package snapshot

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"singularity/internal/contrato"
)

func ptr[T any](v T) *T { return &v }

// Tipo de conector de prueba con reglas propias (R5): rechaza el wildcard.
type conectorEstricto struct{}

func (conectorEstricto) Inicializar(context.Context, contrato.DescriptorFuente) (contrato.NivelVerificacion, error) {
	return contrato.NivelBase, nil
}
func (conectorEstricto) Ejecutar(context.Context, contrato.Solicitud) (contrato.Envelope, error) {
	return contrato.Envelope{}, nil
}
func (conectorEstricto) TraducirError(err error) *contrato.ErrorGateway {
	return contrato.ErrFalloInterno(err)
}
func (conectorEstricto) Liberar(context.Context) error { return nil }
func (conectorEstricto) ValidarServicio(s contrato.ServicioDeclarado) error {
	if s.Wildcard {
		return errors.New("este tipo no admite wildcard")
	}
	if strings.Contains(s.Operacion, ";") {
		return errors.New("operación inválida")
	}
	return nil
}

func init() {
	contrato.Registrar("estricto_snapshot", func() contrato.Conector { return conectorEstricto{} })
}

func catalogoValido() *Catalogo {
	return &Catalogo{
		VersionCatalogo: 7,
		Fuentes: []FuenteFila{
			{ID: 1, Nombre: "ora", Tipo: "estricto_snapshot", Estado: "PUBLICADO",
				Detalles: json.RawMessage(`{"conexion":{"usuario":"u","clave":{"$secreto":"SING_SECRETO_CLAVE_ORA"}},"pool":{"max_abiertas":20}}`)},
			{ID: 2, Nombre: "erp", Tipo: "libre_snapshot", Estado: "PUBLICADO", Detalles: json.RawMessage(`{"token":{"$secreto":"SING_SECRETO_ERP_TOKEN"}}`)},
		},
		Servicios: []ServicioFila{
			{ID: 10, FuenteID: 1, Nombre: "consultar", Metodo: "GET", Endpoint: "/clientes/{cedula}", PatronNormalizado: "/clientes/{}",
				Operacion: "FUENTE.PKG.CONSULTAR", FormaRetorno: "TERNA", Estado: "PUBLICADO", CuotaPorMinuto: ptr(600), PlazoMs: ptr(5000),
				Parametros: []ParametroFila{
					{ID: 102, Orden: 2, Origen: "QUERY", NombreOrigen: "inactivos", NombreDestino: "P_I", Destino: "PARAM_DB", TipoDato: "BOOLEANO", ValorDefecto: ptr("false")},
					{ID: 101, Orden: 1, Origen: "PATH", NombreOrigen: "cedula", NombreDestino: "P_C", Destino: "PARAM_DB", TipoDato: "CADENA", Obligatorio: true},
					{ID: 103, Orden: 3, Origen: "CONTEXTO", NombreOrigen: "consumidor.id", NombreDestino: "P_K", Destino: "PARAM_DB", TipoDato: "CADENA", Obligatorio: true},
				},
				Grants: []GrantFila{{ClienteID: 1, CuotaPorMinuto: ptr(1200)}}},
			{ID: 11, FuenteID: 1, Nombre: "alta", Metodo: "POST", Endpoint: "/clientes", PatronNormalizado: "/clientes",
				Operacion: "FUENTE.PKG.ALTA", FormaRetorno: "JSON_CLOB", Estado: "PUBLICADO", PlazoMs: ptr(30000),
				Parametros: []ParametroFila{{ID: 111, Origen: "BODY", NombreDestino: "P_CUERPO", Destino: "PARAM_DB", TipoDato: "JSON", Obligatorio: true}},
				Grants:     []GrantFila{{ClienteID: 1}}},
			{ID: 12, FuenteID: 2, Nombre: "proxy", Metodo: "GET", Endpoint: "/proxy/erp/**", PatronNormalizado: "/proxy/erp/**",
				Operacion: "/", Estado: "PUBLICADO",
				Parametros: []ParametroFila{{ID: 121, Origen: "CONSTANTE", NombreOrigen: "X-O", NombreDestino: "X-O", Destino: "HEADER", TipoDato: "CADENA", ValorDefecto: ptr("sg")}}},
		},
		Clientes: []ClienteFila{
			{ID: 1, Nombre: "app", Emisor: "https://emisor", ClaimIdentificador: "client_id", ClaimValor: "app", Habilitado: true},
			{ID: 2, Nombre: "otra", Emisor: "https://emisor", ClaimIdentificador: "azp", ClaimValor: "otra", Habilitado: false},
		},
	}
}

