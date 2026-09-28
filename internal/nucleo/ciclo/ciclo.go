// Package ciclo gobierna la vida del snapshot: arranque desde la base o desde
// disco (A43), polling de sing_catalogo_version (A43 §5), recarga en el orden
// de A23, reemplazo atómico de referencia (Bloque A.4) y liberación por
// drenaje de la generación anterior (A24).
package ciclo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"singularity/internal/nucleo/fuentes"
	"singularity/internal/nucleo/snapshot"
	obs "singularity/internal/observabilidad"
)

// Lector lee el catálogo publicado de la base de configuración.
type Lector interface {
	// Version devuelve sing_catalogo_version.version.
	Version(ctx context.Context) (int64, error)
	// Leer devuelve el catálogo publicado con joins materializados.
	Leer(ctx context.Context) (*snapshot.Catalogo, error)
}

// Generacion es un snapshot con sus conectores. Una solicitud toma la
// generación vigente al comenzar y termina contra ella (Bloque A.4).
type Generacion struct {
	Snapshot *snapshot.Snapshot
	Fuentes  *fuentes.Conjunto
}

// Origen del snapshot vigente (A43 §4).
const (
	OrigenBase  = "base"
	OrigenDisco = "disco"
)

// Opciones del ciclo.
type Opciones struct {
	RutaSnapshot      string
	AntiguedadMax     time.Duration
	IgnorarAntiguedad bool
	IntervaloPolling  time.Duration
	// Ahora permite fijar el reloj de pared en tests (A43: antigüedad).
	Ahora func() time.Time
}

// Ciclo sostiene la generación vigente.
type Ciclo struct {
	lector Lector
	gestor *fuentes.Gestor
	op     Opciones
	log    *slog.Logger

	vigente atomic.Pointer[Generacion]
	mu      sync.Mutex // serializa recargas

	estadoMu sync.Mutex
	estado   Estado

	// AlActivar, si no es nil, se invoca con cada generación puesta en
	// servicio (métricas de versión, A31).
	AlActivar func(*Generacion)
	// AlRecargar, si no es nil, se invoca con el resultado de cada recarga
	// intentada (contador de recargas, A29).
	AlRecargar func(resultado string)
}

// Estado es lo que expone el endpoint de estado del listener administrativo
// (A43 §4, A44 §2).
type Estado struct {
	Origen            string               `json:"origen"`
	VersionSnapshot   int64                `json:"version_snapshot"`
	VersionCatalogo   int64                `json:"version_catalogo"`
	GeneradoEn        time.Time            `json:"generado_en"`
	AntiguedadAnulada bool                 `json:"antiguedad_anulada,omitempty"`
	UltimaRecarga     *ResultadoRecarga    `json:"ultima_recarga,omitempty"`
	UltimoRechazo     *ResultadoRecarga    `json:"ultimo_rechazo,omitempty"`
	Fuentes           []fuentes.InfoFuente `json:"fuentes"`
}

// ResultadoRecarga describe una recarga intentada.
type ResultadoRecarga struct {
	Instante        time.Time            `json:"instante"`
	Resultado       string               `json:"resultado"` // aplicada | rechazada | sin_cambios | fallida
	VersionAnterior int64                `json:"version_anterior"`
	VersionNueva    int64                `json:"version_nueva"`
	Violaciones     []snapshot.Violacion `json:"violaciones,omitempty"`
	Motivo          string               `json:"motivo,omitempty"`
}

// Nuevo crea el ciclo.
func Nuevo(lector Lector, gestor *fuentes.Gestor, op Opciones, log *slog.Logger) *Ciclo {
	if op.Ahora == nil {
		op.Ahora = time.Now
	}
	return &Ciclo{lector: lector, gestor: gestor, op: op, log: log}
}

// Vigente devuelve la generación en servicio (nil antes de arrancar).
func (c *Ciclo) Vigente() *Generacion { return c.vigente.Load() }

// ErrSinSnapshot: ni la base ni el disco ofrecen un snapshot utilizable
// (A43 §3.4, A44: condición de fallo de arranque).
var ErrSinSnapshot = errors.New("sin snapshot utilizable: ni la base ni el archivo persistido")

