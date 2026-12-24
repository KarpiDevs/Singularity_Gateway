//go:build integracion

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/pruebas/pgprueba"
)

func TestMain(m *testing.M) { os.Exit(pgprueba.Principal(m)) }

var defectos = contrato.PoliticaFuente{TiempoMaxVerificacion: 10 * time.Second, FactorCola: 2, RespuestaMaxBytes: 32 << 20}

func conectar(t *testing.T, extra string) (*Conector, string) {
	t.Helper()
	dsn := pgprueba.NuevaBase(t)
	if _, err := pgprueba.Conectar(t, dsn).Exec(context.Background(), pgprueba.FuenteDemo); err != nil {
		t.Fatal(err)
	}
	c := &Conector{}
	d := fmt.Sprintf(`{"conexion":{"cadena":%q}%s}`, dsn, extra)
	if _, err := c.Inicializar(context.Background(), contrato.DescriptorFuente{Detalles: json.RawMessage(d), Defectos: defectos}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Liberar(context.Background()) })
	return c, dsn
}

func ejecutar(c *Conector, op, forma string, ps ...contrato.Parametro) (contrato.Envelope, error, contrato.Descomposicion) {
	g := contrato.NuevoGrabador()
	ini := time.Now()
	env, err := c.Ejecutar(contrato.ConGrabador(context.Background(), g), contrato.Solicitud{Operacion: op, FormaRetorno: forma, Parametros: ps})
	return env, err, g.Descomponer(time.Since(ini))
}

func p(n string, v contrato.Valor) contrato.Parametro {
	return contrato.Parametro{NombreDestino: n, Destino: contrato.DestinoParamDB, Valor: v}
}

func TestVerificacionYTerna(t *testing.T) {
	c, dsn := conectar(t, `,"verificacion":{"operacion":"fuente.salud"}`)
	c2 := &Conector{}
	if n, err := c2.Inicializar(context.Background(), contrato.DescriptorFuente{
		Detalles: json.RawMessage(fmt.Sprintf(`{"conexion":{"cadena":%q},"verificacion":{"operacion":"fuente.salud"}}`, dsn)), Defectos: defectos}); err != nil || n != contrato.NivelDeclarado {
		t.Errorf("verificación declarada: %s %v", n, err)
	}
	c2.Liberar(context.Background())

	const dec = "12345678901234567890.123456789012345678"
	env, err, d := ejecutar(c, "fuente.consultar_cliente", FormaTerna,
		p("p_cedula", contrato.Cadena("1234567")), p("p_monto", contrato.Decimal(dec)), p("p_inactivos", contrato.Booleano(true)))
	if err != nil {
		t.Fatal(err)
	}
	var r map[string]any
	json.Unmarshal(env.Respuesta, &r)
	if env.CodigoHTTP != 200 || r["cedula"] != "1234567" || r["monto"] != dec || r["inactivos"] != true || len(env.Cabeceras["X-SyN-Version"]) != 2 {
		t.Errorf("%d %v %v", env.CodigoHTTP, r, env.Cabeceras)
	}
	if !d.HuboAdquisicion || !d.HuboRuntime {
		t.Errorf("marcas: %+v", d)
	}
}

// R7: P0001 -> 400 con el MESSAGE; otro SQLSTATE -> 502 sin detalle.
func TestTraduccion(t *testing.T) {
	c, _ := conectar(t, "")
	var eg *contrato.ErrorGateway
	_, err, _ := ejecutar(c, "fuente.consultar_cliente", FormaTerna, p("p_cedula", contrato.Cadena("BLOQUEADO")))
	if !errors.As(err, &eg) || eg.Estado != 400 || eg.Detalles != "Cliente bloqueado" || eg.CodigoNativo != "SQLSTATE P0001" {
		t.Errorf("P0001: %+v", eg)
	}
	_, err, _ = ejecutar(c, "fuente.consultar_cliente", FormaTerna, p("p_cedula", contrato.Cadena("SIN_TABLA")))
	if !errors.As(err, &eg) || eg.Estado != 502 || eg.Detalles != "" || eg.CodigoNativo != "SQLSTATE 42P01" {
		t.Errorf("42P01: %+v", eg)
	}
	env, err, _ := ejecutar(c, "fuente.consultar_cliente", FormaTerna, p("p_cedula", contrato.Cadena("NEGOCIO")))
	if err != nil || env.CodigoHTTP != 422 || string(env.Respuesta) != `{"error":"CEDULA_INVALIDA"}` {
		t.Errorf("rechazo de negocio: %d %s %v", env.CodigoHTTP, env.Respuesta, err)
	}
	_, err, _ = ejecutar(c, "fuente.no_existe", FormaTerna)
	if !errors.As(err, &eg) || eg.Estado != 502 {
		t.Errorf("función inexistente: %+v", eg)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err = c.Ejecutar(ctx, contrato.Solicitud{Operacion: "fuente.lento", FormaRetorno: FormaTerna, Parametros: []contrato.Parametro{p("p_segundos", contrato.Entero(3))}})
	if !errors.As(err, &eg) || eg.Codigo != contrato.TiempoAgotado {
		t.Errorf("plazo: %v", err)
	}
}

// R16: el servidor termina la sesión mientras ejecuta (pg_terminate_backend,
// 57P01): 502 sin detalle, marcado como conexión perdida.
func TestSesionTerminadaDuranteLaEjecucion(t *testing.T) {
	c, dsn := conectar(t, "")
	adm := pgprueba.Conectar(t, dsn)
	hecho := make(chan struct{})
	defer func() { <-hecho }() // la goroutine usa adm: termina antes que el Cleanup
	go func() {
		defer close(hecho)
		for i := 0; i < 50; i++ {
			time.Sleep(100 * time.Millisecond)
			var n int
			_ = adm.QueryRow(context.Background(),
				`SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE query LIKE '%fuente.lento%' AND pid <> pg_backend_pid()`).Scan(&n)
			if n > 0 {
				return
			}
		}
	}()
	_, err, _ := ejecutar(c, "fuente.lento", FormaTerna, p("p_segundos", contrato.Entero(10)))
	var eg *contrato.ErrorGateway
	if !errors.As(err, &eg) || eg.Estado != 502 || eg.Codigo != contrato.FalloServicio || eg.Detalles != "" || !eg.ConexionPerdida {
		t.Fatalf("sesión terminada: %+v (%v)", eg, err)
	}
}

// JSON (no jsonb) conserva el cuerpo sin normalizarlo; UTF-8 multibyte > 32 KB.
func TestJSONClobYCuerpo(t *testing.T) {
	c, _ := conectar(t, "")
	cuerpo, _ := json.Marshal(map[string]string{"texto": strings.Repeat("ñandú-€-漢字-", 4000)})
	cuerpo = append([]byte(`{ "orden" : 1, `), cuerpo[1:]...) // espacios y orden propios
	env, err, _ := ejecutar(c, "fuente.alta_cliente", FormaJSONClob, p("p_cuerpo", contrato.DocumentoJSON(cuerpo)), p("p_usuario", contrato.Cadena("u7")))
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Usuario string          `json:"usuario"`
		Cuerpo  json.RawMessage `json:"cuerpo"`
	}
	if err := json.Unmarshal(env.Respuesta, &r); err != nil || env.CodigoHTTP != 201 || r.Usuario != "u7" {
		t.Fatalf("%v %d %s", err, env.CodigoHTTP, r.Usuario)
	}
	if string(r.Cuerpo) != string(cuerpo) {
		t.Error("el cuerpo volvió alterado")
	}
}

