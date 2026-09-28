// Package fuentes gestiona el ciclo de vida de las instancias de conector:
// inicialización ansiosa en paralelo (A20), estados por fuente y reintento
// programado (A21), reconstrucción total en la recarga con el contador
// asociado a la fuente (A23) y liberación por drenaje (A24).
package fuentes

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"singularity/internal/contrato"
)

// Instancia envuelve un conector con el conteo de referencias de A24: cada
// solicitud que la toma lo incrementa y lo decrementa al concluir. El
// drenaje lo coordina el núcleo, de modo que ningún conector puede
// equivocarlo.
type Instancia struct {
	Conector contrato.Conector
	// nil si la construcción falló (tipo no registrado, secreto ausente):
	// la fuente existe en el snapshot pero no tiene conector utilizable.

	refs     atomic.Int64
	retirada atomic.Bool
	aviso    chan struct{} // señal de refs == 0 durante el drenaje
	liberar  sync.Once
}

func nuevaInstancia(c contrato.Conector) *Instancia {
	return &Instancia{Conector: c, aviso: make(chan struct{}, 1)}
}

// Tomar registra una referencia. Devuelve false si la instancia fue
// retirada (recarga, operación por fuente o apagado): la solicitud debe
// resolver de nuevo contra la generación vigente.
//
// El incremento precede a la lectura de retirada, y drenar escribe retirada
// antes de leer refs: o la solicitud ve la retirada, o el drenaje ve la
// referencia. Nunca ambos se pierden.
func (i *Instancia) Tomar() bool {
	i.refs.Add(1)
	if i.retirada.Load() {
		i.Soltar()
		return false
	}
	return true
}

// Soltar libera la referencia tomada.
func (i *Instancia) Soltar() {
	if i.refs.Add(-1) == 0 && i.retirada.Load() {
		select {
		case i.aviso <- struct{}{}:
		default:
		}
	}
}

// Referencias devuelve las solicitudes en curso sobre la instancia.
func (i *Instancia) Referencias() int64 { return i.refs.Load() }

// retirar impide nuevas referencias.
func (i *Instancia) retirar() { i.retirada.Store(true) }

// drenar espera a que no queden referencias o a que venza la ventana.
// Devuelve las referencias pendientes al vencer (0 si drenó).
func (i *Instancia) drenar(ctx context.Context, ventana time.Duration) int64 {
	i.retirar()
	limite := time.NewTimer(ventana)
	defer limite.Stop()
	for {
		if n := i.refs.Load(); n <= 0 {
			return 0
		}
		select {
		case <-i.aviso:
		case <-limite.C:
			return i.refs.Load()
		case <-ctx.Done():
			return i.refs.Load()
		}
	}
}

// cerrar invoca Liberar del conector una única vez (A24: idempotente).
func (i *Instancia) cerrar(ctx context.Context) error {
	var err error
	i.liberar.Do(func() {
		if i.Conector != nil {
			err = i.Conector.Liberar(ctx)
		}
	})
	return err
}
