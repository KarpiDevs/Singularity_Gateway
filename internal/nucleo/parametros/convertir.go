// Package parametros convierte y valida los parámetros de entrada según el
// catálogo cerrado de tipo_dato (A40). La validación ocurre en el núcleo,
// antes de la delegación.
package parametros

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"singularity/internal/contrato"
)

// Tipos de dato admitidos (A40). Mismo conjunto que el CHECK del esquema.
const (
	Cadena    = "CADENA"
	Entero    = "ENTERO"
	Decimal   = "DECIMAL"
	Booleano  = "BOOLEANO"
	Fecha     = "FECHA"
	FechaHora = "FECHA_HORA"
	JSON      = "JSON"
)

// TipoValido indica si t pertenece al catálogo cerrado.
func TipoValido(t string) bool {
	switch t {
	case Cadena, Entero, Decimal, Booleano, Fecha, FechaHora, JSON:
		return true
	}
	return false
}

// reDecimal admite signo opcional, parte entera y parte decimal opcionales.
// Sin exponente ni separadores de miles: el valor se entrega como cadena al
// runtime (A40) y debe ser inequívoco para el motor.
var reDecimal = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)$`)

// ErrNoConvierte indica un valor que no pertenece al tipo declarado.
var ErrNoConvierte = errors.New("valor no convertible al tipo declarado")

// Convertir interpreta texto según tipo. El error nunca incluye el valor:
// puede ser un dato personal (A40).
func Convertir(tipo, texto string) (contrato.Valor, error) {
	switch tipo {
	case Cadena:
		return contrato.Cadena(texto), nil
	case Entero:
		n, err := strconv.ParseInt(texto, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrNoConvierte, tipo)
		}
		return contrato.Entero(n), nil
	case Decimal:
		// Sin pasar por punto flotante: se conserva el texto (A40).
		if !reDecimal.MatchString(texto) {
			return nil, fmt.Errorf("%w: %s", ErrNoConvierte, tipo)
		}
		return contrato.Decimal(texto), nil
	case Booleano:
		switch texto {
		case "true":
			return contrato.Booleano(true), nil
		case "false":
			return contrato.Booleano(false), nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNoConvierte, tipo)
	case Fecha:
		t, err := time.Parse(time.DateOnly, texto)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrNoConvierte, tipo)
		}
		return contrato.Fecha{Anio: t.Year(), Mes: t.Month(), Dia: t.Day()}, nil
	case FechaHora:
		// RFC 3339 exige desplazamiento (Z o ±hh:mm): sin él no parsea (A40).
		t, err := time.Parse(time.RFC3339Nano, texto)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrNoConvierte, tipo)
		}
		return contrato.FechaHora{Time: t}, nil
	case JSON:
		b := []byte(texto)
		if !BienFormado(b) {
			return nil, fmt.Errorf("%w: %s", ErrNoConvierte, tipo)
		}
		return contrato.DocumentoJSON(b), nil
	}
	return nil, fmt.Errorf("tipo_dato %q fuera del catálogo (A40)", tipo)
}

// BienFormado verifica la buena formación de un documento JSON sin construir
// estructuras intermedias (A40): json.Valid recorre el texto con el escáner
// del paquete, sin deserializar a mapa.
func BienFormado(b []byte) bool { return json.Valid(b) }
