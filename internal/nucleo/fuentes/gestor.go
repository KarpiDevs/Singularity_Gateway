package fuentes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/snapshot"
	obs "singularity/internal/observabilidad"
)

// Estado de una fuente (A21).
type Estado string

const (
	Disponible   Estado = "DISPONIBLE"    // superó el método de prueba declarado
	NoValidado   Estado = "NO_VALIDADO"   // superó el nivel base, sin método declarado
	NoDisponible Estado = "NO_DISPONIBLE" // falló construcción o verificación; entra al reintento
	Inactivo     Estado = "INACTIVO"      // agotó los reintentos; solo reactivación manual
)

// Sirve indica si el estado admite tráfico.
func (e Estado) Sirve() bool { return e == Disponible || e == NoValidado }

// Clases de fallo registradas en el estado (A21: diagnóstico).
const (
	ClaseConstruccion = "construccion" // tipo sin conector, secreto ausente
	ClaseVerificacion = "verificacion" // nivel base o método declarado
	ClaseConexion     = "conexion"     // fallas consecutivas de adquisición (A41)
)

// FallasConexionParaDegradar: fallas consecutivas de adquisición antes de
// marcar la fuente NO_DISPONIBLE (A41).
const FallasConexionParaDegradar = 3

// ErrRetirada indica que la instancia de la generación leída fue retirada:
// la solicitud debe resolver de nuevo contra la generación vigente.
var ErrRetirada = errors.New("instancia retirada")

// estadoFuente pertenece a la fuente y no a la instancia: sobrevive a la
// reconstrucción de conectores (A23).
type estadoFuente struct {
	id     int64
	estado atomic.Value // Estado; se lee en caliente sin cerrojo

	mu             sync.Mutex
	nombre, tipo   string
	intentos       int
	claseFallo     string
	detalleFallo   string
	nivel          contrato.NivelVerificacion
	fallasConexion int
	politica       contrato.PoliticaFuente
	timer          *time.Timer
	epoca          uint64 // invalida resultados de reintentos en vuelo
}

func (e *estadoFuente) Estado() Estado {
	v, _ := e.estado.Load().(Estado)
	return v
}

// Ranura es la posición de una fuente en una generación. La instancia se
// reemplaza atómicamente en la operación por fuente y en el reintento.
type Ranura struct {
	Fuente *snapshot.Fuente
	est    *estadoFuente
	inst   atomic.Pointer[Instancia]
}

// Conjunto son las instancias de una generación del snapshot.
type Conjunto struct {
	g       *Gestor
	ranuras map[int64]*Ranura
	version int64
	ventana time.Duration // A24: mayor plazo del catálogo de esta generación
}

// Gestor sostiene el estado por fuente del proceso y la generación activa.
type Gestor struct {
	defectos contrato.PoliticaFuente
	secretos func(string) (string, bool)
	log      *slog.Logger

	ctx    context.Context // base de los reintentos; se cancela al apagar
	cancel context.CancelFunc

	// AlIntentarRecuperacion, si no es nil, recibe cada intento de
	// recuperación (contador de A29).
	AlIntentarRecuperacion func(fuenteID int64, exito bool)

	// Orden de cerrojos: g.mu antes que estadoFuente.mu, nunca al revés.
	mu      sync.Mutex
	estados map[int64]*estadoFuente
	actual  *Conjunto
	cerrado atomic.Bool
}

// Defectos del core (§7) para lo sobrescribible por fuente (R6).
var DefectosCore = contrato.PoliticaFuente{
	IntervaloRecuperacion: time.Minute,
	IntentosRecuperacion:  5,
	TiempoMaxVerificacion: 10 * time.Second,
	FactorCola:            2,
	RespuestaMaxBytes:     32 << 20,
}

// NuevoGestor crea el gestor. secretos resuelve referencias (A22).
func NuevoGestor(defectos contrato.PoliticaFuente, secretos func(string) (string, bool), log *slog.Logger) *Gestor {
	ctx, cancel := context.WithCancel(context.Background())
	return &Gestor{defectos: defectos, secretos: secretos, log: log, ctx: ctx, cancel: cancel, estados: map[int64]*estadoFuente{}}
}

func (g *Gestor) politicaEfectiva(p contrato.PoliticaFuente) contrato.PoliticaFuente {
	if p.IntervaloRecuperacion <= 0 {
		p.IntervaloRecuperacion = g.defectos.IntervaloRecuperacion
	}
	if p.IntentosRecuperacion <= 0 {
		p.IntentosRecuperacion = g.defectos.IntentosRecuperacion
	}
	if p.TiempoMaxVerificacion <= 0 {
		p.TiempoMaxVerificacion = g.defectos.TiempoMaxVerificacion
	}
	if p.FactorCola <= 0 {
		p.FactorCola = g.defectos.FactorCola
	}
	return p
}

