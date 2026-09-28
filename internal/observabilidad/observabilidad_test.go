package observabilidad

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/peticion"
	"singularity/internal/nucleo/snapshot"
)

// A30: buckets en segundos, crecientes, espaciado multiplicativo ≤ 2,5 y
// cierre en el plazo máximo por solicitud en total, runtime y adquisición.
func TestBuckets(t *testing.T) {
	plazo := snapshot.PlazoMaximoPorSolicitud.Seconds()
	for nombre, b := range map[string][]float64{"total": BucketsTotal, "runtime": BucketsRuntime, "adquisicion": BucketsAdquisicion, "propio": BucketsGatewayPropio} {
		for i := 1; i < len(b); i++ {
			if r := b[i] / b[i-1]; r <= 1 || r > 2.5+1e-9 {
				t.Errorf("%s: salto %v -> %v (proporción %.2f)", nombre, b[i-1], b[i], r)
			}
		}
		if nombre != "propio" && b[len(b)-1] != plazo {
			t.Errorf("%s: último límite %v ≠ plazo máximo %v (A30)", nombre, b[len(b)-1], plazo)
		}
	}
	if BucketsGatewayPropio[0] != 0.00005 || BucketsGatewayPropio[len(BucketsGatewayPropio)-1] != 0.25 {
		t.Error("gateway propio: 0,05 ms a 250 ms, en segundos (riesgo de unidad, A30)")
	}
	if len(BucketsTotal) != 17 || len(BucketsRuntime) != 15 || len(BucketsAdquisicion) != 21 || len(BucketsGatewayPropio) != 12 {
		t.Error("cantidad de límites distinta de A30")
	}
}

func grabadorCon(t0 time.Time, rechazo bool) *contrato.Grabador {
	g := contrato.NuevoGrabador()
	g.InformarModo("direct")
	g.InformarIntentos(1)
	g.MarcarPreConexion()
	if rechazo {
		g.MarcarRechazoConexion()
		return g
	}
	g.MarcarPostConexion()
	g.MarcarPreRuntime()
	time.Sleep(time.Millisecond)
	g.MarcarPostRuntime()
	return g
}

func peticionDe(servicio int64, estado int, codigo contrato.CodigoError, g *contrato.Grabador) *peticion.Contexto {
	tipo := "oracle"
	if servicio == 0 {
		tipo = "" // sin ruta no hay fuente
	}
	return &peticion.Contexto{T0: time.Now().Add(-5 * time.Millisecond), Metodo: "GET", RutaPatron: "/clientes/{cedula}",
		ServiceID: servicio, FuenteID: 1, TipoConexion: tipo, CodigoEstado: estado, Codigo: codigo,
		Grabador: g, IntervinoConector: g != nil, VersionSnapshot: 42, PathIntentado: "/secreto/12345678"}
}

func raspar(t *testing.T, m *Metricas) string {
	rec := httptest.NewRecorder()
	m.Manejador().ServeHTTP(rec, httptest.NewRequest("GET", "/metricas", nil))
	b, _ := io.ReadAll(rec.Body)
	return string(b)
}

