// Package tokens firma tokens de prueba, incluidos los casos adversos de
// 2.3.5 (A25, A44 §1). Es artefacto de prueba: no se usa desde el gateway ni
// entra en la imagen.
package tokens

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Emisor, audiencia y kid del JWK Set versionado con las pruebas.
const (
	EmisorPrueba    = "https://emisor.dev.singularity"
	AudienciaPrueba = "singularity-gateway-dev"
	KidPrueba       = "prueba-1"
)

// LeerClave lee una clave privada RSA en PEM (PKCS#1 o PKCS#8).
func LeerClave(ruta string) (*rsa.PrivateKey, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	bloque, _ := pem.Decode(b)
	if bloque == nil {
		return nil, errors.New("PEM inválido")
	}
	if k, err := x509.ParsePKCS1PrivateKey(bloque.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(bloque.Bytes)
	if err != nil {
		return nil, err
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("la clave no es RSA")
	}
	return rk, nil
}

// PEM serializa una clave privada en PKCS#8.
func PEM(k *rsa.PrivateKey) []byte {
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

// JWKS serializa un JWK Set con la clave pública.
func JWKS(kid string, pub *rsa.PublicKey) []byte {
	b, _ := json.MarshalIndent(map[string]any{"keys": []any{JWK(kid, pub)}}, "", "  ")
	return b
}

// JWK serializa una clave pública RSA como JWK con kid y alg (A44 §1).
func JWK(kid string, pub *rsa.PublicKey) map[string]string {
	return map[string]string{
		"kty": "RSA", "kid": kid, "alg": "RS256", "use": "sig",
		"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

// Claims arma los claims estándar de un consumidor.
func Claims(clientID, sub string, vida time.Duration, ahora time.Time) jwt.MapClaims {
	c := jwt.MapClaims{
		"iss": EmisorPrueba, "aud": AudienciaPrueba, "client_id": clientID,
		"iat": ahora.Unix(), "exp": ahora.Add(vida).Unix(),
	}
	if sub != "" {
		c["sub"] = sub
	}
	return c
}

// Firmar firma con RS256 y el kid dado.
func Firmar(k *rsa.PrivateKey, kid string, c jwt.MapClaims) string {
	t := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	t.Header["kid"] = kid
	s, err := t.SignedString(k)
	if err != nil {
		panic(err) // solo pruebas y herramienta
	}
	return s
}

// Adverso produce los casos de 2.3.5 (A25, A44 §1).
func Adverso(caso string, k *rsa.PrivateKey, c jwt.MapClaims, ahora time.Time) (string, error) {
	switch caso {
	case "none":
		t := jwt.NewWithClaims(jwt.SigningMethodNone, c)
		t.Header["kid"] = KidPrueba
		return t.SignedString(jwt.UnsafeAllowNoneSignatureType)
	case "hs256-con-publica":
		// Firma simétrica usando la clave pública como secreto.
		der, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
		pub := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
		t := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
		t.Header["kid"] = KidPrueba
		return t.SignedString(pub)
	case "kid-desconocido":
		return Firmar(k, "otro-kid", c), nil
	case "vencido":
		c["exp"] = ahora.Add(-time.Hour).Unix()
		return Firmar(k, KidPrueba, c), nil
	case "aud-ajeno":
		c["aud"] = "otro-sistema"
		return Firmar(k, KidPrueba, c), nil
	case "sin-exp":
		delete(c, "exp")
		return Firmar(k, KidPrueba, c), nil
	}
	return "", errors.New("caso desconocido: none | hs256-con-publica | kid-desconocido | vencido | aud-ajeno | sin-exp")
}