func TestConstruirValido(t *testing.T) {
	s, err := Construir(catalogoValido())
	if err != nil {
		t.Fatal(err)
	}
	if s.Version != 7 {
		t.Errorf("version = %d", s.Version)
	}
	if s.PlazoMaximo != 60*time.Second {
		t.Errorf("plazo máximo = %v; el servicio sin plazo usa 60 s (A24)", s.PlazoMaximo)
	}
	m, ok := s.Rutas.Buscar("GET", "/clientes/123")
	if !ok || m.Valor.Nombre != "consultar" {
		t.Fatalf("ruta no resuelta: %+v", m)
	}
	srv := m.Valor
	// Joins materializados (Bloque A.5): fuente, grants y parámetros en orden declarado.
	if srv.Fuente.Nombre != "ora" || srv.Habilitados[1].CuotaPorMinuto != 1200 || srv.CuotaPorMinuto != 600 {
		t.Errorf("objeto resuelto incompleto: %+v", srv)
	}
	if srv.Parametros[0].NombreDestino != "P_C" || srv.Parametros[1].NombreDestino != "P_I" {
		t.Errorf("orden de parámetros: %+v", srv.Parametros)
	}
	if srv.Parametros[1].Defecto != contrato.Booleano(false) {
		t.Errorf("defecto no convertido: %#v", srv.Parametros[1].Defecto)
	}
	if srv.Plazo != 5*time.Second {
		t.Errorf("plazo = %v", srv.Plazo)
	}
	px, ok := s.Rutas.Buscar("GET", "/proxy/erp/a/b")
	if !ok || !px.Valor.Passthrough || px.Remanente != "a/b" {
		t.Errorf("passthrough: %+v", px)
	}
	// Identidad (A25, A37).
	claims := map[string]string{"client_id": "app"}
	if c := s.ResolverConsumidor("https://emisor", func(n string) (string, bool) { v, ok := claims[n]; return v, ok }); c == nil || c.ID != 1 {
		t.Errorf("consumidor por client_id: %+v", c)
	}
	claims = map[string]string{"azp": "otra"}
	if c := s.ResolverConsumidor("https://emisor", func(n string) (string, bool) { v, ok := claims[n]; return v, ok }); c == nil || c.Habilitado {
		t.Errorf("consumidor deshabilitado por azp: %+v", c)
	}
	if c := s.ResolverConsumidor("https://otro", func(string) (string, bool) { return "app", true }); c != nil {
		t.Error("otro emisor no debe resolver")
	}
}

