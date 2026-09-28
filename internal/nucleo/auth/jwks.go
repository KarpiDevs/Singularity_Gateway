// Package auth valida localmente los tokens de los consumidores (A10, A12,
// A25, A37, A44 §1) y resuelve la identidad contra el snapshot (A11).
package auth

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
)

// AlgoritmosAdmitidos es el conjunto fijo del core (A25): solo asimétricos,
// RS256 de referencia. Nunca se deriva del encabezado del token.
var AlgoritmosAdmitidos = map[string]bool{"RS256": true}

// Clave es una entrada del mapa kid -> (clave, algoritmo) de A25. El
// algoritmo sale de la configuración de la clave, no del token.
type Clave struct {
	Publica   *rsa.PublicKey
	Algoritmo string
}

// ConjuntoClaves es el mapa precargado en memoria. kid solo se usa como
// clave de búsqueda en este mapa (A25).
type ConjuntoClaves map[string]Clave

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
	K   string `json:"k"`
}

// CargarJWKS parsea, valida e indexa el JWK Set de la variable de entorno
// (A44 §1). Rechaza el arranque si el documento no parsea, si no contiene
// ninguna clave utilizable, si alguna es simétrica, si declara un algoritmo
// fuera de los admitidos o si dos claves comparten kid. Las claves de
// cifrado (use=enc) se ignoran.
func CargarJWKS(texto string) (ConjuntoClaves, error) {
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal([]byte(texto), &doc); err != nil {
		return nil, fmt.Errorf("JWK Set ilegible: %w", err)
	}
	out := ConjuntoClaves{}
	var errs []error
	for i, k := range doc.Keys {
		if k.Kty == "oct" || k.K != "" {
			errs = append(errs, fmt.Errorf("clave %d (kid %q): simétrica; solo se admiten claves asimétricas (A25)", i, k.Kid))
			continue
		}
		if k.Use == "enc" {
			continue
		}
		if k.Kid == "" || k.Alg == "" {
			errs = append(errs, fmt.Errorf("clave %d: sin kid o sin alg; el mapa kid -> (clave, algoritmo) los exige (A25, A44)", i))
			continue
		}
		if !AlgoritmosAdmitidos[k.Alg] {
			errs = append(errs, fmt.Errorf("clave %q: algoritmo %q no admitido (A25)", k.Kid, k.Alg))
			continue
		}
		if _, dup := out[k.Kid]; dup {
			errs = append(errs, fmt.Errorf("kid %q repetido (A44)", k.Kid))
			continue
		}
		if k.Kty != "RSA" {
			errs = append(errs, fmt.Errorf("clave %q: kty %q incompatible con %s", k.Kid, k.Kty, k.Alg))
			continue
		}
		pub, err := rsaDesdeJWK(k.N, k.E)
		if err != nil {
			errs = append(errs, fmt.Errorf("clave %q: %w", k.Kid, err))
			continue
		}
		out[k.Kid] = Clave{Publica: pub, Algoritmo: k.Alg}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("JWK Set inválido: %w", err)
	}
	if len(out) == 0 {
		return nil, errors.New("JWK Set sin ninguna clave utilizable (A44)")
	}
	return out, nil
}

func rsaDesdeJWK(n, e string) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(n)
	if err != nil || len(nb) == 0 {
		return nil, errors.New("módulo n inválido")
	}
	eb, err := base64.RawURLEncoding.DecodeString(e)
	if err != nil || len(eb) == 0 || len(eb) > 4 {
		return nil, errors.New("exponente e inválido")
	}
	exp := 0
	for _, b := range eb {
		exp = exp<<8 | int(b)
	}
	pub := &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: exp}
	if pub.N.BitLen() < 2048 {
		return nil, fmt.Errorf("módulo de %d bits; mínimo 2048", pub.N.BitLen())
	}
	return pub, nil
}
