package ciclo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/fuentes"
	"singularity/internal/nucleo/snapshot"
	"singularity/internal/pruebas/conectorfalso"
)

type lectorFalso struct {
	mu  sync.Mutex
	cat *snapshot.Catalogo
	err error
}

func (l *lectorFalso) poner(cat *snapshot.Catalogo, err error) {
	l.mu.Lock()
	l.cat, l.err = cat, err
	l.mu.Unlock()
}
func (l *lectorFalso) Version(context.Context) (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return 0, l.err
	}
	return l.cat.VersionCatalogo, nil
}
func (l *lectorFalso) Leer(context.Context) (*snapshot.Catalogo, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return nil, l.err
	}
	b, _ := json.Marshal(l.cat) // copia: el snapshot no comparte memoria con el lector
	var c snapshot.Catalogo
	_ = json.Unmarshal(b, &c)
	return &c, nil
}

func catalogo(version int64, escenario string) *snapshot.Catalogo {
	return &snapshot.Catalogo{
		VersionCatalogo: version,
		Fuentes: []snapshot.FuenteFila{{ID: 1, Nombre: "f", Tipo: conectorfalso.Tipo, Estado: "PUBLICADO",
			Detalles: json.RawMessage(`{"escenario":"` + escenario + `","clave":{"$secreto":"SING_SECRETO_CLAVE_F"}}`)}},
		Servicios: []snapshot.ServicioFila{{ID: 10, FuenteID: 1, Nombre: "s", Metodo: "GET", Endpoint: "/s/{id}",
			PatronNormalizado: "/s/{}", Operacion: "op", Estado: "PUBLICADO", PlazoMs: new(int(2000)),
			Parametros: []snapshot.ParametroFila{{ID: 1, Origen: "PATH", NombreOrigen: "id", NombreDestino: "ID", Destino: "PARAM_DB", TipoDato: "ENTERO", Obligatorio: true}}}},
	}
}

type prueba struct {
	lector *lectorFalso
	ciclo  *Ciclo
	ruta   string
	log    *bytes.Buffer
	ahora  time.Time
}

func nuevaPrueba(t *testing.T) *prueba {
	t.Helper()
	p := &prueba{lector: &lectorFalso{}, ruta: filepath.Join(t.TempDir(), "snapshot.json"), log: &bytes.Buffer{},
		ahora: time.Date(2026, 9, 22, 10, 0, 0, 0, time.UTC)}
	log := slog.New(slog.NewJSONHandler(p.log, nil))
	sec := func(n string) (string, bool) {
		if n == "SING_SECRETO_CLAVE_F" {
			return "valor-resuelto-no-persistible", true
		}
		return "", false
	}
	g := fuentes.NuevoGestor(fuentes.DefectosCore, sec, log)
	p.ciclo = Nuevo(p.lector, g, Opciones{RutaSnapshot: p.ruta, AntiguedadMax: 24 * time.Hour, IntervaloPolling: time.Minute,
		Ahora: func() time.Time { return p.ahora }}, log)
	t.Cleanup(p.ciclo.Apagar)
	return p
}

// ejecutar simula una solicitud: toma la generación vigente y la instancia.
func ejecutar(t *testing.T, g *Generacion, ctx context.Context) (contrato.Envelope, error) {
	t.Helper()
	m, ok := g.Snapshot.Rutas.Buscar("GET", "/s/1")
	if !ok {
		t.Fatal("ruta no resuelta")
	}
	inst, err := g.Fuentes.Tomar(m.Valor.Fuente.ID)
	if err != nil {
		return contrato.Envelope{}, err
	}
	defer inst.Soltar()
	return inst.Conector.Ejecutar(ctx, contrato.Solicitud{Operacion: m.Valor.Operacion})
}

func TestArranqueDesdeBaseYPersistencia(t *testing.T) {
	conectorfalso.Nuevo("c-base")
	p := nuevaPrueba(t)
	p.lector.poner(catalogo(3, "c-base"), nil)
	if err := p.ciclo.Arrancar(context.Background()); err != nil {
		t.Fatal(err)
	}
	e := p.ciclo.Estado()
	if e.Origen != OrigenBase || e.VersionSnapshot != 3 || len(e.Fuentes) != 1 || e.Fuentes[0].Estado != fuentes.Disponible {
		t.Fatalf("estado: %+v", e)
	}
	b, err := os.ReadFile(p.ruta)
	if err != nil {
		t.Fatalf("no se persistió el snapshot aceptado: %v", err)
	}
	// 2.3.5 / A43: el archivo no contiene el secreto resuelto.
	if strings.Contains(string(b), "valor-resuelto-no-persistible") {
		t.Fatal("el archivo persistido contiene un secreto resuelto")
	}
}

