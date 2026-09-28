package abm

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const (
	cookieSesion   = "sing_abm"
	duracionSesion = 8 * time.Hour
)

// sesiones guarda las sesiones en memoria del proceso: un reinicio del ABM
// obliga a ingresar de nuevo, lo que es aceptable para un prototipo.
type sesiones struct {
	credencial []byte
	segura     bool // cookie Secure (detrás de TLS)
	ahora      func() time.Time

	mu    sync.Mutex
	vivas map[string]time.Time
}

func nuevasSesiones(credencial string, segura bool) *sesiones {
	return &sesiones{credencial: []byte(credencial), segura: segura, ahora: time.Now, vivas: map[string]time.Time{}}
}

// ingresar valida la credencial en tiempo constante y crea la sesión.
func (s *sesiones) ingresar(w http.ResponseWriter, dada string) bool {
	if len(s.credencial) == 0 || subtle.ConstantTimeCompare([]byte(dada), s.credencial) != 1 {
		return false
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	s.mu.Lock()
	s.vivas[tok] = s.ahora().Add(duracionSesion)
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: cookieSesion, Value: tok, Path: "/", HttpOnly: true, Secure: s.segura,
		SameSite: http.SameSiteStrictMode, MaxAge: int(duracionSesion.Seconds())})
	return true
}

func (s *sesiones) salir(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieSesion); err == nil {
		s.mu.Lock()
		delete(s.vivas, c.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: cookieSesion, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func (s *sesiones) valida(r *http.Request) bool {
	c, err := r.Cookie(cookieSesion)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	vence, ok := s.vivas[c.Value]
	if !ok || s.ahora().After(vence) {
		delete(s.vivas, c.Value)
		return false
	}
	return true
}

// proteger exige sesión y, en los POST, que el origen sea el propio sitio
// (defensa CSRF junto con SameSite=Strict).
func (s *sesiones) proteger(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && !mismoOrigen(r) {
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		if !s.valida(r) {
			if r.Method == http.MethodGet {
				http.Redirect(w, r, "/ingresar", http.StatusSeeOther)
				return
			}
			http.Error(w, "sesión vencida", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func mismoOrigen(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		o = r.Header.Get("Referer")
	}
	if o == "" {
		return true // clientes sin Origin ni Referer; SameSite=Strict sigue aplicando
	}
	u, err := url.Parse(o)
	return err == nil && u.Host == r.Host
}
