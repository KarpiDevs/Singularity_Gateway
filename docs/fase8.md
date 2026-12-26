# Fase 8 · Observabilidad

**Estado:** ✅ terminada · 2026-09-24
**Decisiones:** A28, A29, A30, A31, A32, A33

## Qué se hizo

| Tema | Archivo | Detalle |
|---|---|---|
| Histogramas (A30) | `internal/observabilidad/metricas.go` | Cuatro métricas separadas en **segundos**: `http.server.request.duration`, `gateway.propio.duracion`, `gateway.runtime.duracion`, `gateway.adquisicion_conexion.duracion`, con los límites de A30 como constantes en código (`metric.WithExplicitBucketBoundaries`) |
| Etiquetas (A29) | | `service_id` (`sin_ruta` si no hubo ruta), `tipo_conexion`, `modo_invocacion`, `clase_estado` en histogramas; `codigo_estado` y `codigo` solo en el contador `gateway.peticiones`; adquisición por `fuente_id` y `resultado` |
| Estado y saturación (A29) | | `gateway.fuente.estado` (1 en el estado vigente, 0 en los otros tres), `gateway.fuente.recuperacion.intentos`, `gateway.fuente.conexiones` (abiertas/en_uso/ociosas), `gateway.fuente.cola`, `gateway.snapshot.recargas`, `gateway.violaciones_contrato`, `gateway.cuota.rechazos`, `gateway.reintentos`, colectores estándar de Go y del proceso |
| Versión (A31) | | `gateway.snapshot.version`: gauge **sin etiquetas** cuyo valor es la versión; nunca etiqueta |
| Cardinalidad (A29) | | `sdkmetric.WithCardinalityLimit(SING_METRICAS_LIMITE_CARDINALIDAD)`, 2000 por defecto |
| Exposición | `borde.Admin` `/metricas` | Exportador Prometheus de OTel sobre un registro propio, en el listener administrativo |
| Ocupación del pool | `contrato.InformanteOcupacion` (opcional), `oracle.Ocupacion` | `db.Stats()` y la cola de A27 llegan a las métricas sin que el núcleo conozca el driver |
| Trazas (A33) | `internal/observabilidad/trazas.go` | `TraceIDRatioBased` **sin `ParentBased`** (decide por `trace_id` e ignora la marca entrante), 10 % por defecto (`SING_TRAZAS_PROPORCION`); continúa el `trace_id` de `traceparent`; lotes con descarte; exportación OTLP/HTTP si hay `SING_OTLP_ENDPOINT` |
| Spans (A29) | `Trazas.Finalizar` | `gateway` (patrón de ruta, ids, versión, `codigo` ante error) y los hijos `adquisicion_conexion` (siempre que intervino el conector; con error y sin `runtime` ante saturación) y `runtime`, **armados con las marcas del grabador**: los conectores no conocen OpenTelemetry |
| Log por petición (A32) | `observabilidad.Completador` | Una única descomposición alimenta log, métricas y trazas, después de escribir la respuesta |
| Percentiles de evaluación (A29) | `internal/observabilidad/evaluacion`, `herramientas/percentiles` | Percentiles exactos por petición; excluye `SATURACION` del gateway propio y reporta aparte las peticiones con `intentos > 1` (A38); **descarta la corrida** con más de una `version_snapshot` (A31) o con líneas ≠ peticiones enviadas (A32) |

## Criterio de terminación

| Criterio del plan | Evidencia | Resultado |
|---|---|---|
| Los percentiles de evaluación salen del registro por petición, no del histograma | `herramientas/percentiles` + `evaluacion.TestPercentilesExactos` (p50/p95/p99 exactos sobre 100 peticiones) y `TestDescarteDeCorrida`. Probado sobre los logs de la imagen real | ✅ |
| `peticion_completada` se escribe también cuando la petición falla antes de la delegación | `despacho_test.TestPeticionCompletadaSiempre` (404 sin ruta y 401: tres peticiones → tres líneas; sin `intentos` ni adquisición cuando no intervino conector) | ✅ |
| Medición del costo del trazado: 0 % vs proporción configurada | `BenchmarkCostoTrazado`, ver tabla | ✅ (micro-benchmark; la medición de Release 3 se hace con k6 sobre la imagen) |