// Arrancar construye la primera generación. Intenta la base; si no responde
// o su catálogo no valida (A44 §2), recurre al archivo persistido (A43).
// Sin ninguno de los dos, el arranque falla.
func (c *Ciclo) Arrancar(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	cat, errBase := c.lector.Leer(ctx)
	var snap *snapshot.Snapshot
	if errBase == nil {
		snap, errBase = snapshot.Construir(cat)
		if errBase != nil {
			c.registrarRechazo(0, cat.VersionCatalogo, errBase)
		}
	}
	if errBase == nil {
		c.activar(ctx, snap, OrigenBase, c.op.Ahora(), false)
		c.persistir(snap)
		obs.Evento(ctx, c.log, slog.LevelInfo, obs.EvArranque, "arranque desde la base",
			obs.Comunes{VersionSnapshot: snap.Version}, slog.String("origen", OrigenBase))
		return nil
	}

	obs.Evento(ctx, c.log, slog.LevelWarn, obs.EvArranque, "base de configuración no utilizable; se intenta el snapshot persistido",
		obs.Comunes{}, slog.String("detalle", obs.Truncar(errBase.Error())))
	leido, errDisco := snapshot.Leer(c.op.RutaSnapshot, c.op.AntiguedadMax, c.op.IgnorarAntiguedad, c.op.Ahora())
	if errDisco == nil {
		snap, errDisco = snapshot.Construir(leido.Catalogo)
	}
	if errDisco != nil {
		return fmt.Errorf("%w: base: %v; disco: %v", ErrSinSnapshot, errBase, errDisco)
	}
	c.activar(ctx, snap, OrigenDisco, leido.Encabezado.GeneradoEn, leido.ExcedeAntiguedad)
	nivel := slog.LevelWarn
	if leido.ExcedeAntiguedad {
		nivel = slog.LevelError // A43: la anulación operativa queda registrada
	}
	obs.Evento(ctx, c.log, nivel, obs.EvArranque, "arranque en modo degradado desde disco",
		obs.Comunes{VersionSnapshot: snap.Version},
		slog.String("origen", OrigenDisco), slog.Int64("antiguedad_ns", int64(leido.Antiguedad)),
		slog.Bool("antiguedad_anulada", leido.ExcedeAntiguedad))
	return nil
}

// Recargar lee el catálogo y, si cambió o si es forzada, construye una
// generación nueva en el orden de A23: candidato → validación →
// inicialización de conectores → reemplazo atómico → liberación de la
// anterior. Un candidato inválido se rechaza íntegro y la generación vigente
// sigue sirviendo.
func (c *Ciclo) Recargar(ctx context.Context, forzada bool) ResultadoRecarga {
	c.mu.Lock()
	defer c.mu.Unlock()
	inicio := time.Now()
	actual := c.vigente.Load()
	var vAnterior int64
	if actual != nil {
		vAnterior = actual.Snapshot.Version
	}
	res := ResultadoRecarga{Instante: c.op.Ahora(), VersionAnterior: vAnterior}

	if !forzada && actual != nil && c.origen() == OrigenBase {
		v, err := c.lector.Version(ctx)
		if err != nil {
			res.Resultado, res.Motivo = "fallida", err.Error()
			return c.cerrarRecarga(ctx, res, inicio)
		}
		if v == actual.Snapshot.VersionCatalogo {
			res.Resultado, res.VersionNueva = "sin_cambios", v
			return res // no se registra: es el caso normal del polling
		}
	}

	cat, err := c.lector.Leer(ctx)
	if err != nil {
		res.Resultado, res.Motivo = "fallida", err.Error()
		return c.cerrarRecarga(ctx, res, inicio)
	}
	res.VersionNueva = cat.VersionCatalogo
	snap, err := snapshot.Construir(cat)
	if err != nil {
		c.registrarRechazo(vAnterior, cat.VersionCatalogo, err)
		res.Resultado, res.Motivo = "rechazada", err.Error()
		var inv *snapshot.ErrCatalogoInvalido
		if errors.As(err, &inv) {
			res.Violaciones = inv.Violaciones
		}
		return c.cerrarRecarga(ctx, res, inicio)
	}
	anterior := c.activar(ctx, snap, OrigenBase, c.op.Ahora(), false)
	if anterior != nil {
		go c.gestor.Liberar(anterior.Fuentes) // A24: drenaje fuera del camino de la recarga
	}
	c.persistir(snap)
	res.Resultado = "aplicada"
	return c.cerrarRecarga(ctx, res, inicio)
}

