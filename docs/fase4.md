# Fase 4 · Borde HTTP

**Estado:** ✅ terminada · 2026-09-23
**Decisiones:** Bloque A (puntos 6–7), A26, A32, A42, A43 §4

## Qué se hizo

| Tema | Archivo | Detalle |
|---|---|---|
| Dos listeners | `internal/borde/servidor.go`, `admin.go`, `cmd/gateway/main.go` | Público (`:8080`) y administrativo (`:9090`), en puertos separados; compose publica solo el público |
| Límites (A42 §4) | `borde.NuevoServidor` | `ReadHeaderTimeout` 5 s, `IdleTimeout` 60 s, **sin** `ReadTimeout`/`WriteTimeout` |
| Cuerpo entrante | `borde.Publico`, `despacho.Manejador` | Global 10 MB **antes de resolver la ruta**: con `Content-Length` mayor → 413 sin leer; sin él, `http.MaxBytesReader`. Límite por servicio aplicado después de resolver la ruta |
| Contexto de la petición | `internal/nucleo/peticion` | `request_id`, `trace_id`, `span_id`, `t0` monótono, instante de pared, IP y protocolo, método, patrón de ruta, identidad, servicio, fuente, tipo, versión del snapshot, deadline, grabador y resultado |
| Identificadores | `borde.Identificadores` | Continúa el `trace-id` de un `traceparent` válido; `request_id` = `X-Request-Id` admisible, o el `trace-id` |
| Origen (A42 §1) | `borde.ResolverOrigen` | `X-Forwarded-For` y `X-Forwarded-Proto` solo si el par es confiable; recorrido de derecha a izquierda; lista vacía = cabeceras ignoradas |
| `X-Request-Id` | `borde.Publico` | En **toda** respuesta, incluidas 404 y 413 |
| Enrutamiento | `despacho.Manejador` | `URL.EscapedPath()` → árbol de la fase 3 (decode después de partir); 404 plano también ante método incorrecto; `path_intentado` truncado, solo para el log |
| Camino único de error | `internal/nucleo/errores` | `application/json`, `{codigo, mensaje, detalles}` con `detalles: null` cuando no aplica; `Retry-After` redondeado hacia arriba (para A34) |
| Admin sin credencial | `/vitalidad`, `/disponibilidad`, `/estado`, `/metricas` (fase 8) | Disponibilidad = hay snapshot; **no** depende de las fuentes ni del origen (A42, A43) |
| Admin con credencial | `POST /recarga`, `POST /fuentes/{id}/reactivar`, `/debug/pprof/*` | pprof solo con `SING_PPROF_HABILITADO=true` |
| Cableado | `cmd/gateway/main.go` | Configuración → pool del catálogo → gestor → ciclo → `Arrancar` → listeners → polling → apagado ordenado (`Shutdown` del público acotado a 60 s → drenaje y liberación de conectores → admin) |

## Criterio de terminación

| Criterio del plan | Test | Resultado |
|---|---|---|
| `%2F` en un segmento no fabrica segmentos falsos | `TestBarraCodificadaHTTP` (y `ruta.TestBarraCodificadaNoFabricaSegmentos`) | ✅ |
| `X-Forwarded-For` desde origen no confiable se descarta | `TestXFFNoConfiableHTTP`, `TestResolverOrigen` (8 casos, incluido el valor falsificado a la izquierda) | ✅ |
| Ninguna ruta administrativa responde en el listener público | `TestAdminNoExpuestoEnPublico` (7 rutas → 404) | ✅ |
| Cuerpo por encima del límite → 413 sin leerlo completo | `TestCuerpoExcedidoSinLeer`: un lector que cuenta bytes registra **0** leídos | ✅ |

Además: `X-Request-Id` en 200, 404 y 413; 404 con cuerpo sin pistas; admin con y sin credencial; pprof deshabilitado; sin `Read/WriteTimeout`.

**Prueba de humo real** (imagen + PostgreSQL del compose): migraciones aplicadas y reaplicadas sin cambios; 404 con `X-Request-Id`; `/estado` muestra la fuente Oracle `NO_DISPONIBLE` (clase `construccion`: el conector llega en la fase 7). Con PostgreSQL apagado y el mismo volumen, el gateway reinicia con `origen: disco` y `/disponibilidad` 200.

## Huecos y supuestos (a revisar)

| Tema | Qué hice | Por qué |
|---|---|---|
| **Cuerpo del 413** | **Sin cuerpo** (solo `X-Request-Id` y `Connection: close`) | A42 dice que 413 es el único código fuera de A26 y que `PARAMETRO_INVALIDO` lo describiría mal, pero A26 exige un único formato con vocabulario **cerrado**. Emitir un cuerpo exigiría un símbolo nuevo. **Pregunta abierta:** ¿413 sin cuerpo, o se incorpora un símbolo? |
| Mecanismo de la credencial administrativa | `Authorization: Bearer <SING_CREDENCIAL_ADMIN>`, comparación en tiempo constante; 401 con el formato común | A42 exige «credencial propia» desde el entorno sin fijar el mecanismo |
| `X-Request-Id` entrante | Se acepta si cumple `^[A-Za-z0-9._:-]{1,128}$`; si no, se usa el `trace-id` | Evita inyección en el log con un valor controlado por el consumidor |
| Formato de `request_id` generado | Igual al `trace_id` (32 hex) | Una petición sin cabeceras queda con un único identificador de correlación |
| Rutas administrativas | `/vitalidad`, `/disponibilidad`, `/estado`, `/metricas`, `/recarga`, `/fuentes/{id}/reactivar` | No están fijadas en el diseño |
| Límite por servicio | Solo se aplica si es **menor** que el global | El global se aplica antes de resolver la ruta (A42), así que un límite por servicio mayor no puede tener efecto |
| Apagado | `Shutdown` del público con 60 s, después drenaje de conectores | A24: el rechazo explícito es propio del apagado |

## Pendientes

- El manejador público todavía no tiene autenticación, cuotas, parámetros ni delegación: responde `FALLO_INTERNO` para rutas existentes. Se completa en las fases 5 y 6.
- `peticion_completada` se conecta a `OpcionesPublico.AlCompletar` en la fase 8.
