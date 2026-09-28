package contrato

import (
	"fmt"
	"sort"
	"sync"
)

// Fabrica construye una instancia sin inicializar de un tipo de conector.
type Fabrica func() Conector

var (
	muRegistro sync.RWMutex
	registro   = map[string]Fabrica{}
)

// Registrar asocia un tipo de fuente con su fábrica. Se invoca desde init()
// del paquete del conector, que main importa en blanco (A8): agregar un
// conector es un paquete nuevo, una línea de import y recompilar, sin tocar
// el núcleo.
//
// Entra en pánico ante un tipo vacío, una fábrica nula o un registro
// duplicado: son errores de programación que deben impedir el arranque.
func Registrar(tipo string, f Fabrica) {
	if tipo == "" {
		panic("contrato: registro de conector con tipo vacío")
	}
	if f == nil {
		panic("contrato: registro de conector " + tipo + " con fábrica nula")
	}
	muRegistro.Lock()
	defer muRegistro.Unlock()
	if _, dup := registro[tipo]; dup {
		panic("contrato: conector " + tipo + " registrado dos veces")
	}
	registro[tipo] = f
}

// ErrTipoNoRegistrado indica una fuente cuyo tipo no tiene conector
// compilado en el binario.
type ErrTipoNoRegistrado struct{ Tipo string }

func (e ErrTipoNoRegistrado) Error() string {
	return fmt.Sprintf("no hay conector registrado para el tipo de fuente %q", e.Tipo)
}

// Nuevo construye una instancia sin inicializar del tipo indicado. La
// resolución tipo -> implementación ocurre al construir las instancias, no
// por petición (§3.2).
func Nuevo(tipo string) (Conector, error) {
	muRegistro.RLock()
	f, ok := registro[tipo]
	muRegistro.RUnlock()
	if !ok {
		return nil, ErrTipoNoRegistrado{Tipo: tipo}
	}
	return f(), nil
}

// TiposRegistrados devuelve los tipos registrados, ordenados.
func TiposRegistrados() []string {
	muRegistro.RLock()
	defer muRegistro.RUnlock()
	tipos := make([]string, 0, len(registro))
	for t := range registro {
		tipos = append(tipos, t)
	}
	sort.Strings(tipos)
	return tipos
}
