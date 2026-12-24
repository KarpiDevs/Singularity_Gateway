// Package evaluacion calcula los percentiles de Release 3 a partir del
// registro por petición (A29: no de los histogramas) y aplica los criterios
// de descarte de una corrida (A31, A32).
package evaluacion

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"time"
)

// Serie es una distribución de duraciones.
type Serie struct {
	N             int
	P50, P95, P99 time.Duration
}

// Servicio agrupa las series de un servicio.
type Servicio struct {
	GatewayPropio, Runtime, Adquisicion, Total Serie
	// ConReintento cuenta las peticiones con intentos > 1, reportadas aparte
	// (A38: su adquisición incluye una conexión fallida).
	ConReintento int
}

// Informe es el resultado de una corrida.
type Informe struct {
	Lineas    int
	Versiones []int64
	// SinVersion cuenta las líneas con version_snapshot 0: peticiones
	// rechazadas en el borde antes de consultar el snapshot (413, presupuesto
	// de cuerpos de R15). No indican una recarga.
	SinVersion int
	Servicios map[string]*Servicio
}

// Errores de validez de la corrida.
var (
	ErrVariasVersiones = errors.New("la corrida atravesó una recarga: más de una version_snapshot (A31)")
	ErrLineas          = errors.New("líneas peticion_completada distintas de las peticiones enviadas (A32)")
)

type linea struct {
	Evento    string `json:"evento"`
	ServiceID string `json:"service_id"`
	Version   int64  `json:"version_snapshot"`
	Codigo    string `json:"codigo"`
	Total     *int64 `json:"duracion_total_ns"`
	Propio    *int64 `json:"duracion_gateway_propio_ns"`
	Runtime   *int64 `json:"duracion_runtime_ns"`
	Adq       *int64 `json:"duracion_adquisicion_ns"`
	Intentos  *int   `json:"intentos"`
}

// Analizar lee un log JSON (una línea por evento). esperadas > 0 verifica
// la integridad contra la herramienta de carga (A32, condición 2).
func Analizar(r io.Reader, esperadas int) (*Informe, error) {
	inf := &Informe{Servicios: map[string]*Servicio{}}
	crudo := map[string]map[string][]time.Duration{}
	reint := map[string]int{}
	versiones := map[int64]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var l linea
		if json.Unmarshal(sc.Bytes(), &l) != nil || l.Evento != "peticion_completada" {
			continue
		}
		inf.Lineas++
		if l.Version == 0 {
			inf.SinVersion++
		} else {
			versiones[l.Version] = true
		}
		s := crudo[l.ServiceID]
		if s == nil {
			s = map[string][]time.Duration{}
			crudo[l.ServiceID] = s
		}
		agregar := func(k string, v *int64) {
			if v != nil {
				s[k] = append(s[k], time.Duration(*v))
			}
		}
		agregar("total", l.Total)
		agregar("adq", l.Adq)
		if l.Intentos != nil && *l.Intentos > 1 {
			reint[l.ServiceID]++
			continue // A38: se reportan por separado
		}
		// A28: una petición rechazada por SATURACION queda fuera del gateway
		// propio y del runtime.
		if l.Codigo != "SATURACION" {
			agregar("propio", l.Propio)
			agregar("runtime", l.Runtime)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	for v := range versiones {
		inf.Versiones = append(inf.Versiones, v)
	}
	sort.Slice(inf.Versiones, func(i, j int) bool { return inf.Versiones[i] < inf.Versiones[j] })
	for id, s := range crudo {
		inf.Servicios[id] = &Servicio{GatewayPropio: serie(s["propio"]), Runtime: serie(s["runtime"]),
			Adquisicion: serie(s["adq"]), Total: serie(s["total"]), ConReintento: reint[id]}
	}
	if len(inf.Versiones) > 1 {
		return inf, fmt.Errorf("%w: %v", ErrVariasVersiones, inf.Versiones)
	}
	if esperadas > 0 && inf.Lineas != esperadas {
		return inf, fmt.Errorf("%w: %d líneas, %d enviadas", ErrLineas, inf.Lineas, esperadas)
	}
	return inf, nil
}

// serie calcula percentiles exactos por rango más cercano sobre la
// distribución por petición (A28: los percentiles no se restan).
func serie(ds []time.Duration) Serie {
	if len(ds) == 0 {
		return Serie{}
	}
	s := slices.Clone(ds)
	slices.Sort(s)
	p := func(q int) time.Duration {
		i := (len(s)*q + 99) / 100
		return s[max(i-1, 0)]
	}
	return Serie{N: len(s), P50: p(50), P95: p(95), P99: p(99)}
}
