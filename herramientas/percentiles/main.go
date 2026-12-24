// Command percentiles calcula los percentiles de la evaluación a partir de
// las líneas peticion_completada (A29) y valida la corrida (A31, A32).
//
//	docker logs gateway 2>&1 | go run ./herramientas/percentiles -esperadas 100000
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"

	"singularity/internal/observabilidad/evaluacion"
)

func main() {
	esperadas := flag.Int("esperadas", 0, "peticiones enviadas por la herramienta de carga (0: no verificar)")
	flag.Parse()
	inf, err := evaluacion.Analizar(os.Stdin, *esperadas)
	if inf != nil {
		fmt.Printf("líneas: %d · versiones: %v · rechazadas en el borde: %d\n", inf.Lineas, inf.Versiones, inf.SinVersion)
		ids := make([]string, 0, len(inf.Servicios))
		for id := range inf.Servicios {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		fmt.Printf("%-10s %8s %12s %12s %12s %12s %12s\n", "servicio", "n", "propio p50", "propio p95", "propio p99", "runtime p95", "total p95")
		for _, id := range ids {
			s := inf.Servicios[id]
			fmt.Printf("%-10s %8d %12v %12v %12v %12v %12v  (reintentos aparte: %d)\n", id, s.GatewayPropio.N,
				s.GatewayPropio.P50, s.GatewayPropio.P95, s.GatewayPropio.P99, s.Runtime.P95, s.Total.P95, s.ConReintento)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "CORRIDA DESCARTADA:", err)
		os.Exit(1)
	}
}
