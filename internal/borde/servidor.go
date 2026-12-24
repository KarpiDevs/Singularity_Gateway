package borde

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/errores"
	"singularity/internal/nucleo/peticion"
)

// Límites del servidor (A42 §4).
const (
	LecturaCabeceras = 5 * time.Second  // protección ante slowloris
	ConexionOciosa   = 60 * time.Second // liberación de conexiones inactivas
)

// NuevoServidor crea un servidor con los límites de A42. No fija
// ReadTimeout ni WriteTimeout: son absolutos desde el inicio de la conexión
// y competirían con el plazo por solicitud, que es el único mecanismo de
// vencimiento (A42 §4).
func NuevoServidor(direccion string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              direccion,
		Handler:           h,
		ReadHeaderTimeout: LecturaCabeceras,
		IdleTimeout:       ConexionOciosa,
	}
}

// OpcionesPublico configura el envoltorio del listener público.
type OpcionesPublico struct {
	Confiables     []netip.Prefix
	CuerpoMaxBytes int64
	// Presupuesto acota la suma de cuerpos en vuelo (D1). nil: sin tope.
	Presupuesto *Presupuesto
	// AlCompletar se invoca una vez por petición, después de escribir la
	// respuesta (A32, condición 1): ahí se emite peticion_completada.
	AlCompletar func(*peticion.Contexto)
	// Trazador abre el span de la petición (A33). Opcional.
	Trazador Trazador
}

// Trazador abre la traza de una petición y devuelve el trace_id (continuado
// o nuevo), el span_id propio, la decisión de muestreo y un manejador opaco.
type Trazador interface {
	Iniciar(ctx context.Context, h http.Header, t0 time.Time) (context.Context, string, string, bool, any)
}

// Publico envuelve el manejador del núcleo: crea el contexto de la petición,
// emite X-Request-Id en toda respuesta (A26), resuelve el origen (A42 §1) y
// aplica el límite global de cuerpo antes de resolver la ruta (A42 §4).
func Publico(siguiente http.Handler, op OpcionesPublico) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t0 := time.Now() // lectura monótona: base de las duraciones
		rid, tid, sid := Identificadores(r.Header.Get(errores.CabeceraRequestID), r.Header.Get("Traceparent"))
		var (
			muestreada bool
			traza      any
		)
		ctx := r.Context()
		if op.Trazador != nil {
			ctx, tid, sid, muestreada, traza = op.Trazador.Iniciar(ctx, r.Header, t0)
			if !reRequestID.MatchString(strings.TrimSpace(r.Header.Get(errores.CabeceraRequestID))) {
				rid = tid
			}
		}
		ip, proto := ResolverOrigen(r.RemoteAddr, r.Header.Values("X-Forwarded-For"), r.Header.Get("X-Forwarded-Proto"), op.Confiables)
		p := &peticion.Contexto{
			RequestID: rid, TraceID: tid, SpanID: sid,
			T0: t0, Instante: t0.Round(0).UTC(),
			IP: ip, Proto: proto, Metodo: r.Method, Muestreada: muestreada, Traza: traza,
		}
		rw := &Registrador{ResponseWriter: w}
		rw.Header().Set(errores.CabeceraRequestID, rid)
		defer func() {
			p.CodigoEstado, p.BytesRespuesta = rw.Estado(), rw.Bytes
			if op.AlCompletar != nil {
				op.AlCompletar(p)
			}
		}()

		// A42 §4: el límite global se aplica antes de resolver el servicio.
		// Con Content-Length declarado se rechaza sin leer el cuerpo; sin él,
		// el lector acotado corta al superar el límite.
		if op.CuerpoMaxBytes > 0 {
			if r.ContentLength > op.CuerpoMaxBytes {
				errores.Escribir413(rw)
				return
			}
			r.Body = http.MaxBytesReader(rw, r.Body, op.CuerpoMaxBytes)
		}
		// D1: la reserva se toma antes de leer el cuerpo y se sostiene hasta
		// el final de la petición, porque el cuerpo (y sus copias hacia el
		// driver) vive mientras dura la delegación. Sin lugar: 503 SATURACION,
		// el símbolo de A27 para «el gateway no admite más trabajo ahora».
		if n := reserva(r.ContentLength, op.CuerpoMaxBytes); n > 0 && op.Presupuesto != nil {
			if !op.Presupuesto.Reservar(n) {
				e := contrato.ErrSaturacion(errPresupuesto)
				p.Codigo, p.Error = e.Codigo, e
				rw.Header().Set("Connection", "close") // no se drena un cuerpo que no se va a leer
				errores.Escribir(rw, e, 0)
				return
			}
			defer op.Presupuesto.Liberar(n)
		}
		siguiente.ServeHTTP(rw, r.WithContext(peticion.Con(ctx, p)))
	})
}

// errPresupuesto es la causa del rechazo por D1. Va al log, no al consumidor.
var errPresupuesto = errors.New("presupuesto de cuerpos en vuelo agotado (D1)")

// Registrador captura el código y los bytes escritos.
type Registrador struct {
	http.ResponseWriter
	codigo int
	Bytes  int64
}

func (r *Registrador) WriteHeader(c int) {
	if r.codigo == 0 {
		r.codigo = c
	}
	r.ResponseWriter.WriteHeader(c)
}

func (r *Registrador) Write(b []byte) (int, error) {
	if r.codigo == 0 {
		r.codigo = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.Bytes += int64(n)
	return n, err
}

// Estado devuelve el código escrito (200 si no se escribió explícitamente).
func (r *Registrador) Estado() int {
	if r.codigo == 0 {
		return http.StatusOK
	}
	return r.codigo
}

// Unwrap permite a http.ResponseController llegar al escritor original.
func (r *Registrador) Unwrap() http.ResponseWriter { return r.ResponseWriter }
