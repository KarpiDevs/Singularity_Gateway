package despacho_test

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"singularity/internal/borde"
	"singularity/internal/contrato"
	"singularity/internal/nucleo/auth"
	"singularity/internal/nucleo/ciclo"
	"singularity/internal/nucleo/cuotas"
	"singularity/internal/nucleo/despacho"
	"singularity/internal/nucleo/fuentes"
	"singularity/internal/nucleo/peticion"
	"singularity/internal/nucleo/snapshot"
	obs "singularity/internal/observabilidad"
	"singularity/internal/pruebas/conectorfalso"
	"singularity/internal/pruebas/tokens"
)

const dirClaves = "../../../herramientas/tokens/prueba/"

type bufLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *bufLog) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *bufLog) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

func (l *bufLog) eventos(nombre string) []map[string]any {
	var out []map[string]any
	for _, linea := range strings.Split(l.String(), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(linea), &m) == nil && m["evento"] == nombre {
			out = append(out, m)
		}
	}
	return out
}

type lector struct{ cat *snapshot.Catalogo }

func (l lector) Version(context.Context) (int64, error)           { return l.cat.VersionCatalogo, nil }
func (l lector) Leer(context.Context) (*snapshot.Catalogo, error) { return l.cat, nil }

type entorno struct {
	h     http.Handler
	log   *bufLog
	esc   *conectorfalso.Escenario
	clave *rsa.PrivateKey
}

func ptr[T any](v T) *T { return &v }

func servicios() []snapshot.ServicioFila {
	return []snapshot.ServicioFila{
		{ID: 10, FuenteID: 1, Nombre: "consultar", Metodo: "GET", Endpoint: "/clientes/{cedula}", PatronNormalizado: "/clientes/{}",
			Operacion: "PKG.CONSULTAR", Estado: "PUBLICADO", CuotaPorMinuto: ptr(3),
			Parametros: []snapshot.ParametroFila{
				{ID: 1, Orden: 1, Origen: "PATH", NombreOrigen: "cedula", NombreDestino: "P_CEDULA", Destino: "PARAM_DB", TipoDato: "CADENA", Obligatorio: true},
				{ID: 2, Orden: 2, Origen: "QUERY", NombreOrigen: "monto", NombreDestino: "P_MONTO", Destino: "PARAM_DB", TipoDato: "DECIMAL"},
				{ID: 3, Orden: 3, Origen: "QUERY", NombreOrigen: "pagina", NombreDestino: "P_PAGINA", Destino: "PARAM_DB", TipoDato: "ENTERO", ValorDefecto: ptr("1")},
				{ID: 4, Orden: 4, Origen: "QUERY", NombreOrigen: "desde", NombreDestino: "P_DESDE", Destino: "PARAM_DB", TipoDato: "FECHA"},
				{ID: 5, Orden: 5, Origen: "CONTEXTO", NombreOrigen: "consumidor.id", NombreDestino: "P_CONSUMIDOR", Destino: "PARAM_DB", TipoDato: "ENTERO", Obligatorio: true},
				{ID: 6, Orden: 6, Origen: "HEADER", NombreOrigen: "X-Canal", NombreDestino: "P_CANAL", Destino: "PARAM_DB", TipoDato: "CADENA"},
			},
			Grants: []snapshot.GrantFila{{ClienteID: 1}}},
		{ID: 11, FuenteID: 1, Nombre: "alta", Metodo: "POST", Endpoint: "/clientes", PatronNormalizado: "/clientes",
			Operacion: "PKG.ALTA", Estado: "PUBLICADO",
			Parametros: []snapshot.ParametroFila{
				{ID: 11, Orden: 1, Origen: "BODY", NombreDestino: "P_CUERPO", Destino: "PARAM_DB", TipoDato: "JSON", Obligatorio: true},
				{ID: 12, Orden: 2, Origen: "CONTEXTO", NombreOrigen: "token.sub", NombreDestino: "P_USUARIO", Destino: "PARAM_DB", TipoDato: "CADENA", Obligatorio: true},
			},
			Grants: []snapshot.GrantFila{{ClienteID: 1, CuotaPorMinuto: ptr(1000)}}},
		{ID: 12, FuenteID: 1, Nombre: "proxy", Metodo: "GET", Endpoint: "/proxy/**", PatronNormalizado: "/proxy/**",
			Operacion: "/", Estado: "PUBLICADO", Grants: []snapshot.GrantFila{{ClienteID: 1}}},
	}
}

