package snapshot

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// ClaveSecreto es la convención de escritura de una referencia (A22).
const ClaveSecreto = "$secreto"

// ErrSecretoNoResuelto indica una referencia sin valor en el origen de
// secretos. Deja la fuente en NO_DISPONIBLE (A22). Lleva el nombre de la
// referencia, nunca un valor.
type ErrSecretoNoResuelto struct{ Referencia string }

func (e ErrSecretoNoResuelto) Error() string {
	return fmt.Sprintf("referencia a secreto %q sin valor", e.Referencia)
}

// ResolverSecretos reemplaza todo objeto cuya única clave sea "$secreto" por
// el valor que devuelve buscar, sin interpretar en qué campo está ni qué
// representa (A22: sustitución sintáctica). Devuelve el documento resuelto
// —que no se registra ni se persiste jamás— y los nombres de las
// referencias encontradas.
func ResolverSecretos(detalles json.RawMessage, buscar func(nombre string) (string, bool)) (json.RawMessage, []string, error) {
	dec := json.NewDecoder(bytes.NewReader(detalles))
	dec.UseNumber() // los números viajan con su texto original
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, nil, fmt.Errorf("detalles_conexion ilegible: %w", err)
	}
	var refs []string
	var errRes error
	var recorrer func(v any) any
	recorrer = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			if len(x) == 1 {
				if nombre, ok := x[ClaveSecreto].(string); ok {
					refs = append(refs, nombre)
					valor, ok := buscar(nombre)
					if !ok && errRes == nil {
						errRes = ErrSecretoNoResuelto{Referencia: nombre}
					}
					return valor
				}
			}
			for k, e := range x {
				x[k] = recorrer(e)
			}
			return x
		case []any:
			for i, e := range x {
				x[i] = recorrer(e)
			}
			return x
		}
		return v
	}
	doc = recorrer(doc)
	if errRes != nil {
		return nil, refs, errRes
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, refs, err
	}
	return out, refs, nil
}
