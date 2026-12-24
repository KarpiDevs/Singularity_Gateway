//go:build integracion

package catalogo

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"singularity/internal/pruebas/pgprueba"
	"singularity/migraciones"
)

func TestMain(m *testing.M) { os.Exit(pgprueba.Principal(m)) }

// baseSembrada devuelve una conexión a una base nueva con esquema y semillas dev.
func baseSembrada(t *testing.T) *pgx.Conn {
	t.Helper()
	conn := pgprueba.Conectar(t, pgprueba.NuevaBase(t))
	if _, err := Migrar(context.Background(), conn, migraciones.Archivos, "dev"); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestMigrarBaseVaciaEIdempotente(t *testing.T) {
	ctx := context.Background()
	conn := pgprueba.Conectar(t, pgprueba.NuevaBase(t))

	hechas, err := Migrar(ctx, conn, migraciones.Archivos, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(hechas) < 3 {
		t.Fatalf("se aplicaron %d migraciones, se esperaban esquema + semillas", len(hechas))
	}
	otra, err := Migrar(ctx, conn, migraciones.Archivos, "dev")
	if err != nil {
		t.Fatalf("reaplicar: %v", err)
	}
	if len(otra) != 0 {
		t.Fatalf("reaplicar aplicó %d migraciones; debe ser idempotente", len(otra))
	}
	var version int64
	if err := conn.QueryRow(ctx, `SELECT version FROM sing_catalogo_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 3 {
		t.Errorf("version = %d; cada semilla (tres) la incrementa una vez (A44 §3)", version)
	}
}

func TestMigrarRechazaScriptEditado(t *testing.T) {
	ctx := context.Background()
	conn := pgprueba.Conectar(t, pgprueba.NuevaBase(t))
	fs1 := fstest.MapFS{"esquema/0001.sql": {Data: []byte("CREATE TABLE t (a int);")}}
	if _, err := Migrar(ctx, conn, fs1, ""); err != nil {
		t.Fatal(err)
	}
	fs2 := fstest.MapFS{"esquema/0001.sql": {Data: []byte("CREATE TABLE t (a int, b int);")}}
	if _, err := Migrar(ctx, conn, fs2, ""); err == nil || !strings.Contains(err.Error(), "otro contenido") {
		t.Fatalf("se esperaba rechazo por contenido modificado, err = %v", err)
	}
}

func TestPatronNormalizado(t *testing.T) {
	conn := pgprueba.Conectar(t, pgprueba.NuevaBase(t))
	ctx := context.Background()
	if _, err := Migrar(ctx, conn, migraciones.Archivos, ""); err != nil {
		t.Fatal(err)
	}
	casos := map[string]string{
		"/":                        "/",
		"/Clientes/{cedula}/":      "/clientes/{}",
		"/cuentas/{n}/movimientos": "/cuentas/{}/movimientos",
		"/proxy/ERP/**":            "/proxy/erp/**",
		"/a/{x}/b/{y}":             "/a/{}/b/{}",
	}
	for entrada, quiero := range casos {
		var got string
		if err := conn.QueryRow(ctx, `SELECT sing_normalizar_patron($1)`, entrada).Scan(&got); err != nil {
			t.Errorf("%s: %v", entrada, err)
			continue
		}
		if got != quiero {
			t.Errorf("normalizar(%q) = %q, quiero %q", entrada, got, quiero)
		}
	}
}

// Cada caso intenta una escritura inválida y comprueba el rechazo (plan, fase 1).
func TestTriggersRechazanCatalogoInvalido(t *testing.T) {
	conn := baseSembrada(t)
	const (
		violacionCheck = "23514"
		violacionUnica = "23505"
	)
	oracle := `(SELECT id_fuente FROM sing_fuentes_servicios WHERE nombre = 'oracle-demo')`
	http := `(SELECT id_fuente FROM sing_fuentes_servicios WHERE nombre = 'erp-http')`
	svc := func(n string) string { return `(SELECT id_servicio FROM sing_servicios WHERE nombre = '` + n + `')` }

	casos := []struct {
		nombre, sql, sqlstate, regla string
	}{
		{"patron ambiguo", `INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno)
			VALUES (` + oracle + `, 'x', 'GET', '/clientes/{id}', 'A.B', 'TERNA')`, violacionUnica, "Bloque A / A44"},
		{"patron ambiguo por mayúsculas y barra final", `INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno)
			VALUES (` + oracle + `, 'x', 'GET', '/CLIENTES/{otra}/', 'A.B', 'TERNA')`, violacionUnica, "Bloque A"},
		{"wildcard no final", `INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion)
			VALUES (` + http + `, 'x', 'GET', '/proxy/**/facturas', '/')`, violacionCheck, "A14.2"},
		{"doble wildcard", `INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion)
			VALUES (` + http + `, 'x', 'GET', '/proxy/**/**', '/')`, violacionCheck, "A14.3"},
		{"wildcard en fuente oracle", `INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno)
			VALUES (` + oracle + `, 'x', 'GET', '/o/**', 'A.B', 'TERNA')`, violacionCheck, "A14.1"},
		{"wildcard con parámetro QUERY", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("erp-passthrough") + `, 'QUERY', 'q', 'q', 'QUERY', 'CADENA')`, violacionCheck, "A14.4"},
		{"wildcard con parámetro BODY", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("erp-passthrough") + `, 'BODY', NULL, 'b', 'BODY', 'JSON')`, violacionCheck, "A14.4 / A40"},
		{"segmento inválido", `INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno)
			VALUES (` + oracle + `, 'x', 'GET', '/a/b%2Fc', 'A.B', 'TERNA')`, violacionCheck, "Bloque A"},
		{"variable repetida", `INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno)
			VALUES (` + oracle + `, 'x', 'GET', '/r/{a}/{a}', 'A.B', 'TERNA')`, violacionCheck, "Bloque A"},
		{"CONTEXTO fuera del vocabulario", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("clientes-consultar") + `, 'CONTEXTO', 'token.email', 'P_X', 'PARAM_DB', 'CADENA')`, violacionCheck, "A35"},
		{"BODY no JSON", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("clientes-consultar") + `, 'BODY', NULL, 'P_B', 'PARAM_DB', 'CADENA')`, violacionCheck, "A40"},
		{"BODY con nombre de origen", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("clientes-consultar") + `, 'BODY', 'cuerpo', 'P_B', 'PARAM_DB', 'JSON')`, violacionCheck, "A44"},
		{"segundo BODY", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("clientes-alta") + `, 'BODY', NULL, 'P_OTRO', 'PARAM_DB', 'JSON')`, violacionCheck, "A40"},
		{"tipo_dato fuera del catálogo", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("clientes-consultar") + `, 'QUERY', 'f', 'P_F', 'PARAM_DB', 'FLOAT')`, violacionCheck, "A40"},
		{"CONSTANTE sin valor", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("clientes-consultar") + `, 'CONSTANTE', 'P_K', 'P_K', 'PARAM_DB', 'CADENA')`, violacionCheck, "§6"},
		{"destino colisionado", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("clientes-consultar") + `, 'QUERY', 'otro', 'P_CEDULA', 'PARAM_DB', 'CADENA')`, violacionUnica, "§6 uq_param_destino"},
		{"PARAM_DB en fuente http", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato, valor_defecto)
			VALUES (` + svc("erp-passthrough") + `, 'CONSTANTE', 'k', 'k', 'PARAM_DB', 'CADENA', 'v')`, violacionCheck, "§6"},
		{"HEADER en fuente oracle", `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			VALUES (` + svc("clientes-consultar") + `, 'QUERY', 'h', 'X-H', 'HEADER', 'CADENA')`, violacionCheck, "§6"},
		{"operación oracle con inyección", `UPDATE sing_servicios SET operacion = 'FUENTE.PKG; DROP TABLE X' WHERE nombre = 'clientes-consultar'`, violacionCheck, "A41"},
		{"operación oracle con cuatro componentes", `UPDATE sing_servicios SET operacion = 'A.B.C.D' WHERE nombre = 'clientes-consultar'`, violacionCheck, "A41"},
		{"operación oracle entre comillas", `UPDATE sing_servicios SET operacion = '"FUENTE"."PKG"' WHERE nombre = 'clientes-consultar'`, violacionCheck, "A41"},
		{"oracle sin forma de retorno", `UPDATE sing_servicios SET forma_retorno = NULL WHERE nombre = 'clientes-consultar'`, violacionCheck, "A41"},
		{"forma de retorno en fuente http", `UPDATE sing_servicios SET forma_retorno = 'TERNA' WHERE nombre = 'erp-passthrough'`, violacionCheck, "A41"},
		{"postgres sin forma de retorno (R8)", `UPDATE sing_servicios SET forma_retorno = NULL WHERE nombre = 'pg-clientes-consultar'`, violacionCheck, "R8"},
		{"postgres con OBJETO (R8)", `UPDATE sing_servicios SET forma_retorno = 'OBJETO' WHERE nombre = 'pg-clientes-consultar'`, violacionCheck, "R8"},
		{"postgres con operación inválida (R8)", `UPDATE sing_servicios SET operacion = 'fuente.f(); DROP' WHERE nombre = 'pg-clientes-consultar'`, violacionCheck, "R8"},
		{"forma de retorno fuera del catálogo", `UPDATE sing_servicios SET forma_retorno = 'CURSOR' WHERE nombre = 'clientes-consultar'`, violacionCheck, "A41"},
		{"publicar con fuente en borrador", `UPDATE sing_fuentes_servicios SET estado = 'BORRADOR' WHERE nombre = 'postgres-demo';
			INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno, estado)
			SELECT id_fuente, 'pg-nuevo', 'GET', '/pg/nuevo', 'fuente.salud', 'TERNA', 'PUBLICADO' FROM sing_fuentes_servicios WHERE nombre = 'postgres-demo'`, violacionCheck, "§6 / A21"},
		{"cambio de tipo de fuente", `UPDATE sing_fuentes_servicios SET tipo_fuente = 'http' WHERE nombre = 'oracle-demo'`, violacionCheck, "A41 / §6"},
		{"versión decreciente", `UPDATE sing_catalogo_version SET version = version - 1`, violacionCheck, "A31"},
		{"segunda fila de versión", `INSERT INTO sing_catalogo_version (id, version) VALUES (2, 9)`, violacionCheck, "A31"},
		{"plazo mayor al máximo", `UPDATE sing_servicios SET plazo_ms = 60001 WHERE nombre = 'clientes-consultar'`, violacionCheck, "Bloque D / A30"},
		{"método no admitido", `UPDATE sing_servicios SET metodo = 'TRACE' WHERE nombre = 'clientes-consultar'`, violacionCheck, "Bloque A"},
	}
	ctx := context.Background()
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			_, err := conn.Exec(ctx, c.sql)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) {
				t.Fatalf("[%s] se esperaba rechazo %s, err = %v", c.regla, c.sqlstate, err)
			}
			if pgErr.Code != c.sqlstate {
				t.Fatalf("[%s] SQLSTATE = %s (%s), quiero %s", c.regla, pgErr.Code, pgErr.Message, c.sqlstate)
			}
		})
	}
}

// Un servicio y sus parámetros se dan de alta en una transacción: la
// validación diferida los evalúa juntos al confirmar.
func TestAltaTransaccionalDeServicio(t *testing.T) {
	conn := baseSembrada(t)
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno, estado)
			SELECT id_fuente, 'nuevo', 'PUT', '/clientes/{cedula}/domicilio', 'FUENTE.PKG_DEMO.DOMICILIO', 'TERNA', 'PUBLICADO'
			FROM sing_fuentes_servicios WHERE nombre = 'oracle-demo'`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato)
			SELECT id_servicio, 'BODY', NULL, 'P_CUERPO', 'PARAM_DB', 'JSON' FROM sing_servicios WHERE nombre = 'nuevo'`)
		return err
	})
	if err != nil {
		t.Fatalf("alta válida rechazada: %v", err)
	}
}
