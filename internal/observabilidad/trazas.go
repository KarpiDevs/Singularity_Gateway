package observabilidad

import (
	"context"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/peticion"
)

// Trazas implementa el trazado de A29 y A33.
type Trazas struct {
	proveedor *sdktrace.TracerProvider
	tracer    trace.Tracer
	prop      propagation.TraceContext
}

// NuevasTrazas crea el proveedor. El muestreador es TraceIDRatioBased sin
// ParentBased: decide por trace_id e ignora la marca de muestreo entrante,
// para que un consumidor no fuerce el trazado del 100 % (A33). El
// procesador por lotes descarta al llenarse la cola en lugar de bloquear la
// petición. Sin exportador, los spans muestreados se descartan.
func NuevasTrazas(proporcion float64, exportador sdktrace.SpanExporter) *Trazas {
	var extra []sdktrace.TracerProviderOption
	if exportador != nil {
		extra = append(extra, sdktrace.WithBatcher(exportador))
	}
	return nuevasTrazas(proporcion, extra...)
}

func nuevasTrazas(proporcion float64, extra ...sdktrace.TracerProviderOption) *Trazas {
	opts := append([]sdktrace.TracerProviderOption{sdktrace.WithSampler(sdktrace.TraceIDRatioBased(proporcion))}, extra...)
	tp := sdktrace.NewTracerProvider(opts...)
	return &Trazas{proveedor: tp, tracer: tp.Tracer("singularity/gateway")}
}

// Cerrar vacía la cola y libera el proveedor.
func (t *Trazas) Cerrar(ctx context.Context) error { return t.proveedor.Shutdown(ctx) }

// Iniciar abre el span gateway al recibir la petición. Continúa el trace_id
// de un traceparent entrante (W3C) si viene.
func (t *Trazas) Iniciar(ctx context.Context, h http.Header, t0 time.Time) (context.Context, string, string, bool, any) {
	ctx = t.prop.Extract(ctx, propagation.HeaderCarrier(h))
	ctx, span := t.tracer.Start(ctx, "gateway", trace.WithTimestamp(t0), trace.WithSpanKind(trace.SpanKindServer))
	sc := span.SpanContext()
	return ctx, sc.TraceID().String(), sc.SpanID().String(), sc.IsSampled(), span
}

// Finalizar completa el span gateway y crea los hijos adquisicion_conexion y
// runtime a partir de las marcas del conector (A28, A29). Atributos: solo
// identificadores y el patrón de ruta; nunca valores de parámetros ni de
// cabeceras (A29).
func (t *Trazas) Finalizar(p *peticion.Contexto, d contrato.Descomposicion) {
	span, ok := p.Traza.(trace.Span)
	if !ok {
		return
	}
	fin := time.Now()
	if !span.IsRecording() {
		span.End(trace.WithTimestamp(fin))
		return
	}
	attrs := []attribute.KeyValue{
		attribute.String("request_id", p.RequestID),
		attribute.String("http.request.method", p.Metodo),
		attribute.String("http.route", p.RutaPatron),
		attribute.Int("http.response.status_code", p.CodigoEstado),
		attribute.String("service_id", servicioOSinRuta(p.ServiceID)),
		attribute.String("fuente_id", ID(p.FuenteID)),
		attribute.String("tipo_conexion", p.TipoConexion),
		attribute.String("modo_invocacion", d.ModoInvocacion),
		attribute.Int64("version_snapshot", p.VersionSnapshot),
		attribute.String("consumidor_id", ID(p.ConsumidorID)),
	}
	if p.Codigo != "" {
		attrs = append(attrs, attribute.String("codigo", string(p.Codigo)))
		span.SetStatus(codes.Error, string(p.Codigo))
	}
	span.SetAttributes(attrs...)

	ctx := trace.ContextWithSpan(context.Background(), span)
	m := p.Grabador.Marcas()
	// A28: adquisicion_conexion se emite siempre que intervino el conector,
	// aunque dure cero.
	if d.HuboAdquisicion {
		resultado := "obtenida"
		if d.AdquisicionRechazada {
			resultado = "rechazada"
			if p.Codigo == contrato.Saturacion {
				resultado = "saturacion"
			}
		}
		_, s := t.tracer.Start(ctx, "adquisicion_conexion", trace.WithTimestamp(m.PreConexion))
		s.SetAttributes(attribute.String("fuente_id", ID(p.FuenteID)), attribute.String("resultado", resultado),
			attribute.Int("intentos", max(d.Intentos, 1)))
		if d.ColaInformada {
			s.SetAttributes(attribute.Int("profundidad_cola", d.ProfundidadCola))
		}
		if d.AdquisicionRechazada {
			s.SetStatus(codes.Error, resultado)
		}
		s.End(trace.WithTimestamp(m.PostConexion))
	}
	// Un rechazo por saturación no genera span de runtime (A28).
	if d.HuboRuntime {
		_, s := t.tracer.Start(ctx, "runtime", trace.WithTimestamp(m.PreRuntime), trace.WithSpanKind(trace.SpanKindClient))
		s.SetAttributes(attribute.String("fuente_id", ID(p.FuenteID)), attribute.String("tipo_conexion", p.TipoConexion),
			attribute.String("operacion", p.Operacion))
		if p.Codigo != "" && p.Error != nil && p.IntervinoConector {
			s.SetAttributes(attribute.String("codigo", string(p.Codigo)))
			s.SetStatus(codes.Error, string(p.Codigo))
		}
		s.End(trace.WithTimestamp(m.PostRuntime))
	}
	span.End(trace.WithTimestamp(fin))
}

func servicioOSinRuta(id int64) string {
	if id == 0 {
		return SinRuta
	}
	return ID(id)
}
