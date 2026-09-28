// Package conectorfalso registra el tipo de conector "falso" para las pruebas
// del núcleo. Su comportamiento lo fija un escenario nombrado en
// detalles_conexion: {"escenario": "nombre"}. No se importa desde main.
package conectorfalso

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"singularity/internal/contrato"
)

// Tipo es el tipo_fuente del conector falso.
const Tipo = "falso"

// Escenario gobierna las instancias que lo nombran.
type Escenario struct {
	mu          sync.Mutex
	fallosInit  int                        // Inicializar falla estas veces
	nivel       contrato.NivelVerificacion // nivel al tener éxito
	bloqueo     chan struct{}              // Ejecutar espera su cierre
	politica    contrato.PoliticaFuente
	errEjecutar error
	respuesta   *contrato.Envelope

	Ejecuciones atomic.Int32 // llamadas a Ejecutar
	// UltimaSolicitud es la última contrato.Solicitud recibida.
	UltimaSolicitud atomic.Value

	Inits     atomic.Int32 // llamadas a Inicializar
	Liberados atomic.Int32 // llamadas efectivas a Liberar
	secuencia atomic.Int32
	// Detalles recibidos en el último Inicializar (secretos ya resueltos).
	UltimosDetalles atomic.Value
}

var escenarios sync.Map

// Nuevo registra un escenario y lo devuelve.
func Nuevo(nombre string) *Escenario {
	e := &Escenario{nivel: contrato.NivelDeclarado}
	escenarios.Store(nombre, e)
	return e
}

// FallarInit hace fallar las próximas n inicializaciones.
func (e *Escenario) FallarInit(n int) *Escenario {
	e.mu.Lock()
	e.fallosInit = n
	e.mu.Unlock()
	return e
}

// Nivel fija el nivel alcanzado al inicializar con éxito.
func (e *Escenario) Nivel(n contrato.NivelVerificacion) *Escenario {
	e.mu.Lock()
	e.nivel = n
	e.mu.Unlock()
	return e
}

// Politica fija la política informada (R6).
func (e *Escenario) Politica(p contrato.PoliticaFuente) *Escenario {
	e.mu.Lock()
	e.politica = p
	e.mu.Unlock()
	return e
}

// Bloquear hace que Ejecutar espere hasta Desbloquear.
func (e *Escenario) Bloquear() *Escenario {
	e.mu.Lock()
	e.bloqueo = make(chan struct{})
	e.mu.Unlock()
	return e
}

// Desbloquear libera las ejecuciones en espera.
func (e *Escenario) Desbloquear() {
	e.mu.Lock()
	if e.bloqueo != nil {
		close(e.bloqueo)
		e.bloqueo = nil
	}
	e.mu.Unlock()
}

// Responder fija el envelope que devuelve Ejecutar.
func (e *Escenario) Responder(env contrato.Envelope) *Escenario {
	e.mu.Lock()
	e.respuesta = &env
	e.mu.Unlock()
	return e
}

// ErrorEjecutar fija el error que devuelve Ejecutar (nil: éxito).
func (e *Escenario) ErrorEjecutar(err error) { e.mu.Lock(); e.errEjecutar = err; e.mu.Unlock() }

type conector struct {
	esc      *Escenario
	id       int32
	liberado atomic.Bool
}

func init() {
	contrato.Registrar(Tipo, func() contrato.Conector { return &conector{} })
}

func (c *conector) Inicializar(ctx context.Context, f contrato.DescriptorFuente) (contrato.NivelVerificacion, error) {
	var d struct {
		Escenario string `json:"escenario"`
	}
	if err := json.Unmarshal(f.Detalles, &d); err != nil {
		return "", err
	}
	v, ok := escenarios.Load(d.Escenario)
	if !ok {
		return "", fmt.Errorf("escenario %q no registrado", d.Escenario)
	}
	c.esc = v.(*Escenario)
	c.esc.Inits.Add(1)
	c.id = c.esc.secuencia.Add(1)
	c.esc.UltimosDetalles.Store(string(f.Detalles))
	c.esc.mu.Lock()
	defer c.esc.mu.Unlock()
	if c.esc.fallosInit > 0 {
		c.esc.fallosInit--
		return contrato.NivelBase, errors.New("verificación fallida (escenario)")
	}
	return c.esc.nivel, nil
}

func (c *conector) Ejecutar(ctx context.Context, s contrato.Solicitud) (contrato.Envelope, error) {
	c.esc.Ejecuciones.Add(1)
	c.esc.UltimaSolicitud.Store(s)
	g := contrato.GrabadorDe(ctx)
	g.InformarModo("falso")
	g.InformarIntentos(1)
	g.MarcarPreConexion()
	g.MarcarPostConexion()
	c.esc.mu.Lock()
	bloqueo, errEj, resp := c.esc.bloqueo, c.esc.errEjecutar, c.esc.respuesta
	c.esc.mu.Unlock()
	g.MarcarPreRuntime()
	if bloqueo != nil {
		select {
		case <-bloqueo:
		case <-ctx.Done():
			g.MarcarPostRuntime()
			return contrato.Envelope{}, c.TraducirError(ctx.Err())
		}
	}
	g.MarcarPostRuntime()
	if c.liberado.Load() {
		return contrato.Envelope{}, contrato.ErrFalloInterno(errors.New("ejecución sobre instancia liberada"))
	}
	if errEj != nil {
		return contrato.Envelope{}, c.TraducirError(errEj)
	}
	if resp != nil {
		return *resp, nil
	}
	return contrato.Envelope{
		CodigoHTTP: 200,
		Cabeceras:  map[string][]string{"Content-Type": {"application/json"}},
		Respuesta:  []byte(fmt.Sprintf(`{"instancia":%d}`, c.id)),
	}, nil
}

func (c *conector) TraducirError(err error) *contrato.ErrorGateway {
	var eg *contrato.ErrorGateway
	if errors.As(err, &eg) {
		return eg
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return contrato.ErrTiempoAgotado(err)
	}
	return contrato.ErrFalloServicio("FALSO", err)
}

func (c *conector) Liberar(context.Context) error {
	if c.liberado.CompareAndSwap(false, true) && c.esc != nil {
		c.esc.Liberados.Add(1)
	}
	return nil
}

func (c *conector) Politica() contrato.PoliticaFuente {
	if c.esc == nil {
		return contrato.PoliticaFuente{}
	}
	c.esc.mu.Lock()
	defer c.esc.mu.Unlock()
	return c.esc.politica
}

// Instancia devuelve el identificador de instancia de un envelope del
// conector falso.
func Instancia(env contrato.Envelope) int {
	var r struct{ Instancia int }
	_ = json.Unmarshal(env.Respuesta, &r)
	return r.Instancia
}

// Espera es un plazo corto para pruebas que esperan un efecto asíncrono.
const Espera = 2 * time.Second
