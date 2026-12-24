package borde

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"singularity/internal/nucleo/ciclo"
	"singularity/internal/nucleo/despacho"
	"singularity/internal/nucleo/fuentes"
	"singularity/internal/nucleo/peticion"
	"singularity/internal/nucleo/snapshot"
	"singularity/internal/pruebas/conectorfalso"
)

func prefijos(t *testing.T, ps ...string) []netip.Prefix {
	var out []netip.Prefix
	for _, p := range ps {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}

func TestResolverOrigen(t *testing.T) {
	lb := prefijos(t, "10.0.0.0/24")
	casos := []struct {
		nombre     string
		remote     string
		xff        []string
		confiables []netip.Prefix
		quiero     string
	}{
		{"sin confiables: se ignora la cabecera", "10.0.0.5:1234", []string{"1.2.3.4"}, nil, "10.0.0.5"},
		{"par no confiable: se descarta", "203.0.113.9:1234", []string{"1.2.3.4"}, lb, "203.0.113.9"},
		{"par confiable: primer no confiable desde la derecha", "10.0.0.5:1234", []string{"1.1.1.1, 198.51.100.7"}, lb, "198.51.100.7"},
		{"falsificado a la izquierda no gana", "10.0.0.5:1234", []string{"6.6.6.6, 198.51.100.7, 10.0.0.9"}, lb, "198.51.100.7"},
		{"varias cabeceras en orden", "10.0.0.5:1234", []string{"6.6.6.6", "198.51.100.7"}, lb, "198.51.100.7"},
		{"todo confiable: el más a la izquierda", "10.0.0.5:1234", []string{"10.0.0.8, 10.0.0.9"}, lb, "10.0.0.8"},
		{"valor ilegible corta la cadena", "10.0.0.5:1234", []string{"basura, 10.0.0.9"}, lb, "10.0.0.9"},
		{"ipv6", "[2001:db8::1]:443", nil, nil, "2001:db8::1"},
	}
	for _, c := range casos {
		ip, _ := ResolverOrigen(c.remote, c.xff, "", c.confiables)
		if ip.String() != c.quiero {
			t.Errorf("%s: %s, quiero %s", c.nombre, ip, c.quiero)
		}
	}
	if _, proto := ResolverOrigen("203.0.113.9:1", nil, "https", lb); proto != "http" {
		t.Error("X-Forwarded-Proto de un origen no confiable debe ignorarse")
	}
	if _, proto := ResolverOrigen("10.0.0.5:1", nil, "https", lb); proto != "https" {
		t.Error("X-Forwarded-Proto confiable debe respetarse")
	}
}

func TestIdentificadores(t *testing.T) {
	rid, tid, sid := Identificadores("", "")
	if len(tid) != 32 || len(sid) != 16 || rid != tid {
		t.Errorf("generados: %s %s %s", rid, tid, sid)
	}
	tp := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	rid, tid, _ = Identificadores("", tp)
	if tid != "4bf92f3577b34da6a3ce929d0e0e4736" || rid != tid {
		t.Errorf("traceparent: %s %s", rid, tid)
	}
	rid, _, _ = Identificadores("pedido-123", tp)
	if rid != "pedido-123" {
		t.Errorf("X-Request-Id entrante: %s", rid)
	}
	// Un valor inadmisible (inyección en el log) se reemplaza.
	rid, tid, _ = Identificadores("a\nb", "")
	if rid != tid {
		t.Errorf("X-Request-Id inadmisible aceptado: %q", rid)
	}
}

// --- servidor público sobre una generación real con el conector falso ---

type lector struct{ cat *snapshot.Catalogo }

func (l lector) Version(context.Context) (int64, error)           { return l.cat.VersionCatalogo, nil }
func (l lector) Leer(context.Context) (*snapshot.Catalogo, error) { return l.cat, nil }

func nuevoCiclo(t *testing.T) *ciclo.Ciclo {
	t.Helper()
	conectorfalso.Nuevo("borde")
	cat := &snapshot.Catalogo{
		VersionCatalogo: 4,
		Fuentes: []snapshot.FuenteFila{{ID: 1, Nombre: "f", Tipo: conectorfalso.Tipo, Estado: "PUBLICADO",
			Detalles: json.RawMessage(`{"escenario":"borde"}`)}},
		Servicios: []snapshot.ServicioFila{
			{ID: 10, FuenteID: 1, Nombre: "cuentas", Metodo: "GET", Endpoint: "/clientes/{cedula}/cuentas",
				PatronNormalizado: "/clientes/{}/cuentas", Operacion: "op", Estado: "PUBLICADO"},
			{ID: 11, FuenteID: 1, Nombre: "alta", Metodo: "POST", Endpoint: "/alta", PatronNormalizado: "/alta",
				Operacion: "op", Estado: "PUBLICADO", CuerpoMaxBytes: new(int64(100))},
		},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	c := ciclo.Nuevo(lector{cat}, fuentes.NuevoGestor(fuentes.DefectosCore, func(string) (string, bool) { return "", false }, log),
		ciclo.Opciones{}, log)
	if err := c.Arrancar(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Apagar)
	return c
}

func publico(t *testing.T, c *ciclo.Ciclo, completadas *[]*peticion.Contexto) http.Handler {
	m := &despacho.Manejador{Vigente: c.Vigente, Procesar: func(w http.ResponseWriter, r *http.Request, p *peticion.Contexto, res despacho.Resuelta) {
		w.Header().Set("X-Variable", res.Variables["cedula"])
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "ok")
	}}
	return Publico(m, OpcionesPublico{CuerpoMaxBytes: 1000, Confiables: prefijos(t, "192.0.2.0/24"),
		AlCompletar: func(p *peticion.Contexto) {
			if completadas != nil {
				*completadas = append(*completadas, p)
			}
		}})
}

func TestRequestIDEnTodaRespuesta(t *testing.T) {
	var completadas []*peticion.Contexto
	h := publico(t, nuevoCiclo(t), &completadas)
	for _, ruta := range []string{"/clientes/1/cuentas", "/no/existe"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", ruta, nil))
		if rec.Header().Get("X-Request-Id") == "" {
			t.Errorf("%s: sin X-Request-Id (A26)", ruta)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/alta", strings.NewReader(strings.Repeat("x", 2000)))
	h.ServeHTTP(rec, req)
	if rec.Code != 413 || rec.Header().Get("X-Request-Id") == "" {
		t.Errorf("413: código %d, rid %q", rec.Code, rec.Header().Get("X-Request-Id"))
	}
	if len(completadas) != 3 {
		t.Errorf("AlCompletar debe invocarse una vez por petición: %d", len(completadas))
	}
}

func TestRutaInexistenteYMetodoIncorrecto(t *testing.T) {
	var completadas []*peticion.Contexto
	h := publico(t, nuevoCiclo(t), &completadas)
	for _, c := range [][2]string{{"GET", "/nada"}, {"DELETE", "/clientes/1/cuentas"}, {"GET", "/alta"}} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c[0], c[1], nil))
		if rec.Code != 404 {
			t.Errorf("%s %s: %d", c[0], c[1], rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type %q (A44 §4)", ct)
		}
		var cuerpo map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
			t.Fatal(err)
		}
		if cuerpo["codigo"] != "RUTA_INEXISTENTE" || cuerpo["detalles"] != nil || len(cuerpo) != 3 {
			t.Errorf("cuerpo 404: %v (sin pistas, Bloque A.7)", cuerpo)
		}
	}
	if completadas[0].PathIntentado != "/nada" {
		t.Errorf("el path intentado debe quedar para el log: %q", completadas[0].PathIntentado)
	}
}

