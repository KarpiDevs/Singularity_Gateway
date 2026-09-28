// Package errores es el camino único de error del gateway (Bloque A.7, A26,
// A44 §4): 404 de ruta inexistente, rechazos del núcleo y errores traducidos
// por los conectores salen todos por Escribir.
package errores

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"singularity/internal/contrato"
)

// CabeceraRequestID viaja en toda respuesta, no solo en las de error (A26).
const CabeceraRequestID = "X-Request-Id"

// Cuerpo es el formato único del cuerpo de error (A26).
type Cuerpo struct {
	Codigo   contrato.CodigoError `json:"codigo"`
	Mensaje  string               `json:"mensaje"`
	Detalles *string              `json:"detalles"`
}

// Serializar produce el cuerpo de error. detalles es null salvo en los casos
// que A26 y A40 habilitan.
func Serializar(e *contrato.ErrorGateway) []byte {
	c := Cuerpo{Codigo: e.Codigo, Mensaje: e.Codigo.Mensaje()}
	if e.Detalles != "" {
		d := e.Detalles
		c.Detalles = &d
	}
	b, _ := json.Marshal(c) // solo cadenas: no falla
	return b
}

// Escribir emite el error. El mensaje es genérico: la causa nativa nunca
// llega al consumidor (A5, A26). reintentarTras > 0 agrega Retry-After
// redondeado hacia arriba (A34).
func Escribir(w http.ResponseWriter, e *contrato.ErrorGateway, reintentarTras time.Duration) int {
	b := Serializar(e)
	h := w.Header()
	h.Set("Content-Type", "application/json") // A44 §4: no problem+json
	h.Set("Content-Length", strconv.Itoa(len(b)))
	if reintentarTras > 0 {
		seg := int64((reintentarTras + time.Second - 1) / time.Second)
		h.Set("Retry-After", strconv.FormatInt(seg, 10))
	}
	w.WriteHeader(e.Estado)
	n, _ := w.Write(b)
	return n
}

// Escribir413 responde cuerpo entrante demasiado grande (A42 §4). Es el único
// código fuera del vocabulario de A26 y se responde sin cuerpo de error, para
// no ampliar el vocabulario cerrado (ver fase4.md). La conexión se cierra
// para no drenar un cuerpo que no se va a leer.
func Escribir413(w http.ResponseWriter) {
	w.Header().Set("Connection", "close")
	w.WriteHeader(http.StatusRequestEntityTooLarge)
}
