package contrato

import (
	"context"
	"sync"
	"time"
)

// Grabador recibe las cuatro marcas de A28 y los datos de la invocación que
// solo el conector conoce. Viaja en el contexto de la petición: el núcleo lo
// crea y lo lee; el conector marca.
//
// Las marcas usan time.Now(), que en Go lleva lectura de reloj monótono; las
// restas usan esa lectura, así que un ajuste de NTP no produce duraciones
// negativas (Bloque A.6).
//
// Un *Grabador nulo es inerte: todos sus métodos son no-ops. Un conector
// invocado sin grabador en el contexto (verificación de A20, tests) no
// necesita comprobarlo.
type Grabador struct {
	mu sync.Mutex

	preConexion, postConexion time.Time // adquisición de conexión, cola de A27 incluida
	preRuntime, postRuntime   time.Time // execute hasta la devolución del control
	adquisicionRechazada      bool      // SATURACION o falla de conexión: sin runtime

	modoInvocacion  string // R4: lo informa el conector (A41)
	intentos        int    // A38
	profundidadCola int    // A29: atributo del span adquisicion_conexion
	colaInformada   bool
}

// NuevoGrabador crea un grabador vacío.
func NuevoGrabador() *Grabador { return &Grabador{} }

type claveGrabador struct{}

// ConGrabador devuelve un contexto que transporta g.
func ConGrabador(ctx context.Context, g *Grabador) context.Context {
	return context.WithValue(ctx, claveGrabador{}, g)
}

// GrabadorDe devuelve el grabador del contexto, o nil (inerte) si no hay.
func GrabadorDe(ctx context.Context) *Grabador {
	g, _ := ctx.Value(claveGrabador{}).(*Grabador)
	return g
}

func (g *Grabador) marcar(t *time.Time) {
	if g == nil {
		return
	}
	ahora := time.Now()
	g.mu.Lock()
	*t = ahora
	g.mu.Unlock()
}

// MarcarPreConexion: antes de solicitar la conexión al pool (A28).
func (g *Grabador) MarcarPreConexion() {
	if g != nil {
		g.marcar(&g.preConexion)
	}
}

// MarcarPostConexion: conexión obtenida (A28).
func (g *Grabador) MarcarPostConexion() {
	if g != nil {
		g.marcar(&g.postConexion)
	}
}

// MarcarRechazoConexion cierra la adquisición sin conexión: rechazo por
// SATURACION (A27) o falla de conexión. No habrá runtime (A28).
func (g *Grabador) MarcarRechazoConexion() {
	if g == nil {
		return
	}
	g.marcar(&g.postConexion)
	g.mu.Lock()
	g.adquisicionRechazada = true
	g.mu.Unlock()
}

// MarcarPreRuntime: parámetros enlazados, inmediatamente antes de entregar la
// invocación al driver (A28).
func (g *Grabador) MarcarPreRuntime() {
	if g != nil {
		g.marcar(&g.preRuntime)
	}
}

// MarcarPostRuntime: inmediatamente después de que el driver devuelve el
// control (A28). En HTTP, con el cuerpo leído por completo.
func (g *Grabador) MarcarPostRuntime() {
	if g != nil {
		g.marcar(&g.postRuntime)
	}
}

// InformarModo registra el modo de invocación de la fuente (R4, A41).
func (g *Grabador) InformarModo(modo string) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.modoInvocacion = modo
	g.mu.Unlock()
}

// InformarIntentos registra la cantidad de intentos de conexión (A38).
func (g *Grabador) InformarIntentos(n int) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.intentos = n
	g.mu.Unlock()
}

// InformarProfundidadCola registra la profundidad de cola al ingresar (A29).
func (g *Grabador) InformarProfundidadCola(n int) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.profundidadCola, g.colaInformada = n, true
	g.mu.Unlock()
}

// Descomposicion es el resultado de A28 para una petición.
type Descomposicion struct {
	Total         time.Duration
	GatewayPropio time.Duration // total − runtime − adquisición, por petición
	Runtime       time.Duration
	Adquisicion   time.Duration

	// HuboRuntime y HuboAdquisicion distinguen un segmento inexistente de
	// uno de duración cero: el inexistente se omite, no se registra como
	// cero (A28, A32).
	HuboRuntime     bool
	HuboAdquisicion bool
	// AdquisicionRechazada: la adquisición terminó sin conexión (SATURACION
	// o falla de conexión).
	AdquisicionRechazada bool

	ModoInvocacion  string
	Intentos        int
	ProfundidadCola int
	ColaInformada   bool
}

// Descomponer calcula la descomposición a partir del total medido por el
// núcleo. Ningún segmento resulta negativo: marcas faltantes o fuera de
// orden anulan el segmento, y el gateway propio se acota a cero.
func (g *Grabador) Descomponer(total time.Duration) Descomposicion {
	d := Descomposicion{Total: max(total, 0), GatewayPropio: max(total, 0)}
	if g == nil {
		return d
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	d.ModoInvocacion = g.modoInvocacion
	d.Intentos = g.intentos
	d.ProfundidadCola, d.ColaInformada = g.profundidadCola, g.colaInformada
	d.AdquisicionRechazada = g.adquisicionRechazada

	if !g.preConexion.IsZero() && !g.postConexion.IsZero() && !g.postConexion.Before(g.preConexion) {
		d.HuboAdquisicion = true
		d.Adquisicion = g.postConexion.Sub(g.preConexion)
	}
	// A28: un rechazo por saturación no genera runtime aunque se hayan
	// tomado marcas por error.
	if !g.adquisicionRechazada && !g.preRuntime.IsZero() && !g.postRuntime.IsZero() && !g.postRuntime.Before(g.preRuntime) {
		d.HuboRuntime = true
		d.Runtime = g.postRuntime.Sub(g.preRuntime)
	}
	d.GatewayPropio = max(d.Total-d.Runtime-d.Adquisicion, 0)
	return d
}

// Marcas son las lecturas de reloj de A28. Llevan también reloj de pared, de
// modo que el núcleo arma con ellas los spans adquisicion_conexion y runtime
// (A29) sin que el conector conozca la biblioteca de trazas.
type Marcas struct {
	PreConexion, PostConexion time.Time
	PreRuntime, PostRuntime   time.Time
}

// Marcas devuelve una copia de las marcas tomadas.
func (g *Grabador) Marcas() Marcas {
	if g == nil {
		return Marcas{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return Marcas{g.preConexion, g.postConexion, g.preRuntime, g.postRuntime}
}