// Plan fase 4: %2F en un segmento no fabrica segmentos falsos.
func TestBarraCodificadaHTTP(t *testing.T) {
	h := publico(t, nuevoCiclo(t), nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/clientes/1%2Fx/cuentas", nil))
	if rec.Code != 404 {
		t.Errorf("/clientes/1%%2Fx/cuentas: %d; una barra codificada no puede ser valor de variable", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/clientes%2F1%2Fcuentas", nil))
	if rec.Code != 404 {
		t.Errorf("/clientes%%2F1%%2Fcuentas resolvió como tres segmentos: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/clientes/Jos%C3%A9/cuentas", nil))
	if rec.Code != 200 || rec.Header().Get("X-Variable") != "José" {
		t.Errorf("escape legítimo: %d %q", rec.Code, rec.Header().Get("X-Variable"))
	}
}

// Plan fase 4: X-Forwarded-For desde origen no confiable se descarta.
func TestXFFNoConfiableHTTP(t *testing.T) {
	var completadas []*peticion.Contexto
	h := publico(t, nuevoCiclo(t), &completadas)
	req := httptest.NewRequest("GET", "/clientes/1/cuentas", nil)
	req.RemoteAddr = "203.0.113.50:5555"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	h.ServeHTTP(httptest.NewRecorder(), req)
	req = httptest.NewRequest("GET", "/clientes/1/cuentas", nil)
	req.RemoteAddr = "192.0.2.10:5555"
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.20")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if got := completadas[0].IP.String(); got != "203.0.113.50" {
		t.Errorf("no confiable: ip %s", got)
	}
	if got := completadas[1].IP.String(); got != "198.51.100.20" {
		t.Errorf("confiable: ip %s", got)
	}
}

type lectorContado struct {
	n atomic.Int64
}

func (l *lectorContado) Read(p []byte) (int, error) {
	l.n.Add(int64(len(p)))
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}

// Plan fase 4: cuerpo por encima del límite responde 413 sin leerlo completo.
func TestCuerpoExcedidoSinLeer(t *testing.T) {
	h := publico(t, nuevoCiclo(t), nil)
	cuerpo := &lectorContado{}
	req := httptest.NewRequest("POST", "/alta", io.NopCloser(cuerpo))
	req.ContentLength = 50 << 20
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 413 {
		t.Fatalf("código %d", rec.Code)
	}
	if cuerpo.n.Load() != 0 {
		t.Errorf("se leyeron %d bytes de un cuerpo rechazado por Content-Length", cuerpo.n.Load())
	}
	// Límite por servicio menor que el global (A42): /alta admite 100 bytes.
	req = httptest.NewRequest("POST", "/alta", strings.NewReader(strings.Repeat("y", 500)))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 413 {
		t.Errorf("límite por servicio: %d", rec.Code)
	}
}

// D1: la suma de cuerpos en vuelo está acotada. Con el presupuesto tomado
// por una petición que todavía no terminó, la siguiente se rechaza con 503
// SATURACION sin leer su cuerpo; al terminar la primera, se devuelve.
func TestPresupuestoCuerposEnVuelo(t *testing.T) {
	c := nuevoCiclo(t)
	dentro, soltar := make(chan struct{}), make(chan struct{})
	m := &despacho.Manejador{Vigente: c.Vigente, Procesar: func(w http.ResponseWriter, r *http.Request, p *peticion.Contexto, res despacho.Resuelta) {
		io.Copy(io.Discard, r.Body)
		if r.Header.Get("X-Bloquear") != "" {
			dentro <- struct{}{}
			<-soltar
		}
		w.WriteHeader(http.StatusOK)
	}}
	pres := NuevoPresupuesto(1500)
	var completadas []*peticion.Contexto
	h := Publico(m, OpcionesPublico{CuerpoMaxBytes: 1000, Presupuesto: pres,
		AlCompletar: func(p *peticion.Contexto) { completadas = append(completadas, p) }})

	pedir := func(n int, bloquear bool, cl int64) (*httptest.ResponseRecorder, *lectorContado) {
		cuerpo := &lectorContado{}
		req := httptest.NewRequest("GET", "/clientes/1/cuentas", io.NopCloser(io.LimitReader(cuerpo, int64(n)))) // GET con cuerpo: la ruta del catálogo de prueba
		req.ContentLength = cl
		if bloquear {
			req.Header.Set("X-Bloquear", "1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec, cuerpo
	}

	hecho := make(chan *httptest.ResponseRecorder)
	go func() { rec, _ := pedir(900, true, 900); hecho <- rec }()
	<-dentro
	if u := pres.Usado(); u != 900 {
		t.Fatalf("reservado %d, quiero 900", u)
	}
	// 900 + 900 > 1500: rechazo sin leer.
	rec, cuerpo := pedir(900, false, 900)
	if rec.Code != 503 || !strings.Contains(rec.Body.String(), `"SATURACION"`) {
		t.Errorf("con el presupuesto tomado: %d %s", rec.Code, rec.Body)
	}
	if cuerpo.n.Load() != 0 {
		t.Errorf("se leyeron %d bytes de un cuerpo rechazado", cuerpo.n.Load())
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Error("el rechazo no lleva X-Request-Id (A26)")
	}
	// Sin Content-Length (chunked) se reserva el límite de cuerpo: 900 + 1000 > 1500.
	if rec, _ := pedir(10, false, -1); rec.Code != 503 {
		t.Errorf("chunked con el presupuesto tomado: %d", rec.Code)
	}
	// Una que entra (900 + 500 ≤ 1500) y una sin cuerpo pasan.
	if rec, _ := pedir(500, false, 500); rec.Code != 200 {
		t.Errorf("dentro del presupuesto: %d", rec.Code)
	}
	if rec, _ := pedir(0, false, 0); rec.Code != 200 {
		t.Errorf("sin cuerpo: %d", rec.Code)
	}
	close(soltar)
	if rec := <-hecho; rec.Code != 200 {
		t.Errorf("la primera: %d", rec.Code)
	}
	if u := pres.Usado(); u != 0 {
		t.Errorf("quedaron %d bytes reservados", u)
	}
	if rec, _ := pedir(900, false, 900); rec.Code != 200 {
		t.Errorf("tras liberar: %d", rec.Code)
	}
	// A32: una línea por petición, también para los rechazos; con el código.
	if len(completadas) != 6 {
		t.Fatalf("completadas = %d, quiero 6", len(completadas))
	}
	rechazos := 0
	for _, p := range completadas {
		if p.Codigo == "SATURACION" {
			rechazos++
		}
	}
	if rechazos != 2 {
		t.Errorf("rechazos registrados = %d, quiero 2", rechazos)
	}
}

// --- listener administrativo ---

func admin(t *testing.T, c *ciclo.Ciclo, pprof bool) http.Handler {
	return Admin(c, OpcionesAdmin{Credencial: "s3cr3t", Pprof: pprof, Metricas: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "# metricas")
	})})
}

// Plan fase 4: ninguna ruta administrativa responde en el listener público.
func TestAdminNoExpuestoEnPublico(t *testing.T) {
	h := publico(t, nuevoCiclo(t), nil)
	for _, c := range [][2]string{
		{"GET", RutaVitalidad}, {"GET", RutaDisponibilidad}, {"GET", RutaEstado}, {"GET", RutaMetricas},
		{"POST", RutaRecarga}, {"POST", "/fuentes/1/reactivar"}, {"GET", "/debug/pprof/"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c[0], c[1], nil))
		if rec.Code != 404 {
			t.Errorf("%s %s respondió %d en el listener público", c[0], c[1], rec.Code)
		}
	}
}