func (c *Ciclo) cerrarRecarga(ctx context.Context, res ResultadoRecarga, inicio time.Time) ResultadoRecarga {
	nivel := slog.LevelInfo
	if res.Resultado != "aplicada" {
		nivel = slog.LevelError // A32: recarga rechazada es ERROR
	}
	attrs := []slog.Attr{
		slog.Int64("version_anterior", res.VersionAnterior), slog.Int64("version_nueva", res.VersionNueva),
		slog.String("resultado", res.Resultado), slog.Int64("duracion_ns", int64(time.Since(inicio))),
	}
	if res.Motivo != "" {
		attrs = append(attrs, slog.String("motivo_rechazo", obs.Truncar(res.Motivo)))
	}
	v := res.VersionAnterior
	if res.Resultado == "aplicada" {
		v = res.VersionNueva
	}
	obs.Evento(ctx, c.log, nivel, obs.EvRecargaSnapshot, "recarga de snapshot", obs.Comunes{VersionSnapshot: v}, attrs...)
	c.estadoMu.Lock()
	r := res
	c.estado.UltimaRecarga = &r
	c.estadoMu.Unlock()
	if c.AlRecargar != nil {
		c.AlRecargar(res.Resultado)
	}
	return res
}

func (c *Ciclo) registrarRechazo(vAnterior, vNueva int64, err error) {
	r := &ResultadoRecarga{Instante: c.op.Ahora(), Resultado: "rechazada", VersionAnterior: vAnterior, VersionNueva: vNueva, Motivo: err.Error()}
	var inv *snapshot.ErrCatalogoInvalido
	if errors.As(err, &inv) {
		r.Violaciones = inv.Violaciones
	}
	c.estadoMu.Lock()
	c.estado.UltimoRechazo = r // A44 §2: una recarga rechazada no queda en silencio
	c.estadoMu.Unlock()
}

// activar inicializa los conectores del snapshot (antes del reemplazo, A23)
// y pone la generación en servicio. Devuelve la anterior.
func (c *Ciclo) activar(ctx context.Context, snap *snapshot.Snapshot, origen string, generadoEn time.Time, anulada bool) *Generacion {
	conj := c.gestor.Construir(ctx, snap)
	g := &Generacion{Snapshot: snap, Fuentes: conj}
	c.gestor.Activar(conj)
	anterior := c.vigente.Swap(g)
	c.estadoMu.Lock()
	c.estado.Origen = origen
	c.estado.VersionSnapshot = snap.Version
	c.estado.VersionCatalogo = snap.VersionCatalogo
	c.estado.GeneradoEn = generadoEn
	c.estado.AntiguedadAnulada = anulada
	c.estadoMu.Unlock()
	if c.AlActivar != nil {
		c.AlActivar(g)
	}
	return anterior
}

func (c *Ciclo) persistir(snap *snapshot.Snapshot) {
	if c.op.RutaSnapshot == "" {
		return
	}
	if err := snapshot.Persistir(c.op.RutaSnapshot, snap, c.op.Ahora()); err != nil {
		// No invalida el snapshot aceptado; sí deja sin cobertura el
		// arranque degradado, por eso es ERROR.
		c.log.Error("no se pudo persistir el snapshot", "evento", "persistencia_snapshot",
			"version_snapshot", snap.Version, "detalle", obs.Truncar(err.Error()))
	}
}

func (c *Ciclo) origen() string {
	c.estadoMu.Lock()
	defer c.estadoMu.Unlock()
	return c.estado.Origen
}

// Estado devuelve una copia del estado del ciclo con el de las fuentes.
func (c *Ciclo) Estado() Estado {
	c.estadoMu.Lock()
	e := c.estado
	c.estadoMu.Unlock()
	e.Fuentes = c.gestor.Estados()
	return e
}

// Sondear consulta la versión del catálogo cada IntervaloPolling hasta que
// ctx se cancele (A43 §5). En modo degradado, cada ciclo intenta
// reconstruir desde la base.
func (c *Ciclo) Sondear(ctx context.Context) {
	t := time.NewTicker(c.op.IntervaloPolling)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.Recargar(ctx, c.origen() == OrigenDisco)
		}
	}
}

// Apagar libera la generación vigente con drenaje (A24).
func (c *Ciclo) Apagar() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gestor.Apagar()
}

// Reactivar es la operación administrativa por fuente (A21, A23). No altera
// el snapshot: reconstruye un único conector.
func (c *Ciclo) Reactivar(ctx context.Context, fuenteID int64) (fuentes.Estado, error) {
	return c.gestor.Reactivar(ctx, fuenteID)
}
