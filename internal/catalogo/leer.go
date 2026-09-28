package catalogo

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"singularity/internal/nucleo/snapshot"
)

// Lector lee el catálogo publicado. La base es fuente de verdad pero no
// camino de lectura: solo se consulta al construir el snapshot y en el
// polling de la versión (Bloque A.4).
type Lector struct{ pool *pgxpool.Pool }

// NuevoLector crea el lector sobre un pool ya abierto.
func NuevoLector(pool *pgxpool.Pool) *Lector { return &Lector{pool: pool} }

// Version devuelve sing_catalogo_version.version.
func (l *Lector) Version(ctx context.Context) (int64, error) {
	var v int64
	err := l.pool.QueryRow(ctx, `SELECT version FROM sing_catalogo_version WHERE id = 1`).Scan(&v)
	return v, err
}

// Leer devuelve el catálogo publicado en una única transacción de solo
// lectura (REPEATABLE READ), para que la versión y las filas sean
// consistentes entre sí.
//
// Se leen: los servicios PUBLICADO con sus parámetros y grants habilitados;
// las fuentes PUBLICADO y las referidas por un servicio publicado (para que
// el snapshot detecte un servicio sobre una fuente despublicada, A36); y
// todos los consumidores (uno deshabilitado responde 403, A25).
func (l *Lector) Leer(ctx context.Context) (*snapshot.Catalogo, error) {
	var cat snapshot.Catalogo
	err := pgx.BeginTxFunc(ctx, l.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT version FROM sing_catalogo_version WHERE id = 1`).Scan(&cat.VersionCatalogo); err != nil {
			return fmt.Errorf("versión: %w", err)
		}

		filas, err := tx.Query(ctx, `
			SELECT id_fuente, nombre, coalesce(descripcion, ''), tipo_fuente, estado, detalles_conexion::text
			FROM sing_fuentes_servicios f
			WHERE estado = 'PUBLICADO'
			   OR EXISTS (SELECT 1 FROM sing_servicios s WHERE s.id_fuente = f.id_fuente AND s.estado = 'PUBLICADO')
			ORDER BY id_fuente`)
		if err != nil {
			return fmt.Errorf("fuentes: %w", err)
		}
		for filas.Next() {
			var f snapshot.FuenteFila
			var det string
			if err := filas.Scan(&f.ID, &f.Nombre, &f.Descripcion, &f.Tipo, &f.Estado, &det); err != nil {
				filas.Close()
				return err
			}
			f.Detalles = json.RawMessage(det) // texto tal cual: referencias sin resolver (A22)
			cat.Fuentes = append(cat.Fuentes, f)
		}
		if err := filas.Err(); err != nil {
			return err
		}

		porID := map[int64]int{}
		filas, err = tx.Query(ctx, `
			SELECT id_servicio, id_fuente, nombre, metodo, endpoint, patron_normalizado, operacion,
			       coalesce(forma_retorno, ''), estado, cuota_por_minuto, plazo_ms, cuerpo_max_bytes
			FROM sing_servicios WHERE estado = 'PUBLICADO' ORDER BY id_servicio`)
		if err != nil {
			return fmt.Errorf("servicios: %w", err)
		}
		for filas.Next() {
			var s snapshot.ServicioFila
			if err := filas.Scan(&s.ID, &s.FuenteID, &s.Nombre, &s.Metodo, &s.Endpoint, &s.PatronNormalizado, &s.Operacion,
				&s.FormaRetorno, &s.Estado, &s.CuotaPorMinuto, &s.PlazoMs, &s.CuerpoMaxBytes); err != nil {
				filas.Close()
				return err
			}
			s.Parametros, s.Grants = []snapshot.ParametroFila{}, []snapshot.GrantFila{}
			porID[s.ID] = len(cat.Servicios)
			cat.Servicios = append(cat.Servicios, s)
		}
		if err := filas.Err(); err != nil {
			return err
		}

		filas, err = tx.Query(ctx, `
			SELECT p.id_parametro, p.id_servicio, p.orden, p.origen_parametro, coalesce(p.nombre_origen, ''),
			       p.nombre_destino, p.destino_parametro, p.tipo_dato, p.obligatorio, p.valor_defecto
			FROM sing_servicios_parametros p JOIN sing_servicios s USING (id_servicio)
			WHERE s.estado = 'PUBLICADO' ORDER BY p.id_servicio, p.orden, p.id_parametro`)
		if err != nil {
			return fmt.Errorf("parámetros: %w", err)
		}
		for filas.Next() {
			var p snapshot.ParametroFila
			var idServicio int64
			if err := filas.Scan(&p.ID, &idServicio, &p.Orden, &p.Origen, &p.NombreOrigen, &p.NombreDestino,
				&p.Destino, &p.TipoDato, &p.Obligatorio, &p.ValorDefecto); err != nil {
				filas.Close()
				return err
			}
			if i, ok := porID[idServicio]; ok {
				cat.Servicios[i].Parametros = append(cat.Servicios[i].Parametros, p)
			}
		}
		if err := filas.Err(); err != nil {
			return err
		}

		filas, err = tx.Query(ctx, `
			SELECT g.id_servicio, g.id_cliente, g.cuota_por_minuto
			FROM sing_clientes_servicios g JOIN sing_servicios s USING (id_servicio)
			WHERE s.estado = 'PUBLICADO' AND g.habilitado ORDER BY g.id_servicio, g.id_cliente`)
		if err != nil {
			return fmt.Errorf("grants: %w", err)
		}
		for filas.Next() {
			var g snapshot.GrantFila
			var idServicio int64
			if err := filas.Scan(&idServicio, &g.ClienteID, &g.CuotaPorMinuto); err != nil {
				filas.Close()
				return err
			}
			if i, ok := porID[idServicio]; ok {
				cat.Servicios[i].Grants = append(cat.Servicios[i].Grants, g)
			}
		}
		if err := filas.Err(); err != nil {
			return err
		}

		filas, err = tx.Query(ctx, `
			SELECT id_cliente, nombre, emisor, claim_identificador, claim_valor, habilitado
			FROM sing_clientes ORDER BY id_cliente`)
		if err != nil {
			return fmt.Errorf("clientes: %w", err)
		}
		for filas.Next() {
			var c snapshot.ClienteFila
			if err := filas.Scan(&c.ID, &c.Nombre, &c.Emisor, &c.ClaimIdentificador, &c.ClaimValor, &c.Habilitado); err != nil {
				filas.Close()
				return err
			}
			cat.Clientes = append(cat.Clientes, c)
		}
		return filas.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("leer catálogo: %w", err)
	}
	return &cat, nil
}
