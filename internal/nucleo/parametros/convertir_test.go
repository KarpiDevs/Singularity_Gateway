package parametros

import (
	"strings"
	"testing"
	"time"

	"singularity/internal/contrato"
)

func TestConvertirValidos(t *testing.T) {
	casos := []struct {
		tipo, texto string
		want        contrato.Valor
	}{
		{Cadena, "José Pérez", contrato.Cadena("José Pérez")},
		{Entero, "-42", contrato.Entero(-42)},
		{Entero, "9223372036854775807", contrato.Entero(9223372036854775807)},
		{Decimal, "150000.50", contrato.Decimal("150000.50")},
		// A40: 38 dígitos sin pérdida.
		{Decimal, "12345678901234567890.123456789012345678", contrato.Decimal("12345678901234567890.123456789012345678")},
		{Decimal, "-.5", contrato.Decimal("-.5")},
		{Booleano, "true", contrato.Booleano(true)},
		{Booleano, "false", contrato.Booleano(false)},
		{Fecha, "2026-02-28", contrato.Fecha{Anio: 2026, Mes: time.February, Dia: 28}},
		{JSON, `{"items":[1,2,{"a":null}]}`, contrato.DocumentoJSON(`{"items":[1,2,{"a":null}]}`)},
	}
	for _, c := range casos {
		got, err := Convertir(c.tipo, c.texto)
		if err != nil {
			t.Errorf("%s %q: %v", c.tipo, c.texto, err)
			continue
		}
		if got.Texto() != c.want.Texto() {
			t.Errorf("%s %q -> %q, quiero %q", c.tipo, c.texto, got.Texto(), c.want.Texto())
		}
	}
	v, err := Convertir(FechaHora, "2026-09-22T10:00:00.5-03:00")
	if err != nil {
		t.Fatal(err)
	}
	fh := v.(contrato.FechaHora)
	if _, off := fh.Zone(); off != -3*3600 {
		t.Errorf("se perdió el desplazamiento: %v", fh)
	}
}

func TestConvertirInvalidos(t *testing.T) {
	casos := []struct{ tipo, texto string }{
		{Entero, "1.5"}, {Entero, "9223372036854775808"}, {Entero, " 1"}, {Entero, ""},
		{Decimal, "1e10"}, {Decimal, "1,5"}, {Decimal, "abc"}, {Decimal, ""}, {Decimal, "1.2.3"},
		{Booleano, "TRUE"}, {Booleano, "1"}, {Booleano, "si"},
		{Fecha, "2026-02-30"}, {Fecha, "22/09/2026"}, {Fecha, "2026-09-22T00:00:00Z"},
		{FechaHora, "2026-09-22T10:00:00"}, // sin desplazamiento (A40)
		{FechaHora, "2026-09-22"},
		{JSON, `{"a":`}, {JSON, `{'a':1}`}, {JSON, ""},
		{"FLOAT", "1"},
	}
	for _, c := range casos {
		if _, err := Convertir(c.tipo, c.texto); err == nil {
			t.Errorf("%s %q debía fallar", c.tipo, c.texto)
		} else if c.texto != "" && strings.Contains(err.Error(), c.texto) {
			t.Errorf("el error expone el valor: %v", err)
		}
	}
}