func montar(t testing.TB, escenario string) *entorno {
	return montarCon(t, escenario, nil)
}

func montarCon(t testing.TB, escenario string, trazas *obs.Trazas) *entorno {
	t.Helper()
	e := &entorno{log: &bufLog{}, esc: conectorfalso.Nuevo(escenario)}
	log := slog.New(slog.NewJSONHandler(e.log, nil))
	cat := &snapshot.Catalogo{
		VersionCatalogo: 3,
		Fuentes: []snapshot.FuenteFila{{ID: 1, Nombre: "f", Tipo: conectorfalso.Tipo, Estado: "PUBLICADO",
			Detalles: json.RawMessage(`{"escenario":"` + escenario + `"}`)}},
		Servicios: servicios(),
		Clientes: []snapshot.ClienteFila{
			{ID: 1, Nombre: "app-demo", Emisor: tokens.EmisorPrueba, ClaimIdentificador: "client_id", ClaimValor: "app-demo", Habilitado: true},
			{ID: 2, Nombre: "sin-permisos", Emisor: tokens.EmisorPrueba, ClaimIdentificador: "client_id", ClaimValor: "sin-permisos", Habilitado: true},
		},
	}
	cic := ciclo.Nuevo(lector{cat}, fuentes.NuevoGestor(fuentes.DefectosCore, nil, log), ciclo.Opciones{}, log)
	if err := cic.Arrancar(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cic.Apagar)

	k, err := tokens.LeerClave(dirClaves + "clave_privada.pem")
	if err != nil {
		t.Fatal(err)
	}
	e.clave = k
	b, _ := os.ReadFile(dirClaves + "jwks.json")
	claves, err := auth.CargarJWKS(string(b))
	if err != nil {
		t.Fatal(err)
	}
	pl := &despacho.Pipeline{
		Validador: auth.NuevoValidador(claves, tokens.AudienciaPrueba, nil), Cuotas: cuotas.Nuevo(nil),
		Vigente: cic.Vigente, RespuestaMax: 1 << 20, Log: log,
	}
	op := borde.OpcionesPublico{CuerpoMaxBytes: 10 << 20, AlCompletar: func(p *peticion.Contexto) { obs.RegistrarPeticion(log, p) }}
	if trazas != nil {
		op.Trazador = trazas
		op.AlCompletar = (&obs.Completador{Log: log, Trazas: trazas}).Completar
	}
	e.h = borde.Publico(&despacho.Manejador{Vigente: cic.Vigente, Procesar: pl.Procesar}, op)
	return e
}

func (e *entorno) token(clientID, sub string) string {
	return tokens.Firmar(e.clave, tokens.KidPrueba, tokens.Claims(clientID, sub, 10*time.Minute, time.Now()))
}

func (e *entorno) pedir(metodo, ruta, token string, cuerpo io.Reader, cab map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(metodo, ruta, cuerpo)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range cab {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	return rec
}

func cuerpoError(t *testing.T, rec *httptest.ResponseRecorder) (codigo string, detalles any) {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("cuerpo de error no JSON: %q", rec.Body.String())
	}
	return m["codigo"].(string), m["detalles"]
}

// ---------------- fase 5 ----------------