Además: `TestBuckets` (último límite = plazo máximo de 60 s en total/runtime/adquisición, proporción entre límites ≤ 2,5, unidad en segundos), `TestMetricas` (series esperadas; ningún `version_snapshot`, path, consumidor ni `request_id` como etiqueta; la saturación no entra al gateway propio), `TestMuestreoIgnoraMarcaEntrante` (proporción 0 con `traceparent` muestreado → no se exporta nada y se continúa el `trace_id`), `TestSpansDesdeMarcas`.

### Costo del trazado (A33) — `BenchmarkCostoTrazado`

Pipeline completo (borde → auth RS256 → cuota → parámetros con cuerpo JSON → conector falso → envelope → log), exportación por lotes hacia un exportador que descarta. Mediana de 5 corridas de 3 s, Apple Silicon:

| Muestreo | ns/op | Diferencia contra 0 % |
|---|---|---|
| 0 % | 43 178 | — |
| 10 % (defecto) | 45 122 | **+1,9 µs (+4,5 %)** |
| 100 % | 51 365 | +8,2 µs (+19 %) |

El conector falso tiene runtime ~0, así que la diferencia es gateway propio: es el **costo de observar** que A33 pide separar del costo de la arquitectura. En la primera medición usé un `traceparent` fijo y el 10 % dio igual que el 0 %: `TraceIDRatioBased` decide por `trace_id`, así que un id constante muestrea todo o nada. Las corridas de Release 3 tienen que usar ids distintos por petición.

### Humo real

Imagen + PostgreSQL + Oracle Free: `/metricas` expone `gateway_snapshot_version 1`, `gateway_fuente_estado{estado="DISPONIBLE",fuente_id="1"} 1`, la ocupación del pool y los contadores; `docker logs … | herramientas/percentiles -esperadas 4` valida la corrida (4 líneas, 1 versión).

## Supuestos (a revisar)

| Tema | Supuesto |
|---|---|
| Nombres de métrica no fijados por A29 | `gateway.peticiones`, `gateway.fuente.estado`, `gateway.fuente.recuperacion.intentos`, `gateway.fuente.conexiones{estado}`, `gateway.fuente.cola`, `gateway.snapshot.recargas`, `gateway.violaciones_contrato`, `gateway.cuota.rechazos` |
| `clase_estado` | También `3xx` (una fuente puede devolver redirecciones con `Location`) |
| Adquisición fallida por conexión | No se registra en el histograma de adquisición: A29 define `resultado` como `obtenida`/`saturacion`. Sí cuenta en el contador de peticiones |
| Gateway propio ante saturación | Excluido del histograma y de los percentiles (A28); la línea `peticion_completada` lo conserva, porque A32 lo lista como campo por petición |
| `db.system.name` / `server.address` en el span runtime | No se emiten: son específicos del tipo y el núcleo no los conoce; el span lleva `tipo_conexion` y `operacion` |
| Exportador de trazas | OTLP/HTTP (parte de OpenTelemetry Go, R2). Sin endpoint, los spans muestreados se descartan |
| Nueva interfaz opcional | `contrato.InformanteOcupacion` (patrón de R5/R6), para `db.Stats()` sin que el núcleo conozca el driver |

## Pendientes

- Gateway propio de ~1,5 ms en el extremo a extremo con Oracle (p50, 3 peticiones): sospecho la lectura de los CLOB por `Lob` (viajes adicionales al motor) y la verificación RS256. Hay que desagregarlo con `pprof` antes de Release 3, porque es la magnitud del criterio de aceptación.
- La revisión única de los buckets (A30) va después de la primera corrida de carga.