// Plan fase 3: base apagada + archivo válido -> el gateway levanta y el
// estado indica origen disco.
func TestArranqueDesdeDisco(t *testing.T) {
	conectorfalso.Nuevo("c-disco")
	p1 := nuevaPrueba(t)
	p1.lector.poner(catalogo(5, "c-disco"), nil)
	if err := p1.ciclo.Arrancar(context.Background()); err != nil {
		t.Fatal(err)
	}

	p2 := nuevaPrueba(t)
	p2.ruta = p1.ruta
	p2.ciclo.op.RutaSnapshot = p1.ruta
	p2.ahora = p1.ahora.Add(2 * time.Hour)
	p2.lector.poner(nil, errors.New("connection refused"))
	if err := p2.ciclo.Arrancar(context.Background()); err != nil {
		t.Fatalf("arranque desde disco: %v", err)
	}
	e := p2.ciclo.Estado()
	if e.Origen != OrigenDisco || e.VersionSnapshot != 5 {
		t.Fatalf("estado: %+v", e)
	}
	env, err := ejecutar(t, p2.ciclo.Vigente(), context.Background())
	if err != nil || env.CodigoHTTP != 200 {
		t.Fatalf("no sirve desde disco: %v", err)
	}
	if !strings.Contains(p2.log.String(), `"origen":"disco"`) {
		t.Error("falta el evento de arranque con origen disco (A43 §4)")
	}

	// Al volver la base, el polling termina el modo degradado sin intervención.
	p2.lector.poner(catalogo(6, "c-disco"), nil)
	if r := p2.ciclo.Recargar(context.Background(), p2.ciclo.origen() == OrigenDisco); r.Resultado != "aplicada" {
		t.Fatalf("recarga al volver la base: %+v", r)
	}
	if e := p2.ciclo.Estado(); e.Origen != OrigenBase || e.VersionSnapshot != 6 {
		t.Fatalf("no salió del modo degradado: %+v", e)
	}
}

func TestArranqueFallaSinSnapshotUtilizable(t *testing.T) {
	conectorfalso.Nuevo("c-falla")
	p1 := nuevaPrueba(t)
	p1.lector.poner(catalogo(5, "c-falla"), nil)
	if err := p1.ciclo.Arrancar(context.Background()); err != nil {
		t.Fatal(err)
	}
	orig, _ := os.ReadFile(p1.ruta)

	casos := map[string]func(p *prueba){
		"archivo truncado": func(p *prueba) { os.WriteFile(p.ruta, orig[:len(orig)-40], 0o600) },
		"archivo antiguo":  func(p *prueba) { os.WriteFile(p.ruta, orig, 0o600); p.ahora = p1.ahora.Add(25 * time.Hour) },
		"sin archivo":      func(p *prueba) { os.Remove(p.ruta) },
	}
	for nombre, preparar := range casos {
		t.Run(nombre, func(t *testing.T) {
			p := nuevaPrueba(t)
			p.ruta, p.ciclo.op.RutaSnapshot, p.ahora = p1.ruta, p1.ruta, p1.ahora
			preparar(p)
			p.lector.poner(nil, errors.New("connection refused"))
			if err := p.ciclo.Arrancar(context.Background()); !errors.Is(err, ErrSinSnapshot) {
				t.Fatalf("se esperaba ErrSinSnapshot, err = %v", err)
			}
		})
	}

	t.Run("anulación operativa de antigüedad", func(t *testing.T) {
		p := nuevaPrueba(t)
		os.WriteFile(p1.ruta, orig, 0o600)
		p.ruta, p.ciclo.op.RutaSnapshot, p.ahora = p1.ruta, p1.ruta, p1.ahora.Add(25*time.Hour)
		p.ciclo.op.IgnorarAntiguedad = true
		p.lector.poner(nil, errors.New("connection refused"))
		if err := p.ciclo.Arrancar(context.Background()); err != nil {
			t.Fatal(err)
		}
		if e := p.ciclo.Estado(); !e.AntiguedadAnulada {
			t.Error("la anulación debe quedar visible en el estado (A43 §3)")
		}
	})

	t.Run("catálogo inválido en la base y sin disco", func(t *testing.T) {
		p := nuevaPrueba(t)
		p.ruta, p.ciclo.op.RutaSnapshot = filepath.Join(t.TempDir(), "no.json"), filepath.Join(t.TempDir(), "no.json")
		cat := catalogo(9, "c-falla")
		cat.Servicios[0].Parametros[0].ValorDefecto = new("x")
		p.lector.poner(cat, nil)
		if err := p.ciclo.Arrancar(context.Background()); !errors.Is(err, ErrSinSnapshot) {
			t.Fatalf("A44: catálogo que no valida + disco no utilizable debe fallar; err = %v", err)
		}
	})
}

