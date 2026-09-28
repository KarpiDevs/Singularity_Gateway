// Command tokens genera la clave de prueba y firma tokens de consumidor,
// incluidos los casos adversos de 2.3.5 (A44 §1). No se distribuye en la
// imagen del gateway.
//
//	go run ./herramientas/tokens -generar                       # clave + JWK Set en herramientas/tokens/prueba
//	go run ./herramientas/tokens -client_id app-demo -sub u1    # token válido por 10 min
//	go run ./herramientas/tokens -caso hs256-con-publica        # caso adverso
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"singularity/internal/pruebas/tokens"
)

func main() {
	dir := flag.String("dir", "herramientas/tokens/prueba", "directorio de la clave de prueba")
	generar := flag.Bool("generar", false, "genera clave_privada.pem y jwks.json")
	clientID := flag.String("client_id", "app-demo", "claim client_id (A37)")
	sub := flag.String("sub", "", "claim sub: usuario final (A35)")
	vida := flag.Duration("vida", 10*time.Minute, "vigencia (exp)")
	caso := flag.String("caso", "", "caso adverso: none | hs256-con-publica | kid-desconocido | vencido | aud-ajeno | sin-exp")
	flag.Parse()

	if *generar {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		salir(err)
		salir(os.MkdirAll(*dir, 0o755))
		salir(os.WriteFile(filepath.Join(*dir, "clave_privada.pem"), tokens.PEM(k), 0o600))
		salir(os.WriteFile(filepath.Join(*dir, "jwks.json"), tokens.JWKS(tokens.KidPrueba, &k.PublicKey), 0o644))
		fmt.Println("generados", filepath.Join(*dir, "clave_privada.pem"), "y jwks.json")
		return
	}
	k, err := tokens.LeerClave(filepath.Join(*dir, "clave_privada.pem"))
	salir(err)
	ahora := time.Now()
	c := tokens.Claims(*clientID, *sub, *vida, ahora)
	if *caso != "" {
		t, err := tokens.Adverso(*caso, k, c, ahora)
		salir(err)
		fmt.Println(t)
		return
	}
	fmt.Println(tokens.Firmar(k, tokens.KidPrueba, c))
}

func salir(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
