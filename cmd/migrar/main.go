// Command migrar aplica el esquema de configuración y, opcionalmente, las
// semillas de un entorno (A44 §3).
//
//	migrar -dsn postgres://... [-semillas dev]
//
// Si -dsn no se indica, se usa SING_CATALOGO_DSN.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"singularity/internal/catalogo"
	"singularity/internal/configuracion"
	"singularity/migraciones"
)

func main() {
	dsn := flag.String("dsn", os.Getenv(configuracion.VarDSNCatalogo), "cadena de conexión a la base de configuración")
	semillas := flag.String("semillas", "", "entorno de semillas a aplicar (dev, prueba); vacío: solo esquema")
	flag.Parse()
	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "falta -dsn o", configuracion.VarDSNCatalogo)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, *dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "conexión:", err)
		os.Exit(1)
	}
	defer conn.Close(context.Background())
	hechas, err := catalogo.Migrar(ctx, conn, migraciones.Archivos, *semillas)
	for _, m := range hechas {
		fmt.Printf("aplicada %s/%s\n", m.Conjunto, m.Nombre)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if len(hechas) == 0 {
		fmt.Println("sin migraciones pendientes")
	}
}