func TestConstruirRechazaCandidatoInvalido(t *testing.T) {
	casos := []struct {
		nombre string
		regla  string
		mutar  func(c *Catalogo)
	}{
		{"defecto no convertible", "valor_defecto", func(c *Catalogo) { c.Servicios[0].Parametros[0].ValorDefecto = ptr("tal vez") }},
		{"ambigüedad", "ambiguedad", func(c *Catalogo) {
			s := c.Servicios[0]
			s.ID, s.Nombre, s.Endpoint, s.Parametros = 99, "dup", "/Clientes/{id}/", nil
			c.Servicios = append(c.Servicios, s)
		}},
		{"patrón alterado", "patron", func(c *Catalogo) { c.Servicios[0].PatronNormalizado = "/clientes/x" }},
		{"fuente no publicada", "fuente_publicada", func(c *Catalogo) { c.Fuentes[0].Estado = "BORRADOR" }},
		{"fuente ausente", "fuente_publicada", func(c *Catalogo) { c.Servicios[0].FuenteID = 404 }},
		{"wildcard con QUERY", "wildcard_constantes", func(c *Catalogo) {
			c.Servicios[2].Parametros = append(c.Servicios[2].Parametros, ParametroFila{ID: 122, Origen: "QUERY", NombreOrigen: "q", NombreDestino: "q", Destino: "QUERY", TipoDato: "CADENA"})
		}},
		{"CONTEXTO fuera del vocabulario", "vocabulario_contexto", func(c *Catalogo) { c.Servicios[0].Parametros[2].NombreOrigen = "token.email" }},
		{"dos BODY", "parametro_cuerpo", func(c *Catalogo) {
			c.Servicios[1].Parametros = append(c.Servicios[1].Parametros, ParametroFila{ID: 112, Origen: "BODY", NombreDestino: "P_2", Destino: "PARAM_DB", TipoDato: "JSON"})
		}},
		{"BODY no JSON", "parametro_cuerpo", func(c *Catalogo) { c.Servicios[1].Parametros[0].TipoDato = "CADENA" }},
		{"tipo_dato desconocido", "tipo_dato", func(c *Catalogo) { c.Servicios[0].Parametros[0].TipoDato = "FLOAT" }},
		{"constante sin valor", "constante_sin_valor", func(c *Catalogo) { c.Servicios[2].Parametros[0].ValorDefecto = nil }},
		{"plazo excesivo", "plazo", func(c *Catalogo) { c.Servicios[0].PlazoMs = ptr(61000) }},
		{"regla del tipo (R5)", "regla_de_tipo:estricto_snapshot", func(c *Catalogo) { c.Servicios[0].Operacion = "X; DROP" }},
		{"wildcard en tipo que no lo admite (R5)", "regla_de_tipo:estricto_snapshot", func(c *Catalogo) {
			c.Servicios[2].FuenteID = 1
		}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			cat := catalogoValido()
			c.mutar(cat)
			_, err := Construir(cat)
			var inv *ErrCatalogoInvalido
			if !errors.As(err, &inv) {
				t.Fatalf("se esperaba rechazo, err = %v", err)
			}
			for _, v := range inv.Violaciones {
				if v.Regla == c.regla && v.Filas != "" {
					return
				}
			}
			t.Errorf("no se informó la regla %q con filas: %v", c.regla, inv.Violaciones)
		})
	}
}

func TestResolverSecretos(t *testing.T) {
	entorno := map[string]string{"SING_SECRETO_CLAVE_ORA": "s3cr3t-valor"}
	buscar := func(n string) (string, bool) { v, ok := entorno[n]; return v, ok }
	det := json.RawMessage(`{"conexion":{"usuario":"u","clave":{"$secreto":"SING_SECRETO_CLAVE_ORA"},"puerto":1521.0},"lista":[{"$secreto":"SING_SECRETO_CLAVE_ORA"}],"no_ref":{"$secreto":"X","otra":1}}`)
	out, refs, err := ResolverSecretos(det, buscar)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["conexion"].(map[string]any)["clave"] != "s3cr3t-valor" || doc["lista"].([]any)[0] != "s3cr3t-valor" {
		t.Errorf("sustitución incompleta: %s", out)
	}
	if _, ok := doc["no_ref"].(map[string]any); !ok {
		t.Error("un objeto con más de una clave no es referencia (A22)")
	}
	if !strings.Contains(string(out), "1521.0") {
		t.Errorf("los números deben conservar su texto: %s", out)
	}
	if len(refs) != 2 {
		t.Errorf("refs = %v", refs)
	}
	_, _, err = ResolverSecretos(json.RawMessage(`{"a":{"$secreto":"SING_SECRETO_AUSENTE"}}`), buscar)
	var noRes ErrSecretoNoResuelto
	if !errors.As(err, &noRes) || noRes.Referencia != "SING_SECRETO_AUSENTE" {
		t.Errorf("referencia ausente: %v", err)
	}
}

// D3: una referencia fuera de SING_SECRETO_* falla sin consultar el origen,
// aunque la variable exista (configuración del propio proceso).
func TestResolverSecretosFueraDeEspacio(t *testing.T) {
	consultadas := []string{}
	buscar := func(n string) (string, bool) { consultadas = append(consultadas, n); return "valor-del-proceso", true }
	for _, nombre := range []string{"SING_CATALOGO_DSN", "SING_CREDENCIAL_ADMIN", "PATH", "SING_SECRETO_", "sing_secreto_X"} {
		_, refs, err := ResolverSecretos(json.RawMessage(`{"clave":{"$secreto":"`+nombre+`"}}`), buscar)
		var fuera ErrSecretoFueraDeEspacio
		if !errors.As(err, &fuera) || fuera.Referencia != nombre {
			t.Errorf("%s: %v", nombre, err)
		}
		if strings.Contains(err.Error(), "valor-del-proceso") {
			t.Errorf("%s: el error expone el valor", nombre)
		}
		if len(refs) != 1 {
			t.Errorf("%s: refs = %v", nombre, refs)
		}
	}
	if len(consultadas) != 0 {
		t.Errorf("se consultó el origen para nombres fuera del espacio: %v", consultadas)
	}
}

