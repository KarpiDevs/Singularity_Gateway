package abm

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestFormularioIdaYVuelta(t *testing.T) {
	orig := []byte(`{"conexion":{"cadena":"h:1521/s","usuario":"u","clave":{"$secreto":"CLAVE_X"}},"pool":{"max_abiertas":20},
		"retorno":{"tipo_objeto":"HELIOS.T_RESPUESTA"},"verificacion":{"operacion":"A.B.C","tiempo_maximo_s":5}}`)
	v, av, err := ValoresDeFormulario("oracle", orig)
	if err != nil {
		t.Fatal(err)
	}
	if v["conexion.clave"] != "CLAVE_X" || v["pool.max_abiertas"] != "20" || v["verificacion.operacion"] != "A.B.C" {
		t.Errorf("valores: %v", v)
	}
	// Lo que el formulario cubre no se repite en la sección avanzada.
	if strings.Contains(av, "cadena") || strings.Contains(av, "max_abiertas") || !strings.Contains(av, "HELIOS.T_RESPUESTA") {
		t.Errorf("avanzado: %s", av)
	}
	form := url.Values{"avanzado": {av}}
	for k, x := range v {
		form.Set("d."+k, x)
	}
	nuevo, err := DetallesDeFormulario("oracle", form, orig)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	json.Unmarshal(orig, &a)
	json.Unmarshal(nuevo, &b)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Errorf("ida y vuelta alteró los detalles:\n%s\n%s", ja, jb)
	}
}

func TestSecretoLiteralNoSeMuestraNiSePierde(t *testing.T) {
	orig := []byte(`{"conexion":{"cadena":"h","usuario":"u","clave":"valor-secreto"}}`)
	v, av, _ := ValoresDeFormulario("oracle", orig)
	for _, x := range v {
		if strings.Contains(x, "valor-secreto") {
			t.Fatal("el valor literal llegó a un campo")
		}
	}
	if strings.Contains(av, "valor-secreto") {
		t.Fatal("el valor literal llegó a la sección avanzada")
	}
	if v["conexion.clave.literal"] != "1" {
		t.Error("falta la marca de literal")
	}
	form := url.Values{"d.conexion.cadena": {"h"}, "d.conexion.usuario": {"u"}, "d.conexion.clave.literal": {"1"}}
	nuevo, _ := DetallesDeFormulario("oracle", form, orig)
	if !strings.Contains(string(nuevo), "valor-secreto") {
		t.Errorf("se perdió el literal: %s", nuevo)
	}
}

func TestValidacionesDelFormulario(t *testing.T) {
	casos := map[string]url.Values{
		"obligatorio ausente": {"d.conexion.usuario": {"u"}},
		"número inválido":     {"d.conexion.cadena": {"h"}, "d.conexion.usuario": {"u"}, "d.pool.max_abiertas": {"diez"}},
		"secreto como valor":  {"d.conexion.cadena": {"h"}, "d.conexion.usuario": {"u"}, "d.conexion.clave": {"p@ss w0rd"}},
		"avanzado no es JSON": {"d.conexion.cadena": {"h"}, "d.conexion.usuario": {"u"}, "avanzado": {"{"}},
	}
	for n, f := range casos {
		if _, err := DetallesDeFormulario("oracle", f, nil); err == nil {
			t.Errorf("%s: aceptado", n)
		}
	}
	d, err := DetallesDeFormulario("http", url.Values{"d.base": {"http://x"}, "d.credencial": {"ERP_TOKEN"}}, nil)
	if err != nil || string(d) != `{"base":"http://x","credencial":{"$secreto":"ERP_TOKEN"}}` {
		t.Errorf("http: %s %v", d, err)
	}
}
