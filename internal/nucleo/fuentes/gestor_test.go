package fuentes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/snapshot"
	"singularity/internal/pruebas/conectorfalso"
)

type bufLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *bufLog) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *bufLog) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

func nuevoLog() (*slog.Logger, *bufLog) {
	b := &bufLog{}
	return slog.New(slog.NewJSONHandler(b, nil)), b
}

var entorno = map[string]string{"SING_SECRETO_CLAVE": "valor-secreto"}

func secretos(n string) (string, bool) { v, ok := entorno[n]; return v, ok }

func snap(fs ...snapshot.FuenteFila) *snapshot.Snapshot {
	s, err := snapshot.Construir(&snapshot.Catalogo{VersionCatalogo: 1, Fuentes: fs})
	if err != nil {
		panic(err)
	}
	return s
}

func fuenteFalsa(id int64, escenario string) snapshot.FuenteFila {
	return snapshot.FuenteFila{ID: id, Nombre: escenario, Tipo: conectorfalso.Tipo, Estado: "PUBLICADO",
		Detalles: json.RawMessage(`{"escenario":"` + escenario + `","clave":{"$secreto":"SING_SECRETO_CLAVE"}}`)}
}

func estadoDe(g *Gestor, id int64) InfoFuente {
	for _, i := range g.Estados() {
		if i.ID == id {
			return i
		}
	}
	return InfoFuente{}
}

func TestInicializacionYEstados(t *testing.T) {
	conectorfalso.Nuevo("ini-declarado")
	conectorfalso.Nuevo("ini-base").Nivel(contrato.NivelBase)
	conectorfalso.Nuevo("ini-falla").FallarInit(1)
	log, buf := nuevoLog()
	g := NuevoGestor(DefectosCore, secretos, log)
	s := snap(fuenteFalsa(1, "ini-declarado"), fuenteFalsa(2, "ini-base"), fuenteFalsa(3, "ini-falla"),
		snapshot.FuenteFila{ID: 4, Nombre: "sin-conector", Tipo: "inexistente", Estado: "PUBLICADO", Detalles: json.RawMessage(`{}`)},
		snapshot.FuenteFila{ID: 5, Nombre: "sin-secreto", Tipo: conectorfalso.Tipo, Estado: "PUBLICADO",
			Detalles: json.RawMessage(`{"escenario":"ini-base","clave":{"$secreto":"SING_SECRETO_AUSENTE"}}`)},
		// D3: referencia a la configuración del proceso, fuera del espacio.
		snapshot.FuenteFila{ID: 6, Nombre: "intrusa", Tipo: conectorfalso.Tipo, Estado: "PUBLICADO",
			Detalles: json.RawMessage(`{"escenario":"ini-base","clave":{"$secreto":"SING_CATALOGO_DSN"}}`)})
	c := g.Construir(context.Background(), s)
	g.Activar(c)
	defer g.Apagar()

	quiero := map[int64]Estado{1: Disponible, 2: NoValidado, 3: NoDisponible, 4: NoDisponible, 5: NoDisponible, 6: NoDisponible}
	for id, e := range quiero {
		if got := estadoDe(g, id).Estado; got != e {
			t.Errorf("fuente %d: estado %s, quiero %s (A21)", id, got, e)
		}
	}
	if cl := estadoDe(g, 5).ClaseFallo; cl != ClaseConstruccion {
		t.Errorf("secreto ausente: clase %q", cl)
	}
	if cl := estadoDe(g, 6).ClaseFallo; cl != ClaseConstruccion {
		t.Errorf("secreto fuera del espacio: clase %q", cl)
	}
	// A22: se registra el nombre de la referencia, nunca un valor.
	salida := buf.String()
	if !strings.Contains(salida, `"referencia_secreto":"SING_SECRETO_AUSENTE"`) {
		t.Error("falta la referencia en el evento verificacion_fuente")
	}
	if !strings.Contains(salida, `"referencia_secreto":"SING_CATALOGO_DSN"`) {
		t.Error("falta la referencia fuera del espacio en el evento verificacion_fuente")
	}
	if strings.Contains(salida, "valor-secreto") {
		t.Fatal("un valor de secreto resuelto llegó al log")
	}
	// Cortocircuito (A21): una fuente NO_DISPONIBLE responde 503 sin conectar.
	_, err := c.Tomar(3)
	var eg *contrato.ErrorGateway
	if !errors.As(err, &eg) || eg.Codigo != contrato.FuenteNoDisponible {
		t.Errorf("Tomar sobre NO_DISPONIBLE: %v", err)
	}
	if inst, err := c.Tomar(1); err != nil || inst == nil {
		t.Errorf("Tomar sobre DISPONIBLE: %v", err)
	} else {
		inst.Soltar()
	}
}