// Casos adversos de 2.3.5 a través del pipeline completo: todos 401.
func TestAdversosHTTP(t *testing.T) {
	e := montar(t, "adversos")
	ahora := time.Now()
	for _, caso := range []string{"none", "hs256-con-publica", "kid-desconocido", "vencido", "aud-ajeno", "sin-exp"} {
		tok, _ := tokens.Adverso(caso, e.clave, tokens.Claims("app-demo", "", 10*time.Minute, ahora), ahora)
		rec := e.pedir("GET", "/clientes/1", tok, nil, nil)
		if rec.Code != 401 {
			t.Errorf("%s: %d", caso, rec.Code)
			continue
		}
		if c, _ := cuerpoError(t, rec); c != "NO_AUTENTICADO" {
			t.Errorf("%s: codigo %s", caso, c)
		}
	}
	if n := e.esc.Ejecuciones.Load(); n != 0 {
		t.Errorf("un rechazo de autenticación llegó al conector (%d)", n)
	}
}

// Token válido sin grant: 403 (A25). El cuerpo no distingue la condición.
func TestSinGrantHTTP(t *testing.T) {
	e := montar(t, "sin-grant")
	rec := e.pedir("GET", "/clientes/1", e.token("sin-permisos", ""), nil, nil)
	if rec.Code != 403 {
		t.Fatalf("código %d", rec.Code)
	}
	if c, d := cuerpoError(t, rec); c != "SIN_PERMISO" || d != nil {
		t.Errorf("cuerpo: %s %v", c, d)
	}
}

// A35: token.sub obligatorio y ausente -> 403, sin ampliar el vocabulario.
func TestTokenSubObligatorio(t *testing.T) {
	e := montar(t, "sub")
	rec := e.pedir("POST", "/clientes", e.token("app-demo", ""), strings.NewReader(`{}`), map[string]string{"Content-Type": "application/json"})
	if rec.Code != 403 {
		t.Errorf("sin sub: %d", rec.Code)
	}
}

