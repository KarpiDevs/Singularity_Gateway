package contrato

import (
	"errors"
	"fmt"
	"net/http"
)

// CodigoError es el vocabulario cerrado del núcleo (A26, A34, A40). No se
// amplía por conector: enumera condiciones de fallo del gateway, no de las
// fuentes. Un conector nuevo no agrega símbolos.
type CodigoError string

const (
	RutaInexistente    CodigoError = "RUTA_INEXISTENTE"     // 404 · Bloque A.7
	NoAutenticado      CodigoError = "NO_AUTENTICADO"       // 401 · A25
	SinPermiso         CodigoError = "SIN_PERMISO"          // 403 · A25, A35
	CuotaExcedida      CodigoError = "CUOTA_EXCEDIDA"       // 429 · A34
	ParametroInvalido  CodigoError = "PARAMETRO_INVALIDO"   // 400 · A40
	FalloServicio      CodigoError = "FALLO_SERVICIO"       // 400 / 502 · A26
	EnvelopeNoConforme CodigoError = "ENVELOPE_NO_CONFORME" // 502 · A16, A18, A42
	FuenteNoDisponible CodigoError = "FUENTE_NO_DISPONIBLE" // 503 · A21
	Saturacion         CodigoError = "SATURACION"           // 503 · A27
	TiempoAgotado      CodigoError = "TIEMPO_AGOTADO"       // 504
	FalloInterno       CodigoError = "FALLO_INTERNO"        // 500 · A16
)

// Vocabulario devuelve todos los códigos, en orden estable.
func Vocabulario() []CodigoError {
	return []CodigoError{RutaInexistente, NoAutenticado, SinPermiso, CuotaExcedida, ParametroInvalido,
		FalloServicio, EnvelopeNoConforme, FuenteNoDisponible, Saturacion, TiempoAgotado, FalloInterno}
}

// mensajes son los textos genéricos que produce el gateway (A26). No varían
// según la causa: el detalle nativo va al log, nunca al consumidor.
var mensajes = map[CodigoError]string{
	RutaInexistente:    "La ruta solicitada no existe.",
	NoAutenticado:      "Credencial ausente o no válida.",
	SinPermiso:         "La credencial no está autorizada para este servicio.",
	CuotaExcedida:      "Se excedió la cuota de peticiones para este servicio.",
	ParametroInvalido:  "Parámetro inválido.",
	FalloServicio:      "El servicio no pudo completar la operación.",
	EnvelopeNoConforme: "La fuente devolvió una respuesta que no cumple el contrato.",
	FuenteNoDisponible: "La fuente del servicio no está disponible.",
	Saturacion:         "La fuente del servicio está saturada.",
	TiempoAgotado:      "Se agotó el tiempo de espera de la fuente.",
	FalloInterno:       "Fallo interno del gateway.",
}

// Mensaje devuelve el texto genérico del código.
func (c CodigoError) Mensaje() string { return mensajes[c] }

// ErrorGateway es el error en formato común (A17, A26). Lo producen los
// conectores desde TraducirError y el núcleo en sus propios rechazos; el
// núcleo lo convierte en el cuerpo codigo/mensaje/detalles.
type ErrorGateway struct {
	Codigo CodigoError
	// Estado es el código HTTP. Lo fija el constructor; FALLO_SERVICIO es
	// 400 o 502 según el origen de la excepción (A26).
	Estado int
	// Detalles es la información adicional que A26/A40 habilitan: el texto
	// de una excepción del rango reservado de la aplicación, o el nombre del
	// parámetro inválido. Vacío en todos los demás casos.
	Detalles string
	// CodigoNativo identifica el error del runtime (p. ej. ORA-01403) para
	// el evento error_runtime. Solo va a slog (A32).
	CodigoNativo string
	// Causa es el error nativo. Solo va a slog; nunca al consumidor (A5, A26).
	Causa error
	// ConexionPerdida marca un 502 por pérdida de una conexión ya adquirida:
	// el resultado de la operación es incierto (no es 503 ni se reintenta),
	// pero la falla cuenta para la racha de A41 igual que una adquisición
	// fallida (D2, Release 3). El núcleo solo lee la marca; quién la fija y
	// con qué criterio es del conector (A17).
	ConexionPerdida bool
}

func (e *ErrorGateway) Error() string {
	if e.Causa != nil {
		return fmt.Sprintf("%s (%d): %v", e.Codigo, e.Estado, e.Causa)
	}
	return fmt.Sprintf("%s (%d)", e.Codigo, e.Estado)
}

func (e *ErrorGateway) Unwrap() error { return e.Causa }

