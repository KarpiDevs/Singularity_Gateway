// Command verificar-oracle comprueba, dentro de la imagen de runtime, que
// godror encuentra y carga Oracle Instant Client (A39).
//
// Intenta una conexión contra un destino inexistente: si la biblioteca
// cliente no carga, el error es DPI-1047; si carga, el error es de red
// (ORA-12xxx). Se usa en la fase 0 y en CI; no forma parte de la imagen
// final del gateway.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/godror/godror"
)

func main() {
	db, err := sql.Open("godror", `user="x" password="x" connectString="127.0.0.1:1/NADA"`)
	if err != nil {
		fmt.Println("FALLO: sql.Open:", err)
		os.Exit(1)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = db.PingContext(ctx)
	switch {
	case err == nil:
		fmt.Println("FALLO: el ping no debía tener éxito")
		os.Exit(1)
	case strings.Contains(err.Error(), "DPI-1047"):
		fmt.Println("FALLO: Instant Client no carga:", err)
		os.Exit(1)
	default:
		fmt.Println("OK: Instant Client cargado; error de red esperado:", firstLine(err.Error()))
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
