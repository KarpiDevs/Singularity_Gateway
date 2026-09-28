// Package despacho es el camino de una petición por el núcleo (§3.1, pasos
// 2–11): resolución de ruta, políticas transversales, parámetros,
// delegación al conector y validación del envelope.
package despacho

import (
	"net/http"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/ciclo"
	"singularity/internal/nucleo/errores"
	"singularity/internal/nucleo/peticion"
	"singularity/internal/nucleo/snapshot"
	obs "singularity/internal/observabilidad"
)

// Resuelta es una petición con su ruta resuelta contra una generación.
type Resuelta struct {
	Gen       *ciclo.Generacion
	Servicio  *snapshot.Servicio
	Variables map[string]string
	Remanente string
}

// Etapa procesa una petición ya enrutada y escribe la respuesta.
type Etapa func(w http.ResponseWriter, r *http.Request, p *peticion.Contexto, res Resuelta)

// Manejador resuelve la ruta y delega en Procesar.
type Manejador struct {
	Vigente  func() *ciclo.Generacion
	Procesar Etapa
}

func (m *Manejador) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := peticion.De(r.Context())
	g := m.Vigente()
	if g == nil {
		// Solo antes de arrancar: el proceso no admite tráfico sin snapshot (A43).
		Fallar(w, p, contrato.ErrFalloInterno(nil))
		return
	}
	p.VersionSnapshot = g.Snapshot.Version

	// Bloque A: el path se parte sin decodificar y cada segmento se
	// decodifica después (ruta.Buscar).
	coinc, ok := g.Snapshot.Rutas.Buscar(r.Method, r.URL.EscapedPath())
	if !ok {
		// 404 plano, también ante método incorrecto; el path intentado solo
		// va al log (Bloque A.7, A29, A32).
		p.PathIntentado = obs.Truncar(r.URL.EscapedPath())
		Fallar(w, p, contrato.ErrRutaInexistente())
		return
	}
	srv := coinc.Valor
	p.ServiceID, p.FuenteID, p.TipoConexion = srv.ID, srv.Fuente.ID, srv.Fuente.Tipo
	p.RutaPatron = srv.Endpoint

	// A42 §4: límite de cuerpo por servicio, cuando es menor que el global.
	if srv.CuerpoMaxBytes > 0 && r.ContentLength > srv.CuerpoMaxBytes {
		errores.Escribir413(w)
		return
	}
	res := Resuelta{Gen: g, Servicio: srv, Variables: coinc.Variables, Remanente: coinc.Remanente}
	if m.Procesar == nil {
		Fallar(w, p, contrato.ErrFalloInterno(nil))
		return
	}
	m.Procesar(w, r, p, res)
}

// Fallar escribe el error por el camino único y lo registra en el contexto.
func Fallar(w http.ResponseWriter, p *peticion.Contexto, e *contrato.ErrorGateway) {
	FallarConReintento(w, p, e, 0)
}

// FallarConReintento es Fallar con Retry-After (A34).
func FallarConReintento(w http.ResponseWriter, p *peticion.Contexto, e *contrato.ErrorGateway, tras time.Duration) {
	if p != nil {
		p.Codigo, p.Error = e.Codigo, e
	}
	errores.Escribir(w, e, tras)
}