func TestFechas(t *testing.T) {
	c, _ := conectar(t, "")
	zona := time.FixedZone("PY", -3*3600)
	env, err, _ := ejecutar(c, "fuente.movimientos", FormaJSONClob, p("p_desde", contrato.Fecha{Anio: 2026, Mes: 2, Dia: 28}),
		p("p_hasta", contrato.FechaHora{Time: time.Date(2026, 9, 22, 23, 30, 0, 5e8, zona)}))
	if err != nil {
		t.Fatal(err)
	}
	var r map[string]string
	json.Unmarshal(env.Respuesta, &r)
	if r["desde"] != "2026-02-28" || r["hasta_utc"] != "2026-09-23T02:30:00.500" {
		t.Errorf("fechas: %v", r)
	}
}

// El enlace por nombre tolera un argumento opcional agregado al principio.
func TestArgumentoOpcionalAgregado(t *testing.T) {
	c, dsn := conectar(t, "")
	db := pgprueba.Conectar(t, dsn)
	// PostgreSQL exige DEFAULT en todo argumento posterior a uno con DEFAULT.
	crear := func(extra string) {
		t.Helper()
		if _, err := db.Exec(context.Background(), `DROP FUNCTION IF EXISTS fuente.evoluciona;
			CREATE FUNCTION fuente.evoluciona(`+extra+`p_a text DEFAULT NULL, OUT codigo_http int, OUT cabeceras json, OUT respuesta text)
			LANGUAGE sql AS $$ SELECT 200, NULL::json, to_json(p_a)::text $$`); err != nil {
			t.Fatal(err)
		}
	}
	crear("")
	if env, err, _ := ejecutar(c, "fuente.evoluciona", FormaTerna, p("p_a", contrato.Cadena("x"))); err != nil || string(env.Respuesta) != `"x"` {
		t.Fatalf("antes: %s %v", env.Respuesta, err)
	}
	crear("p_nuevo int DEFAULT 0, ")
	if env, err, _ := ejecutar(c, "fuente.evoluciona", FormaTerna, p("p_a", contrato.Cadena("y"))); err != nil || string(env.Respuesta) != `"y"` {
		t.Errorf("después: %s %v", env.Respuesta, err)
	}
}

// A27: saturación con la cola llena; la ocupación refleja el pool.
func TestSaturacion(t *testing.T) {
	c, _ := conectar(t, `,"pool":{"max_abiertas":2,"factor_cola":1}`)
	var wg sync.WaitGroup
	res := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Go(func() {
			_, err, _ := ejecutar(c, "fuente.lento", FormaTerna, p("p_segundos", contrato.Entero(1)))
			res <- err
		})
	}
	time.Sleep(400 * time.Millisecond)
	if oc := c.Ocupacion(); oc.EnUso != 2 || oc.EnCola != 2 {
		t.Errorf("ocupación: %+v", oc)
	}
	wg.Wait()
	close(res)
	ok, sat := 0, 0
	for err := range res {
		var eg *contrato.ErrorGateway
		if err == nil {
			ok++
		} else if errors.As(err, &eg) && eg.Codigo == contrato.Saturacion {
			sat++
		} else {
			t.Errorf("inesperado: %v", err)
		}
	}
	if ok != 4 || sat != 2 {
		t.Errorf("ok=%d saturadas=%d", ok, sat)
	}
}
