//go:build integracion

package abm

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"singularity/internal/catalogo"
	"singularity/internal/nucleo/snapshot"
	"singularity/internal/pruebas/pgprueba"
	"singularity/migraciones"
)

func TestMain(m *testing.M) { os.Exit(pgprueba.Principal(m)) }

type entorno struct {
	srv     *httptest.Server
	cliente *http.Client
	pool    *pgxpool.Pool
}

func montar(t *testing.T) *entorno {
	t.Helper()
	dsn := pgprueba.NuevaBase(t)
	if _, err := catalogo.Migrar(context.Background(), pgprueba.Conectar(t, dsn), migraciones.Archivos, ""); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s, err := Nuevo(NuevoRepo(pool), Opciones{Credencial: "clave-abm", Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Manejador())
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &entorno{srv: srv, pool: pool, cliente: &http.Client{Jar: jar}}
}

func (e *entorno) get(t *testing.T, ruta string) (int, string) {
	t.Helper()
	r, err := e.cliente.Get(e.srv.URL + ruta)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

// post envía un formulario desde el propio sitio y sigue la redirección.
func (e *entorno) post(t *testing.T, ruta string, v url.Values) (int, string, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+ruta, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", e.srv.URL)
	r, err := e.cliente.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b), r.Request.URL.Path
}

func (e *entorno) ingresar(t *testing.T) {
	t.Helper()
	if c, _, _ := e.post(t, "/ingresar", url.Values{"credencial": {"clave-abm"}}); c != 200 {
		t.Fatalf("ingreso: %d", c)
	}
}

func (e *entorno) version(t *testing.T) int64 {
	var v int64
	if err := e.pool.QueryRow(context.Background(), `SELECT version FROM sing_catalogo_version`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (e *entorno) escalar(t *testing.T, sql string, args ...any) string {
	var s string
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAcceso(t *testing.T) {
	e := montar(t)
	if _, body := e.get(t, "/fuentes"); !strings.Contains(body, `name="credencial"`) {
		t.Error("sin sesión debe llevar a /ingresar")
	}
	if c, _, _ := e.post(t, "/ingresar", url.Values{"credencial": {"otra"}}); c != 401 {
		t.Errorf("credencial errónea: %d", c)
	}
	e.ingresar(t)
	if c, body := e.get(t, "/fuentes"); c != 200 || !strings.Contains(body, "Todavía no hay fuentes") {
		t.Errorf("listado: %d", c)
	}
	// CSRF: un POST desde otro origen se rechaza aunque haya sesión.
	req, _ := http.NewRequest("POST", e.srv.URL+"/fuentes", strings.NewReader("nombre=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://atacante.example")
	r, _ := e.cliente.Do(req)
	if r.StatusCode != 403 {
		t.Errorf("POST de otro origen: %d", r.StatusCode)
	}
}

// Flujo completo: fuente → servicio → parámetros → publicar → el gateway
// construye un snapshot válido con lo cargado desde las pantallas.
func TestFlujoCompletoYSnapshot(t *testing.T) {
	e := montar(t)
	e.ingresar(t)
	v0 := e.version(t)

	c, body, ruta := e.post(t, "/fuentes", url.Values{"tipo": {"oracle"}, "nombre": {"ora-abm"},
		"d.conexion.cadena": {"db:1521/FREEPDB1"}, "d.conexion.usuario": {"fuente"}, "d.conexion.clave": {"SING_SECRETO_ORA_ABM_CLAVE"},
		"d.pool.max_abiertas": {"8"}, "d.modo_invocacion": {"direct"}, "avanzado": {`{"retorno":{"salida_codigo":"P_COD"}}`}})
	if c != 200 || !strings.HasPrefix(ruta, "/fuentes/") || !strings.Contains(body, "Fuente guardada") {
		t.Fatalf("alta de fuente: %d %s", c, ruta)
	}
	fuente := strings.TrimPrefix(ruta, "/fuentes/")
	det := e.escalar(t, `SELECT detalles_conexion::text FROM sing_fuentes_servicios WHERE nombre = 'ora-abm'`)
	for _, quiero := range []string{`"clave":{"$secreto":"SING_SECRETO_ORA_ABM_CLAVE"}`, `"max_abiertas":8`, `"salida_codigo":"P_COD"`, `"cadena":"db:1521/FREEPDB1"`} {
		if !strings.Contains(det, quiero) {
			t.Errorf("detalles_conexion sin %s: %s", quiero, det)
		}
	}
	if e.version(t) != v0+1 {
		t.Error("cada escritura incrementa la versión del catálogo (A44 §3)")
	}

	// Rechazo del trigger visible en la pantalla (A41).
	c, body, _ = e.post(t, "/fuentes/"+fuente+"/servicios", url.Values{"nombre": {"s1"}, "metodo": {"GET"},
		"endpoint": {"/clientes/{cedula}"}, "operacion": {"PKG.X; DROP"}, "forma_retorno": {"TERNA"}})
	if c != 422 || !strings.Contains(body, "identificador PL/SQL") {
		t.Errorf("operación inválida: %d", c)
	}
	c, _, ruta = e.post(t, "/fuentes/"+fuente+"/servicios", url.Values{"nombre": {"s1"}, "metodo": {"GET"},
		"endpoint": {"/clientes/{cedula}"}, "operacion": {"FUENTE.PKG.CONSULTAR"}, "forma_retorno": {"TERNA"}, "plazo_ms": {"5000"}})
	if c != 200 || !strings.HasPrefix(ruta, "/servicios/") {
		t.Fatalf("alta de servicio: %d %s", c, ruta)
	}
	servicio := strings.TrimPrefix(ruta, "/servicios/")
	// Ambigüedad: misma ruta con otro nombre de variable.
	_, body, _ = e.post(t, "/fuentes/"+fuente+"/servicios", url.Values{"nombre": {"s2"}, "metodo": {"GET"},
		"endpoint": {"/Clientes/{id}"}, "operacion": {"FUENTE.PKG.OTRO"}, "forma_retorno": {"TERNA"}})
	if !strings.Contains(body, "misma ruta") {
		t.Error("la ambigüedad de rutas debe explicarse (Bloque A)")
	}

	for _, p := range []url.Values{
		{"orden": {"1"}, "origen": {"PATH"}, "nombre_origen": {"cedula"}, "destino": {"PARAM_DB"}, "nombre_destino": {"P_CEDULA"}, "tipo_dato": {"CADENA"}, "obligatorio": {"on"}},
		{"orden": {"2"}, "origen": {"QUERY"}, "nombre_origen": {"pagina"}, "destino": {"PARAM_DB"}, "nombre_destino": {"P_PAGINA"}, "tipo_dato": {"ENTERO"}, "valor_defecto": {"1"}},
		{"orden": {"3"}, "origen": {"CONTEXTO"}, "nombre_origen": {"consumidor.id"}, "destino": {"PARAM_DB"}, "nombre_destino": {"P_CONSUMIDOR"}, "tipo_dato": {"CADENA"}},
	} {
		if _, body, _ := e.post(t, "/servicios/"+servicio+"/parametros", p); !strings.Contains(body, "Parámetro guardado") {
			t.Fatalf("parámetro %v: %s", p, body)
		}
	}
	// Vocabulario cerrado de CONTEXTO (A35): el rechazo llega a la pantalla.
	_, body, _ = e.post(t, "/servicios/"+servicio+"/parametros", url.Values{"orden": {"4"}, "origen": {"CONTEXTO"}, "nombre_origen": {"token.email"},
		"destino": {"PARAM_DB"}, "nombre_destino": {"P_EMAIL"}, "tipo_dato": {"CADENA"}})
	if !strings.Contains(body, "vocabulario") || strings.Contains(body, "violates") {
		t.Errorf("CONTEXTO inválido no se explicó: %s", extracto(body))
	}

	// Publicar el servicio con la fuente en BORRADOR lo rechaza el trigger (§6).
	_, body, _ = e.post(t, "/servicios/"+servicio+"/estado", url.Values{"estado": {"PUBLICADO"}})
	if !strings.Contains(body, "no puede publicarse") {
		t.Errorf("publicar con fuente en borrador: %s", extracto(body))
	}
	e.post(t, "/fuentes/"+fuente+"/publicar", nil)
	if _, body, _ = e.post(t, "/servicios/"+servicio+"/estado", url.Values{"estado": {"PUBLICADO"}}); !strings.Contains(body, "Estado: PUBLICADO") {
		t.Fatalf("publicar: %s", extracto(body))
	}

	// El gateway construye el snapshot con lo cargado desde el ABM.
	cat, err := catalogo.NuevoLector(e.pool).Leer(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	snap, err := snapshot.Construir(cat)
	if err != nil {
		t.Fatalf("el catálogo cargado desde el ABM no construye: %v", err)
	}
	m, ok := snap.Rutas.Buscar("GET", "/clientes/123")
	if !ok || len(m.Valor.Parametros) != 3 || m.Valor.Plazo.Milliseconds() != 5000 {
		t.Errorf("servicio en el snapshot: %+v", m.Valor)
	}
}

// Los secretos: solo referencias; un literal existente no se muestra ni se pisa.
func TestSecretos(t *testing.T) {
	e := montar(t)
	e.ingresar(t)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO sing_fuentes_servicios (nombre, tipo_fuente, detalles_conexion)
		VALUES ('legado', 'oracle', '{"conexion":{"cadena":"h:1/s","usuario":"u","clave":"valor-literal-secreto"}}')`); err != nil {
		t.Fatal(err)
	}
	id := e.escalar(t, `SELECT id_fuente::text FROM sing_fuentes_servicios WHERE nombre = 'legado'`)
	_, body := e.get(t, "/fuentes/"+id)
	if strings.Contains(body, "valor-literal-secreto") {
		t.Fatal("la pantalla muestra un secreto literal")
	}
	if !strings.Contains(body, "valor literal guardado") {
		t.Error("falta el aviso de secreto literal")
	}
	// Guardar sin tocar la clave conserva el literal (no se pierde ni se muestra).
	e.post(t, "/fuentes/"+id, url.Values{"nombre": {"legado"}, "d.conexion.cadena": {"h:1/s"}, "d.conexion.usuario": {"u"},
		"d.conexion.clave.literal": {"1"}})
	if det := e.escalar(t, `SELECT detalles_conexion::text FROM sing_fuentes_servicios WHERE nombre = 'legado'`); !strings.Contains(det, "valor-literal-secreto") {
		t.Errorf("se perdió el valor guardado: %s", det)
	}
	// Un valor con aspecto de secreto (no un nombre de variable) se rechaza.
	c, body, _ := e.post(t, "/fuentes/"+id, url.Values{"nombre": {"legado"}, "d.conexion.cadena": {"h:1/s"}, "d.conexion.usuario": {"u"},
		"d.conexion.clave": {"p@ss w0rd!"}})
	if c != 422 || !strings.Contains(body, "nombre de la variable") {
		t.Errorf("valor como referencia: %d", c)
	}
}

// A36: despublicación en cascada con doble verificación validada en el servidor.
func TestDespublicarEnCascada(t *testing.T) {
	e := montar(t)
	e.ingresar(t)
	_, _, ruta := e.post(t, "/fuentes", url.Values{"tipo": {"http"}, "nombre": {"erp"}, "d.base": {"http://erp:8080"}})
	fuente := strings.TrimPrefix(ruta, "/fuentes/")
	e.post(t, "/fuentes/"+fuente+"/publicar", nil)
	var ids []string
	for _, ep := range []string{"/a", "/b"} {
		_, _, r := e.post(t, "/fuentes/"+fuente+"/servicios", url.Values{"nombre": {"s" + ep[1:]}, "metodo": {"GET"}, "endpoint": {ep}, "operacion": {ep}})
		id := strings.TrimPrefix(r, "/servicios/")
		e.post(t, "/servicios/"+id+"/estado", url.Values{"estado": {"PUBLICADO"}})
		ids = append(ids, id)
	}
	_, body := e.get(t, "/fuentes/"+fuente+"/despublicar")
	if !strings.Contains(body, "GET /a") || !strings.Contains(body, "GET /b") {
		t.Fatal("la confirmación debe listar los servicios que caen en cascada")
	}
	// Lista desactualizada (falta uno): se rechaza.
	_, body, _ = e.post(t, "/fuentes/"+fuente+"/despublicar", url.Values{"confirmo": {"si"}, "servicio": {ids[0]}})
	if !strings.Contains(body, "cambió desde que se mostró") {
		t.Errorf("lista desactualizada aceptada: %s", extracto(body))
	}
	if n := e.escalar(t, `SELECT count(*)::text FROM sing_servicios WHERE estado = 'PUBLICADO'`); n != "2" {
		t.Errorf("un rechazo no debe despublicar nada (transacción única): %s publicados", n)
	}
	_, body, _ = e.post(t, "/fuentes/"+fuente+"/despublicar", url.Values{"confirmo": {"si"}, "servicio": ids})
	if !strings.Contains(body, "junto con 2 servicio") {
		t.Errorf("cascada: %s", extracto(body))
	}
	if n := e.escalar(t, `SELECT count(*)::text FROM sing_servicios WHERE estado = 'PUBLICADO'`); n != "0" {
		t.Errorf("quedaron %s publicados", n)
	}
}

func extracto(html string) string {
	if i := strings.Index(html, `class="error"`); i >= 0 {
		return html[i:min(len(html), i+300)]
	}
	if i := strings.Index(html, `class="aviso"`); i >= 0 {
		return html[i:min(len(html), i+300)]
	}
	return "(sin mensaje)"
}

// Alta con los valores precargados: quedan escritos; edición: el defecto se
// muestra como indicación y un campo vacío no se escribe.
func TestValoresPorDefecto(t *testing.T) {
	e := montar(t)
	e.ingresar(t)
	_, body := e.get(t, "/fuentes/nueva?tipo=oracle")
	for _, quiero := range []string{`name="d.pool.max_abiertas" value="10"`, `name="d.recuperacion.intentos_maximos" value="5"`,
		`name="d.verificacion.tiempo_maximo_s" value="10"`, `name="d.pool.factor_cola" value="2"`} {
		if !strings.Contains(body, quiero) {
			t.Errorf("el alta no precarga %s", quiero)
		}
	}
	// Se envía el formulario tal como vino precargado.
	form := url.Values{"tipo": {"oracle"}, "nombre": {"con-defectos"}, "d.conexion.cadena": {"h:1/s"}, "d.conexion.usuario": {"u"}}
	for k, v := range DefectosDe("oracle") {
		form.Set("d."+k, v)
	}
	_, _, ruta := e.post(t, "/fuentes", form)
	det := e.escalar(t, `SELECT detalles_conexion::text FROM sing_fuentes_servicios WHERE nombre = 'con-defectos'`)
	for _, quiero := range []string{`"max_abiertas":10`, `"intentos_maximos":5`, `"tiempo_maximo_s":10`} {
		if !strings.Contains(det, quiero) {
			t.Errorf("defecto no guardado %s: %s", quiero, det)
		}
	}
	// Servicio nuevo: plazo y cuerpo máximo precargados.
	_, body = e.get(t, strings.Replace(ruta, "/fuentes/", "/fuentes/", 1)+"/servicios/nuevo")
	if !strings.Contains(body, `value="60000"`) || !strings.Contains(body, `value="10485760"`) {
		t.Error("el alta de servicio no precarga plazo y cuerpo máximo")
	}
	// Edición de una fuente sin esos campos: vacíos, con el defecto como indicación.
	e.pool.Exec(context.Background(), `INSERT INTO sing_fuentes_servicios (nombre, tipo_fuente, detalles_conexion)
		VALUES ('sin-pool', 'oracle', '{"conexion":{"cadena":"h","usuario":"u"}}')`)
	id := e.escalar(t, `SELECT id_fuente::text FROM sing_fuentes_servicios WHERE nombre = 'sin-pool'`)
	_, body = e.get(t, "/fuentes/"+id)
	if !strings.Contains(body, `name="d.pool.max_abiertas" value="" placeholder="defecto: 10"`) {
		t.Error("la edición debe dejar el campo vacío con el defecto como indicación")
	}
}
