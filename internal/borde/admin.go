package borde

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"strconv"
	"strings"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/ciclo"
	"singularity/internal/nucleo/errores"
	"singularity/internal/nucleo/fuentes"
)

// Nucleo es lo que el listener administrativo necesita del ciclo.
type Nucleo interface {
	Vigente() *ciclo.Generacion
	Estado() ciclo.Estado
	Recargar(ctx context.Context, forzada bool) ciclo.ResultadoRecarga
	Reactivar(ctx context.Context, fuenteID int64) (fuentes.Estado, error)
}

// OpcionesAdmin configura el listener administrativo (A42 §3).
type OpcionesAdmin struct {
	Credencial string       // protege las operaciones mutantes y pprof
	Pprof      bool         // deshabilitado por defecto
	Metricas   http.Handler // nil hasta la fase 8
	Log        *slog.Logger
}

// Rutas del listener administrativo.
const (
	RutaMetricas       = "/metricas"
	RutaVitalidad      = "/vitalidad"
	RutaDisponibilidad = "/disponibilidad"
	RutaEstado         = "/estado"
	RutaRecarga        = "/recarga"
	RutaReactivar      = "/fuentes/{id}/reactivar"
)

// Admin construye el manejador del listener administrativo, en puerto
// separado y no publicado (A42 §3). Las lecturas no exigen credencial; las
// operaciones mutantes y pprof sí.
func Admin(n Nucleo, op OpcionesAdmin) http.Handler {
	mux := http.NewServeMux()

	// Vitalidad: el proceso responde.
	mux.HandleFunc("GET "+RutaVitalidad, func(w http.ResponseWriter, r *http.Request) {
		escribirJSON(w, http.StatusOK, map[string]string{"estado": "vivo"})
	})
	// Disponibilidad: hay snapshot cargado. No depende del estado de las
	// fuentes ni del origen del snapshot (A42 §3, A43 §4).
	mux.HandleFunc("GET "+RutaDisponibilidad, func(w http.ResponseWriter, r *http.Request) {
		if g := n.Vigente(); g != nil {
			escribirJSON(w, http.StatusOK, map[string]any{"estado": "disponible", "version_snapshot": g.Snapshot.Version})
			return
		}
		escribirJSON(w, http.StatusServiceUnavailable, map[string]string{"estado": "sin_snapshot"})
	})
	// Estado por fuente, origen del snapshot y último rechazo (A21, A43, A44).
	mux.HandleFunc("GET "+RutaEstado, func(w http.ResponseWriter, r *http.Request) {
		escribirJSON(w, http.StatusOK, n.Estado())
	})
	if op.Metricas != nil {
		mux.Handle("GET "+RutaMetricas, op.Metricas)
	}

	protegido := func(h http.HandlerFunc) http.Handler { return conCredencial(op.Credencial, h) }

	// Recarga forzada (Bloque A.4, A23, A43 §5).
	mux.Handle("POST "+RutaRecarga, protegido(func(w http.ResponseWriter, r *http.Request) {
		res := n.Recargar(r.Context(), true)
		estado := http.StatusOK
		if res.Resultado != "aplicada" {
			estado = http.StatusConflict
		}
		escribirJSON(w, estado, res)
	}))
	// Operación por fuente = reactivación manual (A21, A23).
	mux.Handle("POST "+RutaReactivar, protegido(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			escribirJSON(w, http.StatusBadRequest, map[string]string{"error": "id de fuente inválido"})
			return
		}
		estado, err := n.Reactivar(r.Context(), id)
		cuerpo := map[string]any{"fuente_id": id, "estado": estado}
		if err != nil {
			// El detalle queda en el estado de la fuente; acá solo el resultado.
			cuerpo["resultado"] = "fallo"
			escribirJSON(w, http.StatusConflict, cuerpo)
			return
		}
		cuerpo["resultado"] = "exito"
		escribirJSON(w, http.StatusOK, cuerpo)
	}))

	// pprof: deshabilitado por defecto; con credencial (A42 §3).
	if op.Pprof {
		mux.Handle("GET /debug/pprof/", protegido(pprof.Index))
		mux.Handle("GET /debug/pprof/cmdline", protegido(pprof.Cmdline))
		mux.Handle("GET /debug/pprof/profile", protegido(pprof.Profile))
		mux.Handle("GET /debug/pprof/symbol", protegido(pprof.Symbol))
		mux.Handle("GET /debug/pprof/trace", protegido(pprof.Trace))
	}
	return mux
}

// conCredencial exige Authorization: Bearer <credencial>, comparada en tiempo
// constante. La credencial nunca se registra (A42).
func conCredencial(credencial string, h http.Handler) http.Handler {
	esperado := []byte("Bearer " + credencial)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dado := []byte(strings.TrimSpace(r.Header.Get("Authorization")))
		if credencial == "" || subtle.ConstantTimeCompare(dado, esperado) != 1 {
			errores.Escribir(w, contrato.ErrNoAutenticado(errors.New("credencial administrativa inválida")), 0)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func escribirJSON(w http.ResponseWriter, estado int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(estado)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