func TestPersistirYLeer(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, "snapshot.json")
	s, err := Construir(catalogoValido())
	if err != nil {
		t.Fatal(err)
	}
	ahora := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	if err := Persistir(ruta, s, ahora); err != nil {
		t.Fatal(err)
	}
	l, err := Leer(ruta, 24*time.Hour, false, ahora.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if l.Encabezado.VersionCatalogo != 7 || l.Encabezado.VersionSnapshot != 7 || l.Antiguedad != time.Hour {
		t.Errorf("encabezado: %+v", l.Encabezado)
	}
	s2, err := Construir(l.Catalogo)
	if err != nil {
		t.Fatalf("el catálogo persistido no reconstruye: %v", err)
	}
	if _, ok := s2.Rutas.Buscar("POST", "/clientes"); !ok {
		t.Error("ruta perdida tras persistir")
	}
	entradas, _ := os.ReadDir(dir)
	if len(entradas) != 1 {
		t.Errorf("quedaron temporales: %v", entradas)
	}
}

// A43/2.3.5: el archivo persistido no contiene ningún valor de secreto
// resuelto, aunque el proceso los haya resuelto para inicializar.
func TestArchivoSinSecretosResueltos(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "snapshot.json")
	s, err := Construir(catalogoValido())
	if err != nil {
		t.Fatal(err)
	}
	const valor = "VALOR-SECRETO-QUE-NO-DEBE-PERSISTIRSE"
	// Resolver como lo hace la inicialización de conectores.
	for _, f := range s.Fuentes {
		if _, _, err := ResolverSecretos(f.Detalles, func(string) (string, bool) { return valor, true }); err != nil {
			t.Fatal(err)
		}
	}
	if err := Persistir(ruta, s, time.Now()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(ruta)
	if strings.Contains(string(b), valor) {
		t.Fatal("el archivo persistido contiene un secreto resuelto")
	}
	if !strings.Contains(string(b), `{"$secreto":"SING_SECRETO_CLAVE_ORA"}`) {
		t.Error("el archivo debe conservar la referencia sin resolver")
	}
}

func TestLeerDescarta(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, "snapshot.json")
	s, _ := Construir(catalogoValido())
	ahora := time.Now()
	if err := Persistir(ruta, s, ahora); err != nil {
		t.Fatal(err)
	}
	orig, _ := os.ReadFile(ruta)

	t.Run("truncado", func(t *testing.T) {
		os.WriteFile(ruta, orig[:len(orig)/2], 0o600)
		if _, err := Leer(ruta, time.Hour, false, ahora); !errors.Is(err, ErrResumenInvalido) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("alterado", func(t *testing.T) {
		alt := strings.Replace(string(orig), `"FUENTE.PKG.ALTA"`, `"FUENTE.PKG.OTRA"`, 1)
		os.WriteFile(ruta, []byte(alt), 0o600)
		if _, err := Leer(ruta, time.Hour, false, ahora); !errors.Is(err, ErrResumenInvalido) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("formato desconocido", func(t *testing.T) {
		alt := strings.Replace(string(orig), `"version_formato":1`, `"version_formato":2`, 1)
		os.WriteFile(ruta, []byte(alt), 0o600)
		if _, err := Leer(ruta, time.Hour, false, ahora); !errors.Is(err, ErrFormatoDesconocido) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("antiguo", func(t *testing.T) {
		os.WriteFile(ruta, orig, 0o600)
		if _, err := Leer(ruta, time.Hour, false, ahora.Add(25*time.Hour)); !errors.Is(err, ErrAntiguo) {
			t.Errorf("err = %v", err)
		}
		l, err := Leer(ruta, time.Hour, true, ahora.Add(25*time.Hour))
		if err != nil || !l.ExcedeAntiguedad {
			t.Errorf("anulación operativa: %+v %v", l, err)
		}
	})
}
