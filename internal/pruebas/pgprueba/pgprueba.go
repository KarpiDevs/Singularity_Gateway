//go:build integracion

// Package pgprueba levanta un PostgreSQL efímero con testcontainers para los
// tests de integración y entrega una base vacía por test.
package pgprueba

import (
	"context"
	_ "embed"
	"fmt"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// FuenteDemo crea el esquema "fuente" con las funciones de prueba del
// conector PostgreSQL (R7, R8).
//
//go:embed fuente_demo.sql
var FuenteDemo string

var (
	once       sync.Once
	baseDSN    string
	errInicio  error
	contador   atomic.Int64
	contenedor testcontainers.Container
)

// Principal se usa desde TestMain: levanta el contenedor, corre los tests y
// lo descarta.
func Principal(m *testing.M) int {
	codigo := m.Run()
	if contenedor != nil {
		_ = contenedor.Terminate(context.Background())
	}
	return codigo
}

func iniciar() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, err := postgres.Run(ctx, "postgres:17",
		postgres.WithDatabase("postgres"),
		postgres.WithUsername("singularity"),
		postgres.WithPassword("singularity"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").
			WithOccurrence(2).WithStartupTimeout(2*time.Minute)),
	)
	if err != nil {
		errInicio = err
		return
	}
	contenedor = c
	baseDSN, errInicio = c.ConnectionString(ctx, "sslmode=disable")
}

// NuevaBase crea una base vacía y devuelve su DSN. Se descarta al terminar el test.
func NuevaBase(t *testing.T) string {
	t.Helper()
	once.Do(iniciar)
	if errInicio != nil {
		t.Fatalf("postgres de prueba: %v", errInicio)
	}
	nombre := fmt.Sprintf("prueba_%d_%d", os.Getpid(), contador.Add(1))
	ctx := context.Background()
	adm, err := pgx.Connect(ctx, baseDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer adm.Close(ctx)
	if _, err := adm.Exec(ctx, "CREATE DATABASE "+nombre); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		adm, err := pgx.Connect(context.Background(), baseDSN)
		if err == nil {
			_, _ = adm.Exec(context.Background(), "DROP DATABASE IF EXISTS "+nombre+" WITH (FORCE)")
			adm.Close(context.Background())
		}
	})
	u, _ := url.Parse(baseDSN)
	u.Path = "/" + nombre
	return u.String()
}

// Conectar abre una conexión a dsn que se cierra al terminar el test.
func Conectar(t *testing.T, dsn string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}
