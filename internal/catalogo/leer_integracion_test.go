//go:build integracion

package catalogo

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/snapshot"
	"singularity/internal/pruebas/pgprueba"
	"singularity/migraciones"
)

func lectorSembrado(t *testing.T) (*Lector, *pgxpool.Pool) {
	t.Helper()
	dsn := pgprueba.NuevaBase(t)
	conn := pgprueba.Conectar(t, dsn)
	if _, err := Migrar(context.Background(), conn, migraciones.Archivos, "dev"); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return NuevoLector(pool), pool
}

// Integración base -> snapshot con la semilla dev (plan, fase 9).
func TestLeerSemillaYConstruir(t *testing.T) {
	l, _ := lectorSembrado(t)
	ctx := context.Background()
	v, err := l.Version(ctx)
	if err != nil || v != 3 {
		t.Fatalf("versión = %d, %v (tres semillas dev)", v, err)
	}
	cat, err := l.Leer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s, err := snapshot.Construir(cat)
	if err != nil {
		t.Fatalf("la semilla dev no construye un snapshot válido: %v", err)
	}
	if len(s.Servicios) != 6 {
		t.Errorf("servicios publicados = %d, quiero 6 (3 oracle, 2 postgres, 1 passthrough)", len(s.Servicios))
	}
	m, ok := s.Rutas.Buscar("GET", "/cuentas/001-2/movimientos")
	if !ok {
		t.Fatal("ruta de movimientos no resuelta")
	}
	srv := m.Valor
	if srv.Fuente.Tipo != "oracle" || srv.FormaRetorno != "JSON_CLOB" || srv.Plazo.Seconds() != 60 {
		t.Errorf("objeto resuelto: %+v", srv)
	}
	if len(srv.Parametros) != 6 || srv.Parametros[3].Defecto != contrato.Decimal("0") {
		t.Errorf("parámetros: %+v", srv.Parametros)
	}
	if len(srv.Habilitados) != 1 {
		t.Errorf("grants = %v", srv.Habilitados)
	}
	claims := map[string]string{"client_id": "app-demo"}
	c := s.ResolverConsumidor("https://emisor.dev.singularity", func(n string) (string, bool) { v, ok := claims[n]; return v, ok })
	if c == nil || c.Nombre != "app-demo" {
		t.Errorf("consumidor: %+v", c)
	}
	// Los detalles llegan sin resolver (A22).
	if got := string(srv.Fuente.Detalles); !strings.Contains(got, `"$secreto"`) {
		t.Errorf("detalles: %s", got)
	}
	// D3: la semilla 0003 llevó todas las referencias al espacio SING_SECRETO_.
	for _, f := range cat.Fuentes {
		if _, _, err := snapshot.ResolverSecretos(f.Detalles, func(string) (string, bool) { return "v", true }); err != nil {
			t.Errorf("fuente %s: %v · %s", f.Nombre, err, f.Detalles)
		}
	}
}

// A36 condición 3: la base admite despublicar una fuente con servicios
// publicados (la cascada está diferida); el snapshot rechaza ese estado.
func TestFuenteDespublicadaRechazaSnapshot(t *testing.T) {
	l, pool := lectorSembrado(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE sing_fuentes_servicios SET estado = 'BORRADOR' WHERE nombre = 'oracle-demo';
		UPDATE sing_catalogo_version SET version = version + 1`); err != nil {
		t.Fatal(err)
	}
	cat, err := l.Leer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = snapshot.Construir(cat)
	var inv *snapshot.ErrCatalogoInvalido
	if !errors.As(err, &inv) || inv.Violaciones[0].Regla != "fuente_publicada" {
		t.Fatalf("se esperaba rechazo por fuente_publicada, err = %v", err)
	}
}