func TestReintentoRecupera(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		esc := conectorfalso.Nuevo("reintento-recupera").FallarInit(3)
		log, _ := nuevoLog()
		g := NuevoGestor(DefectosCore, secretos, log)
		g.Activar(g.Construir(context.Background(), snap(fuenteFalsa(1, "reintento-recupera"))))
		defer g.Apagar()

		if e := estadoDe(g, 1); e.Estado != NoDisponible {
			t.Fatalf("estado inicial %s", e.Estado)
		}
		time.Sleep(time.Minute) // intento 1: falla
		synctest.Wait()
		if e := estadoDe(g, 1); e.Estado != NoDisponible || e.Intentos != 1 {
			t.Fatalf("tras 1 min: %+v", e)
		}
		time.Sleep(2 * time.Minute) // intento 2 falla, intento 3 recupera
		synctest.Wait()
		e := estadoDe(g, 1)
		if e.Estado != Disponible || e.Intentos != 0 {
			t.Fatalf("tras 3 min: %+v; quiero DISPONIBLE con contador restablecido", e)
		}
		if n := esc.Inits.Load(); n != 4 {
			t.Errorf("inicializaciones = %d, quiero 4", n)
		}
	})
}

func TestReintentosAgotadosInactivoYReactivacion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		esc := conectorfalso.Nuevo("agotado").FallarInit(1000).
			Politica(contrato.PoliticaFuente{IntervaloRecuperacion: 30 * time.Second, IntentosRecuperacion: 3})
		log, _ := nuevoLog()
		g := NuevoGestor(DefectosCore, secretos, log)
		s := snap(fuenteFalsa(1, "agotado"))
		g.Activar(g.Construir(context.Background(), s))
		defer g.Apagar()

		time.Sleep(90 * time.Second) // tres intentos con la política informada (R6)
		synctest.Wait()
		if e := estadoDe(g, 1); e.Estado != Inactivo || e.Intentos != 3 {
			t.Fatalf("tras agotar: %+v", e)
		}
		inits := esc.Inits.Load()
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if esc.Inits.Load() != inits {
			t.Error("INACTIVO es terminal para el reintento automático (A21)")
		}

		// A23: la recarga completa no reactiva una fuente INACTIVO.
		g.Activar(g.Construir(context.Background(), s))
		synctest.Wait()
		if e := estadoDe(g, 1); e.Estado != Inactivo || esc.Inits.Load() != inits {
			t.Fatalf("la recarga reactivó una fuente INACTIVO: %+v", e)
		}

		// Reactivación manual: restablece el contador e intenta de inmediato.
		esc.FallarInit(0)
		estado, err := g.Reactivar(context.Background(), 1)
		if err != nil || estado != Disponible {
			t.Fatalf("reactivar: %s %v", estado, err)
		}
		if e := estadoDe(g, 1); e.Intentos != 0 {
			t.Errorf("contador no restablecido: %+v", e)
		}
	})
}

// A23: el contador pertenece a la fuente y sobrevive a la recarga.
func TestContadorSobreviveRecarga(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conectorfalso.Nuevo("contador").FallarInit(1000)
		log, _ := nuevoLog()
		g := NuevoGestor(DefectosCore, secretos, log)
		s := snap(fuenteFalsa(1, "contador"))
		g.Activar(g.Construir(context.Background(), s))
		defer g.Apagar()
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if e := estadoDe(g, 1); e.Intentos != 2 {
			t.Fatalf("intentos = %d", e.Intentos)
		}
		anterior := g.Activar(g.Construir(context.Background(), s))
		g.Liberar(anterior)
		if e := estadoDe(g, 1); e.Intentos != 2 || e.Estado != NoDisponible {
			t.Fatalf("tras recarga: %+v; el contador se conserva (A23)", e)
		}
		// Fuente ausente del catálogo nuevo: su estado se descarta.
		conectorfalso.Nuevo("otra")
		g.Activar(g.Construir(context.Background(), snap(fuenteFalsa(2, "otra"))))
		if len(g.Estados()) != 1 || estadoDe(g, 1).ID != 0 {
			t.Errorf("el estado de la fuente ausente debía descartarse: %+v", g.Estados())
		}
	})
}

