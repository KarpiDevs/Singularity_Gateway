// Package observabilidad concentra el log estructurado (A32), las métricas
// (A29–A31) y las trazas (A33).
package observabilidad

import (
	"context"
	"log/slog"
	"strconv"
	"unicode/utf8"
)

// Nombres de evento (A32). Constituyen un contrato: no se modifican.
const (
	EvPeticionCompletada          = "peticion_completada"
	EvErrorRuntime                = "error_runtime"
	EvCabecerasDescartadas        = "cabeceras_descartadas"
	EvViolacionContrato           = "violacion_contrato"
	EvRespuestaUpstreamSustituida = "respuesta_upstream_sustituida"
	EvVerificacionFuente          = "verificacion_fuente"
	EvTransicionEstadoFuente      = "transicion_estado_fuente"
	EvCierreForzadoConector       = "cierre_forzado_conector"
	EvRecargaSnapshot             = "recarga_snapshot"
	// Eventos de proceso, fuera del catálogo de A32 (ver fase3.md).
	EvArranque = "arranque"
	EvApagado  = "apagado"
)

// SinRuta es el valor centinela de service_id para una ruta inexistente (A29).
const SinRuta = "sin_ruta"

// LongitudTruncado es el truncado de mensaje_nativo, cuerpo_original y
// path_intentado (A32, §7: 2 KB).
const LongitudTruncado = 2048

// Truncar acota s a LongitudTruncado bytes sin cortar un carácter UTF-8.
func Truncar(s string) string {
	if len(s) <= LongitudTruncado {
		return s
	}
	corte := LongitudTruncado
	for corte > 0 && !utf8.RuneStart(s[corte]) {
		corte--
	}
	return s[:corte]
}

// Comunes son los campos fijos de todo evento (A32). Los identificadores de
// petición quedan vacíos en eventos ajenos a una petición; version_snapshot
// está siempre.
type Comunes struct {
	RequestID       string
	TraceID         string
	SpanID          string
	ServiceID       string
	FuenteID        string
	VersionSnapshot int64
}

// ID formatea un identificador numérico del catálogo como campo de log.
func ID(id int64) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

// Evento emite un evento del catálogo con los campos comunes. msg es texto
// libre; evento es el identificador estable.
func Evento(ctx context.Context, log *slog.Logger, nivel slog.Level, evento, msg string, c Comunes, attrs ...slog.Attr) {
	if log == nil || !log.Enabled(ctx, nivel) {
		return
	}
	base := []slog.Attr{
		slog.String("evento", evento),
		slog.String("request_id", c.RequestID),
		slog.String("trace_id", c.TraceID),
		slog.String("span_id", c.SpanID),
		slog.String("service_id", c.ServiceID),
		slog.String("fuente_id", c.FuenteID),
		slog.Int64("version_snapshot", c.VersionSnapshot),
	}
	log.LogAttrs(ctx, nivel, msg, append(base, attrs...)...)
}
