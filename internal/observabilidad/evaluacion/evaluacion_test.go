package evaluacion

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func lineaPC(servicio string, version int64, codigo string, propio, runtime int64, intentos int) string {
	s := fmt.Sprintf(`{"evento":"peticion_completada","service_id":%q,"version_snapshot":%d,"codigo":%q,"duracion_total_ns":%d,"duracion_gateway_propio_ns":%d`,
		servicio, version, codigo, propio+runtime, propio)
	if runtime > 0 {
		s += fmt.Sprintf(`,"duracion_runtime_ns":%d,"duracion_adquisicion_ns":0`, runtime)
	}
	if intentos > 0 {
		s += fmt.Sprintf(`,"intentos":%d`, intentos)
	}
	return s + "}"
}

func TestPercentilesExactos(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 100; i++ {
		b.WriteString(lineaPC("10", 3, "", int64(i)*1000, 5_000_000, 1) + "\n")
	}
	b.WriteString(lineaPC("10", 3, "SATURACION", 1, 0, 1) + "\n")        // fuera del gateway propio (A28)
	b.WriteString(lineaPC("10", 3, "", 999_999_999, 1, 2) + "\n")        // reintento: aparte (A38)
	b.WriteString(`{"evento":"error_runtime","service_id":"10"}` + "\n") // otros eventos se ignoran
	inf, err := Analizar(strings.NewReader(b.String()), 102)
	if err != nil {
		t.Fatal(err)
	}
	s := inf.Servicios["10"]
	if s.GatewayPropio.N != 100 || s.GatewayPropio.P50 != 50*time.Microsecond || s.GatewayPropio.P95 != 95*time.Microsecond || s.GatewayPropio.P99 != 99*time.Microsecond {
		t.Errorf("gateway propio: %+v", s.GatewayPropio)
	}
	if s.ConReintento != 1 {
		t.Errorf("reintentos: %d", s.ConReintento)
	}
}

func TestDescarteDeCorrida(t *testing.T) {
	l := lineaPC("10", 3, "", 1, 1, 1) + "\n" + lineaPC("10", 4, "", 1, 1, 1) + "\n"
	if _, err := Analizar(strings.NewReader(l), 0); !errors.Is(err, ErrVariasVersiones) {
		t.Errorf("A31: %v", err)
	}
	if _, err := Analizar(strings.NewReader(lineaPC("10", 3, "", 1, 1, 1)), 2); !errors.Is(err, ErrLineas) {
		t.Errorf("A32: %v", err)
	}
	// Un rechazo del borde (versión 0) no es una recarga, pero cuenta como línea.
	inf, err := Analizar(strings.NewReader(lineaPC("10", 3, "", 1, 1, 1)+"\n"+lineaPC("", 0, "SATURACION", 1, 0, 0)+"\n"), 2)
	if err != nil || inf.SinVersion != 1 || len(inf.Versiones) != 1 {
		t.Errorf("rechazo del borde: %v %+v", err, inf)
	}
}