// A41: tres fallas consecutivas de adquisición degradan la fuente; una falla
// de ejecución restablece la racha.
func TestFallasDeConexionConsecutivas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conectorfalso.Nuevo("conexion")
		log, _ := nuevoLog()
		g := NuevoGestor(DefectosCore, secretos, log)
		c := g.Construir(context.Background(), snap(fuenteFalsa(1, "conexion")))
		g.Activar(c)
		defer g.Apagar()

		conexion := contrato.ErrFuenteNoDisponible(errors.New("ORA-12541"))
		ejecucion := contrato.ErrFalloServicio("ORA-00942", errors.New("tabla"))
		c.RegistrarResultado(1, conexion)
		c.RegistrarResultado(1, conexion)
		c.RegistrarResultado(1, ejecucion) // restablece
		c.RegistrarResultado(1, conexion)
		c.RegistrarResultado(1, conexion)
		if e := estadoDe(g, 1); e.Estado != Disponible {
			t.Fatalf("degradó antes de tres consecutivas: %+v", e)
		}
		c.RegistrarResultado(1, conexion)
		if e := estadoDe(g, 1); e.Estado != NoDisponible || e.ClaseFallo != ClaseConexion {
			t.Fatalf("tras tres consecutivas: %+v", e)
		}
		time.Sleep(time.Minute) // el reintento la recupera
		synctest.Wait()
		if e := estadoDe(g, 1); e.Estado != Disponible {
			t.Fatalf("no se recuperó: %+v", e)
		}
	})
}

// D2: la pérdida de una conexión ya adquirida responde 502 pero cuenta para
// la racha de A41, mezclada con adquisiciones fallidas.
func TestConexionPerdidaCuentaParaLaRacha(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conectorfalso.Nuevo("perdida")
		log, _ := nuevoLog()
		g := NuevoGestor(DefectosCore, secretos, log)
		c := g.Construir(context.Background(), snap(fuenteFalsa(1, "perdida")))
		g.Activar(c)
		defer g.Apagar()

		perdida := contrato.ErrFalloServicioConexion("ORA-03135", errors.New("connection lost contact"))
		if perdida.Estado != 502 || perdida.Codigo != contrato.FalloServicio {
			t.Fatalf("la pérdida de conexión debe seguir siendo 502 FALLO_SERVICIO: %+v", perdida)
		}
		c.RegistrarResultado(1, perdida)
		c.RegistrarResultado(1, contrato.ErrFuenteNoDisponible(errors.New("ORA-12541")))
		if e := estadoDe(g, 1); e.Estado != Disponible {
			t.Fatalf("degradó antes de tres: %+v", e)
		}
		c.RegistrarResultado(1, perdida)
		if e := estadoDe(g, 1); e.Estado != NoDisponible || e.ClaseFallo != ClaseConexion {
			t.Fatalf("tras tres fallas de conexión: %+v", e)
		}
	})
}

// A24: liberar no interrumpe solicitudes en curso; vencida la ventana,
// cierra igual y lo registra.
func TestDrenaje(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		esc := conectorfalso.Nuevo("drenaje")
		log, buf := nuevoLog()
		g := NuevoGestor(DefectosCore, secretos, log)
		c := g.Construir(context.Background(), snap(fuenteFalsa(1, "drenaje")))
		g.Activar(c)

		inst, err := c.Tomar(1)
		if err != nil {
			t.Fatal(err)
		}
		hecho := make(chan struct{})
		go func() { g.Liberar(c); close(hecho) }()
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if esc.Liberados.Load() != 0 {
			t.Fatal("se liberó con una solicitud en curso")
		}
		if _, err := c.Tomar(1); !errors.Is(err, ErrRetirada) {
			t.Errorf("una instancia en drenaje no admite nuevas referencias: %v", err)
		}
		inst.Soltar()
		<-hecho
		if esc.Liberados.Load() != 1 {
			t.Fatal("no se liberó al drenar")
		}

		// Ventana vencida: cierre forzado registrado.
		esc2 := conectorfalso.Nuevo("drenaje-forzado")
		c2 := g.Construir(context.Background(), snap(fuenteFalsa(2, "drenaje-forzado")))
		g.Activar(c2)
		if _, err := c2.Tomar(2); err != nil {
			t.Fatal(err)
		}
		g.Liberar(c2) // ventana: 60 s (PlazoMaximo por defecto)
		if esc2.Liberados.Load() != 1 {
			t.Error("vencida la ventana, el cierre se ejecuta igual")
		}
		if !strings.Contains(buf.String(), `"evento":"cierre_forzado_conector"`) || !strings.Contains(buf.String(), `"referencias_pendientes":1`) {
			t.Error("falta el evento cierre_forzado_conector")
		}
	})
}
