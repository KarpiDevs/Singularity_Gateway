package ruta

import (
	"errors"
	"testing"
)

func TestNormalizar(t *testing.T) {
	// Mismos casos que TestPatronNormalizado contra la base: ambas
	// normalizaciones deben coincidir.
	casos := map[string]string{
		"/":                        "/",
		"/Clientes/{cedula}/":      "/clientes/{}",
		"/cuentas/{n}/movimientos": "/cuentas/{}/movimientos",
		"/proxy/ERP/**":            "/proxy/erp/**",
		"/a/{x}/b/{y}":             "/a/{}/b/{}",
	}
	for in, want := range casos {
		p, err := Normalizar(in)
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if p.Normalizado != want {
			t.Errorf("Normalizar(%q) = %q, quiero %q", in, p.Normalizado, want)
		}
	}
	for _, malo := range []string{"sin-barra", "/a//b", "/**/x", "/a/**/**", "/a/{x}/{x}", "/a/b%2Fc", "/a/{1x}", "/a/b*"} {
		if _, err := Normalizar(malo); err == nil {
			t.Errorf("Normalizar(%q) debía fallar", malo)
		}
	}
}

func arbol(t *testing.T, rutas ...[2]string) *Arbol[string] {
	t.Helper()
	a := NuevoArbol[string]()
	for _, r := range rutas {
		p, err := Normalizar(r[1])
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Insertar(r[0], p, r[0]+" "+r[1]); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

func TestPrecedenciaYBacktracking(t *testing.T) {
	a := arbol(t,
		[2]string{"GET", "/clientes/{cedula}"},
		[2]string{"GET", "/clientes/activos"},
		[2]string{"GET", "/a/{x}/c"},
		[2]string{"GET", "/a/b/d"},
		[2]string{"GET", "/proxy/erp/**"},
		[2]string{"GET", "/proxy/erp/facturas"},
		[2]string{"POST", "/clientes"},
	)
	casos := []struct {
		metodo, ruta, quiero string
		vars                 map[string]string
		remanente            string
	}{
		{"GET", "/clientes/activos", "GET /clientes/activos", nil, ""}, // literal > parámetro
		{"GET", "/clientes/123", "GET /clientes/{cedula}", map[string]string{"cedula": "123"}, ""},
		{"GET", "/Clientes/AbC/", "GET /clientes/{cedula}", map[string]string{"cedula": "AbC"}, ""}, // literal sin mayúsculas, valor intacto
		{"GET", "/a/b/c", "GET /a/{x}/c", map[string]string{"x": "b"}, ""},                          // backtracking
		{"GET", "/a/b/d", "GET /a/b/d", nil, ""},
		{"GET", "/proxy/erp/facturas", "GET /proxy/erp/facturas", nil, ""}, // literal > wildcard (A14)
		{"GET", "/proxy/erp/facturas/2026/01", "GET /proxy/erp/**", nil, "facturas/2026/01"},
		{"GET", "/proxy/erp/a%2Fb", "GET /proxy/erp/**", nil, "a%2Fb"}, // remanente sin decodificar
		{"GET", "/proxy/erp", "GET /proxy/erp/**", nil, ""},
		{"GET", "/clientes/Jos%C3%A9", "GET /clientes/{cedula}", map[string]string{"cedula": "José"}, ""},
	}
	for _, c := range casos {
		m, ok := a.Buscar(c.metodo, c.ruta)
		if !ok {
			t.Errorf("%s %s: sin coincidencia", c.metodo, c.ruta)
			continue
		}
		if m.Valor != c.quiero {
			t.Errorf("%s %s -> %s, quiero %s", c.metodo, c.ruta, m.Valor, c.quiero)
		}
		for k, v := range c.vars {
			if m.Variables[k] != v {
				t.Errorf("%s: variable %s = %q, quiero %q", c.ruta, k, m.Variables[k], v)
			}
		}
		if m.Remanente != c.remanente {
			t.Errorf("%s: remanente = %q, quiero %q", c.ruta, m.Remanente, c.remanente)
		}
	}
}

func TestSinCoincidencia(t *testing.T) {
	a := arbol(t, [2]string{"GET", "/clientes/{cedula}"}, [2]string{"GET", "/clientes/{cedula}/cuentas"})
	for _, c := range [][2]string{
		{"POST", "/clientes/1"},          // método incorrecto: también 404 (Bloque A.7)
		{"GET", "/clientes"},             // falta el segmento
		{"GET", "/clientes/1/cuentas/x"}, // sobra un segmento
		{"GET", "/clientes//cuentas"},    // segmento vacío
		{"GET", "/clientes/%zz"},         // escape inválido
		{"GET", "clientes/1"},
	} {
		if m, ok := a.Buscar(c[0], c[1]); ok {
			t.Errorf("%s %s no debía resolver (-> %s)", c[0], c[1], m.Valor)
		}
	}
}

// Bloque A: el decode va después de partir en segmentos. Un %2F no fabrica
// segmentos falsos ni puede ser valor de una variable de path.
func TestBarraCodificadaNoFabricaSegmentos(t *testing.T) {
	a := arbol(t, [2]string{"GET", "/clientes/{cedula}/cuentas"}, [2]string{"GET", "/archivos/{nombre}"})
	if _, ok := a.Buscar("GET", "/clientes/1%2Fcuentas"); ok {
		t.Error("/clientes/1%2Fcuentas no debe resolver como /clientes/{cedula}/cuentas")
	}
	if _, ok := a.Buscar("GET", "/archivos/a%2Fb"); ok {
		t.Error("una barra decodificada no puede ser valor de variable")
	}
	if m, ok := a.Buscar("GET", "/archivos/a%20b"); !ok || m.Variables["nombre"] != "a b" {
		t.Errorf("escape común: %+v %v", m, ok)
	}
}

func TestAmbiguedad(t *testing.T) {
	a := arbol(t, [2]string{"GET", "/clientes/{cedula}"})
	p, _ := Normalizar("/Clientes/{id}/")
	if err := a.Insertar("GET", p, "otro"); !errors.Is(err, ErrAmbiguo) {
		t.Errorf("se esperaba ErrAmbiguo, err = %v", err)
	}
	p2, _ := Normalizar("/clientes/{id}")
	if err := a.Insertar("DELETE", p2, "otro"); err != nil {
		t.Errorf("otro método no es ambiguo: %v", err)
	}
}
