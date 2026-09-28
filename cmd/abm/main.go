// Command abm es la administración visual del catálogo: fuentes, servicios
// y parámetros. Proceso aparte del gateway: escribe en la base de
// configuración, que el gateway solo lee (Bloque A.4).
//
// Variables: SING_CATALOGO_DSN (obligatoria), SING_ABM_CREDENCIAL
// (obligatoria), SING_ABM_DIRECCION (defecto :8090), SING_ABM_COOKIE_SEGURA
// (true detrás de TLS).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"singularity/internal/abm"
	"singularity/internal/configuracion"
)

func main() {
	if err := ejecutar(); err != nil {
		fmt.Fprintln(os.Stderr, "abm:", err)
		os.Exit(1)
	}
}

func ejecutar() error {
	dsn, cred := os.Getenv(configuracion.VarDSNCatalogo), os.Getenv("SING_ABM_CREDENCIAL")
	if dsn == "" || cred == "" {
		return errors.New("faltan " + configuracion.VarDSNCatalogo + " o SING_ABM_CREDENCIAL")
	}
	dir := os.Getenv("SING_ABM_DIRECCION")
	if dir == "" {
		dir = ":8090"
	}
	segura, _ := strconv.ParseBool(os.Getenv("SING_ABM_COOKIE_SEGURA"))
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, cancelar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelar()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	srv, err := abm.Nuevo(abm.NuevoRepo(pool), abm.Opciones{Credencial: cred, CookieSegura: segura, Log: log})
	if err != nil {
		return err
	}
	s := &http.Server{Addr: dir, Handler: srv.Manejador(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		apagar, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = s.Shutdown(apagar)
	}()
	log.Info("ABM atendiendo", "evento", "arranque", "direccion", dir)
	if err := s.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
