package conectorhttp

import (
	"strconv"

	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"singularity/internal/abm"
	"strings"
	"sync"
	"testing"
	"time"

	"singularity/internal/contrato"
)

var defectos = contrato.PoliticaFuente{TiempoMaxVerificacion: 5 * time.Second, FactorCola: 2, RespuestaMaxBytes: 1 << 20}

type recibido struct {
	metodo, ruta, rawPath, consulta string
	cab                             http.Header
	cuerpo                          string
}

func upstream(t *testing.T, h http.HandlerFunc) (*httptest.Server, func() []recibido) {
	var mu sync.Mutex
	var rs []recibido
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		rs = append(rs, recibido{r.Method, r.URL.Path, r.URL.RawPath, r.URL.RawQuery, r.Header.Clone(), string(b)})
		mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(s.Close)
	return s, func() []recibido { mu.Lock(); defer mu.Unlock(); return append([]recibido(nil), rs...) }
}

func conectar(t *testing.T, base, extra string) *Conector {
	t.Helper()
	c := &Conector{}
	d := `{"base":"` + base + `","credencial":"tok-upstream","cabeceras":{"X-Api":"k"}` + extra + `}`
	if _, err := c.Inicializar(context.Background(), contrato.DescriptorFuente{Detalles: json.RawMessage(d), Defectos: defectos}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Liberar(context.Background()) })
	return c
}

func ejecutar(c *Conector, s contrato.Solicitud) (contrato.Envelope, error, contrato.Descomposicion) {
	g := contrato.NuevoGrabador()
	ini := time.Now()
	env, err := c.Ejecutar(contrato.ConGrabador(context.Background(), g), s)
	return env, err, g.Descomponer(time.Since(ini))
}

func p(d contrato.Destino, n string, v contrato.Valor) contrato.Parametro {
	return contrato.Parametro{NombreDestino: n, Destino: d, Valor: v}
}

// A15: cada parámetro va a su destino; A40: DECIMAL sin punto flotante.
func TestInvocacionEstructurada(t *testing.T) {
	up, rs := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Connection", "close")
		w.WriteHeader(201)
		io.WriteString(w, `{"ok":true}`)
	})
	c := conectar(t, up.URL+"/api", "")
	env, err, d := ejecutar(c, contrato.Solicitud{Operacion: "/clientes/{id}/cuentas", Original: contrato.PeticionOriginal{Metodo: "POST",
		Cabeceras: map[string][]string{"Authorization": {"Bearer del-consumidor"}, "X-Canal": {"no-declarada"}}},
		Parametros: []contrato.Parametro{
			p(contrato.DestinoPath, "id", contrato.Cadena("a/b ñ")),
			p(contrato.DestinoQuery, "pagina", contrato.Entero(2)),
			p(contrato.DestinoHeader, "X-Consumidor", contrato.Cadena("7")),
			p(contrato.DestinoBody, "monto", contrato.Decimal("12345678901234567890.123456789012345678")),
			p(contrato.DestinoBody, "activo", contrato.Booleano(true)),
		}})
	if err != nil {
		t.Fatal(err)
	}
	r := rs()[0]
	if r.metodo != "POST" || r.rawPath != "/api/clientes/a%2Fb%20%C3%B1/cuentas" || r.consulta != "pagina=2" {
		t.Errorf("petición: %+v", r)
	}
	if r.cuerpo != `{"activo":true,"monto":12345678901234567890.123456789012345678}` {
		t.Errorf("cuerpo: %s", r.cuerpo)
	}
	if r.cab.Get("X-Consumidor") != "7" || r.cab.Get("Authorization") != "Bearer tok-upstream" || r.cab.Get("X-Api") != "k" {
		t.Errorf("cabeceras: %v", r.cab)
	}
	if r.cab.Get("X-Canal") != "" {
		t.Error("una cabecera no declarada llegó al upstream (A40)")
	}
	if env.CodigoHTTP != 201 || string(env.Respuesta) != `{"ok":true}` || env.Cabeceras["Connection"] != nil {
		t.Errorf("envelope: %d %s %v", env.CodigoHTTP, env.Respuesta, env.Cabeceras)
	}
	if !d.HuboAdquisicion || !d.HuboRuntime || d.Intentos != 1 {
		t.Errorf("marcas A28/A38: %+v", d)
	}
}