// ComoErrorGateway extrae un *ErrorGateway de la cadena de err. Si no hay
// uno, el error no fue traducido: es un fallo de la capa de integración y se
// devuelve FALLO_INTERNO (A16).
func ComoErrorGateway(err error) *ErrorGateway {
	if err == nil {
		return nil
	}
	var eg *ErrorGateway
	if errors.As(err, &eg) {
		return eg
	}
	return ErrFalloInterno(err)
}

func nuevo(c CodigoError, estado int, detalles string, causa error) *ErrorGateway {
	return &ErrorGateway{Codigo: c, Estado: estado, Detalles: detalles, Causa: causa}
}

// ErrRutaInexistente: la ruta no existe en el snapshot, o el método no
// corresponde (Bloque A.7). 404 plano, sin detalles.
func ErrRutaInexistente() *ErrorGateway {
	return nuevo(RutaInexistente, http.StatusNotFound, "", nil)
}

// ErrNoAutenticado: credencial ausente o inválida (A25). El cuerpo no
// distingue la condición; la causa va al log.
func ErrNoAutenticado(causa error) *ErrorGateway {
	return nuevo(NoAutenticado, http.StatusUnauthorized, "", causa)
}

// ErrSinPermiso: credencial válida sin consumidor habilitado, sin grant, o
// sin un dato de identidad obligatorio para el servicio (A25, A35).
func ErrSinPermiso(causa error) *ErrorGateway {
	return nuevo(SinPermiso, http.StatusForbidden, "", causa)
}

// ErrCuotaExcedida: el consumidor excedió su cuota (A34). El núcleo agrega
// Retry-After.
func ErrCuotaExcedida() *ErrorGateway {
	return nuevo(CuotaExcedida, http.StatusTooManyRequests, "", nil)
}

// ErrParametroInvalido: parámetro obligatorio ausente, no convertible, o
// cuerpo no admisible (A40). detalles lleva el nombre del parámetro, nunca
// su valor.
func ErrParametroInvalido(nombre string, causa error) *ErrorGateway {
	return nuevo(ParametroInvalido, http.StatusBadRequest, nombre, causa)
}

// ErrFalloServicioAplicacion: excepción prevista por la aplicación (rango
// reservado de la fuente, p. ej. ORA-20000..20999). 400 con el texto, ya
// recortado de su prefijo por el conector, en detalles (A26).
func ErrFalloServicioAplicacion(texto, codigoNativo string, causa error) *ErrorGateway {
	e := nuevo(FalloServicio, http.StatusBadRequest, texto, causa)
	e.CodigoNativo = codigoNativo
	return e
}

// ErrFalloServicio: excepción no prevista del motor o falla de red durante la
// ejecución. 502 sin detalles: el texto nativo solo va al log (A26).
func ErrFalloServicio(codigoNativo string, causa error) *ErrorGateway {
	e := nuevo(FalloServicio, http.StatusBadGateway, "", causa)
	e.CodigoNativo = codigoNativo
	return e
}

// ErrFalloServicioConexion: la conexión ya adquirida se perdió durante la
// ejecución. 502 sin detalles como ErrFalloServicio, con ConexionPerdida
// para que alimente la regla de tres fallas (D2).
func ErrFalloServicioConexion(codigoNativo string, causa error) *ErrorGateway {
	e := ErrFalloServicio(codigoNativo, causa)
	e.ConexionPerdida = true
	return e
}

// ErrEnvelopeNoConforme: el runtime completó la ejecución pero su resultado
// no cumple el contrato (A16, A18, A42).
func ErrEnvelopeNoConforme(causa error) *ErrorGateway {
	return nuevo(EnvelopeNoConforme, http.StatusBadGateway, "", causa)
}

// ErrFuenteNoDisponible: la fuente no está en estado de servir, o falló la
// conexión al adquirir (A21, A41).
func ErrFuenteNoDisponible(causa error) *ErrorGateway {
	return nuevo(FuenteNoDisponible, http.StatusServiceUnavailable, "", causa)
}

// ErrSaturacion: la cola de espera del pool excedió su límite (A27). Lo
// emite el conector, que es quien lee la configuración del pool.
func ErrSaturacion(causa error) *ErrorGateway {
	return nuevo(Saturacion, http.StatusServiceUnavailable, "", causa)
}

// ErrTiempoAgotado: venció el plazo de la solicitud (Bloque D, A26).
func ErrTiempoAgotado(causa error) *ErrorGateway {
	return nuevo(TiempoAgotado, http.StatusGatewayTimeout, "", causa)
}

// ErrFalloInterno: fallo de la capa de integración (A16). Es el único que
// produce 500.
func ErrFalloInterno(causa error) *ErrorGateway {
	return nuevo(FalloInterno, http.StatusInternalServerError, "", causa)
}
