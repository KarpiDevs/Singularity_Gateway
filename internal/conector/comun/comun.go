// Package comun reúne lo que varios conectores leen igual: la terna de
// retorno (A16, A41) y la cola de espera por fuente (A27). No es parte del
// núcleo ni del contrato: es código compartido detrás del contrato.
package comun

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"

	"singularity/internal/contrato"
)

// ErrEnvelopeInvalido: la ejecución terminó pero la terna es ilegible. A16:
// se procesa por traducirError como fallo del runtime (502).
var ErrEnvelopeInvalido = errors.New("terna devuelta ilegible")

// ErrSaturacion: la cola de espera del pool superó su límite (A27).
var ErrSaturacion = errors.New("cola de espera del pool excedida")

// Cabeceras interpreta el JSON de cabeceras (A16): objeto cuyos valores son
// cadena o lista de cadenas. Vacío o nulo es ausencia; malformado es fallo.
func Cabeceras(b []byte) (map[string][]string, error) {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil, nil
	}
	var crudo map[string]json.RawMessage
	if err := json.Unmarshal(b, &crudo); err != nil {
		return nil, fmt.Errorf("%w: cabeceras: %v", ErrEnvelopeInvalido, err)
	}
	out := make(map[string][]string, len(crudo))
	for k, v := range crudo {
		var uno string
		if json.Unmarshal(v, &uno) == nil {
			out[k] = []string{uno}
			continue
		}
		var varios []string
		if err := json.Unmarshal(v, &varios); err != nil {
			return nil, fmt.Errorf("%w: cabecera %q", ErrEnvelopeInvalido, k)
		}
		out[k] = varios
	}
	return out, nil
}

// Claves del documento de la forma JSON_CLOB.
type Claves struct{ Codigo, Cabeceras, Respuesta string }

// Documento lee la forma JSON_CLOB: interpreta las tres claves y traslada el
// cuerpo como fragmento ya formado, sin reserializarlo (A41, A5).
func Documento(b []byte, k Claves) (contrato.Envelope, error) {
	var d map[string]json.RawMessage
	if err := json.Unmarshal(b, &d); err != nil {
		return contrato.Envelope{}, fmt.Errorf("%w: documento: %v", ErrEnvelopeInvalido, err)
	}
	var codigo int
	if err := json.Unmarshal(d[k.Codigo], &codigo); err != nil {
		return contrato.Envelope{}, fmt.Errorf("%w: %s", ErrEnvelopeInvalido, k.Codigo)
	}
	cab, err := Cabeceras(d[k.Cabeceras])
	if err != nil {
		return contrato.Envelope{}, err
	}
	var cuerpo []byte
	if raw, ok := d[k.Respuesta]; ok && string(bytes.TrimSpace(raw)) != "null" {
		cuerpo = []byte(raw)
	}
	return contrato.Envelope{CodigoHTTP: codigo, Cabeceras: cab, Respuesta: cuerpo}, nil
}

// Cola limita las solicitudes con conexión o esperándola (A27): el tope es
// max_abiertas × (1 + factor_cola).
type Cola struct {
	enCurso     atomic.Int64
	limite      int64
	maxAbiertas int64
}

// NuevaCola crea la cola de una fuente.
func NuevaCola(maxAbiertas, factor int) *Cola {
	return &Cola{limite: int64(maxAbiertas) * int64(1+factor), maxAbiertas: int64(maxAbiertas)}
}

// Entrar registra la solicitud y devuelve la función para salir. Con la cola
// llena devuelve ErrSaturacion sin registrar. Informa la profundidad de cola
// al ingresar (A29).
func (c *Cola) Entrar(g *contrato.Grabador) (func(), error) {
	n := c.enCurso.Add(1)
	g.InformarProfundidadCola(int(max(0, n-1-c.maxAbiertas)))
	if n > c.limite {
		c.enCurso.Add(-1)
		return nil, ErrSaturacion
	}
	return func() { c.enCurso.Add(-1) }, nil
}

// EnCurso devuelve las solicitudes con conexión o esperándola.
func (c *Cola) EnCurso() int64 { return c.enCurso.Load() }
