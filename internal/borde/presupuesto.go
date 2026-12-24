package borde

import "sync"

// Presupuesto acota los bytes de cuerpo entrante en vuelo en el proceso
// (D1, Release 3). A42 §4 limita cada cuerpo, no la suma: con cuerpos
// grandes concurrentes el proceso se quedaba sin memoria antes de que la
// cola por fuente (A27) interviniera, porque el cuerpo se lee antes de
// llegar a ella. La reserva se toma en el borde, antes de leer, y se
// devuelve al terminar la petición. No espera: si no alcanza, se rechaza.
type Presupuesto struct {
	mu         sync.Mutex
	max, usado int64
}

// NuevoPresupuesto crea un presupuesto de max bytes. max <= 0 lo deshabilita.
func NuevoPresupuesto(max int64) *Presupuesto {
	if max <= 0 {
		return nil
	}
	return &Presupuesto{max: max}
}

// Reservar intenta tomar n bytes. Devuelve false si no hay lugar.
func (p *Presupuesto) Reservar(n int64) bool {
	if p == nil || n <= 0 {
		return true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.usado+n > p.max {
		return false
	}
	p.usado += n
	return true
}

// Liberar devuelve n bytes reservados.
func (p *Presupuesto) Liberar(n int64) {
	if p == nil || n <= 0 {
		return
	}
	p.mu.Lock()
	p.usado -= n
	p.mu.Unlock()
}

// Usado devuelve los bytes reservados en este momento.
func (p *Presupuesto) Usado() int64 {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.usado
}

// reserva es lo que una petición toma del presupuesto: el Content-Length
// declarado o, sin él (chunked), el límite de cuerpo, que es lo máximo que
// el lector acotado va a dejar pasar. Sin cuerpo no reserva.
func reserva(contentLength, cuerpoMax int64) int64 {
	switch {
	case contentLength > 0:
		return contentLength
	case contentLength < 0:
		return cuerpoMax
	}
	return 0
}
