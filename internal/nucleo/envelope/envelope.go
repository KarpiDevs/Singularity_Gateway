// Package envelope valida en el núcleo el envelope devuelto por un conector
// (A18): filtrado de cabeceras contra la allowlist general (A13),
// verificación del código de estado (A16) y sustitución del cuerpo en
// respuestas 5xx de passthrough (A16). Es una invariante del gateway: todo
// resultado la atraviesa, cualquiera sea el conector.
//
// El cuerpo nunca se deserializa (A5).
package envelope

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"singularity/internal/contrato"
)

// Prefijos de cabecera (A13).
const (
	PrefijoCore    = "x-singularityc-" // producido por el core; de una fuente se descarta siempre
	PrefijoNegocio = "x-syn-"          // producido por la fuente; admitido
)

// admitidas es la allowlist general, no configurable por servicio (A13).
var admitidas = map[string]bool{
	"content-type":        true,
	"location":            true,
	"content-disposition": true,
}

// Admitida indica si una cabecera de fuente atraviesa la allowlist.
func Admitida(nombre string) bool {
	n := strings.ToLower(nombre)
	if strings.HasPrefix(n, PrefijoCore) {
		return false // ninguna fuente puede suplantar una cabecera del gateway
	}
	return admitidas[n] || strings.HasPrefix(n, PrefijoNegocio)
}

// Resultado de la validación.
type Resultado struct {
	Estado      int
	Cabeceras   http.Header
	Cuerpo      []byte
	Error       *contrato.ErrorGateway // si no es nil, se responde por el camino único de error
	Descartadas []string               // nombres, para cabeceras_descartadas (A13, A32)

	// Violación de contrato por código 500 (A16): códigos para el evento.
	Violacion       string
	CodigoDeclarado int

	// Sustitución del cuerpo 5xx de un passthrough (A16).
	Sustituida     bool
	CodigoUpstream int
	CuerpoOriginal []byte
}

// ErrRespuestaExcedida la devuelve un conector que cortó la lectura al
// superar el límite de respuesta (A42 §4).
var ErrRespuestaExcedida = errors.New("respuesta de la fuente excede el límite")

// Validar aplica A18 sobre el envelope de una ejecución exitosa.
func Validar(env contrato.Envelope, passthrough bool, respuestaMax int64) Resultado {
	var r Resultado

	// A42 §4: una respuesta mayor al límite no la admite el contrato.
	if respuestaMax > 0 && int64(len(env.Respuesta)) > respuestaMax {
		r.Error = contrato.ErrEnvelopeNoConforme(fmt.Errorf("%w: %d bytes", ErrRespuestaExcedida, len(env.Respuesta)))
		return r
	}

	// A16: 500 prohibido para toda fuente; se registra y se responde 502.
	if env.CodigoHTTP == http.StatusInternalServerError {
		r.Violacion, r.CodigoDeclarado = "estado_500", env.CodigoHTTP
		r.Error = contrato.ErrEnvelopeNoConforme(errors.New("la fuente declaró 500"))
		return r
	}
	if env.CodigoHTTP < 100 || env.CodigoHTTP > 599 {
		r.Violacion, r.CodigoDeclarado = "estado_invalido", env.CodigoHTTP
		r.Error = contrato.ErrEnvelopeNoConforme(fmt.Errorf("código de estado %d fuera de rango", env.CodigoHTTP))
		return r
	}

	// A13: allowlist; lo no previsto se descarta.
	r.Cabeceras = http.Header{}
	for k, vs := range env.Cabeceras {
		if !Admitida(k) {
			r.Descartadas = append(r.Descartadas, k)
			continue
		}
		for _, v := range vs {
			r.Cabeceras.Add(k, v)
		}
	}
	sort.Strings(r.Descartadas)

	// A16: ningún cuerpo 5xx de passthrough llega al consumidor.
	if passthrough && env.CodigoHTTP >= 500 {
		r.Sustituida, r.CodigoUpstream, r.CuerpoOriginal = true, env.CodigoHTTP, env.Respuesta
		r.Error = sustituto(env.CodigoHTTP)
		return r
	}

	r.Estado, r.Cuerpo = env.CodigoHTTP, env.Respuesta
	return r
}

// sustituto elige el error común para un 5xx de passthrough, conservando la
// atribución a la fuente (A16): 503 no disponible, 504 tiempo agotado, el
// resto falla del servicio con su código original.
func sustituto(codigo int) *contrato.ErrorGateway {
	switch codigo {
	case http.StatusServiceUnavailable:
		return contrato.ErrFuenteNoDisponible(errors.New("upstream 503"))
	case http.StatusGatewayTimeout:
		return contrato.ErrTiempoAgotado(errors.New("upstream 504"))
	}
	e := contrato.ErrFalloServicio(fmt.Sprintf("HTTP_%d", codigo), fmt.Errorf("upstream %d", codigo))
	e.Estado = codigo
	return e
}
