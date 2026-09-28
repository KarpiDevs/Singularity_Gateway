package observabilidad

import (
	"context"
	"net/http"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/peticion"
)

// Límites de bucket (A30), en SEGUNDOS: 0,05 ms se escribe 0.00005. Son
// constantes en código: un cambio produce datos no combinables.
var (
	BucketsGatewayPropio = []float64{0.00005, 0.0001, 0.00025, 0.0005, 0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25}
	BucketsRuntime       = []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 25, 60}
	BucketsAdquisicion   = []float64{0.00001, 0.000025, 0.00005, 0.0001, 0.00025, 0.0005, 0.001, 0.0025, 0.005, 0.01, 0.025,
		0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 25, 60}
	BucketsTotal = []float64{0.00025, 0.0005, 0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 25, 60}
)

// Nombres de métrica (A29–A31). Mismos nombres de etiqueta que logs y trazas (A32).
const (
	MetricaTotal         = "http.server.request.duration"
	MetricaPropio        = "gateway.propio.duracion"
	MetricaRuntime       = "gateway.runtime.duracion"
	MetricaAdquisicion   = "gateway.adquisicion_conexion.duracion"
	MetricaPeticiones    = "gateway.peticiones"
	MetricaEstadoFuente  = "gateway.fuente.estado"
	MetricaRecuperacion  = "gateway.fuente.recuperacion.intentos"
	MetricaConexiones    = "gateway.fuente.conexiones"
	MetricaCola          = "gateway.fuente.cola"
	MetricaRecargas      = "gateway.snapshot.recargas"
	MetricaVersion       = "gateway.snapshot.version"
	MetricaViolaciones   = "gateway.violaciones_contrato"
	MetricaRechazosCuota = "gateway.cuota.rechazos"
	MetricaReintentos    = "gateway.reintentos"
)

// EstadoMetrica es el estado de una fuente para el gauge de A21.
type EstadoMetrica struct {
	FuenteID int64
	Estado   string
}

// OcupacionMetrica es la ocupación del pool de una fuente (db.Stats()).
type OcupacionMetrica struct {
	FuenteID int64
	contrato.Ocupacion
}

// Fuentes de datos para los instrumentos observables. Las provee main para
// que observabilidad no dependa del ciclo.
type Lecturas struct {
	Version     func() int64
	Estados     func() []EstadoMetrica
	Ocupaciones func() []OcupacionMetrica
}

// EstadosFuente es el vocabulario de estados de A21.
var EstadosFuente = []string{"DISPONIBLE", "NO_VALIDADO", "NO_DISPONIBLE", "INACTIVO"}

// Metricas contiene los instrumentos.
type Metricas struct {
	Registro  *prometheus.Registry
	proveedor *sdkmetric.MeterProvider

	total, propio, runtime, adquisicion    metric.Float64Histogram
	peticiones, recuperacion, recargas     metric.Int64Counter
	violaciones, rechazosCuota, reintentos metric.Int64Counter
}