// A14/A15: passthrough como reenvío; A35: el token no se reenvía.
func TestPassthrough(t *testing.T) {
	up, rs := upstream(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	c := conectar(t, up.URL, "")
	_, err, _ := ejecutar(c, contrato.Solicitud{Operacion: "/erp/**",
		Parametros: []contrato.Parametro{p(contrato.DestinoHeader, "X-Origen", contrato.Cadena("singularity"))},
		Original: contrato.PeticionOriginal{Metodo: "PUT", PathRemanente: "facturas/a%2Fb", Consulta: "x=1&y=2",
			Cabeceras: map[string][]string{"Authorization": {"Bearer consumidor"}, "X-Origen": {"falsificado"}, "Accept": {"text/csv"},
				"Connection": {"keep-alive, X-Salto"}, "X-Salto": {"1"}},
			Cuerpo: strings.NewReader("crudo, no JSON")}})
	if err != nil {
		t.Fatal(err)
	}
	r := rs()[0]
	if r.metodo != "PUT" || r.rawPath != "/erp/facturas/a%2Fb" || r.consulta != "x=1&y=2" || r.cuerpo != "crudo, no JSON" {
		t.Errorf("reenvío: %+v", r)
	}
	if r.cab.Get("Authorization") != "Bearer tok-upstream" {
		t.Errorf("el token del consumidor llegó al upstream (A35): %q", r.cab.Get("Authorization"))
	}
	if r.cab.Get("X-Origen") != "singularity" || r.cab.Get("Accept") != "text/csv" || r.cab.Get("X-Salto") != "" {
		t.Errorf("cabeceras reenviadas: %v", r.cab)
	}
}

// R10: los 3xx no se siguen.
func TestRedireccionNoSeSigue(t *testing.T) {
	up, rs := upstream(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/otra", http.StatusFound) })
	c := conectar(t, up.URL, "")
	env, err, _ := ejecutar(c, contrato.Solicitud{Operacion: "/x"})
	if err != nil || env.CodigoHTTP != 302 || env.Cabeceras["Location"][0] != "/otra" || len(rs()) != 1 {
		t.Errorf("%d %v %v (peticiones: %d)", env.CodigoHTTP, env.Cabeceras, err, len(rs()))
	}
}

// R9 + A38: conexión rechazada -> un reintento y 503 FUENTE_NO_DISPONIBLE.
func TestConexionRechazada(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	dir := l.Addr().String()
	l.Close()
	c := conectar(t, "http://"+dir, "")
	_, err, d := ejecutar(c, contrato.Solicitud{Operacion: "/x"})
	var eg *contrato.ErrorGateway
	if !errors.As(err, &eg) || eg.Codigo != contrato.FuenteNoDisponible || eg.Estado != 503 {
		t.Fatalf("err = %v", err)
	}
	if d.Intentos != 2 || d.HuboRuntime || !d.AdquisicionRechazada {
		t.Errorf("A38: dos intentos, sin runtime: %+v", d)
	}
}

// A38: falla después de escribir la petición -> sin reintento, 502.
func TestFallaDespuesDeEscribir(t *testing.T) {
	up, rs := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		hj, _ := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		conn.Close() // el upstream recibió y cortó sin responder
	})
	c := conectar(t, up.URL, "")
	_, err, d := ejecutar(c, contrato.Solicitud{Operacion: "/x", Original: contrato.PeticionOriginal{Metodo: "POST"}})
	var eg *contrato.ErrorGateway
	if !errors.As(err, &eg) || eg.Codigo != contrato.FalloServicio || eg.Estado != 502 {
		t.Fatalf("err = %v", err)
	}
	if len(rs()) != 1 {
		t.Errorf("se reenvió una petición ya escrita: %d", len(rs()))
	}
	if !d.HuboRuntime {
		t.Errorf("hubo intervalo de runtime: %+v", d)
	}
}

