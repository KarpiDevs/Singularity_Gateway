// Package cuotas implementa el rate limiting de A34: ventana deslizante con
// contador aproximado, ventana fija de un minuto, estado por par
// (consumidor_id, service_id), local a la réplica.
package cuotas

import (
	"context"
	"hash/maphash"
	"math"
	"sync"
	"time"
)

// Ventana es fija para todo el gateway y no sobrescribible (A34, §7).
const Ventana = time.Minute

// Desalojo: un par sin uso durante dos ventanas tiene ambos contadores en
// cero; se elimina sin alterar el comportamiento (A34).
const Desalojo = 2 * Ventana

const fragmentos = 64

type clave struct{ consumidor, servicio int64 }

type contador struct {
	ventana  int64 // índice de la ventana actual (minutos desde la época)
	actual   int64
	anterior int64
	ultimo   time.Time
}

type fragmento struct {
	mu    sync.Mutex
	pares map[clave]*contador
}

// Limitador sostiene los contadores. Particionado en fragmentos con cerrojo
// propio: un cerrojo global sería cuello de botella bajo la concurrencia que
// mide A7 (A34).
type Limitador struct {
	semilla maphash.Seed
	frags   [fragmentos]fragmento
	ahora   func() time.Time
}

// Nuevo crea el limitador. ahora permite fijar el reloj en pruebas.
func Nuevo(ahora func() time.Time) *Limitador {
	if ahora == nil {
		ahora = time.Now
	}
	l := &Limitador{semilla: maphash.MakeSeed(), ahora: ahora}
	for i := range l.frags {
		l.frags[i].pares = map[clave]*contador{}
	}
	return l
}

func (l *Limitador) fragmentoDe(k clave) *fragmento {
	var h maphash.Hash
	h.SetSeed(l.semilla)
	var b [16]byte
	for i := 0; i < 8; i++ {
		b[i] = byte(k.consumidor >> (8 * i))
		b[8+i] = byte(k.servicio >> (8 * i))
	}
	h.Write(b[:])
	return &l.frags[h.Sum64()%fragmentos]
}

// Permitir decide si la petición entra. cuota es el límite por minuto y por
// réplica ya resuelto (la del par reemplaza a la del servicio); 0 significa
// sin cuota. Una petición rechazada no incrementa el contador. Si rechaza,
// devuelve la espera sugerida para Retry-After (A34).
func (l *Limitador) Permitir(consumidor, servicio int64, cuota int) (bool, time.Duration) {
	if cuota <= 0 {
		return true, 0
	}
	ahora := l.ahora()
	k := clave{consumidor, servicio}
	f := l.fragmentoDe(k)
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.pares[k]
	if c == nil {
		c = &contador{}
		f.pares[k] = c
	}
	indice, transcurrido := posicion(ahora)
	rotar(c, indice)
	c.ultimo = ahora

	peso := 1 - float64(transcurrido)/float64(Ventana)
	estimacion := float64(c.anterior)*peso + float64(c.actual)
	if estimacion+1 > float64(cuota) {
		return false, espera(c, cuota, transcurrido)
	}
	c.actual++
	return true, 0
}

// posicion devuelve el índice de la ventana y lo transcurrido dentro de ella.
func posicion(t time.Time) (int64, time.Duration) {
	ns := t.UnixNano()
	return ns / int64(Ventana), time.Duration(ns % int64(Ventana))
}

func rotar(c *contador, indice int64) {
	switch {
	case indice == c.ventana:
	case indice == c.ventana+1:
		c.anterior, c.actual = c.actual, 0
	default:
		c.anterior, c.actual = 0, 0
	}
	c.ventana = indice
}

// espera despeja el instante en que la estimación desciende por debajo de la
// cuota, bajo el mismo supuesto de reparto uniforme; se redondea hacia arriba
// al escribir la cabecera (A34).
func espera(c *contador, cuota int, transcurrido time.Duration) time.Duration {
	v := float64(Ventana)
	e := float64(transcurrido)
	q := float64(cuota)
	// Se necesita estimación + 1 <= cuota: margen para una petición más.
	lim := q - 1
	if float64(c.actual) > lim {
		// Recién en la ventana siguiente, cuando actual pasa a anterior:
		// actual*(1 - t'/V) <= lim  =>  t' >= V*(1 - lim/actual).
		resto := v - e
		tp := v * (1 - lim/float64(c.actual))
		return time.Duration(math.Ceil(resto + math.Max(tp, 0)))
	}
	if c.anterior == 0 {
		return time.Second
	}
	// anterior*(1 - (e+t)/V) + actual <= lim  =>  t >= V*(1 - (lim-actual)/anterior) - e.
	t := v*(1-(lim-float64(c.actual))/float64(c.anterior)) - e
	return time.Duration(math.Ceil(math.Max(t, float64(time.Second))))
}

// Desalojar elimina los pares sin uso durante Desalojo.
func (l *Limitador) Desalojar() int {
	limite := l.ahora().Add(-Desalojo)
	n := 0
	for i := range l.frags {
		f := &l.frags[i]
		f.mu.Lock()
		for k, c := range f.pares {
			if !c.ultimo.After(limite) {
				delete(f.pares, k)
				n++
			}
		}
		f.mu.Unlock()
	}
	return n
}

// Pares devuelve la cantidad de pares con estado (pruebas y diagnóstico).
func (l *Limitador) Pares() int {
	n := 0
	for i := range l.frags {
		l.frags[i].mu.Lock()
		n += len(l.frags[i].pares)
		l.frags[i].mu.Unlock()
	}
	return n
}

// Barrer desaloja periódicamente hasta que ctx se cancele.
func (l *Limitador) Barrer(ctx context.Context) {
	t := time.NewTicker(Ventana)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			l.Desalojar()
		}
	}
}