// NuevasMetricas crea el proveedor con el exportador Prometheus, el límite de
// cardinalidad explícito (A29) y los colectores estándar de Go (Release 3).
func NuevasMetricas(limiteCardinalidad int, lect Lecturas) (*Metricas, error) {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	exp, err := otelprom.New(otelprom.WithRegisterer(reg), otelprom.WithoutScopeInfo())
	if err != nil {
		return nil, err
	}
	prov := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exp), sdkmetric.WithCardinalityLimit(limiteCardinalidad))
	m := &Metricas{Registro: reg, proveedor: prov}
	mt := prov.Meter("singularity/gateway")

	hist := func(nombre, desc string, b []float64) metric.Float64Histogram {
		h, e := mt.Float64Histogram(nombre, metric.WithUnit("s"), metric.WithDescription(desc), metric.WithExplicitBucketBoundaries(b...))
		if e != nil && err == nil {
			err = e
		}
		return h
	}
	cont := func(nombre, desc string) metric.Int64Counter {
		c, e := mt.Int64Counter(nombre, metric.WithDescription(desc))
		if e != nil && err == nil {
			err = e
		}
		return c
	}
	m.total = hist(MetricaTotal, "Latencia total percibida por el consumidor (A30)", BucketsTotal)
	m.propio = hist(MetricaPropio, "Gateway propio: total − runtime − adquisición (A28)", BucketsGatewayPropio)
	m.runtime = hist(MetricaRuntime, "Runtime: execute hasta la devolución del control (A28)", BucketsRuntime)
	m.adquisicion = hist(MetricaAdquisicion, "Adquisición de conexión, cola de A27 incluida (A28)", BucketsAdquisicion)
	m.peticiones = cont(MetricaPeticiones, "Peticiones por código exacto (A29)")
	m.recuperacion = cont(MetricaRecuperacion, "Intentos de recuperación de fuente (A21)")
	m.recargas = cont(MetricaRecargas, "Recargas de snapshot por resultado (Bloque A.4)")
	m.violaciones = cont(MetricaViolaciones, "Violaciones de contrato del envelope (A13, A16, A18)")
	m.rechazosCuota = cont(MetricaRechazosCuota, "Rechazos por cuota (A34)")
	m.reintentos = cont(MetricaReintentos, "Reintentos de invocación (A38)")

	if lect.Version != nil {
		// A31: sin etiquetas; una sola serie cuyo valor es la versión.
		_, e := mt.Int64ObservableGauge(MetricaVersion, metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			o.Observe(lect.Version())
			return nil
		}))
		if e != nil && err == nil {
			err = e
		}
	}
	if lect.Estados != nil {
		_, e := mt.Int64ObservableGauge(MetricaEstadoFuente, metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			for _, ef := range lect.Estados() {
				for _, est := range EstadosFuente {
					v := int64(0)
					if est == ef.Estado {
						v = 1 // A29: 1 en el estado vigente
					}
					o.Observe(v, metric.WithAttributes(attribute.String("fuente_id", ID(ef.FuenteID)), attribute.String("estado", est)))
				}
			}
			return nil
		}))
		if e != nil && err == nil {
			err = e
		}
	}
	if lect.Ocupaciones != nil {
		conex, e1 := mt.Int64ObservableGauge(MetricaConexiones)
		cola, e2 := mt.Int64ObservableGauge(MetricaCola)
		if err == nil {
			err = firstErr(e1, e2)
		}
		if err == nil {
			_, err = mt.RegisterCallback(func(_ context.Context, o metric.Observer) error {
				for _, oc := range lect.Ocupaciones() {
					f := attribute.String("fuente_id", ID(oc.FuenteID))
					o.ObserveInt64(conex, int64(oc.Abiertas), metric.WithAttributes(f, attribute.String("estado", "abiertas")))
					o.ObserveInt64(conex, int64(oc.EnUso), metric.WithAttributes(f, attribute.String("estado", "en_uso")))
					o.ObserveInt64(conex, int64(oc.Ociosas), metric.WithAttributes(f, attribute.String("estado", "ociosas")))
					o.ObserveInt64(cola, int64(oc.EnCola), metric.WithAttributes(f))
				}
				return nil
			}, conex, cola)
		}
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

func firstErr(es ...error) error {
	for _, e := range es {
		if e != nil {
			return e
		}
	}
	return nil
}

// Manejador expone las métricas para el listener administrativo.
func (m *Metricas) Manejador() http.Handler {
	return promhttp.HandlerFor(m.Registro, promhttp.HandlerOpts{})
}

// Cerrar libera el proveedor.
func (m *Metricas) Cerrar(ctx context.Context) error { return m.proveedor.Shutdown(ctx) }

// ClaseEstado agrupa el código en su clase (A29).
func ClaseEstado(c int) string { return strconv.Itoa(c/100) + "xx" }

// RegistrarPeticion registra los histogramas y el contador de una petición.
// Solo etiquetas de valores cerrados por el catálogo o el vocabulario (A29):
// nunca path, consumidor, IP ni version_snapshot (A31).
func (m *Metricas) RegistrarPeticion(p *peticion.Contexto, d contrato.Descomposicion) {
	ctx := context.Background()
	servicio := SinRuta
	if p.ServiceID != 0 {
		servicio = ID(p.ServiceID)
	}
	clase := attribute.String("clase_estado", ClaseEstado(p.CodigoEstado))
	svc, tipo := attribute.String("service_id", servicio), attribute.String("tipo_conexion", p.TipoConexion)
	modo := attribute.String("modo_invocacion", d.ModoInvocacion)

	m.total.Record(ctx, d.Total.Seconds(), metric.WithAttributes(svc, tipo, clase))
	m.peticiones.Add(ctx, 1, metric.WithAttributes(svc, tipo,
		attribute.Int("codigo_estado", p.CodigoEstado), attribute.String("codigo", string(p.Codigo))))

	// A28: una petición rechazada por SATURACION queda fuera del gateway
	// propio y del runtime; sí cuenta en la adquisición y en la tasa de error.
	if !d.AdquisicionRechazada {
		m.propio.Record(ctx, d.GatewayPropio.Seconds(), metric.WithAttributes(svc, tipo, modo, clase))
	}
	if d.HuboRuntime {
		m.runtime.Record(ctx, d.Runtime.Seconds(), metric.WithAttributes(svc, tipo, modo, clase))
	}
	if d.HuboAdquisicion {
		resultado := "obtenida"
		if d.AdquisicionRechazada {
			if p.Codigo != contrato.Saturacion {
				return // falla de conexión: ni obtenida ni saturación (ver fase8.md)
			}
			resultado = "saturacion"
		}
		m.adquisicion.Record(ctx, d.Adquisicion.Seconds(), metric.WithAttributes(
			attribute.String("fuente_id", ID(p.FuenteID)), tipo, attribute.String("resultado", resultado)))
	}
}

// CuotaRechazada implementa despacho.Observador.
func (m *Metricas) CuotaRechazada(serviceID int64, alcance string) {
	m.rechazosCuota.Add(context.Background(), 1, metric.WithAttributes(
		attribute.String("service_id", ID(serviceID)), attribute.String("alcance", alcance)))
}

// ViolacionContrato implementa despacho.Observador.
func (m *Metricas) ViolacionContrato(serviceID int64, tipo string) {
	m.violaciones.Add(context.Background(), 1, metric.WithAttributes(
		attribute.String("service_id", ID(serviceID)), attribute.String("tipo", tipo)))
}

// Reintentos implementa despacho.Observador (A38): cuenta los reintentos, no
// las peticiones.
func (m *Metricas) Reintentos(fuenteID int64, intentos int, exito bool) {
	if intentos <= 1 {
		return
	}
	resultado := "fallo"
	if exito {
		resultado = "exito"
	}
	m.reintentos.Add(context.Background(), int64(intentos-1), metric.WithAttributes(
		attribute.String("fuente_id", ID(fuenteID)), attribute.String("resultado", resultado)))
}

// IntentoRecuperacion alimenta el contador de A21.
func (m *Metricas) IntentoRecuperacion(fuenteID int64, exito bool) {
	resultado := "fallo"
	if exito {
		resultado = "exito"
	}
	m.recuperacion.Add(context.Background(), 1, metric.WithAttributes(
		attribute.String("fuente_id", ID(fuenteID)), attribute.String("resultado", resultado)))
}

// Recarga alimenta el contador de recargas (aplicada / rechazada / fallida).
func (m *Metricas) Recarga(resultado string) {
	if resultado == "sin_cambios" {
		return
	}
	m.recargas.Add(context.Background(), 1, metric.WithAttributes(attribute.String("resultado", resultado)))
}