// A34: 429 con Retry-After; 401/403/404 no incrementan contadores.
func TestCuotaHTTP(t *testing.T) {
	e := montar(t, "cuota")
	for i := 0; i < 10; i++ {
		e.pedir("GET", "/clientes/1", "", nil, nil)                          // 401
		e.pedir("GET", "/clientes/1", e.token("sin-permisos", ""), nil, nil) // 403
		e.pedir("GET", "/no-existe", e.token("app-demo", ""), nil, nil)      // 404
	}
	tok := e.token("app-demo", "")
	for i := 0; i < 3; i++ {
		if rec := e.pedir("GET", "/clientes/1", tok, nil, nil); rec.Code != 200 {
			t.Fatalf("petición %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	rec := e.pedir("GET", "/clientes/1", tok, nil, nil)
	if rec.Code != 429 {
		t.Fatalf("la 4.ª con cuota 3: %d", rec.Code)
	}
	if c, _ := cuerpoError(t, rec); c != "CUOTA_EXCEDIDA" {
		t.Errorf("codigo %s", c)
	}
	if ra, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || ra < 1 {
		t.Errorf("Retry-After %q", rec.Header().Get("Retry-After"))
	}
	// La cuota del par reemplaza a la del servicio (A34): /clientes POST tiene 1000.
	for i := 0; i < 5; i++ {
		rec := e.pedir("POST", "/clientes", e.token("app-demo", "u"), strings.NewReader(`{}`), map[string]string{"Content-Type": "application/json"})
		if rec.Code != 200 {
			t.Fatalf("par con cuota propia: %d", rec.Code)
		}
	}
}

// ---------------- fase 6 ----------------

// Plan: cuerpo mal formado responde 400 antes de tomar conexión alguna.
func TestCuerpoMalFormadoAntesDeConexion(t *testing.T) {
	e := montar(t, "mal-formado")
	tok := e.token("app-demo", "u")
	casos := map[string]struct {
		cuerpo, ct string
	}{
		"mal formado":        {`{"items": [1, 2`, "application/json"},
		"Content-Type ajeno": {`{"a":1}`, "text/plain"},
		"vacío obligatorio":  {``, "application/json"},
	}
	for nombre, c := range casos {
		rec := e.pedir("POST", "/clientes", tok, strings.NewReader(c.cuerpo), map[string]string{"Content-Type": c.ct})
		if rec.Code != 400 {
			t.Errorf("%s: %d", nombre, rec.Code)
			continue
		}
		if cod, det := cuerpoError(t, rec); cod != "PARAMETRO_INVALIDO" || det != "cuerpo" {
			t.Errorf("%s: %s %v", nombre, cod, det)
		}
	}
	if n := e.esc.Ejecuciones.Load(); n != 0 {
		t.Errorf("se tomó conexión con un cuerpo inválido: %d ejecuciones", n)
	}
	for _, l := range e.log.eventos(obs.EvPeticionCompletada) {
		if _, ok := l["duracion_adquisicion_ns"]; ok {
			t.Error("una petición rechazada antes de delegar registró adquisición")
		}
	}
}

// Plan: un DECIMAL de 38 dígitos llega al conector sin pérdida. Además:
// orden, defecto, ausentes que no viajan, contexto y no declarados.
func TestParametrosAlConector(t *testing.T) {
	e := montar(t, "params")
	const dec = "12345678901234567890.123456789012345678"
	rec := e.pedir("GET", "/clientes/Jos%C3%A9?monto="+dec+"&extra=1&otro=2", e.token("app-demo", ""), nil, nil)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	s := e.esc.UltimaSolicitud.Load().(contrato.Solicitud)
	vals := map[string]contrato.Valor{}
	var orden []string
	for _, p := range s.Parametros {
		vals[p.NombreDestino] = p.Valor
		orden = append(orden, p.NombreDestino)
	}
	if vals["P_MONTO"] != contrato.Decimal(dec) {
		t.Errorf("DECIMAL alterado: %#v", vals["P_MONTO"])
	}
	if vals["P_CEDULA"] != contrato.Cadena("José") {
		t.Errorf("PATH: %#v", vals["P_CEDULA"])
	}
	if vals["P_PAGINA"] != contrato.Entero(1) {
		t.Errorf("defecto: %#v", vals["P_PAGINA"])
	}
	if vals["P_CONSUMIDOR"] != contrato.Entero(1) {
		t.Errorf("CONTEXTO consumidor.id: %#v", vals["P_CONSUMIDOR"])
	}
	if _, ok := vals["P_DESDE"]; ok {
		t.Error("un parámetro ausente y no obligatorio no viaja (A40)")
	}
	if _, ok := vals["P_CANAL"]; ok {
		t.Error("cabecera ausente no debía viajar")
	}
	if strings.Join(orden, ",") != "P_CEDULA,P_MONTO,P_PAGINA,P_CONSUMIDOR" {
		t.Errorf("orden: %v", orden)
	}
	if s.Operacion != "PKG.CONSULTAR" {
		t.Errorf("operación: %s", s.Operacion)
	}
	pc := e.log.eventos(obs.EvPeticionCompletada)
	if len(pc) != 1 || pc[0]["parametros_descartados"] != float64(2) {
		t.Errorf("no declarados descartados con conteo (A40): %v", pc)
	}
	if strings.Contains(e.log.String(), "extra") {
		t.Error("el log registró el nombre de un parámetro no declarado")
	}
}

// A40: detalles lleva el nombre, nunca el valor; un único error, el primero
// en el orden declarado.
func TestParametroInvalidoDetalles(t *testing.T) {
	e := montar(t, "invalido")
	rec := e.pedir("GET", "/clientes/1?monto=no-numerico-secreto&pagina=x&desde=ayer", e.token("app-demo", ""), nil, nil)
	if rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	cod, det := cuerpoError(t, rec)
	if cod != "PARAMETRO_INVALIDO" || det != "monto" {
		t.Errorf("%s %v; quiero el primero en orden: monto", cod, det)
	}
	if strings.Contains(rec.Body.String(), "no-numerico-secreto") {
		t.Error("el valor del parámetro volvió al consumidor")
	}
}

// D4 (IN13): una consulta que no se descompone limpia se rechaza con 400
// antes de tomar conexión, sin devolver el texto; también en el passthrough.
func TestConsultaMalFormada(t *testing.T) {
	e := montar(t, "consulta-mal-formada")
	tok := e.token("app-demo", "")
	for _, ruta := range []string{
		"/clientes/1?monto=1;DROP",
		"/clientes/1?pagina=2&monto=%zz",
		"/clientes/1?x=1;y=2", // aunque el par defectuoso no esté declarado
		"/proxy/algo?a=1;b=2",
	} {
		rec := e.pedir("GET", ruta, tok, nil, nil)
		if rec.Code != 400 {
			t.Errorf("%s: %d", ruta, rec.Code)
			continue
		}
		if cod, det := cuerpoError(t, rec); cod != "PARAMETRO_INVALIDO" || det != "consulta" {
			t.Errorf("%s: %s %v", ruta, cod, det)
		}
		if strings.Contains(rec.Body.String(), "DROP") {
			t.Errorf("%s: el texto de la consulta volvió al consumidor", ruta)
		}
	}
	if n := e.esc.Ejecuciones.Load(); n != 0 {
		t.Errorf("se delegó con una consulta mal formada: %d ejecuciones", n)
	}
	// Entorno nuevo: /clientes tiene cuota de 3 por minuto.
	e = montar(t, "consulta-codificada")
	if rec := e.pedir("GET", "/clientes/1?monto=1%3BDROP", e.token("app-demo", ""), nil, nil); rec.Code != 400 {
		t.Errorf("';' codificado: %d (debía fallar la conversión a DECIMAL)", rec.Code)
	} else if _, det := cuerpoError(t, rec); det != "monto" {
		t.Errorf("';' codificado: detalles %v, quiero monto", det)
	}
}

// Plan: una fuente que devuelve 500 produce 502 ENVELOPE_NO_CONFORME.
func TestFuente500(t *testing.T) {
	e := montar(t, "quinientos")
	e.esc.Responder(contrato.Envelope{CodigoHTTP: 500, Respuesta: []byte(`{"traza":"ORA-06512 at SCHEMA.PKG line 42"}`)})
	rec := e.pedir("GET", "/clientes/1", e.token("app-demo", ""), nil, nil)
	if rec.Code != 502 {
		t.Fatalf("%d", rec.Code)
	}
	if c, _ := cuerpoError(t, rec); c != "ENVELOPE_NO_CONFORME" {
		t.Errorf("codigo %s", c)
	}
	if strings.Contains(rec.Body.String(), "ORA-06512") {
		t.Error("el cuerpo de la fuente llegó al consumidor")
	}
	v := e.log.eventos(obs.EvViolacionContrato)
	if len(v) != 1 || v[0]["codigo_declarado"] != float64(500) || v[0]["codigo_emitido"] != float64(502) || v[0]["level"] != "ERROR" {
		t.Errorf("violacion_contrato: %v", v)
	}
}

// Plan: una cabecera fuera de la allowlist no llega al consumidor (A13).
func TestAllowlistCabeceras(t *testing.T) {
	e := montar(t, "cabeceras")
	e.esc.Responder(contrato.Envelope{CodigoHTTP: 201, Respuesta: []byte(`{"ok":true}`), Cabeceras: map[string][]string{
		"Content-Type":                {"application/json"},
		"Location":                    {"/clientes/9"},
		"X-SyN-Folio":                 {"A1", "A2"},
		"Set-Cookie":                  {"sesion=valor-secreto"},
		"Access-Control-Allow-Origin": {"*"},
		"Strict-Transport-Security":   {"max-age=1"},
		"X-SingularityC-Request":      {"falso"},
		"X-Request-Id":                {"suplantado"},
		"Cache-Control":               {"public"},
	}})
	rec := e.pedir("GET", "/clientes/1", e.token("app-demo", ""), nil, nil)
	if rec.Code != 201 {
		t.Fatalf("%d", rec.Code)
	}
	h := rec.Header()
	for _, prohibida := range []string{"Set-Cookie", "Access-Control-Allow-Origin", "Strict-Transport-Security", "X-Singularityc-Request", "Cache-Control"} {
		if h.Get(prohibida) != "" {
			t.Errorf("%s llegó al consumidor", prohibida)
		}
	}
	if h.Get("X-Request-Id") == "suplantado" || h.Get("X-Request-Id") == "" {
		t.Errorf("la fuente sobrescribió X-Request-Id: %q", h.Get("X-Request-Id"))
	}
	if h.Get("Location") != "/clientes/9" || len(h.Values("X-Syn-Folio")) != 2 || h.Get("Content-Type") != "application/json" {
		t.Errorf("admitidas perdidas: %v", h)
	}
	d := e.log.eventos(obs.EvCabecerasDescartadas)
	if len(d) != 1 {
		t.Fatalf("un único evento por petición: %d", len(d))
	}
	if strings.Contains(e.log.String(), "valor-secreto") {
		t.Error("el valor de Set-Cookie llegó al log (A32)")
	}
}

// A5: el cuerpo viaja opaco, byte a byte, también en un rechazo de negocio 4xx (A26).
func TestCuerpoOpaco(t *testing.T) {
	e := montar(t, "opaco")
	raro := []byte("{ \"b\":1,  \"a\" : [ 1.50 , \"\\u00e9\" ] }\n")
	e.esc.Responder(contrato.Envelope{CodigoHTTP: 422, Respuesta: raro, Cabeceras: map[string][]string{"Content-Type": {"application/json"}}})
	rec := e.pedir("GET", "/clientes/1", e.token("app-demo", ""), nil, nil)
	if rec.Code != 422 || !bytes.Equal(rec.Body.Bytes(), raro) {
		t.Errorf("rechazo de negocio alterado: %d %q", rec.Code, rec.Body.String())
	}
}

// A26: excepción no prevista -> 502 sin texto nativo; el texto solo al log.
func TestErrorRuntimeSinDetalleNativo(t *testing.T) {
	e := montar(t, "runtime")
	e.esc.ErrorEjecutar(errors.New("ORA-00942: table or view does not exist"))
	rec := e.pedir("GET", "/clientes/1", e.token("app-demo", ""), nil, nil)
	if rec.Code != 502 {
		t.Fatalf("%d", rec.Code)
	}
	if c, d := cuerpoError(t, rec); c != "FALLO_SERVICIO" || d != nil {
		t.Errorf("%s %v", c, d)
	}
	if strings.Contains(rec.Body.String(), "ORA-") {
		t.Error("texto nativo en la respuesta")
	}
	er := e.log.eventos(obs.EvErrorRuntime)
	if len(er) != 1 || !strings.Contains(er[0]["mensaje_nativo"].(string), "ORA-00942") {
		t.Errorf("error_runtime: %v", er)
	}
}

// A16: el cuerpo 5xx de un passthrough se sustituye; el original va al log.
func TestPassthrough5xxSustituido(t *testing.T) {
	e := montar(t, "passthrough")
	e.esc.Responder(contrato.Envelope{CodigoHTTP: 503, Respuesta: []byte("<html>stack trace de upstream</html>")})
	rec := e.pedir("GET", "/proxy/erp/facturas", e.token("app-demo", ""), nil, nil)
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "stack trace") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if c, _ := cuerpoError(t, rec); c != "FUENTE_NO_DISPONIBLE" {
		t.Errorf("codigo %s", c)
	}
	s := e.log.eventos(obs.EvRespuestaUpstreamSustituida)
	if len(s) != 1 || !strings.Contains(s[0]["cuerpo_original"].(string), "stack trace") {
		t.Errorf("respuesta_upstream_sustituida: %v", s)
	}
	sol := e.esc.UltimaSolicitud.Load().(contrato.Solicitud)
	if sol.Original.PathRemanente != "erp/facturas" {
		t.Errorf("remanente: %q", sol.Original.PathRemanente)
	}
	// Un 404 de passthrough conserva su cuerpo (A16: solo 5xx).
	e.esc.Responder(contrato.Envelope{CodigoHTTP: 404, Respuesta: []byte("no hay factura")})
	if rec := e.pedir("GET", "/proxy/x", e.token("app-demo", ""), nil, nil); rec.Body.String() != "no hay factura" {
		t.Errorf("4xx de passthrough alterado: %q", rec.Body.String())
	}
}

// A32 (se verifica también en la fase 8): una línea por petición, también
// cuando falla antes de la delegación.
func TestPeticionCompletadaSiempre(t *testing.T) {
	e := montar(t, "completada")
	e.pedir("GET", "/nada", "", nil, nil)
	e.pedir("GET", "/clientes/1", "", nil, nil)
	e.pedir("GET", "/clientes/1", e.token("app-demo", ""), nil, nil)
	pc := e.log.eventos(obs.EvPeticionCompletada)
	if len(pc) != 3 {
		t.Fatalf("líneas = %d, peticiones = 3", len(pc))
	}
	if pc[0]["service_id"] != "sin_ruta" || pc[0]["path_intentado"] != "/nada" || pc[0]["codigo_estado"] != float64(404) {
		t.Errorf("404: %v", pc[0])
	}
	if _, ok := pc[1]["intentos"]; ok || pc[1]["codigo"] != "NO_AUTENTICADO" {
		t.Errorf("401 sin conector no registra intentos: %v", pc[1])
	}
	if pc[2]["intentos"] != float64(1) || pc[2]["modo_invocacion"] != "falso" || pc[2]["consumidor_id"] != "1" {
		t.Errorf("200: %v", pc[2])
	}
	for _, k := range []string{"duracion_runtime_ns", "duracion_adquisicion_ns", "duracion_gateway_propio_ns", "duracion_total_ns"} {
		if _, ok := pc[2][k]; !ok {
			t.Errorf("falta %s", k)
		}
	}
}

// A33: costo del trazado. Misma operación con muestreo 0 %, 10 % y 100 %,
// exportación por lotes hacia un exportador que descarta. La diferencia en
// ns/op es el costo de instrumentar (el runtime del conector falso es ~0).
// Sin traceparent: cada petición tiene su trace_id, y la decisión de
// TraceIDRatioBased depende de él.
func BenchmarkCostoTrazado(b *testing.B) {
	for _, prop := range []float64{0, 0.1, 1} {
		b.Run(fmt.Sprintf("muestreo=%.0f%%", prop*100), func(b *testing.B) {
			tr := obs.NuevasTrazas(prop, tracetest.NewNoopExporter())
			defer tr.Cerrar(context.Background())
			e := montarCon(b, fmt.Sprintf("bench-%v", prop), tr)
			tok := e.token("app-demo", "")
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				r := httptest.NewRequest("POST", "/clientes", strings.NewReader(`{"a":1}`))
				r.Header.Set("Authorization", "Bearer "+tok)
				r.Header.Set("Content-Type", "application/json")
				e.h.ServeHTTP(httptest.NewRecorder(), r)
			}
		})
	}
}

// Plan fase 9: verificación del corte de A28 sobre el registro por petición.
func TestCorteA28(t *testing.T) {
	e := montar(t, "corte")
	e.esc.Bloquear()
	go func() { time.Sleep(20 * time.Millisecond); e.esc.Desbloquear() }()
	tok := e.token("app-demo", "")
	inicio := time.Now()
	rec := e.pedir("GET", "/clientes/1", tok, nil, nil)
	externa := time.Since(inicio)
	if rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	l := e.log.eventos(obs.EvPeticionCompletada)[0]
	ns := func(k string) time.Duration { return time.Duration(int64(l[k].(float64))) }
	total, propio, runtime, adq := ns("duracion_total_ns"), ns("duracion_gateway_propio_ns"), ns("duracion_runtime_ns"), ns("duracion_adquisicion_ns")
	if propio+runtime+adq != total || propio < 0 || runtime < 0 || adq < 0 {
		t.Errorf("la descomposición no cierra: %v + %v + %v ≠ %v", propio, runtime, adq, total)
	}
	if runtime < 10*time.Millisecond || runtime > total {
		t.Errorf("el runtime (%v) debe contener la espera de la fuente y caber en el total (%v)", runtime, total)
	}
	if total > externa {
		t.Errorf("el total registrado (%v) supera la latencia medida fuera del handler (%v)", total, externa)
	}
	t.Logf("externa %v · total %v = propio %v + runtime %v + adquisición %v", externa, total, propio, runtime, adq)
}