type resultadoInit struct {
	inst       *Instancia
	nivel      contrato.NivelVerificacion
	politica   contrato.PoliticaFuente
	err        error
	clase      string
	referencia string
}

// inicializar ejecuta la inicialización completa de una fuente (A20, A22):
// resolución de secretos, construcción de la instancia y verificación. Se
// usa al arrancar, en la recarga, en el reintento y en la operación por
// fuente: siempre la inicialización completa (A21).
func (g *Gestor) inicializar(ctx context.Context, f *snapshot.Fuente, version int64) resultadoInit {
	inicio := time.Now()
	r := resultadoInit{}
	defer func() {
		nivel := slog.LevelInfo
		resultado := "exito"
		attrs := []slog.Attr{slog.String("nivel_alcanzado", string(r.nivel)), slog.Int64("duracion_ns", int64(time.Since(inicio)))}
		if r.err != nil {
			nivel, resultado = slog.LevelWarn, "fallo"
			attrs = append(attrs, slog.String("clase_fallo", r.clase), slog.String("detalle", obs.Truncar(r.err.Error())))
		}
		if r.referencia != "" {
			// A22: el nombre de la referencia, nunca su valor.
			attrs = append(attrs, slog.String("referencia_secreto", r.referencia))
		}
		attrs = append(attrs, slog.String("resultado", resultado))
		obs.Evento(ctx, g.log, nivel, obs.EvVerificacionFuente, "verificación de fuente",
			obs.Comunes{FuenteID: obs.ID(f.ID), VersionSnapshot: version}, attrs...)
	}()

	detalles, _, err := snapshot.ResolverSecretos(f.Detalles, g.secretos)
	if err != nil {
		var noRes snapshot.ErrSecretoNoResuelto
		var fuera snapshot.ErrSecretoFueraDeEspacio
		switch {
		case errors.As(err, &noRes):
			r.referencia = noRes.Referencia
		case errors.As(err, &fuera):
			r.referencia = fuera.Referencia
		}
		r.err, r.clase = err, ClaseConstruccion
		r.inst = nuevaInstancia(nil)
		return r
	}
	c, err := contrato.Nuevo(f.Tipo)
	if err != nil {
		r.err, r.clase = err, ClaseConstruccion
		r.inst = nuevaInstancia(nil)
		return r
	}
	r.inst = nuevaInstancia(c)
	desc := contrato.DescriptorFuente{
		ID: f.ID, Tipo: f.Tipo, Nombre: f.Nombre, Descripcion: f.Descripcion, Estado: f.Estado,
		Detalles: detalles, Defectos: g.defectos,
	}
	// R6: el conector aplica su propio tiempo máximo de verificación.
	r.nivel, r.err = c.Inicializar(ctx, desc)
	if ip, ok := c.(contrato.InformantePolitica); ok {
		r.politica = ip.Politica()
	}
	if r.err != nil {
		r.clase = ClaseVerificacion
	}
	return r
}

// Construir crea las instancias de una generación e inicializa sus fuentes
// en paralelo (A20): el arranque insume el tiempo de la más lenta. Una
// fuente que falla no impide el resto (A21). Las fuentes INACTIVO se
// construyen sin inicializar: publicar no las reactiva (A23).
func (g *Gestor) Construir(ctx context.Context, s *snapshot.Snapshot) *Conjunto {
	c := &Conjunto{g: g, ranuras: map[int64]*Ranura{}, version: s.Version, ventana: s.PlazoMaximo}
	var wg sync.WaitGroup
	for _, f := range s.Fuentes {
		if f.Estado != "PUBLICADO" {
			continue
		}
		r := &Ranura{Fuente: f, est: g.estadoPara(f)}
		c.ranuras[f.ID] = r
		if r.est.Estado() == Inactivo {
			inst := nuevaInstancia(nil)
			if con, err := contrato.Nuevo(f.Tipo); err == nil {
				inst = nuevaInstancia(con)
			}
			r.inst.Store(inst)
			continue
		}
		wg.Go(func() {
			res := g.inicializar(ctx, f, s.Version)
			r.inst.Store(res.inst)
			g.aplicarResultado(r.est, res, "inicializacion", s.Version)
		})
	}
	wg.Wait()
	return c
}