func TestAdmin(t *testing.T) {
	c := nuevoCiclo(t)
	h := admin(t, c, false)
	pedir := func(metodo, ruta, cred string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(metodo, ruta, nil)
		if cred != "" {
			req.Header.Set("Authorization", "Bearer "+cred)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	// Lecturas sin credencial.
	for _, r := range []string{RutaVitalidad, RutaDisponibilidad, RutaEstado, RutaMetricas} {
		if rec := pedir("GET", r, ""); rec.Code != 200 {
			t.Errorf("GET %s: %d", r, rec.Code)
		}
	}
	var est ciclo.Estado
	json.Unmarshal(pedir("GET", RutaEstado, "").Body.Bytes(), &est)
	if est.Origen != "base" || est.VersionSnapshot != 4 || len(est.Fuentes) != 1 {
		t.Errorf("estado: %+v", est)
	}
	// Mutantes con credencial.
	if rec := pedir("POST", RutaRecarga, ""); rec.Code != 401 {
		t.Errorf("recarga sin credencial: %d", rec.Code)
	}
	if rec := pedir("POST", RutaRecarga, "otra"); rec.Code != 401 {
		t.Errorf("recarga con credencial errónea: %d", rec.Code)
	}
	if rec := pedir("POST", RutaRecarga, "s3cr3t"); rec.Code != 200 {
		t.Errorf("recarga con credencial: %d %s", rec.Code, rec.Body)
	}
	if rec := pedir("POST", "/fuentes/1/reactivar", "s3cr3t"); rec.Code != 200 {
		t.Errorf("reactivar: %d %s", rec.Code, rec.Body)
	}
	if rec := pedir("POST", "/fuentes/99/reactivar", "s3cr3t"); rec.Code != 409 {
		t.Errorf("reactivar fuente inexistente: %d", rec.Code)
	}
	// pprof deshabilitado por defecto.
	if rec := pedir("GET", "/debug/pprof/", "s3cr3t"); rec.Code != 404 {
		t.Errorf("pprof deshabilitado respondió %d", rec.Code)
	}
	hp := admin(t, c, true)
	rec := httptest.NewRecorder()
	hp.ServeHTTP(rec, httptest.NewRequest("GET", "/debug/pprof/", nil))
	if rec.Code != 401 {
		t.Errorf("pprof sin credencial: %d", rec.Code)
	}
}

func TestDisponibilidadSinSnapshot(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	c := ciclo.Nuevo(lector{&snapshot.Catalogo{}}, fuentes.NuevoGestor(fuentes.DefectosCore, nil, log), ciclo.Opciones{}, log)
	rec := httptest.NewRecorder()
	Admin(c, OpcionesAdmin{}).ServeHTTP(rec, httptest.NewRequest("GET", RutaDisponibilidad, nil))
	if rec.Code != 503 {
		t.Errorf("sin snapshot: %d", rec.Code)
	}
}

func TestLimitesDelServidor(t *testing.T) {
	s := NuevoServidor(":0", http.NotFoundHandler())
	if s.ReadTimeout != 0 || s.WriteTimeout != 0 {
		t.Error("A42: sin ReadTimeout ni WriteTimeout; el vencimiento es el plazo por solicitud")
	}
	if s.ReadHeaderTimeout != LecturaCabeceras || s.IdleTimeout != ConexionOciosa {
		t.Errorf("límites: %v %v", s.ReadHeaderTimeout, s.IdleTimeout)
	}
}
