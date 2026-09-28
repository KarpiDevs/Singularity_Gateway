// Package catalogo accede a la base de configuración: aplica las migraciones
// versionadas y lee el catálogo publicado para construir el snapshot.
package catalogo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// claveBloqueo serializa migraciones concurrentes (varias réplicas o
// operadores) con un advisory lock de sesión.
const claveBloqueo int64 = 0x53494E47 // "SING"

// Migracion es un script aplicado o por aplicar.
type Migracion struct {
	Conjunto string // "esquema" o "semillas/<entorno>"
	Nombre   string // nombre de archivo, define el orden
	Resumen  string // sha256 del contenido
	sql      string
}

// Migrar aplica sobre conn los scripts del conjunto "esquema" y, si entorno
// no es vacío, los de "semillas/<entorno>". Cada script corre en su propia
// transacción y se registra en sing_migraciones. Reaplicar es idempotente;
// un script ya aplicado cuyo contenido cambió es un error.
func Migrar(ctx context.Context, conn *pgx.Conn, archivos fs.FS, entorno string) ([]Migracion, error) {
	conjuntos := []string{"esquema"}
	if entorno != "" {
		conjuntos = append(conjuntos, path.Join("semillas", entorno))
	}
	var pendientes []Migracion
	for _, c := range conjuntos {
		ms, err := leerConjunto(archivos, c)
		if err != nil {
			return nil, err
		}
		pendientes = append(pendientes, ms...)
	}

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, claveBloqueo); err != nil {
		return nil, fmt.Errorf("tomar bloqueo de migración: %w", err)
	}
	defer conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, claveBloqueo) //nolint:errcheck

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS sing_migraciones (
		conjunto    text        NOT NULL,
		nombre      text        NOT NULL,
		resumen     text        NOT NULL,
		aplicada_en timestamptz NOT NULL DEFAULT now(),
		PRIMARY KEY (conjunto, nombre))`); err != nil {
		return nil, fmt.Errorf("crear sing_migraciones: %w", err)
	}

	aplicadas := map[string]string{}
	filas, err := conn.Query(ctx, `SELECT conjunto, nombre, resumen FROM sing_migraciones`)
	if err != nil {
		return nil, fmt.Errorf("leer sing_migraciones: %w", err)
	}
	for filas.Next() {
		var c, n, r string
		if err := filas.Scan(&c, &n, &r); err != nil {
			filas.Close()
			return nil, err
		}
		aplicadas[c+"/"+n] = r
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}

	var hechas []Migracion
	for _, m := range pendientes {
		if r, ok := aplicadas[m.Conjunto+"/"+m.Nombre]; ok {
			if r != m.Resumen {
				return hechas, fmt.Errorf("migración %s/%s ya aplicada con otro contenido: los scripts aplicados no se editan, se agrega uno nuevo", m.Conjunto, m.Nombre)
			}
			continue
		}
		if err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, m.sql); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO sing_migraciones (conjunto, nombre, resumen) VALUES ($1, $2, $3)`,
				m.Conjunto, m.Nombre, m.Resumen)
			return err
		}); err != nil {
			return hechas, fmt.Errorf("aplicar %s/%s: %w", m.Conjunto, m.Nombre, err)
		}
		hechas = append(hechas, m)
	}
	return hechas, nil
}

func leerConjunto(archivos fs.FS, dir string) ([]Migracion, error) {
	entradas, err := fs.ReadDir(archivos, dir)
	if err != nil {
		return nil, fmt.Errorf("leer conjunto %s: %w", dir, err)
	}
	var out []Migracion
	for _, e := range entradas {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		b, err := fs.ReadFile(archivos, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		suma := sha256.Sum256(b)
		out = append(out, Migracion{Conjunto: dir, Nombre: e.Name(), Resumen: hex.EncodeToString(suma[:]), sql: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nombre < out[j].Nombre })
	return out, nil
}
