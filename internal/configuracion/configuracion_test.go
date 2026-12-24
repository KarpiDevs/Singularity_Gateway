package configuracion

import (
	"strings"
	"testing"
	"time"
)

func entorno(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func minimas() map[string]string {
	return map[string]string{
		VarDSNCatalogo:     "postgres://u:p@localhost/sing",
		VarCredencialAdmin: "secreto",
		VarJWKS:            `{"keys":[]}`,
		VarAudiencia:       "singularity-gateway-test",
	}
}

func TestCargarDefectos(t *testing.T) {
	c, err := Cargar(entorno(minimas()))
	if err != nil {
		t.Fatal(err)
	}
	if c.IntervaloPolling != 60*time.Second {
		t.Errorf("polling = %v, quiero 60s (A43)", c.IntervaloPolling)
	}
	if c.AntiguedadMaxSnapshot != 24*time.Hour {
		t.Errorf("antigüedad = %v, quiero 24h (A43)", c.AntiguedadMaxSnapshot)
	}
	if c.CuerpoMaxBytes != 10<<20 || c.RespuestaMaxBytes != 32<<20 {
		t.Errorf("límites = %d/%d (A42)", c.CuerpoMaxBytes, c.RespuestaMaxBytes)
	}
	if c.CuerposEnVueloMax != 64<<20 {
		t.Errorf("cuerpos en vuelo = %d, quiero 64 MB (D1)", c.CuerposEnVueloMax)
	}
	if c.ProporcionTrazas != 0.10 {
		t.Errorf("proporción = %v, quiero 0.10 (A33)", c.ProporcionTrazas)
	}
	if c.PprofHabilitado {
		t.Error("pprof debe estar deshabilitado por defecto (A42)")
	}
	if len(c.ProxiesConfiables) != 0 {
		t.Error("sin proxies confiables por defecto (A42)")
	}
}

func TestCargarObligatoriasAusentes(t *testing.T) {
	_, err := Cargar(entorno(map[string]string{}))
	if err == nil {
		t.Fatal("se esperaba error")
	}
	for _, v := range []string{VarDSNCatalogo, VarCredencialAdmin, VarJWKS, VarAudiencia} {
		if !strings.Contains(err.Error(), v) {
			t.Errorf("el error no menciona %s: %v", v, err)
		}
	}
}

func TestCargarValoresInvalidos(t *testing.T) {
	m := minimas()
	m[VarIntervaloPolling] = "abc"
	m[VarProporcionTrazas] = "1.5"
	m[VarProxiesConfiables] = "10.0.0.0/8, no-es-ip"
	m[VarDireccionAdmin] = DefectoDireccionPublica
	m[VarCuerposEnVueloMax] = "1048576" // D1: menor que el límite de cuerpo (10 MB)
	_, err := Cargar(entorno(m))
	if err == nil {
		t.Fatal("se esperaba error")
	}
	for _, v := range []string{VarIntervaloPolling, VarProporcionTrazas, VarProxiesConfiables, VarDireccionAdmin, VarCuerposEnVueloMax} {
		if !strings.Contains(err.Error(), v) {
			t.Errorf("el error no menciona %s: %v", v, err)
		}
	}
}

func TestCargarProxies(t *testing.T) {
	m := minimas()
	m[VarProxiesConfiables] = "10.1.2.3/8, 192.168.0.10"
	c, err := Cargar(entorno(m))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.ProxiesConfiables) != 2 {
		t.Fatalf("prefijos = %v", c.ProxiesConfiables)
	}
	if got := c.ProxiesConfiables[0].String(); got != "10.0.0.0/8" {
		t.Errorf("prefijo normalizado = %s", got)
	}
	if got := c.ProxiesConfiables[1].String(); got != "192.168.0.10/32" {
		t.Errorf("host suelto = %s", got)
	}
}