func (g *Gestor) estadoPara(f *snapshot.Fuente) *estadoFuente {
	g.mu.Lock()
	defer g.mu.Unlock()
	e := g.estados[f.ID]
	if e == nil {
		e = &estadoFuente{id: f.ID}
		g.estados[f.ID] = e
	}
	e.mu.Lock()
	e.nombre, e.tipo = f.Nombre, f.Tipo
	e.mu.Unlock()
	return e
}

// aplicarResultado actualiza el estado de la fuente tras una inicialización.
// Devuelve true si la fuente quedó sirviendo.
func (g *Gestor) aplicarResultado(e *estadoFuente, r resultadoInit, motivo string, version int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.politica = g.politicaEfectiva(r.politica)
	if r.err == nil {
		nuevo := NoValidado
		if r.nivel == contrato.NivelDeclarado {
			nuevo = Disponible
		}
		e.intentos = 0 // A23: un intento exitoso restablece el contador
		e.fallasConexion = 0
		e.claseFallo, e.detalleFallo, e.nivel = "", "", r.nivel
		g.transicion(e, nuevo, motivo, version)
		return true
	}
	e.claseFallo, e.detalleFallo, e.nivel = r.clase, obs.Truncar(r.err.Error()), r.nivel
	g.transicion(e, NoDisponible, motivo+":"+r.clase, version)
	return false
}

// transicion registra y aplica un cambio de estado (A21). Requiere e.mu.
func (g *Gestor) transicion(e *estadoFuente, nuevo Estado, motivo string, version int64) {
	anterior := e.Estado()
	e.estado.Store(nuevo)
	if anterior == nuevo {
		return
	}
	nivel := slog.LevelInfo
	if !nuevo.Sirve() {
		nivel = slog.LevelWarn
	}
	obs.Evento(context.Background(), g.log, nivel, obs.EvTransicionEstadoFuente, "transición de estado de fuente",
		obs.Comunes{FuenteID: obs.ID(e.id), VersionSnapshot: version},
		slog.String("estado_anterior", string(anterior)), slog.String("estado_nuevo", string(nuevo)),
		slog.String("motivo", motivo), slog.Int("intento", e.intentos))
}

// Activar pone en servicio el conjunto y devuelve el anterior para su
// liberación (A23, pasos 4–5). Descarta el estado de las fuentes ausentes y
// programa el reintento de las que quedaron NO_DISPONIBLE.
func (g *Gestor) Activar(c *Conjunto) (anterior *Conjunto) {
	g.mu.Lock()
	defer g.mu.Unlock()
	anterior, g.actual = g.actual, c
	for id, e := range g.estados {
		if _, sigue := c.ranuras[id]; !sigue {
			e.mu.Lock()
			if e.timer != nil {
				e.timer.Stop()
			}
			e.epoca++
			e.mu.Unlock()
			delete(g.estados, id) // A23: se descarta con el resto de su estado
		}
	}
	for _, r := range c.ranuras {
		r.est.mu.Lock()
		if r.est.Estado() == NoDisponible && r.est.timer == nil {
			g.programar(r.est)
		}
		r.est.mu.Unlock()
	}
	return anterior
}

// programar agenda el próximo reintento (A21). Requiere e.mu.
func (g *Gestor) programar(e *estadoFuente) {
	if g.cerrado.Load() {
		return
	}
	epoca := e.epoca
	e.timer = time.AfterFunc(e.politica.IntervaloRecuperacion, func() { g.reintentar(e.id, epoca) })
}

// reintentar ejecuta un intento de recuperación sobre la generación activa.
// Opera solo sobre fuentes NO_DISPONIBLE (A21).
func (g *Gestor) reintentar(id int64, epoca uint64) {
	g.mu.Lock()
	c, e := g.actual, g.estados[id]
	g.mu.Unlock()
	if g.cerrado.Load() || c == nil || e == nil {
		return
	}
	r := c.ranuras[id]
	if r == nil {
		return
	}
	e.mu.Lock()
	e.timer = nil
	if e.epoca != epoca || e.Estado() != NoDisponible {
		e.mu.Unlock()
		return
	}
	if e.intentos >= e.politica.IntentosRecuperacion {
		g.transicion(e, Inactivo, "reintentos_agotados", c.version)
		e.mu.Unlock()
		return
	}
	e.intentos++
	e.mu.Unlock()

	res := g.inicializar(g.ctx, r.Fuente, c.version)
	if g.AlIntentarRecuperacion != nil {
		g.AlIntentarRecuperacion(id, res.err == nil)
	}

	g.mu.Lock()
	vigente := g.actual == c && !g.cerrado.Load()
	g.mu.Unlock()
	e.mu.Lock()
	if !vigente || e.epoca != epoca {
		e.mu.Unlock()
		go res.inst.cerrar(context.Background())
		return
	}
	e.mu.Unlock()
	if g.aplicarResultado(e, res, "reintento", c.version) {
		anterior := r.inst.Swap(res.inst)
		go g.liberarInstancia(anterior, c.ventana, id, c.version)
		return
	}
	go res.inst.cerrar(context.Background())
	e.mu.Lock()
	if e.intentos >= e.politica.IntentosRecuperacion {
		g.transicion(e, Inactivo, "reintentos_agotados", c.version)
	} else {
		g.programar(e)
	}
	e.mu.Unlock()
}

