// Package ruta normaliza patrones de ruta y resuelve peticiones sobre un árbol
// de segmentos (Bloque A, puntos 2–3 y 7; A14).
//
// Precedencia por segmento durante el recorrido, con backtracking:
// literal > parámetro > wildcard. Un mapa exacto resuelve en O(1) las rutas
// sin variables; el árbol resuelve el resto en O(profundidad).
package ruta

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const Wildcard = "**"

var (
	reVariable = regexp.MustCompile(`^\{[A-Za-z_][A-Za-z0-9_]*\}$`)
	// Caracteres admitidos en un segmento literal del catálogo: no
	// reservados, sub-delims, ':' y '@'. Coincide con sing_normalizar_patron.
	reLiteral = regexp.MustCompile(`^[A-Za-z0-9._~!$&'()+,;=:@-]+$`)
)

// Patron es un endpoint del catálogo ya analizado.
type Patron struct {
	Normalizado string   // igual a sing_servicios.patron_normalizado
	Variables   []string // nombres de las variables, en orden
	Wildcard    bool     // termina en **
	segmentos   []segmento
}

type tipoSegmento int

const (
	literal tipoSegmento = iota
	variable
	comodin
)

type segmento struct {
	tipo  tipoSegmento
	texto string // literal en minúscula o nombre de variable
}

// Normalizar analiza un endpoint con las mismas reglas que el trigger de la
// base (A44 §2): barra final eliminada, literales sin distinguir mayúsculas,
// {variable} -> {}, ** solo como último segmento y una única vez.
func Normalizar(endpoint string) (Patron, error) {
	if !strings.HasPrefix(endpoint, "/") {
		return Patron{}, fmt.Errorf("endpoint %q debe comenzar con /", endpoint)
	}
	if endpoint == "/" {
		return Patron{Normalizado: "/"}, nil
	}
	cuerpo := strings.TrimSuffix(endpoint, "/")[1:]
	partes := strings.Split(cuerpo, "/")
	p := Patron{}
	salida := make([]string, 0, len(partes))
	vistas := map[string]bool{}
	for i, s := range partes {
		switch {
		case s == "":
			return Patron{}, fmt.Errorf("endpoint %q tiene un segmento vacío", endpoint)
		case s == Wildcard:
			if i != len(partes)-1 {
				return Patron{}, fmt.Errorf("endpoint %q: el wildcard solo puede ocupar el último segmento (A14)", endpoint)
			}
			p.Wildcard = true
			p.segmentos = append(p.segmentos, segmento{tipo: comodin})
			salida = append(salida, Wildcard)
		case reVariable.MatchString(s):
			nombre := s[1 : len(s)-1]
			if vistas[nombre] {
				return Patron{}, fmt.Errorf("endpoint %q: variable {%s} repetida", endpoint, nombre)
			}
			vistas[nombre] = true
			p.Variables = append(p.Variables, nombre)
			p.segmentos = append(p.segmentos, segmento{tipo: variable, texto: nombre})
			salida = append(salida, "{}")
		case reLiteral.MatchString(s):
			l := strings.ToLower(s)
			p.segmentos = append(p.segmentos, segmento{tipo: literal, texto: l})
			salida = append(salida, l)
		default:
			return Patron{}, fmt.Errorf("endpoint %q: segmento inválido %q", endpoint, s)
		}
	}
	p.Normalizado = "/" + strings.Join(salida, "/")
	return p, nil
}

// Coincidencia es el resultado de resolver una petición.
type Coincidencia[T any] struct {
	Valor T
	// Variables por nombre, ya decodificadas. Los valores conservan
	// mayúsculas: solo los literales se comparan sin distinguirlas.
	Variables map[string]string
	// Remanente es lo capturado por **, sin decodificar (A15).
	Remanente string
}

// Arbol indexa valores por método y patrón. Se construye una vez al armar
// el snapshot y después es de solo lectura: admite lecturas concurrentes.
type Arbol[T any] struct {
	exactas map[string]T        // "GET /a/b" para patrones sin variables ni wildcard
	raices  map[string]*nodo[T] // por método
}

type nodo[T any] struct {
	literales map[string]*nodo[T]
	parametro *nodo[T]
	nombreVar string
	comodin   *T // valor si ** cuelga de este nodo
	valor     *T // valor si el patrón termina en este nodo
}

// ErrAmbiguo indica dos servicios con el mismo método y patrón normalizado.
var ErrAmbiguo = errors.New("patrón ambiguo")

