// Command ventanas resume las líneas peticion_completada (A29, A32) por
// ventana de tiempo, para leer la evolución de una corrida de estrés (2.3.6):
// dónde se degrada la latencia, cuándo aparecen los rechazos y cuánto tarda
// en recuperarse. Los percentiles son exactos (registro por petición, A30).
//
//	gzcat gateway.log.gz | go run ./herramientas/estres/ventanas -ventana 10s [-por-fuente] > ventanas.csv
package main

import (
	"bufio"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"time"
)

type linea struct {
	Evento      string    `json:"evento"`
	Instante    time.Time `json:"time"`
	FuenteID    string    `json:"fuente_id"`
	Estado      int       `json:"codigo_estado"`
	Codigo      string    `json:"codigo"`
	Total       int64     `json:"duracion_total_ns"`
	Propio      int64     `json:"duracion_gateway_propio_ns"`
	Runtime     *int64    `json:"duracion_runtime_ns"`
	Adquisicion *int64    `json:"duracion_adquisicion_ns"`
}

type clave struct {
	inicio time.Time
	fuente string
}

type acumulado struct {
	total, propio, runtime, adquisicion []int64
	porClase                            map[string]int
}

// Columnas de conteo: clases HTTP y los símbolos de rechazo que importan bajo carga (A26, A27).
var clases = []string{"2xx", "4xx", "5xx", "SATURACION", "FUENTE_NO_DISPONIBLE", "TIEMPO_AGOTADO"}

func main() {
	ventana := flag.Duration("ventana", 10*time.Second, "ancho de la ventana")
	porFuente := flag.Bool("por-fuente", false, "una fila por ventana y fuente")
	flag.Parse()

	grupos := map[clave]*acumulado{}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var l linea
		if json.Unmarshal(sc.Bytes(), &l) != nil || l.Evento != "peticion_completada" {
			continue
		}
		k := clave{inicio: l.Instante.Truncate(*ventana)}
		if *porFuente {
			k.fuente = l.FuenteID
		}
		a := grupos[k]
		if a == nil {
			a = &acumulado{porClase: map[string]int{}}
			grupos[k] = a
		}
		a.total = append(a.total, l.Total)
		a.propio = append(a.propio, l.Propio)
		if l.Runtime != nil {
			a.runtime = append(a.runtime, *l.Runtime)
		}
		if l.Adquisicion != nil {
			a.adquisicion = append(a.adquisicion, *l.Adquisicion)
		}
		a.porClase[fmt.Sprintf("%dxx", l.Estado/100)]++
		if l.Codigo != "" {
			a.porClase[l.Codigo]++
		}
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	claves := make([]clave, 0, len(grupos))
	for k := range grupos {
		claves = append(claves, k)
	}
	slices.SortFunc(claves, func(a, b clave) int {
		if c := a.inicio.Compare(b.inicio); c != 0 {
			return c
		}
		return cmp.Compare(a.fuente, b.fuente)
	})

	w := csv.NewWriter(os.Stdout)
	cab := []string{"inicio", "fuente_id", "n", "rps",
		"total_p50_ms", "total_p95_ms", "total_p99_ms",
		"propio_p50_ms", "propio_p95_ms", "propio_p99_ms",
		"runtime_p95_ms", "adquisicion_p95_ms"}
	w.Write(append(cab, clases...)) //nolint:errcheck
	for _, k := range claves {
		a := grupos[k]
		fila := []string{k.inicio.UTC().Format(time.RFC3339), k.fuente,
			strconv.Itoa(len(a.total)), strconv.FormatFloat(float64(len(a.total))/ventana.Seconds(), 'f', 1, 64),
			ms(a.total, 50), ms(a.total, 95), ms(a.total, 99),
			ms(a.propio, 50), ms(a.propio, 95), ms(a.propio, 99),
			ms(a.runtime, 95), ms(a.adquisicion, 95)}
		for _, c := range clases {
			fila = append(fila, strconv.Itoa(a.porClase[c]))
		}
		w.Write(fila) //nolint:errcheck
	}
	w.Flush()
	if err := w.Error(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// ms devuelve el percentil p (método del rango más cercano) en milisegundos.
func ms(v []int64, p int) string {
	if len(v) == 0 {
		return ""
	}
	slices.Sort(v)
	i := (p*len(v)+99)/100 - 1
	return strconv.FormatFloat(float64(v[max(i, 0)])/1e6, 'f', 3, 64)
}