func TestTiempoAgotadoYLimite(t *testing.T) {
	up, _ := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/lento" {
			time.Sleep(300 * time.Millisecond)
		}
		io.WriteString(w, strings.Repeat("x", 2<<20))
	})
	c := conectar(t, up.URL, "")
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.Ejecutar(ctx, contrato.Solicitud{Operacion: "/lento"})
	var eg *contrato.ErrorGateway
	if !errors.As(err, &eg) || eg.Codigo != contrato.TiempoAgotado {
		t.Errorf("plazo: %v", err)
	}
	_, err, _ = ejecutar(c, contrato.Solicitud{Operacion: "/grande"})
	if !errors.As(err, &eg) || eg.Codigo != contrato.EnvelopeNoConforme {
		t.Errorf("respuesta excedida (A42): %v", err)
	}
}

func TestVerificacion(t *testing.T) {
	up, _ := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/salud" {
			w.WriteHeader(503)
		}
	})
	for extra, quiero := range map[string]contrato.NivelVerificacion{
		"":                                  contrato.NivelBase,
		`,"verificacion":{"ruta":"/salud"}`: contrato.NivelDeclarado,
	} {
		c := &Conector{}
		n, err := c.Inicializar(context.Background(), contrato.DescriptorFuente{Detalles: json.RawMessage(`{"base":"` + up.URL + `"` + extra + `}`), Defectos: defectos})
		if err != nil || n != quiero {
			t.Errorf("%s: %s %v", extra, n, err)
		}
	}
	c := &Conector{}
	if _, err := c.Inicializar(context.Background(), contrato.DescriptorFuente{Detalles: json.RawMessage(`{"base":"` + up.URL + `","verificacion":{"ruta":"/otra"}}`), Defectos: defectos}); err == nil {
		t.Error("una verificación no 2xx debe fallar")
	}
	// A20: el nivel base no genera tráfico: una dirección inalcanzable no impide inicializar.
	c = &Conector{}
	if n, err := c.Inicializar(context.Background(), contrato.DescriptorFuente{Detalles: json.RawMessage(`{"base":"http://10.255.255.1:1"}`), Defectos: defectos}); err != nil || n != contrato.NivelBase {
		t.Errorf("nivel base sin red: %s %v", n, err)
	}
	if _, err := (&Conector{}).Inicializar(context.Background(), contrato.DescriptorFuente{Detalles: json.RawMessage(`{"base":"ftp://x"}`), Defectos: defectos}); err == nil {
		t.Error("base no http aceptada")
	}
}

func TestValidarServicio(t *testing.T) {
	c := &Conector{}
	ok := []contrato.ServicioDeclarado{
		{Operacion: "/clientes/{id}", Parametros: []contrato.ParametroDeclarado{{NombreDestino: "id", Destino: contrato.DestinoPath}}},
		{Operacion: "/erp/**", Wildcard: true},
		{Operacion: "/x", Parametros: []contrato.ParametroDeclarado{{NombreDestino: "a", Destino: contrato.DestinoBody, TipoDato: "CADENA"}, {NombreDestino: "b", Destino: contrato.DestinoBody, TipoDato: "ENTERO"}}},
	}
	for _, s := range ok {
		if err := c.ValidarServicio(s); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	malos := []contrato.ServicioDeclarado{
		{Operacion: "sin-barra"},
		{Operacion: "/erp", Wildcard: true},
		{Operacion: "/erp/**"},
		{Operacion: "/x", Parametros: []contrato.ParametroDeclarado{{NombreDestino: "a", Destino: contrato.DestinoParamDB}}},
		{Operacion: "/x", Parametros: []contrato.ParametroDeclarado{{NombreDestino: "id", Destino: contrato.DestinoPath}}},
		{Operacion: "/x", Parametros: []contrato.ParametroDeclarado{{NombreDestino: "c", Destino: contrato.DestinoBody, TipoDato: "JSON"}, {NombreDestino: "a", Destino: contrato.DestinoBody, TipoDato: "CADENA"}}},
	}
	for _, s := range malos {
		if err := c.ValidarServicio(s); err == nil {
			t.Errorf("aceptado: %+v", s)
		}
	}
}

// Los defectos que muestra el ABM deben ser los que aplica este conector.
func TestDefectosCoincidenConABM(t *testing.T) {
	if d := abm.DefectosDe(Tipo); d["pool.max_abiertas"] != strconv.Itoa(DefectoMaxAbiertas) {
		t.Errorf("ABM muestra max_abiertas = %q; el conector aplica %d", d["pool.max_abiertas"], DefectoMaxAbiertas)
	}
}