// Reactivar es la operación administrativa por fuente (A21, A23):
// reconstruye el conector a partir del catálogo vigente, restablece el
// contador y ejecuta la inicialización completa, cualquiera sea el estado.
func (g *Gestor) Reactivar(ctx context.Context, id int64) (Estado, error) {
	g.mu.Lock()
	c := g.actual
	g.mu.Unlock()
	if c == nil {
		return "", errors.New("sin generación activa")
	}
	r := c.ranuras[id]
	if r == nil {
		return "", fmt.Errorf("la fuente %d no está en el snapshot vigente", id)
	}
	e := r.est
	e.mu.Lock()
	e.epoca++
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	e.intentos = 0
	e.mu.Unlock()

	res := g.inicializar(ctx, r.Fuente, c.version)
	if g.aplicarResultado(e, res, "reactivacion_manual", c.version) {
		anterior := r.inst.Swap(res.inst)
		go g.liberarInstancia(anterior, c.ventana, id, c.version)
		return e.Estado(), nil
	}
	// La instancia fallida reemplaza a la anterior: la fuente no sirve de
	// todos modos y así la configuración nueva queda aplicada.
	anterior := r.inst.Swap(res.inst)
	go g.liberarInstancia(anterior, c.ventana, id, c.version)
	e.mu.Lock()
	g.programar(e)
	e.mu.Unlock()
	return e.Estado(), res.err
}

// Tomar obtiene la instancia de la fuente para una solicitud. Una fuente
// que no sirve responde por cortocircuito, sin intentar reconectar (A21).
func (c *Conjunto) Tomar(id int64) (*Instancia, error) {
	r := c.ranuras[id]
	if r == nil {
		return nil, contrato.ErrFuenteNoDisponible(fmt.Errorf("fuente %d sin ranura", id))
	}
	if est := r.est.Estado(); !est.Sirve() {
		return nil, contrato.ErrFuenteNoDisponible(fmt.Errorf("fuente %d en estado %s", id, est))
	}
	inst := r.inst.Load()
	if inst == nil || inst.Conector == nil {
		return nil, contrato.ErrFuenteNoDisponible(fmt.Errorf("fuente %d sin conector", id))
	}
	if !inst.Tomar() {
		return nil, ErrRetirada
	}
	return inst, nil
}

// RegistrarResultado aplica A41: tres fallas consecutivas de adquisición
// (FUENTE_NO_DISPONIBLE) degradan la fuente; las fallas de ejecución no
// alteran el estado —el motor respondió— y restablecen la racha. D2: la
// pérdida de una conexión ya adquirida (502 con ConexionPerdida) cuenta
// como falla de conexión aunque no cambie el código de respuesta.
func (c *Conjunto) RegistrarResultado(id int64, err error) {
	r := c.ranuras[id]
	if r == nil {
		return
	}
	e := r.est
	var eg *contrato.ErrorGateway
	errors.As(err, &eg)
	switch {
	case eg != nil && (eg.Codigo == contrato.FuenteNoDisponible || eg.ConexionPerdida):
		e.mu.Lock()
		e.fallasConexion++
		degradar := e.fallasConexion >= FallasConexionParaDegradar && e.Estado().Sirve()
		if degradar {
			e.claseFallo, e.detalleFallo = ClaseConexion, obs.Truncar(err.Error())
			c.g.transicion(e, NoDisponible, "fallas_de_conexion", c.version)
		}
		e.mu.Unlock()
		if !degradar {
			return
		}
		c.g.mu.Lock()
		vigente := c.g.actual == c
		c.g.mu.Unlock()
		if vigente {
			e.mu.Lock()
			if e.timer == nil && e.Estado() == NoDisponible {
				c.g.programar(e)
			}
			e.mu.Unlock()
		}
	case eg != nil && (eg.Codigo == contrato.Saturacion || eg.Codigo == contrato.TiempoAgotado):
		// Ni conexión fallida ni prueba de conexión: no altera la racha.
	default:
		e.mu.Lock()
		e.fallasConexion = 0
		e.mu.Unlock()
	}
}