// A29/A31: etiquetas cerradas; version_snapshot como gauge sin etiquetas;
// saturación fuera del gateway propio.
func TestMetricas(t *testing.T) {
	m, err := NuevasMetricas(2000, Lecturas{
		Version: func() int64 { return 42 },
		Estados: func() []EstadoMetrica { return []EstadoMetrica{{FuenteID: 1, Estado: "NO_VALIDADO"}} },
		Ocupaciones: func() []OcupacionMetrica {
			return []OcupacionMetrica{{FuenteID: 1, Ocupacion: contrato.Ocupacion{Abiertas: 3, EnUso: 2, Ociosas: 1, EnCola: 4}}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &Completador{Log: nil, Metricas: m}
	c.Completar(peticionDe(10, 200, "", grabadorCon(time.Now(), false)))
	c.Completar(peticionDe(0, 404, contrato.RutaInexistente, nil))
	c.Completar(peticionDe(10, 503, contrato.Saturacion, grabadorCon(time.Now(), true)))
	m.CuotaRechazada(10, "par")
	m.ViolacionContrato(10, "estado_500")
	m.Recarga("aplicada")
	m.Recarga("sin_cambios")
	m.IntentoRecuperacion(1, false)
	txt := raspar(t, m)

	for _, quiero := range []string{
		`http_server_request_duration_seconds_bucket{clase_estado="2xx",service_id="10",tipo_conexion="oracle",le="60"}`,
		`http_server_request_duration_seconds_count{clase_estado="4xx",service_id="sin_ruta",tipo_conexion=""}`,
		`gateway_propio_duracion_seconds_count{clase_estado="2xx",modo_invocacion="direct",service_id="10",tipo_conexion="oracle"} 1`,
		`gateway_runtime_duracion_seconds_count{clase_estado="2xx"`,
		`gateway_adquisicion_conexion_duracion_seconds_count{fuente_id="1",resultado="saturacion",tipo_conexion="oracle"} 1`,
		`gateway_peticiones_total{codigo="SATURACION",codigo_estado="503",service_id="10",tipo_conexion="oracle"} 1`,
		`gateway_snapshot_version 42`,
		`gateway_fuente_estado{estado="NO_VALIDADO",fuente_id="1"} 1`,
		`gateway_fuente_estado{estado="DISPONIBLE",fuente_id="1"} 0`,
		`gateway_fuente_conexiones{estado="en_uso",fuente_id="1"} 2`,
		`gateway_fuente_cola{fuente_id="1"} 4`,
		`gateway_cuota_rechazos_total{alcance="par",service_id="10"} 1`,
		`gateway_violaciones_contrato_total{service_id="10",tipo="estado_500"} 1`,
		`gateway_snapshot_recargas_total{resultado="aplicada"} 1`,
		`gateway_fuente_recuperacion_intentos_total{fuente_id="1",resultado="fallo"} 1`,
		`go_goroutines`,
	} {
		if !strings.Contains(txt, quiero) {
			t.Errorf("falta %s", quiero)
		}
	}
	// Una sola observación de gateway propio: la saturación no entra (A28).
	if strings.Contains(txt, `gateway_propio_duracion_seconds_count{clase_estado="5xx"`) {
		t.Error("una petición rechazada por saturación entró al gateway propio")
	}
	var series []string // sin las líneas # HELP / # TYPE
	for _, l := range strings.Split(txt, "\n") {
		if !strings.HasPrefix(l, "#") {
			series = append(series, l)
		}
	}
	for _, prohibido := range []string{"version_snapshot=", "/secreto", "12345678", "consumidor", "request_id", `resultado="sin_cambios"`} {
		if strings.Contains(strings.Join(series, "\n"), prohibido) {
			t.Errorf("etiqueta o valor prohibido en métricas (A29, A31): %s", prohibido)
		}
	}
	// 0,05 ms en segundos (A30, riesgo de unidad).
	if !strings.Contains(txt, `le="5e-05"`) {
		t.Error("el primer límite del gateway propio no está en segundos")
	}
}

func trazasDePrueba(proporcion float64) (*Trazas, *tracetest.SpanRecorder) {
	rec := tracetest.NewSpanRecorder()
	return nuevasTrazas(proporcion, sdktrace.WithSpanProcessor(rec)), rec
}

// A33: se continúa el trace_id entrante pero se ignora su marca de muestreo.
func TestMuestreoIgnoraMarcaEntrante(t *testing.T) {
	tr, rec := trazasDePrueba(0)
	h := http.Header{}
	h.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01") // pide muestreo
	_, tid, sid, muestreada, traza := tr.Iniciar(context.Background(), h, time.Now())
	if tid != "4bf92f3577b34da6a3ce929d0e0e4736" || sid == "00f067aa0ba902b7" || muestreada {
		t.Errorf("trace_id %s, span_id %s, muestreada %v", tid, sid, muestreada)
	}
	p := peticionDe(10, 200, "", grabadorCon(time.Now(), false))
	p.Traza = traza
	tr.Finalizar(p, p.Grabador.Descomponer(time.Millisecond))
	if n := len(rec.Ended()); n != 0 {
		t.Errorf("con proporción 0 se exportaron %d spans pese a la marca del consumidor", n)
	}
}

// A28/A29: spans gateway, adquisicion_conexion y runtime con las marcas del
// conector; sin runtime ante saturación; sin valores de parámetros.
func TestSpansDesdeMarcas(t *testing.T) {
	tr, rec := trazasDePrueba(1)
	ctx, _, _, muestreada, traza := tr.Iniciar(context.Background(), http.Header{}, time.Now())
	_ = ctx
	if !muestreada {
		t.Fatal("proporción 1 debía muestrear")
	}
	g := grabadorCon(time.Now(), false)
	p := peticionDe(10, 200, "", g)
	p.Traza, p.Operacion = traza, "FUENTE.PKG.OP"
	tr.Finalizar(p, g.Descomponer(10*time.Millisecond))
	spans := map[string]sdktrace.ReadOnlySpan{}
	for _, s := range rec.Ended() {
		spans[s.Name()] = s
	}
	if len(spans) != 3 {
		t.Fatalf("spans: %v", spans)
	}
	m := g.Marcas()
	if rt := spans["runtime"]; !rt.StartTime().Equal(m.PreRuntime) || !rt.EndTime().Equal(m.PostRuntime) {
		t.Error("el span runtime no usa las marcas del conector")
	}
	if spans["runtime"].Parent().SpanID() != spans["gateway"].SpanContext().SpanID() {
		t.Error("runtime no es hijo de gateway")
	}
	for _, a := range spans["gateway"].Attributes() {
		if a.Key == "http.route" && a.Value.AsString() != "/clientes/{cedula}" {
			t.Errorf("http.route debe ser el patrón (A29): %s", a.Value.AsString())
		}
	}

	tr2, rec2 := trazasDePrueba(1)
	_, _, _, _, traza2 := tr2.Iniciar(context.Background(), http.Header{}, time.Now())
	g2 := grabadorCon(time.Now(), true)
	p2 := peticionDe(10, 503, contrato.Saturacion, g2)
	p2.Traza = traza2
	tr2.Finalizar(p2, g2.Descomponer(time.Millisecond))
	nombres := []string{}
	for _, s := range rec2.Ended() {
		nombres = append(nombres, s.Name())
	}
	if strings.Contains(strings.Join(nombres, ","), "runtime") || !strings.Contains(strings.Join(nombres, ","), "adquisicion_conexion") {
		t.Errorf("saturación: spans %v; adquisición con error y sin runtime (A28)", nombres)
	}
}
