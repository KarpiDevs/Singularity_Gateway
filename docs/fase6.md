# Fase 6 · Parámetros, envelope y camino único de error

**Estado:** ✅ terminada · 2026-09-23
**Decisiones:** A5, A13, A15, A16, A18, A26, A35, A40, A42 §4, A44 §4

## Qué se hizo

| Tema | Archivo | Detalle |
|---|---|---|
| Extracción por origen (A40) | `internal/nucleo/extraccion` | `PATH` (variables ya decodificadas), `QUERY` y `HEADER` (primer valor), `BODY` (cuerpo completo), `CONTEXTO` (vocabulario cerrado de A35), `CONSTANTE` (defecto ya convertido en el snapshot) |
| Conversión | `internal/nucleo/parametros` (fase 3) | Catálogo cerrado; `DECIMAL` como cadena |
| Obligatoriedad y defecto | `extraccion.Extraer` | Tabla de A40 completa; ausente y no obligatorio **no viaja** |
| Parámetro de cuerpo | `leerCuerpo` | `Content-Type` verificado **antes de leer**; lectura acotada al límite del servicio (413 al excederlo); buena formación con `json.Valid`, **sin deserializar** |
| No declarados (A40) | | Se descartan en silencio; `peticion_completada` registra `parametros_descartados` (cantidad, nunca nombres) |
| `PARAMETRO_INVALIDO` | | `detalles` = nombre del parámetro (`cuerpo` para el de origen `BODY`), **nunca el valor**; un único error, el primero en orden declarado |
| Delegación | `despacho.Pipeline` | Plazo del servicio con `context.WithTimeout` (Bloque D); grabador en el contexto (A28); toma de instancia con reintento único si fue retirada por una recarga; `RegistrarResultado` alimenta la regla de A41 |
| Validación del envelope (A18) | `internal/nucleo/envelope` | Límite de respuesta (A42), `500` → 502 `ENVELOPE_NO_CONFORME` + `violacion_contrato` (ERROR), allowlist de A13 con prefijos `X-SyN-` / `X-SingularityC-`, sustitución de cuerpo 5xx solo en passthrough + `respuesta_upstream_sustituida` |
| Escritura | `despacho.Pipeline` | Cabeceras admitidas sin pisar las del gateway; cuerpo escrito tal cual (A5) |
| Camino único de error (A26, A44 §4) | `internal/nucleo/errores` (fase 4) | `application/json`, `codigo` / `mensaje` genérico / `detalles` |
| Eventos (A32) | | `error_runtime` (WARN; ERROR si es `FALLO_INTERNO`) con `codigo_nativo` y `mensaje_nativo` truncado — **solo en el log**; `cabeceras_descartadas` una vez por petición y solo nombres |
| `peticion_completada` (A32) | `internal/observabilidad/peticion.go` | Una línea por petición después de escribir la respuesta; segmentos inexistentes omitidos; `intentos` solo si intervino conector; `sin_ruta` + `path_intentado` en 404 |

## Criterio de terminación

| Criterio del plan | Test | Resultado |
|---|---|---|
| Cuerpo mal formado → 400 antes de tomar conexión alguna | `TestCuerpoMalFormadoAntesDeConexion`: 0 ejecuciones del conector; tampoco se registra adquisición | ✅ |
| Un `DECIMAL` de 38 dígitos llega al conector sin pérdida | `TestParametrosAlConector`: `12345678901234567890.123456789012345678` idéntico | ✅ |
| Una fuente que devuelve `500` produce `502 ENVELOPE_NO_CONFORME` | `TestFuente500` (el cuerpo de la fuente no llega; `violacion_contrato` con 500→502) | ✅ |
| Una cabecera fuera de la allowlist no llega al consumidor | `TestAllowlistCabeceras`: `Set-Cookie`, CORS, HSTS, `X-SingularityC-*`, `Cache-Control` y un `X-Request-Id` falsificado no pasan; `Location`, `Content-Type` y `X-SyN-*` (multivalor) sí; el valor de `Set-Cookie` no llega al log | ✅ |

Además: detalles con nombre y sin valor, primer error en orden (`TestParametroInvalidoDetalles`); cuerpo opaco byte a byte en un rechazo de negocio 422 (`TestCuerpoOpaco`); `ORA-00942` → 502 sin texto nativo y con `error_runtime` (`TestErrorRuntimeSinDetalleNativo`); passthrough 503 sustituido y 404 intacto (`TestPassthrough5xxSustituido`); una línea `peticion_completada` por petición (`TestPeticionCompletadaSiempre`).

## Supuestos (a revisar)

| Tema | Supuesto |
|---|---|
| Valores repetidos | `QUERY` y `HEADER` toman el **primer** valor |
| No declarados contados | Solo parámetros de consulta; las cabeceras no se cuentan (siempre hay cabeceras estándar y serían ruido) |
| Nombre público del `BODY` | `cuerpo` en `detalles` (no tiene `nombre_origen`; `nombre_destino` es interno de la fuente) |
| Código de estado fuera de 100–599 | Se trata como violación de contrato (`estado_invalido`) → 502 |
| **Sustituto del 5xx de passthrough** | 503 → `FUENTE_NO_DISPONIBLE`; 504 → `TIEMPO_AGOTADO`; el resto → `FALLO_SERVICIO` conservando el código del upstream. A16 fija la sustitución pero no qué código del vocabulario usar. **Pregunta abierta** (el passthrough es de Release 2) |
| Límite de respuesta | El núcleo verifica el tamaño del envelope; el conector recibe el límite en `PoliticaFuente.RespuestaMaxBytes` (estilo R6) para cortar **durante la lectura** (A42) |
| Instancia retirada | Si una recarga retira la instancia entre la lectura de la generación y la toma, se reintenta una vez contra la vigente |
