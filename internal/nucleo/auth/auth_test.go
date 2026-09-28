package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/snapshot"
	"singularity/internal/pruebas/tokens"
)

const dirPrueba = "../../../herramientas/tokens/prueba/"

func clavePrueba(t *testing.T) (*rsa.PrivateKey, ConjuntoClaves) {
	t.Helper()
	k, err := tokens.LeerClave(dirPrueba + "clave_privada.pem")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dirPrueba + "jwks.json")
	if err != nil {
		t.Fatal(err)
	}
	cs, err := CargarJWKS(string(b))
	if err != nil {
		t.Fatal(err)
	}
	return k, cs
}

func TestCargarJWKSRechazos(t *testing.T) {
	k, _ := clavePrueba(t)
	valida := tokens.JWK("a", &k.PublicKey)
	conAlg := func(alg string) map[string]string { m := tokens.JWK("b", &k.PublicKey); m["alg"] = alg; return m }
	doc := func(keys ...any) string { b, _ := json.Marshal(map[string]any{"keys": keys}); return string(b) }
	casos := map[string]string{
		"no parsea":             `{"keys":[`,
		"sin claves":            `{"keys":[]}`,
		"simétrica":             doc(valida, map[string]string{"kty": "oct", "kid": "h", "alg": "HS256", "k": "c2VjcmV0"}),
		"algoritmo no admitido": doc(valida, conAlg("PS512")),
		"none":                  doc(conAlg("none")),
		"kid repetido":          doc(valida, tokens.JWK("a", &k.PublicKey)),
		"sin kid":               doc(map[string]string{"kty": "RSA", "alg": "RS256", "n": valida["n"], "e": valida["e"]}),
	}
	for nombre, texto := range casos {
		if _, err := CargarJWKS(texto); err == nil {
			t.Errorf("%s: se esperaba rechazo del arranque (A44)", nombre)
		}
	}
	chica, _ := rsa.GenerateKey(rand.Reader, 1024)
	if _, err := CargarJWKS(doc(tokens.JWK("c", &chica.PublicKey))); err == nil {
		t.Error("clave RSA de 1024 bits aceptada")
	}
	cs, err := CargarJWKS(doc(valida, map[string]string{"kty": "RSA", "kid": "cifrado", "use": "enc"}))
	if err != nil || len(cs) != 1 {
		t.Errorf("una clave de cifrado se ignora: %v %v", cs, err)
	}
}