// Version es la versión del snapshot de la generación.
func (c *Conjunto) Version() int64 { return c.version }

// Liberar drena y cierra todas las instancias de un conjunto retirado, en
// paralelo (A24): el tiempo total es el de la más lenta.
func (g *Gestor) Liberar(c *Conjunto) {
	if c == nil {
		return
	}
	var wg sync.WaitGroup
	for id, r := range c.ranuras {
		wg.Go(func() { g.liberarInstancia(r.inst.Load(), c.ventana, id, c.version) })
	}
	wg.Wait()
}

func (g *Gestor) liberarInstancia(i *Instancia, ventana time.Duration, fuenteID, version int64) {
	if i == nil {
		return
	}
	if pendientes := i.drenar(context.Background(), ventana); pendientes > 0 {
		// A24: alguna operación no honra su cancelación; es un defecto.
		obs.Evento(context.Background(), g.log, slog.LevelError, obs.EvCierreForzadoConector, "cierre forzado de conector",
			obs.Comunes{FuenteID: obs.ID(fuenteID), VersionSnapshot: version},
			slog.Int64("referencias_pendientes", pendientes), slog.Int64("ventana_ns", int64(ventana)))
	}
	if err := i.cerrar(context.Background()); err != nil {
		g.log.Warn("error al liberar conector", "evento", "liberar_conector", "fuente_id", obs.ID(fuenteID), "detalle", obs.Truncar(err.Error()))
	}
}

// Apagar rechaza nuevas solicitudes, detiene los reintentos y libera la
// generación activa con drenaje (A24: el rechazo explícito es propio del
// apagado).
func (g *Gestor) Apagar() {
	g.mu.Lock()
	g.cerrado.Store(true)
	c := g.actual
	for _, e := range g.estados {
		e.mu.Lock()
		if e.timer != nil {
			e.timer.Stop()
		}
		e.epoca++
		e.mu.Unlock()
	}
	g.mu.Unlock()
	g.cancel()
	g.Liberar(c)
}

// OcupacionFuente es la ocupación del pool de una fuente de la generación
// activa, para las métricas de saturación (A29).
type OcupacionFuente struct {
	ID int64
	contrato.Ocupacion
}

// Ocupaciones devuelve la ocupación de las fuentes cuyo conector la informa.
func (g *Gestor) Ocupaciones() []OcupacionFuente {
	g.mu.Lock()
	c := g.actual
	g.mu.Unlock()
	if c == nil {
		return nil
	}
	var out []OcupacionFuente
	for id, r := range c.ranuras {
		if i := r.inst.Load(); i != nil {
			if io, ok := i.Conector.(contrato.InformanteOcupacion); ok {
				out = append(out, OcupacionFuente{ID: id, Ocupacion: io.Ocupacion()})
			}
		}
	}
	return out
}

// InfoFuente es el estado expuesto en el punto de verificación (A21, A42).
type InfoFuente struct {
	ID           int64  `json:"fuente_id"`
	Nombre       string `json:"nombre"`
	Tipo         string `json:"tipo_conexion"`
	Estado       Estado `json:"estado"`
	Nivel        string `json:"nivel_verificacion,omitempty"`
	Intentos     int    `json:"intentos"`
	ClaseFallo   string `json:"clase_fallo,omitempty"`
	DetalleFallo string `json:"detalle_fallo,omitempty"`
	Referencias  int64  `json:"referencias"`
}

// Estados devuelve el estado de las fuentes de la generación activa.
func (g *Gestor) Estados() []InfoFuente {
	g.mu.Lock()
	c := g.actual
	g.mu.Unlock()
	if c == nil {
		return nil
	}
	out := make([]InfoFuente, 0, len(c.ranuras))
	for id, r := range c.ranuras {
		e := r.est
		e.mu.Lock()
		info := InfoFuente{ID: id, Nombre: e.nombre, Tipo: e.tipo, Estado: e.Estado(), Nivel: string(e.nivel),
			Intentos: e.intentos, ClaseFallo: e.claseFallo, DetalleFallo: e.detalleFallo}
		e.mu.Unlock()
		if i := r.inst.Load(); i != nil {
			info.Referencias = i.Referencias()
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
