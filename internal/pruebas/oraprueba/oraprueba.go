//go:build integracion

// Package oraprueba levanta Oracle Free con testcontainers, una vez por
// paquete de tests, y crea el paquete FUENTE.PKG_DEMO.
package oraprueba

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godror/godror"
	"github.com/godror/godror/dsn"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

//go:embed pkg_demo.sql
var pkgDemo string

// Imagen de Oracle Free usada en las pruebas.
const Imagen = "gvenzl/oracle-free:23-slim-faststart"

// Credenciales del esquema de la fuente de prueba.
const (
	Usuario = "fuente"
	Clave   = "fuente"
)

var (
	once       sync.Once
	cadena     string
	errInicio  error
	contenedor testcontainers.Container
)

// Principal se usa desde TestMain.
func Principal(m *testing.M) int {
	codigo := m.Run()
	if contenedor != nil {
		_ = contenedor.Terminate(context.Background())
	}
	return codigo
}

func iniciar() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        Imagen,
			ExposedPorts: []string{"1521/tcp"},
			Env:          map[string]string{"ORACLE_PASSWORD": "singularity", "APP_USER": Usuario, "APP_USER_PASSWORD": Clave},
			WaitingFor:   wait.ForLog("DATABASE IS READY TO USE!").WithStartupTimeout(8 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		errInicio = err
		return
	}
	contenedor = c
	host, err := c.Host(ctx)
	if err != nil {
		errInicio = err
		return
	}
	puerto, err := c.MappedPort(ctx, "1521/tcp")
	if err != nil {
		errInicio = err
		return
	}
	cadena = fmt.Sprintf("%s:%s/FREEPDB1", host, puerto.Port())
	db := Abrir(cadena)
	defer db.Close()
	for _, bloque := range strings.Split(pkgDemo, "\n/\n") {
		if bloque = strings.TrimSpace(bloque); bloque == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, bloque); err != nil {
			errInicio = fmt.Errorf("crear PKG_DEMO: %w", err)
			return
		}
	}
	var estado string
	if err := db.QueryRowContext(ctx, `SELECT status FROM user_objects WHERE object_name = 'PKG_DEMO' AND object_type = 'PACKAGE BODY'`).Scan(&estado); err != nil || estado != "VALID" {
		var errs []string
		if filas, e := db.QueryContext(ctx, `SELECT line || ': ' || text FROM user_errors WHERE name = 'PKG_DEMO' ORDER BY sequence`); e == nil {
			for filas.Next() {
				var l string
				_ = filas.Scan(&l)
				errs = append(errs, l)
			}
			filas.Close()
		}
		errInicio = fmt.Errorf("PKG_DEMO en estado %q: %v %s", estado, err, strings.Join(errs, " | "))
	}
}

// Cadena devuelve la cadena Easy Connect de la base de prueba.
func Cadena(t *testing.T) string {
	t.Helper()
	once.Do(iniciar)
	if errInicio != nil {
		t.Fatalf("oracle de prueba: %v", errInicio)
	}
	return cadena
}

// Abrir abre una conexión directa (para preparar datos en los tests).
func Abrir(cadena string) *sql.DB {
	var p dsn.ConnectionParams
	p.Username, p.Password, p.ConnectString = Usuario, dsn.NewPassword(Clave), cadena
	return sql.OpenDB(godror.NewConnector(p))
}
