package observabilidad

import (
	"context"
	"log/slog"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/peticion"
)

// RegistrarPeticion emite peticion_completada: una línea por petición,
// siempre, después de escribir la respuesta (A32). Es el registro por
// petición del que salen los percentiles de la evaluación (A29) y el log de
// acceso del componente. Registra duraciones, no marcas; un segmento
// inexistente se omite, no se registra como cero.
func RegistrarPeticion(log *slog.Logger, p *peticion.Contexto) {
	registrarLog(log, p, p.Grabador.Descomponer(time.Since(p.T0)))
}

func registrarLog(log *slog.Logger, p *peticion.Contexto, d contrato.Descomposicion) {
	serviceID := ID(p.ServiceID)
	if p.ServiceID == 0 {
		serviceID = SinRuta // A29: centinela, nunca el path intentado
	}
	attrs := []slog.Attr{
		slog.String("metodo", p.Metodo),
		slog.String("ruta_patron", p.RutaPatron),
		slog.Int("codigo_estado", p.CodigoEstado),
		slog.String("codigo", string(p.Codigo)),
		slog.String("consumidor_id", ID(p.ConsumidorID)),
		slog.String("ip_origen", ipTexto(p)),
		slog.String("tipo_conexion", p.TipoConexion),
		slog.String("modo_invocacion", d.ModoInvocacion),
		slog.Int64("duracion_total_ns", int64(d.Total)),
		slog.Int64("duracion_gateway_propio_ns", int64(d.GatewayPropio)),
		slog.Int64("bytes_respuesta", p.BytesRespuesta),
	}
	if p.ServiceID == 0 {
		attrs = append(attrs, slog.String("path_intentado", Truncar(p.PathIntentado)))
	}
	if d.HuboRuntime {
		attrs = append(attrs, slog.Int64("duracion_runtime_ns", int64(d.Runtime)))
	}
	if p.IntervinoConector {
		// A38: intentos siempre que intervino un conector; 1 es un valor real.
		intentos := max(d.Intentos, 1)
		attrs = append(attrs, slog.Int("intentos", intentos))
		if d.HuboAdquisicion {
			attrs = append(attrs, slog.Int64("duracion_adquisicion_ns", int64(d.Adquisicion)))
		}
	}
	if p.ParamsDescartados > 0 {
		attrs = append(attrs, slog.Int("parametros_descartados", p.ParamsDescartados)) // A40: cantidad, nunca nombres
	}
	Evento(context.Background(), log, slog.LevelInfo, EvPeticionCompletada, "petición completada",
		Comunes{RequestID: p.RequestID, TraceID: p.TraceID, SpanID: p.SpanID, ServiceID: serviceID,
			FuenteID: ID(p.FuenteID), VersionSnapshot: p.VersionSnapshot}, attrs...)
}

func ipTexto(p *peticion.Contexto) string {
	if !p.IP.IsValid() {
		return ""
	}
	return p.IP.String()
}

// Completador cierra una petición después de escribir la respuesta (A32,
// condición 1): log por petición, métricas y trazas, con una única
// descomposición calculada.
type Completador struct {
	Log      *slog.Logger
	Metricas *Metricas // opcional
	Trazas   *Trazas   // opcional
}

// Completar implementa borde.OpcionesPublico.AlCompletar.
func (c *Completador) Completar(p *peticion.Contexto) {
	d := p.Grabador.Descomponer(time.Since(p.T0))
	registrarLog(c.Log, p, d)
	if c.Metricas != nil {
		c.Metricas.RegistrarPeticion(p, d)
	}
	if c.Trazas != nil {
		c.Trazas.Finalizar(p, d)
	}
}
