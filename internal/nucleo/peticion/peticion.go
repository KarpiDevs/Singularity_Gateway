// Package peticion define el contexto de la petición (Bloque A, punto 6): el
// contenedor que atraviesa todos los bloques y que consume la observabilidad.
package peticion

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/netip"
	"time"

	"singularity/internal/contrato"
)

// Contexto reúne los datos de una petición. Lo crea el borde; lo completan
// el núcleo y el conector (a través del Grabador).
type Contexto struct {
	RequestID string // X-Request-Id entrante, trace-id de traceparent, o generado
	TraceID   string // W3C Trace Context
	SpanID    string
	// Muestreada es la decisión propia de muestreo (A33).
	Muestreada bool

	T0       time.Time // lectura monótona: base de todas las duraciones
	Instante time.Time // reloj de pared: peticion.instante (A35)

	IP    netip.Addr // resuelta según proxies confiables (A42)
	Proto string     // X-Forwarded-Proto confiable, o "http"

	Metodo        string
	RutaPatron    string // patrón del servicio, nunca el path resuelto (A29)
	PathIntentado string // solo si no hubo ruta (A32)

	// Identidad (A11, A35, A37). ConsumidorID 0: no autenticado.
	ConsumidorID     int64
	ConsumidorNombre string
	TokenSub         string
	TieneTokenSub    bool

	ServiceID       int64
	FuenteID        int64
	TipoConexion    string
	VersionSnapshot int64
	Deadline        time.Time

	Grabador *contrato.Grabador
	// Operacion del servicio, para el span runtime (A29).
	Operacion string
	// Traza es el span de la petición, opaco para el núcleo (A33).
	Traza any

	// Resultado, para peticion_completada (A32).
	CodigoEstado      int
	Codigo            contrato.CodigoError
	BytesRespuesta    int64
	IntervinoConector bool
	ParamsDescartados int
	Error             *contrato.ErrorGateway
}

type clave struct{}

// Con devuelve un contexto que transporta p.
func Con(ctx context.Context, p *Contexto) context.Context { return context.WithValue(ctx, clave{}, p) }

// De devuelve el contexto de la petición, o nil.
func De(ctx context.Context) *Contexto {
	p, _ := ctx.Value(clave{}).(*Contexto)
	return p
}

// NuevoID genera n bytes aleatorios en hexadecimal.
func NuevoID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand no falla en plataformas soportadas
	return hex.EncodeToString(b)
}
