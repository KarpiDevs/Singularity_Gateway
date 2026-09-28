package contrato

import (
	"strconv"
	"time"
)

// Valor es el valor de un parámetro, acotado al catálogo cerrado de tipo_dato
// de A40. La interfaz está sellada: solo los tipos de este paquete la
// satisfacen, de modo que un conector puede enumerar todos los casos.
//
//	CADENA     -> Cadena
//	ENTERO     -> Entero      (int64)
//	DECIMAL    -> Decimal     (cadena: no pasa por punto flotante)
//	BOOLEANO   -> Booleano
//	FECHA      -> Fecha       (sin hora ni zona)
//	FECHA_HORA -> FechaHora   (instante con desplazamiento)
//	JSON       -> DocumentoJSON (fragmento ya formado, sin reserializar)
type Valor interface {
	// Texto es la representación canónica en texto: la que usa un conector
	// cuando el destino exige cadena (A41: DECIMAL y fechas viajan como cadena).
	Texto() string
	sellado()
}

// Cadena corresponde a tipo_dato CADENA.
type Cadena string

// Entero corresponde a tipo_dato ENTERO: entero con signo de 64 bits.
type Entero int64

// Decimal corresponde a tipo_dato DECIMAL. Se transporta como cadena para no
// perder dígitos antes del motor (A40: NUMBER admite 38 dígitos).
type Decimal string

// Booleano corresponde a tipo_dato BOOLEANO.
type Booleano bool

// Fecha corresponde a tipo_dato FECHA (AAAA-MM-DD).
type Fecha struct {
	Anio int
	Mes  time.Month
	Dia  int
}

// FechaHora corresponde a tipo_dato FECHA_HORA: RFC 3339 con desplazamiento
// obligatorio (A40). Conserva el desplazamiento recibido.
type FechaHora struct{ time.Time }

// DocumentoJSON corresponde a tipo_dato JSON: un documento completo, ya
// verificado como bien formado por el núcleo y nunca deserializado (A40).
type DocumentoJSON []byte

func (v Cadena) Texto() string   { return string(v) }
func (v Entero) Texto() string   { return strconv.FormatInt(int64(v), 10) }
func (v Decimal) Texto() string  { return string(v) }
func (v Booleano) Texto() string { return strconv.FormatBool(bool(v)) }
func (v Fecha) Texto() string {
	return time.Date(v.Anio, v.Mes, v.Dia, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}
func (v FechaHora) Texto() string     { return v.Time.Format(time.RFC3339Nano) }
func (v DocumentoJSON) Texto() string { return string(v) }

func (Cadena) sellado()        {}
func (Entero) sellado()        {}
func (Decimal) sellado()       {}
func (Booleano) sellado()      {}
func (Fecha) sellado()         {}
func (FechaHora) sellado()     {}
func (DocumentoJSON) sellado() {}
