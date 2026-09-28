package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/snapshot"
)

// ToleranciaReloj es fija, global y no sobrescribible (A25).
const ToleranciaReloj = 30 * time.Second

// Validador verifica tokens localmente (A10): sin salto de red.
type Validador struct {
	claves    ConjuntoClaves
	audiencia string
	parser    *jwt.Parser
}

// NuevoValidador crea el validador con la audiencia fija del entorno (A37).
func NuevoValidador(claves ConjuntoClaves, audiencia string, ahora func() time.Time) *Validador {
	metodos := make([]string, 0, len(AlgoritmosAdmitidos))
	for a := range AlgoritmosAdmitidos {
		metodos = append(metodos, a)
	}
	opciones := []jwt.ParserOption{
		jwt.WithValidMethods(metodos),   // defensa adicional: el algoritmo lo fija la clave
		jwt.WithAudience(audiencia),     // A25/A37: aud obligatoria e igual al valor del core
		jwt.WithExpirationRequired(),    // A25: sin exp, token perpetuo
		jwt.WithLeeway(ToleranciaReloj), // A25: exp y nbf con 30 s
	}
	if ahora != nil {
		opciones = append(opciones, jwt.WithTimeFunc(ahora))
	}
	return &Validador{claves: claves, audiencia: audiencia, parser: jwt.NewParser(opciones...)}
}

// Identidad es el resultado de una autenticación exitosa.
type Identidad struct {
	Emisor   string
	Claims   jwt.MapClaims
	Sub      string
	TieneSub bool
}

// Autenticar extrae el token de Authorization y lo valida. Todo fallo es
// NO_AUTENTICADO (401) sin distinguir la condición en el cuerpo (A25); la
// causa va al log.
func (v *Validador) Autenticar(r *http.Request) (*Identidad, *contrato.ErrorGateway) {
	cab := r.Header.Get("Authorization")
	esquema, token, ok := strings.Cut(cab, " ")
	if !ok || !strings.EqualFold(esquema, "Bearer") || strings.TrimSpace(token) == "" {
		return nil, contrato.ErrNoAutenticado(errors.New("credencial ausente"))
	}
	claims := jwt.MapClaims{}
	_, err := v.parser.ParseWithClaims(strings.TrimSpace(token), claims, v.claveDe)
	if err != nil {
		return nil, contrato.ErrNoAutenticado(err)
	}
	iss, _ := claims["iss"].(string)
	if iss == "" {
		return nil, contrato.ErrNoAutenticado(errors.New("token sin iss"))
	}
	id := &Identidad{Emisor: iss, Claims: claims}
	if sub, ok := claims["sub"].(string); ok && sub != "" {
		id.Sub, id.TieneSub = sub, true
	}
	return id, nil
}

// claveDe resuelve la clave por kid. El kid del encabezado no está
// verificado cuando se lee: solo se usa como clave del mapa precargado, y un
// kid ausente o desconocido rechaza sin búsqueda alguna (A25). El algoritmo
// del token debe coincidir con el de la clave; nunca se toma del token.
func (v *Validador) claveDe(t *jwt.Token) (any, error) {
	kid, _ := t.Header["kid"].(string)
	if kid == "" {
		return nil, errors.New("token sin kid")
	}
	c, ok := v.claves[kid]
	if !ok {
		return nil, fmt.Errorf("kid desconocido")
	}
	if t.Method == nil || t.Method.Alg() != c.Algoritmo {
		return nil, fmt.Errorf("algoritmo del token distinto del de la clave")
	}
	return c.Publica, nil
}

// Autorizar resuelve el consumidor contra el snapshot y verifica el grant
// (A11, A25, A37). Un emisor que ningún consumidor declara es iss incorrecto
// (401); un consumidor inexistente, deshabilitado o sin grant es 403.
func Autorizar(s *snapshot.Snapshot, srv *snapshot.Servicio, id *Identidad) (*snapshot.Cliente, snapshot.Grant, *contrato.ErrorGateway) {
	if !s.EmisorConocido(id.Emisor) {
		return nil, snapshot.Grant{}, contrato.ErrNoAutenticado(errors.New("iss no corresponde a ningún consumidor"))
	}
	c := s.ResolverConsumidor(id.Emisor, func(nombre string) (string, bool) {
		v, ok := id.Claims[nombre].(string)
		return v, ok && v != ""
	})
	switch {
	case c == nil:
		return nil, snapshot.Grant{}, contrato.ErrSinPermiso(errors.New("consumidor inexistente"))
	case !c.Habilitado:
		return nil, snapshot.Grant{}, contrato.ErrSinPermiso(errors.New("consumidor deshabilitado"))
	}
	g, ok := srv.Habilitados[c.ID]
	if !ok {
		return c, snapshot.Grant{}, contrato.ErrSinPermiso(errors.New("sin grant sobre el servicio"))
	}
	return c, g, nil
}
