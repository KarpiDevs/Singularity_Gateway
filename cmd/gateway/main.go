// Command gateway es el punto de entrada de Singularity Gateway.
//
// El cableado es explícito (§2.6): sin contenedor de DI. Los conectores se
// incorporan por import en blanco y se auto-registran en init() (A8).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"singularity/internal/borde"
	"singularity/internal/catalogo"
	// A8: cada conector se registra en init(); agregar uno es una línea acá.
	_ "singularity/internal/conector/http"
	_ "singularity/internal/conector/oracle"
	_ "singularity/internal/conector/postgres"
	"singularity/internal/configuracion"
	"singularity/internal/contrato"
	"singularity/internal/nucleo/auth"
	"singularity/internal/nucleo/ciclo"
	"singularity/internal/nucleo/cuotas"
	"singularity/internal/nucleo/despacho"
	"singularity/internal/nucleo/fuentes"
	"singularity/internal/nucleo/snapshot"
	obs "singularity/internal/observabilidad"
)

func main() {
	if err := ejecutar(); err != nil {
		fmt.Fprintln(os.Stderr, "arranque fallido:", err)
		os.Exit(1)
	}
}

func ejecutar() error {
	cfg, err := configuracion.Cargar(os.LookupEnv)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: nivel(cfg.NivelLog)}))
	slog.SetDefault(log)

	// A44 §1: el JWK Set se valida antes de admitir tráfico; material
	// inválido impide el arranque. Se lee una sola vez: rotar exige reiniciar.
	claves, err := auth.CargarJWKS(cfg.JWKS)
	if err != nil {
		return err
	}

	ctx, cancelar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelar()

	// La base de configuración no está en el camino de lectura (Bloque A.4):
	// el pool solo se usa para construir el snapshot y para el polling.
	pool, err := pgxpool.New(ctx, cfg.DSNCatalogo)
	if err != nil {
		return fmt.Errorf("configuración del pool del catálogo: %w", err)
	}
	defer pool.Close()

	defectos := fuentes.DefectosCore
	defectos.TiempoMaxVerificacion = cfg.TiempoMaxVerificacion
	defectos.RespuestaMaxBytes = cfg.RespuestaMaxBytes
	// A22: las referencias {"$secreto":"NOMBRE"} se resuelven contra el
	// entorno; D3: solo nombres SING_SECRETO_* (lo aplica ResolverSecretos).
	gestor := fuentes.NuevoGestor(defectos, os.LookupEnv, log)
	var cicloRef *ciclo.Ciclo // lo leen los instrumentos observables después del arranque
	metricas, err := obs.NuevasMetricas(cfg.LimiteCardinalidad, obs.Lecturas{
		Version: func() int64 {
			if g := cicloRef.Vigente(); g != nil {
				return g.Snapshot.Version
			}
			return 0
		},
		Estados: func() []obs.EstadoMetrica {
			var out []obs.EstadoMetrica
			for _, f := range gestor.Estados() {
				out = append(out, obs.EstadoMetrica{FuenteID: f.ID, Estado: string(f.Estado)})
			}
			return out
		},
		Ocupaciones: func() []obs.OcupacionMetrica {
			var out []obs.OcupacionMetrica
			for _, o := range gestor.Ocupaciones() {
				out = append(out, obs.OcupacionMetrica{FuenteID: o.ID, Ocupacion: o.Ocupacion})
			}
			return out
		},
	})
	if err != nil {
		return fmt.Errorf("métricas: %w", err)
	}
	gestor.AlIntentarRecuperacion = metricas.IntentoRecuperacion

	var exportador sdktrace.SpanExporter
	if cfg.OTLPEndpoint != "" {
		exportador, err = otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(cfg.OTLPEndpoint))
		if err != nil {
			return fmt.Errorf("exportador de trazas: %w", err)
		}
	}
	trazas := obs.NuevasTrazas(cfg.ProporcionTrazas, exportador)

	cic := ciclo.Nuevo(catalogo.NuevoLector(pool), gestor, ciclo.Opciones{
		RutaSnapshot:      cfg.RutaSnapshot,
		AntiguedadMax:     cfg.AntiguedadMaxSnapshot,
		IgnorarAntiguedad: cfg.IgnorarAntiguedad,
		IntervaloPolling:  cfg.IntervaloPolling,
	}, log)
	cicloRef = cic
	cic.AlRecargar = metricas.Recarga

	obs.Evento(ctx, log, slog.LevelInfo, obs.EvArranque, "conectores registrados", obs.Comunes{},
		slog.Any("tipos", contrato.TiposRegistrados()))
	if err := cic.Arrancar(ctx); err != nil {
		return err
	}

	limitador := cuotas.Nuevo(nil)
	go limitador.Barrer(ctx)
	pipeline := &despacho.Pipeline{
		Validador:    auth.NuevoValidador(claves, cfg.Audiencia, nil),
		Cuotas:       limitador,
		Vigente:      cic.Vigente,
		RespuestaMax: cfg.RespuestaMaxBytes,
		Log:          log,
		Observador:   metricas,
	}
	completador := &obs.Completador{Log: log, Metricas: metricas, Trazas: trazas}
	publico := borde.NuevoServidor(cfg.DireccionPublica, borde.Publico(
		&despacho.Manejador{Vigente: cic.Vigente, Procesar: pipeline.Procesar},
		borde.OpcionesPublico{
			Confiables:     cfg.ProxiesConfiables,
			CuerpoMaxBytes: cfg.CuerpoMaxBytes,
			Presupuesto:    borde.NuevoPresupuesto(cfg.CuerposEnVueloMax), // D1
			AlCompletar:    completador.Completar,
			Trazador:       trazas,
		},
	))
	admin := borde.NuevoServidor(cfg.DireccionAdmin, borde.Admin(cic, borde.OpcionesAdmin{
		Credencial: cfg.CredencialAdmin, Pprof: cfg.PprofHabilitado, Log: log, Metricas: metricas.Manejador(),
	}))

	errs := make(chan error, 2)
	for _, s := range []*http.Server{publico, admin} {
		go func() {
			if err := s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errs <- fmt.Errorf("listener %s: %w", s.Addr, err)
			}
		}()
	}
	go cic.Sondear(ctx)
	obs.Evento(ctx, log, slog.LevelInfo, obs.EvArranque, "gateway atendiendo", obs.Comunes{VersionSnapshot: cic.Vigente().Snapshot.Version},
		slog.String("direccion_publica", cfg.DireccionPublica), slog.String("direccion_admin", cfg.DireccionAdmin))

	var fallo error
	select {
	case <-ctx.Done():
	case fallo = <-errs:
	}

	// Apagado (A24): primero se deja de aceptar tráfico y se espera a las
	// peticiones en curso, acotado al plazo máximo; después se drenan y
	// liberan los conectores.
	apagar, cancelarApagado := context.WithTimeout(context.Background(), snapshot.PlazoMaximoPorSolicitud)
	defer cancelarApagado()
	_ = publico.Shutdown(apagar)
	cic.Apagar()
	_ = admin.Shutdown(apagar)
	_ = trazas.Cerrar(apagar)
	_ = metricas.Cerrar(apagar)
	obs.Evento(context.Background(), log, slog.LevelInfo, obs.EvApagado, "gateway detenido", obs.Comunes{})
	return fallo
}

func nivel(s string) slog.Level {
	var l slog.Level
	_ = l.UnmarshalText([]byte(s))
	return l
}
