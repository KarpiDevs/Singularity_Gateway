package cuotas

import (
	"math"
	"testing"
	"testing/synctest"
	"time"
)

func TestVentanaDeslizanteAproximada(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := Nuevo(nil) // el reloj de synctest arranca en un minuto exacto
		for i := 0; i < 10; i++ {
			if ok, _ := l.Permitir(1, 10, 10); !ok {
				t.Fatalf("petición %d rechazada con cuota 10", i+1)
			}
		}
		ok, tras := l.Permitir(1, 10, 10)
		if ok || tras <= 0 {
			t.Fatalf("la 11.ª debía rechazarse con Retry-After: %v %v", ok, tras)
		}
		// Los rechazos no incrementan.
		for i := 0; i < 5; i++ {
			l.Permitir(1, 10, 10)
		}
		// A los 15 s de la ventana siguiente: estimación = 10 × 0,75 + actual.
		time.Sleep(75 * time.Second)
		permitidas := 0
		for i := 0; i < 5; i++ {
			if ok, _ := l.Permitir(1, 10, 10); ok {
				permitidas++
			}
		}
		if permitidas != 2 {
			t.Errorf("a los 15 s: %d permitidas, quiero 2 (7,5 + 2 < 10)", permitidas)
		}
	})
}

// A34: Retry-After redondeado hacia arriba; quien lo respeta no recibe otro 429.
func TestRetryAfterRespetado(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := Nuevo(nil)
		time.Sleep(50 * time.Second)
		for i := 0; i < 30; i++ {
			l.Permitir(1, 10, 30)
		}
		for ronda := 0; ronda < 20; ronda++ {
			ok, tras := l.Permitir(1, 10, 30)
			if ok {
				continue
			}
			time.Sleep(time.Duration(math.Ceil(tras.Seconds())) * time.Second)
			if ok, _ := l.Permitir(1, 10, 30); !ok {
				t.Fatalf("ronda %d: rechazado tras esperar el Retry-After (%v)", ronda, tras)
			}
		}
	})
}

// 2.3.5 / A34: un consumidor que excede su cuota no afecta a otro.
func TestParesIndependientes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := Nuevo(nil)
		for i := 0; i < 100; i++ {
			l.Permitir(1, 10, 5)
		}
		if ok, _ := l.Permitir(2, 10, 5); !ok {
			t.Error("otro consumidor rechazado")
		}
		if ok, _ := l.Permitir(1, 11, 5); !ok {
			t.Error("otro servicio del mismo consumidor rechazado")
		}
		if ok, _ := l.Permitir(1, 10, 0); !ok {
			t.Error("cuota 0 = sin cuota")
		}
	})
}

func TestDesalojo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := Nuevo(nil)
		l.Permitir(1, 10, 5)
		l.Permitir(2, 10, 5)
		time.Sleep(90 * time.Second)
		l.Permitir(2, 10, 5)
		time.Sleep(40 * time.Second) // el par 1 lleva 130 s sin uso; el 2, 40 s
		if n := l.Desalojar(); n != 1 || l.Pares() != 1 {
			t.Errorf("desalojados %d, restan %d", n, l.Pares())
		}
	})
}

func TestConcurrencia(t *testing.T) {
	l := Nuevo(nil)
	hecho := make(chan int)
	for g := 0; g < 8; g++ {
		go func() {
			n := 0
			for i := 0; i < 1000; i++ {
				if ok, _ := l.Permitir(1, 10, 500); ok {
					n++
				}
			}
			hecho <- n
		}()
	}
	total := 0
	for g := 0; g < 8; g++ {
		total += <-hecho
	}
	if total > 1000 { // a lo sumo una ventana completa más la anterior
		t.Errorf("se admitieron %d con cuota 500", total)
	}
}