// NuevoArbol crea un árbol vacío.
func NuevoArbol[T any]() *Arbol[T] {
	return &Arbol[T]{exactas: map[string]T{}, raices: map[string]*nodo[T]{}}
}

// Insertar agrega un valor. Dos patrones con igual forma normalizada bajo el
// mismo método devuelven ErrAmbiguo (defensa secundaria del Bloque A).
func (a *Arbol[T]) Insertar(metodo string, p Patron, v T) error {
	n := a.raices[metodo]
	if n == nil {
		n = &nodo[T]{}
		a.raices[metodo] = n
	}
	for _, s := range p.segmentos {
		switch s.tipo {
		case literal:
			if n.literales == nil {
				n.literales = map[string]*nodo[T]{}
			}
			hijo := n.literales[s.texto]
			if hijo == nil {
				hijo = &nodo[T]{}
				n.literales[s.texto] = hijo
			}
			n = hijo
		case variable:
			if n.parametro == nil {
				n.parametro = &nodo[T]{nombreVar: s.texto}
			}
			n = n.parametro
		case comodin:
			if n.comodin != nil {
				return fmt.Errorf("%w: %s %s", ErrAmbiguo, metodo, p.Normalizado)
			}
			n.comodin = &v
			return nil
		}
	}
	if n.valor != nil {
		return fmt.Errorf("%w: %s %s", ErrAmbiguo, metodo, p.Normalizado)
	}
	n.valor = &v
	if len(p.Variables) == 0 && !p.Wildcard {
		a.exactas[metodo+" "+p.Normalizado] = v
	}
	return nil
}

// Buscar resuelve una petición. rutaCruda es el path sin decodificar
// (URL.EscapedPath): se parte por '/' y recién después se decodifica cada
// segmento, de modo que un %2F no fabrica segmentos (Bloque A). Un método
// sin la ruta resuelve igual que una ruta inexistente (404, Bloque A.7).
func (a *Arbol[T]) Buscar(metodo, rutaCruda string) (Coincidencia[T], bool) {
	var cero Coincidencia[T]
	if !strings.HasPrefix(rutaCruda, "/") {
		return cero, false
	}
	raiz := a.raices[metodo]
	if raiz == nil {
		return cero, false
	}
	recorte := rutaCruda
	if len(recorte) > 1 {
		recorte = strings.TrimSuffix(recorte, "/")
	}
	// Atajo exacto: sin escapes, la forma normalizada es la ruta en minúscula.
	if !strings.Contains(recorte, "%") {
		if v, ok := a.exactas[metodo+" "+strings.ToLower(recorte)]; ok {
			return Coincidencia[T]{Valor: v}, true
		}
	}
	var crudos []string
	if recorte != "/" {
		crudos = strings.Split(recorte[1:], "/")
	}
	decodificados := make([]string, len(crudos))
	for i, c := range crudos {
		if c == "" {
			return cero, false // segmento vacío intermedio
		}
		d, err := url.PathUnescape(c)
		if err != nil {
			return cero, false
		}
		decodificados[i] = d
	}
	vars := map[string]string{}
	v, remanente, ok := buscar(raiz, crudos, decodificados, 0, vars)
	if !ok {
		return cero, false
	}
	return Coincidencia[T]{Valor: *v, Variables: vars, Remanente: remanente}, true
}

func buscar[T any](n *nodo[T], crudos, dec []string, i int, vars map[string]string) (*T, string, bool) {
	if i == len(dec) {
		if n.valor != nil {
			return n.valor, "", true
		}
		// ** admite un remanente vacío (ver fase3.md, supuestos).
		if n.comodin != nil {
			return n.comodin, "", true
		}
		return nil, "", false
	}
	seg := dec[i]
	// 1. literal
	if hijo := n.literales[strings.ToLower(seg)]; hijo != nil {
		if v, r, ok := buscar(hijo, crudos, dec, i+1, vars); ok {
			return v, r, true
		}
	}
	// 2. parámetro: una barra decodificada nunca es valor de variable.
	if n.parametro != nil && !strings.Contains(seg, "/") {
		vars[n.parametro.nombreVar] = seg
		if v, r, ok := buscar(n.parametro, crudos, dec, i+1, vars); ok {
			return v, r, true
		}
		delete(vars, n.parametro.nombreVar)
	}
	// 3. wildcard: captura el resto, sin decodificar.
	if n.comodin != nil {
		return n.comodin, strings.Join(crudos[i:], "/"), true
	}
	return nil, "", false
}
