//go:build integracion

package oracle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/pruebas/oraprueba"
)

func TestMain(m *testing.M) { os.Exit(oraprueba.Principal(m)) }

var defectos = contrato.PoliticaFuente{IntervaloRecuperacion: time.Minute, IntentosRecuperacion: 5,
	TiempoMaxVerificacion: 30 * time.Second, FactorCola: 2, RespuestaMaxBytes: 32 << 20}

func detalles(cadena, extra string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"conexion":{"cadena":%q,"usuario":%q,"clave":%q}%s}`,
		cadena, oraprueba.Usuario, oraprueba.Clave, extra))
}

func conectar(t *testing.T, extra string) *Conector {
	t.Helper()
	c := &Conector{}
	nivel, err := c.Inicializar(context.Background(), contrato.DescriptorFuente{ID: 1, Tipo: Tipo, Detalles: detalles(oraprueba.Cadena(t), extra), Defectos: defectos})
	if err != nil {
		t.Fatalf("inicializar (%s): %v", nivel, err)
	}
	t.Cleanup(func() { c.Liberar(context.Background()) })
	return c
}

func ejecutar(t *testing.T, c *Conector, op, forma string, ps ...contrato.Parametro) (contrato.Envelope, error, contrato.Descomposicion) {
	t.Helper()
	g := contrato.NuevoGrabador()
	inicio := time.Now()
	env, err := c.Ejecutar(contrato.ConGrabador(context.Background(), g), contrato.Solicitud{Operacion: op, FormaRetorno: forma, Parametros: ps})
	return env, err, g.Descomponer(time.Since(inicio))
}

func p(nombre string, v contrato.Valor) contrato.Parametro {
	return contrato.Parametro{NombreDestino: nombre, Destino: contrato.DestinoParamDB, Valor: v}
}

// A20: verificación en dos niveles.
func TestVerificacionDosNiveles(t *testing.T) {
	cadena := oraprueba.Cadena(t)
	casos := []struct {
		extra string
		nivel contrato.NivelVerificacion
		falla bool
	}{
		{"", contrato.NivelBase, false},
		{`,"verificacion":{"operacion":"FUENTE.PKG_DEMO.SALUD"}`, contrato.NivelDeclarado, false},
		{`,"verificacion":{"operacion":"FUENTE.PKG_DEMO.DEVUELVE_500"}`, contrato.NivelBase, true},
		{`,"verificacion":{"operacion":"FUENTE.PKG_DEMO.NO_EXISTE"}`, contrato.NivelBase, true},
	}
	for _, k := range casos {
		c := &Conector{}
		nivel, err := c.Inicializar(context.Background(), contrato.DescriptorFuente{Detalles: detalles(cadena, k.extra), Defectos: defectos})
		c.Liberar(context.Background())
		if (err != nil) != k.falla || (!k.falla && nivel != k.nivel) {
			t.Errorf("%s: nivel %s, err %v", k.extra, nivel, err)
		}
	}
	c := &Conector{}
	mala := json.RawMessage(fmt.Sprintf(`{"conexion":{"cadena":%q,"usuario":"fuente","clave":"otra"}}`, cadena))
	if _, err := c.Inicializar(context.Background(), contrato.DescriptorFuente{Detalles: mala, Defectos: defectos}); err == nil {
		t.Error("credencial inválida debía fallar el nivel base")
	}
	c.Liberar(context.Background())
}

// TERNA con enlace por nombre, DECIMAL de 38 dígitos, BOOLEAN y cuatro marcas.
func TestTernaEnlacePorNombre(t *testing.T) {
	c := conectar(t, "")
	const dec = "12345678901234567890.123456789012345678"
	env, err, d := ejecutar(t, c, "FUENTE.PKG_DEMO.CONSULTAR_CLIENTE", FormaTerna,
		p("P_CEDULA", contrato.Cadena("1234567")), p("P_INACTIVOS", contrato.Booleano(true)),
		p("P_CONSUMIDOR", contrato.Cadena("7")), p("P_MONTO", contrato.Decimal(dec)))
	if err != nil {
		t.Fatal(err)
	}
	var r map[string]any
	if err := json.Unmarshal(env.Respuesta, &r); err != nil {
		t.Fatalf("%v: %s", err, env.Respuesta)
	}
	if env.CodigoHTTP != 200 || r["cedula"] != "1234567" || r["inactivos"] != "true" || r["consumidor"] != "7" || r["version"] != float64(1) {
		t.Errorf("eco: %d %v", env.CodigoHTTP, r)
	}
	if r["monto"] != dec {
		t.Errorf("DECIMAL: llegó %v, envié %s", r["monto"], dec)
	}
	if !slices.Equal(env.Cabeceras["X-SyN-Version"], []string{"1", "2"}) {
		t.Errorf("cabeceras: %v", env.Cabeceras)
	}
	if !d.HuboAdquisicion || !d.HuboRuntime || d.Runtime <= 0 || d.ModoInvocacion != ModoDirect {
		t.Errorf("marcas A28: %+v", d)
	}
}

// Plan fase 7: excepción del rango reservado -> 400 con el texto recortado;
// fuera del rango -> 502 sin texto.
func TestTraduccionConOracle(t *testing.T) {
	c := conectar(t, "")
	_, err, d := ejecutar(t, c, "FUENTE.PKG_DEMO.CONSULTAR_CLIENTE", FormaTerna, p("P_CEDULA", contrato.Cadena("BLOQUEADO")))
	var eg *contrato.ErrorGateway
	if !errors.As(err, &eg) || eg.Estado != 400 || eg.Detalles != "Cliente bloqueado" || eg.CodigoNativo != "ORA-20001" {
		t.Errorf("rango reservado: %+v", eg)
	}
	if !d.HuboRuntime {
		t.Error("una excepción del motor sí tiene runtime")
	}
	_, err, _ = ejecutar(t, c, "FUENTE.PKG_DEMO.CONSULTAR_CLIENTE", FormaTerna, p("P_CEDULA", contrato.Cadena("SIN_TABLA")))
	if !errors.As(err, &eg) || eg.Estado != 502 || eg.Detalles != "" || eg.CodigoNativo != "ORA-00942" {
		t.Errorf("fuera del rango: %+v", eg)
	}
	env, err, _ := ejecutar(t, c, "FUENTE.PKG_DEMO.CONSULTAR_CLIENTE", FormaTerna, p("P_CEDULA", contrato.Cadena("NEGOCIO")))
	if err != nil || env.CodigoHTTP != 422 || string(env.Respuesta) != `{"error":"CEDULA_INVALIDA"}` {
		t.Errorf("rechazo de negocio (A26): %d %s %v", env.CodigoHTTP, env.Respuesta, err)
	}
	env, err, _ = ejecutar(t, c, "FUENTE.PKG_DEMO.DEVUELVE_500", FormaTerna)
	if err != nil || env.CodigoHTTP != 500 {
		t.Errorf("el 500 lo convierte el núcleo (A18), no el conector: %d %v", env.CodigoHTTP, err)
	}
}

// Plan fase 7: CLOB de entrada de más de 32 KB con UTF-8 multibyte.
func TestClobEntradaMultibyte(t *testing.T) {
	c := conectar(t, "")
	texto := strings.Repeat("ñandú-€-漢字-", 4000) // ~ 60 000 caracteres, > 32 KB en bytes y en caracteres
	cuerpo, _ := json.Marshal(map[string]string{"texto": texto})
	env, err, _ := ejecutar(t, c, "FUENTE.PKG_DEMO.ALTA_CLIENTE", FormaJSONClob,
		p("P_CUERPO", contrato.DocumentoJSON(cuerpo)), p("P_USUARIO", contrato.Cadena("usuario-7")))
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Largo   int             `json:"largo"`
		Usuario string          `json:"usuario"`
		Cuerpo  json.RawMessage `json:"cuerpo"`
	}
	if err := json.Unmarshal(env.Respuesta, &r); err != nil {
		t.Fatalf("%v", err)
	}
	if env.CodigoHTTP != 201 || r.Usuario != "usuario-7" {
		t.Errorf("%d %+v", env.CodigoHTTP, r.Usuario)
	}
	if r.Largo != len([]rune(string(cuerpo))) {
		t.Errorf("largo en el motor %d, enviado %d caracteres", r.Largo, len([]rune(string(cuerpo))))
	}
	if string(r.Cuerpo) != string(cuerpo) {
		t.Error("el cuerpo volvió alterado (truncamiento o corrupción de caracteres)")
	}
}

// Fechas y decimales en JSON_CLOB (A40).
func TestFechas(t *testing.T) {
	c := conectar(t, "")
	zona := time.FixedZone("PY", -3*3600)
	env, err, _ := ejecutar(t, c, "FUENTE.PKG_DEMO.MOVIMIENTOS", FormaJSONClob,
		p("P_CUENTA", contrato.Cadena("001-2")), p("P_DESDE", contrato.Fecha{Anio: 2026, Mes: 2, Dia: 28}),
		p("P_HASTA", contrato.FechaHora{Time: time.Date(2026, 9, 22, 23, 30, 0, 500e6, zona)}),
		p("P_MONTO_MIN", contrato.Decimal("-0.5")))
	if err != nil {
		t.Fatal(err)
	}
	var r map[string]any
	json.Unmarshal(env.Respuesta, &r)
	if r["desde"] != "2026-02-28T00:00:00" {
		t.Errorf("FECHA desplazada: %v", r["desde"])
	}
	if r["hasta"] != "2026-09-22T23:30:00.500-03:00" {
		t.Errorf("FECHA_HORA: %v", r["hasta"])
	}
	if r["monto_min"] != "-.5" && r["monto_min"] != "-0.5" {
		t.Errorf("DECIMAL: %v", r["monto_min"])
	}
}

// Plan fase 7: un argumento opcional agregado en la fuente no rompe el enlace
// nominal.
func TestArgumentoOpcionalAgregado(t *testing.T) {
	c := conectar(t, "")
	db := oraprueba.Abrir(oraprueba.Cadena(t))
	defer db.Close()
	crear := func(extra string) {
		t.Helper()
		_, err := db.Exec(`CREATE OR REPLACE PROCEDURE EVOLUCIONA(` + extra + `P_A IN VARCHAR2, P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB) IS
			BEGIN P_CODIGO := 200; P_RESPUESTA := '"' || P_A || '"'; END;`)
		if err != nil {
			t.Fatal(err)
		}
	}
	crear("")
	if env, err, _ := ejecutar(t, c, "FUENTE.EVOLUCIONA", FormaTerna, p("P_A", contrato.Cadena("x"))); err != nil || string(env.Respuesta) != `"x"` {
		t.Fatalf("antes: %s %v", env.Respuesta, err)
	}
	// Argumento nuevo, opcional y en primera posición: el enlace posicional se rompería.
	crear("P_NUEVO IN NUMBER DEFAULT 0, ")
	if env, err, _ := ejecutar(t, c, "FUENTE.EVOLUCIONA", FormaTerna, p("P_A", contrato.Cadena("y"))); err != nil || string(env.Respuesta) != `"y"` {
		t.Errorf("después de agregar un opcional: %s %v", env.Respuesta, err)
	}
}

// Plazo agotado -> TIEMPO_AGOTADO (A41).
func TestTiempoAgotado(t *testing.T) {
	c := conectar(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := c.Ejecutar(ctx, contrato.Solicitud{Operacion: "FUENTE.PKG_DEMO.LENTO", FormaRetorno: FormaTerna,
		Parametros: []contrato.Parametro{p("P_SEGUNDOS", contrato.Entero(5))}})
	var eg *contrato.ErrorGateway
	if !errors.As(err, &eg) || eg.Codigo != contrato.TiempoAgotado {
		t.Errorf("err = %v", err)
	}
}

// Plan fase 7: db.Stats() refleja la ocupación real bajo concurrencia, y la
// cola de A27 rechaza con SATURACION sin runtime.
func TestOcupacionYSaturacion(t *testing.T) {
	c := conectar(t, `,"pool":{"max_abiertas":2,"factor_cola":1}`) // límite: 2 conexiones + 2 en cola
	var wg sync.WaitGroup
	resultados := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Go(func() {
			_, err, _ := ejecutar(t, c, "FUENTE.PKG_DEMO.LENTO", FormaTerna, p("P_SEGUNDOS", contrato.Entero(2)))
			resultados <- err
		})
	}
	time.Sleep(700 * time.Millisecond)
	stats := c.db.Stats()
	oc := c.Ocupacion()
	if stats.InUse != 2 || stats.MaxOpenConnections != 2 || oc.EnUso != 2 || oc.EnCola != 2 {
		t.Errorf("db.Stats durante la carga: en uso %d, máx %d; ocupación %+v", stats.InUse, stats.MaxOpenConnections, oc)
	}
	wg.Wait()
	close(resultados)
	sat, ok := 0, 0
	for err := range resultados {
		var eg *contrato.ErrorGateway
		switch {
		case err == nil:
			ok++
		case errors.As(err, &eg) && eg.Codigo == contrato.Saturacion:
			sat++
		default:
			t.Errorf("error inesperado: %v", err)
		}
	}
	if ok != 4 || sat != 2 {
		t.Errorf("ok=%d saturadas=%d; quiero 4 y 2", ok, sat)
	}
	t.Logf("db.Stats: en uso %d, esperas %d, espera total %v", stats.InUse, stats.WaitCount, stats.WaitDuration)
}

// Plan fase 7: CLOB de salida de 1, 5 y 10 MB, p50 y p95 del gateway propio
// (materialización) y del runtime. El resultado se registra en fase7.md.
func TestClobSalidaGrande(t *testing.T) {
	c := conectar(t, `,"pool":{"max_abiertas":2}`)
	const n = 15
	for _, mb := range []int{1, 5, 10} {
		var propio, runtime []time.Duration
		for i := 0; i < n; i++ {
			env, err, d := ejecutar(t, c, "FUENTE.PKG_DEMO.GRANDE", FormaTerna, p("P_MB", contrato.Entero(mb)))
			if err != nil {
				t.Fatalf("%d MB: %v", mb, err)
			}
			if len(env.Respuesta) < mb<<20 || !json.Valid(env.Respuesta) {
				t.Fatalf("%d MB: %d bytes", mb, len(env.Respuesta))
			}
			propio, runtime = append(propio, d.GatewayPropio), append(runtime, d.Runtime)
		}
		t.Logf("CLOB %2d MB (n=%d): gateway propio p50 %v p95 %v · runtime p50 %v p95 %v",
			mb, n, pct(propio, 50), pct(propio, 95), pct(runtime, 50), pct(runtime, 95))
	}
	// A42: una respuesta mayor al límite se corta sin materializarse.
	c.politica.RespuestaMaxBytes = 2 << 20
	_, err, _ := ejecutar(t, c, "FUENTE.PKG_DEMO.GRANDE", FormaTerna, p("P_MB", contrato.Entero(5)))
	var eg *contrato.ErrorGateway
	if !errors.As(err, &eg) || eg.Codigo != contrato.EnvelopeNoConforme {
		t.Errorf("respuesta excedida: %v", err)
	}
}

func pct(ds []time.Duration, p int) time.Duration {
	s := slices.Clone(ds)
	slices.Sort(s)
	i := (len(s)*p + 99) / 100
	return s[max(i-1, 0)].Round(10 * time.Microsecond)
}