func snapshotPrueba(t *testing.T) *snapshot.Snapshot {
	s, err := snapshot.Construir(&snapshot.Catalogo{
		VersionCatalogo: 1,
		Fuentes:         []snapshot.FuenteFila{{ID: 1, Nombre: "f", Tipo: "x", Estado: "PUBLICADO", Detalles: json.RawMessage(`{}`)}},
		Servicios: []snapshot.ServicioFila{{ID: 10, FuenteID: 1, Nombre: "s", Metodo: "GET", Endpoint: "/s", PatronNormalizado: "/s",
			Operacion: "o", Estado: "PUBLICADO", Grants: []snapshot.GrantFila{{ClienteID: 1}}}},
		Clientes: []snapshot.ClienteFila{
			{ID: 1, Nombre: "app-demo", Emisor: tokens.EmisorPrueba, ClaimIdentificador: "client_id", ClaimValor: "app-demo", Habilitado: true},
			{ID: 2, Nombre: "sin-permisos", Emisor: tokens.EmisorPrueba, ClaimIdentificador: "client_id", ClaimValor: "sin-permisos", Habilitado: true},
			{ID: 3, Nombre: "baja", Emisor: tokens.EmisorPrueba, ClaimIdentificador: "client_id", ClaimValor: "baja", Habilitado: false},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Casos adversos de 2.3.5 (plan, fase 5): todos 401.
func TestAutenticarAdversos(t *testing.T) {
	k, cs := clavePrueba(t)
	ahora := time.Now()
	v := NuevoValidador(cs, tokens.AudienciaPrueba, nil)
	otra, _ := rsa.GenerateKey(rand.Reader, 2048)

	casos := map[string]string{}
	for _, c := range []string{"none", "hs256-con-publica", "kid-desconocido", "vencido", "aud-ajeno", "sin-exp"} {
		tok, err := tokens.Adverso(c, k, tokens.Claims("app-demo", "", 10*time.Minute, ahora), ahora)
		if err != nil {
			t.Fatal(err)
		}
		casos[c] = tok
	}
	casos["firma de otra clave"] = tokens.Firmar(otra, tokens.KidPrueba, tokens.Claims("app-demo", "", 10*time.Minute, ahora))
	sinKid := jwt.NewWithClaims(jwt.SigningMethodRS256, tokens.Claims("app-demo", "", 10*time.Minute, ahora))
	casos["sin kid"], _ = sinKid.SignedString(k)
	nbf := tokens.Claims("app-demo", "", 10*time.Minute, ahora)
	nbf["nbf"] = ahora.Add(5 * time.Minute).Unix()
	casos["nbf futuro"] = tokens.Firmar(k, tokens.KidPrueba, nbf)
	casos["malformado"] = "no.es.un.jwt"
	casos["ausente"] = ""

	for nombre, tok := range casos {
		r := httptest.NewRequest("GET", "/s", nil)
		if tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		_, e := v.Autenticar(r)
		if e == nil || e.Codigo != contrato.NoAutenticado || e.Estado != 401 {
			t.Errorf("%s: se esperaba 401 NO_AUTENTICADO, obtuve %v", nombre, e)
		}
	}
}

// A25: la tolerancia de 30 s aplica a exp y nbf.
func TestToleranciaReloj(t *testing.T) {
	k, cs := clavePrueba(t)
	ahora := time.Now()
	for nombre, c := range map[string]struct {
		ajuste func(jwt.MapClaims)
		ok     bool
	}{
		"vencido hace 20 s":  {func(m jwt.MapClaims) { m["exp"] = ahora.Add(-20 * time.Second).Unix() }, true},
		"vencido hace 40 s":  {func(m jwt.MapClaims) { m["exp"] = ahora.Add(-40 * time.Second).Unix() }, false},
		"nbf dentro de 20 s": {func(m jwt.MapClaims) { m["nbf"] = ahora.Add(20 * time.Second).Unix() }, true},
		"iat en el futuro":   {func(m jwt.MapClaims) { m["iat"] = ahora.Add(time.Hour).Unix() }, true}, // iat no se valida
	} {
		m := tokens.Claims("app-demo", "", 10*time.Minute, ahora)
		c.ajuste(m)
		r := httptest.NewRequest("GET", "/s", nil)
		r.Header.Set("Authorization", "Bearer "+tokens.Firmar(k, tokens.KidPrueba, m))
		_, e := NuevoValidador(cs, tokens.AudienciaPrueba, func() time.Time { return ahora }).Autenticar(r)
		if (e == nil) != c.ok {
			t.Errorf("%s: aceptado=%v, quiero %v (%v)", nombre, e == nil, c.ok, e)
		}
	}
}

func TestAutorizar(t *testing.T) {
	k, cs := clavePrueba(t)
	s := snapshotPrueba(t)
	srv := s.Servicios[0]
	v := NuevoValidador(cs, tokens.AudienciaPrueba, nil)
	autenticar := func(clientID string, mod func(jwt.MapClaims)) *Identidad {
		m := tokens.Claims(clientID, "usuario-7", 10*time.Minute, time.Now())
		if mod != nil {
			mod(m)
		}
		r := httptest.NewRequest("GET", "/s", nil)
		r.Header.Set("Authorization", "bearer "+tokens.Firmar(k, tokens.KidPrueba, m))
		id, e := v.Autenticar(r)
		if e != nil {
			t.Fatalf("%s: %v", clientID, e)
		}
		return id
	}
	c, _, e := Autorizar(s, srv, autenticar("app-demo", nil))
	if e != nil || c.ID != 1 {
		t.Fatalf("válido con grant: %v %v", c, e)
	}
	id := autenticar("app-demo", nil)
	if !id.TieneSub || id.Sub != "usuario-7" {
		t.Errorf("sub: %+v", id)
	}
	for nombre, cid := range map[string]string{"sin grant": "sin-permisos", "deshabilitado": "baja", "inexistente": "nadie"} {
		_, _, e := Autorizar(s, srv, autenticar(cid, nil))
		if e == nil || e.Estado != 403 || e.Codigo != contrato.SinPermiso {
			t.Errorf("%s: se esperaba 403 SIN_PERMISO, obtuve %v", nombre, e)
		}
	}
	// iss que ningún consumidor declara: iss incorrecto, 401 (A25).
	_, _, e = Autorizar(s, srv, autenticar("app-demo", func(m jwt.MapClaims) { m["iss"] = "https://otro" }))
	if e == nil || e.Estado != 401 {
		t.Errorf("iss ajeno: %v", e)
	}
	// El consumidor se identifica por client_id, no por sub (A37).
	_, _, e = Autorizar(s, srv, autenticar("", func(m jwt.MapClaims) { delete(m, "client_id"); m["sub"] = "app-demo" }))
	if e == nil || e.Estado != 403 {
		t.Errorf("sub no identifica al consumidor: %v", e)
	}
	if !strings.Contains(e.Error(), "inexistente") {
		t.Errorf("causa: %v", e)
	}
}