// Plan fase 3: catálogo con regla violada -> el candidato se rechaza y el
// snapshot anterior sigue sirviendo.
func TestRecargaRechazadaConservaAnterior(t *testing.T) {
	conectorfalso.Nuevo("c-rechazo")
	p := nuevaPrueba(t)
	p.lector.poner(catalogo(1, "c-rechazo"), nil)
	if err := p.ciclo.Arrancar(context.Background()); err != nil {
		t.Fatal(err)
	}
	anterior := p.ciclo.Vigente()

	malo := catalogo(2, "c-rechazo")
	malo.Servicios[0].Parametros[0].ValorDefecto = new("no-es-entero")
	p.lector.poner(malo, nil)
	r := p.ciclo.Recargar(context.Background(), false)
	if r.Resultado != "rechazada" || len(r.Violaciones) == 0 || r.Violaciones[0].Regla != "valor_defecto" {
		t.Fatalf("resultado: %+v", r)
	}
	if p.ciclo.Vigente() != anterior {
		t.Fatal("el snapshot anterior debía seguir vigente")
	}
	if _, err := ejecutar(t, p.ciclo.Vigente(), context.Background()); err != nil {
		t.Fatalf("el anterior no sirve: %v", err)
	}
	e := p.ciclo.Estado()
	if e.UltimoRechazo == nil || e.UltimoRechazo.VersionNueva != 2 {
		t.Errorf("el rechazo debe exponerse en el estado (A44 §2): %+v", e.UltimoRechazo)
	}
	if !strings.Contains(p.log.String(), `"evento":"recarga_snapshot"`) || !strings.Contains(p.log.String(), `"level":"ERROR"`) {
		t.Error("falta recarga_snapshot en ERROR (A32)")
	}
	// El archivo persistido sigue siendo el aceptado.
	l, err := snapshot.Leer(p.ruta, time.Hour, false, p.ahora)
	if err != nil || l.Encabezado.VersionCatalogo != 1 {
		t.Errorf("se persistió un candidato rechazado: %+v %v", l, err)
	}
}

func TestPollingSinCambiosYConCambios(t *testing.T) {
	conectorfalso.Nuevo("c-polling")
	p := nuevaPrueba(t)
	p.lector.poner(catalogo(1, "c-polling"), nil)
	if err := p.ciclo.Arrancar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := p.ciclo.Recargar(context.Background(), false); r.Resultado != "sin_cambios" {
		t.Fatalf("misma versión: %+v", r)
	}
	p.lector.poner(catalogo(2, "c-polling"), nil)
	if r := p.ciclo.Recargar(context.Background(), false); r.Resultado != "aplicada" {
		t.Fatalf("versión nueva: %+v", r)
	}
	if v := p.ciclo.Vigente().Snapshot.Version; v != 2 {
		t.Errorf("versión vigente = %d", v)
	}
	// La recarga forzada reconstruye aunque la versión no cambie (A23).
	if r := p.ciclo.Recargar(context.Background(), true); r.Resultado != "aplicada" {
		t.Fatalf("forzada: %+v", r)
	}
}

// Plan fase 3: recarga con petición en curso -> la petición vieja termina
// contra la instancia vieja; la nueva usa la instancia nueva.
func TestRecargaConPeticionEnCurso(t *testing.T) {
	esc := conectorfalso.Nuevo("c-en-curso")
	p := nuevaPrueba(t)
	p.lector.poner(catalogo(1, "c-en-curso"), nil)
	if err := p.ciclo.Arrancar(context.Background()); err != nil {
		t.Fatal(err)
	}
	esc.Bloquear()
	vieja := p.ciclo.Vigente()
	resultado := make(chan contrato.Envelope, 1)
	go func() {
		env, err := ejecutar(t, vieja, context.Background())
		if err != nil {
			t.Error(err)
		}
		resultado <- env
	}()
	// Esperar a que la petición tome la instancia.
	for deadline := time.Now().Add(conectorfalso.Espera); p.ciclo.Estado().Fuentes[0].Referencias == 0; {
		if time.Now().After(deadline) {
			t.Fatal("la petición no tomó la instancia")
		}
		time.Sleep(time.Millisecond)
	}

	p.lector.poner(catalogo(2, "c-en-curso"), nil)
	if r := p.ciclo.Recargar(context.Background(), false); r.Resultado != "aplicada" {
		t.Fatalf("recarga: %+v", r)
	}
	if esc.Liberados.Load() != 0 {
		t.Fatal("la instancia vieja se liberó con una petición en curso (A24)")
	}
	esc.Desbloquear()
	nueva, err := ejecutar(t, p.ciclo.Vigente(), context.Background())
	if err != nil {
		t.Fatal(err)
	}
	envVieja := <-resultado
	if envVieja.CodigoHTTP != 200 {
		t.Fatalf("la petición vieja no terminó bien: %+v", envVieja)
	}
	if conectorfalso.Instancia(envVieja) == conectorfalso.Instancia(nueva) {
		t.Error("la petición vieja y la nueva usaron la misma instancia")
	}
	if conectorfalso.Instancia(envVieja) != 1 || conectorfalso.Instancia(nueva) != 2 {
		t.Errorf("instancias: vieja=%d nueva=%d", conectorfalso.Instancia(envVieja), conectorfalso.Instancia(nueva))
	}
	for deadline := time.Now().Add(conectorfalso.Espera); esc.Liberados.Load() != 1; {
		if time.Now().After(deadline) {
			t.Fatal("la instancia vieja no se liberó tras drenar")
		}
		time.Sleep(time.Millisecond)
	}
}
