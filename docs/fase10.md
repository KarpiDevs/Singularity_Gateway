# Fase 10 · Release 2: conectores PostgreSQL y HTTP

**Estado:** ✅ terminada · 2026-09-28
**Decisiones:** A14, A15, A20, A26, A27, A28, A38, A41, A42 · **Resoluciones nuevas:** R7–R10 (en `CLAUDE.md`)

## Decisiones cerradas antes de empezar (§13.3)

| # | Tema | Resolución |
|---|---|---|
| R7 | Error de aplicación en PostgreSQL | `RAISE EXCEPTION` sin `ERRCODE` (P0001) → 400 con el `MESSAGE`; otro SQLSTATE → 502 sin detalle |
| R8 | Firma de la terna en PostgreSQL | Mismas formas que Oracle (`TERNA`, `JSON_CLOB`), notación nombrada |
| R9 | Falla de conexión HTTP tras el reintento | 503 `FUENTE_NO_DISPONIBLE` |
| R10 | Redirecciones 3xx | No se siguen; viajan en el envelope |

CORS sigue diferido (A42 §5): no apareció un consumidor de navegador.

## Qué se hizo

| Pieza | Archivo | Detalle |
|---|---|---|
| Código compartido entre conectores | `internal/conector/comun` | Lectura de la terna (cabeceras y documento `JSON_CLOB`) y cola de A27. El conector Oracle pasó a usarlo |
| Conector PostgreSQL | `internal/conector/postgres` | `pgxpool`; `SELECT … FROM op(arg => $1, …)` con parámetros **sin tipo** (el motor infiere el tipo por nombre y pgx codifica: `DECIMAL`, fechas y JSON viajan como texto, sin punto flotante); `TERNA` (`codigo_http`, `cabeceras::text`, `respuesta::text`) y `JSON_CLOB` (`::text`); cola A27; verificación en dos niveles; traducción R7; `pool.Stat()` como ocupación; `ValidarServicio` (R5) |
| Conector HTTP | `internal/conector/http` (paquete `conectorhttp`) | Parámetros por destino (`PATH` escapado, `QUERY`, `HEADER`, `BODY` como documento o como objeto de campos con `DECIMAL` exacto); **passthrough** con la operación terminada en `/**`: reenvía método, remanente sin decodificar, consulta, cuerpo como flujo y cabeceras salvo las de conexión y **`Authorization` (A35)**; cabeceras fijas y credencial desde `detalles_conexion`; `httptrace` para las marcas (`GotConn` = post-conexión y pre-runtime; cuerpo leído por completo = post-runtime); **reintento único solo si no se escribió la petición** (A38), contando también los reintentos internos del `Transport`; sin seguir redirecciones (R10); corte al superar 32 MB (A42) |
| Esquema | `migraciones/esquema/0003_postgres_r8.sql` | `forma_retorno` obligatoria también en `postgres` (y `OBJETO` solo en Oracle); validación del identificador de función. **Nueva migración**: los scripts aplicados no se editan |
| Semilla dev | `migraciones/semillas/dev/0002_release2.sql` | Fuente `postgres-demo` con dos servicios; `erp-passthrough` publicado con operación `/**`; upstream `nginx` en el perfil `upstream` del compose |
| Registro (A8) | `cmd/gateway/main.go` | Dos líneas de import en blanco |

## Criterio de terminación

> «Incorporar los dos conectores no modificó una sola línea de `internal/nucleo` ni de `internal/contrato`.»

✅ **Verificado con huella sha256** de los 33 archivos de ambos paquetes, tomada antes de empezar la fase y comparada al terminar: **idénticos**.

### Esfuerzo medido (evidencia del objetivo específico 3)

| Pieza | Líneas Go |
|---|---|
| Conector PostgreSQL | 417 |
| Conector HTTP | 452 |
| Código compartido (`comun`) | 102 (extraído en parte del conector Oracle) |
| Tests de los dos conectores | 503 |
| Cambios fuera de los conectores | 2 líneas de import en `main`; 1 migración de esquema (exigida por R8, no por el contrato); semilla; compose |

Lo que **no** hizo falta tocar: enrutamiento, autenticación, cuotas, parámetros, validación del envelope, observabilidad, ciclo de vida de fuentes, snapshot. Las interfaces opcionales `ValidadorServicios` (R5), `InformantePolitica` (R6) e `InformanteOcupacion` —definidas durante Release 1— bastaron para las reglas propias de cada tipo.

### Verificación

| Prueba | Resultado |
|---|---|
| HTTP (`http_test.go`, servidores `httptest` reales) | ✅ destinos y escape de PATH; `DECIMAL` exacto en el cuerpo; cabecera no declarada que no llega; passthrough con remanente `a%2Fb`, cuerpo crudo, cabeceras de conexión quitadas y **token del consumidor no reenviado**; 302 no seguido; conexión rechazada → **2 intentos**, 503, sin runtime; corte después de escribir → 502 **sin reenvío**; plazo → 504; respuesta excedida → 502; verificación BASE sin red y DECLARADA con 2xx |
| PostgreSQL (`postgres_integracion_test.go`, PostgreSQL 17 real) | ✅ nivel DECLARADO; DECIMAL de 38 dígitos; BOOLEAN; P0001 → 400 «Cliente bloqueado»; 42P01 → 502 sin texto; rechazo de negocio 422 intacto; plazo → 504; cuerpo JSON de ~60 000 caracteres multibyte que vuelve byte a byte (tipo `json`); `date`/`timestamptz` correctos; argumento opcional agregado sin romper el enlace; 6 solicitudes con `max_abiertas=2`, `factor_cola=1` → 4 ok y 2 `SATURACION`, ocupación `en_uso=2`, `en_cola=2` |
| Catálogo | ✅ 3 casos nuevos de trigger (R8); la semilla dev construye un snapshot con 6 servicios de 3 tipos |
| Extremo a extremo desde la imagen | ✅ las tres fuentes `DISPONIBLE` por método declarado; PostgreSQL TERNA 200, P0001 400, JSON_CLOB 201 con UTF-8; passthrough nginx 200 y 404 con su cuerpo; Oracle sin cambios |
| Suite | ✅ `make test` y `make integracion` con `-race` |

## Hallazgos para el informe

1. **Ruido de A13 en el passthrough.** Toda respuesta de un upstream estándar trae `Date`, `Server`, `ETag`, `Last-Modified`, `Accept-Ranges`: se descartan, se registra `cabeceras_descartadas` (WARN) y crece `gateway.violaciones_contrato{tipo="cabecera_filtrada"}` **en cada petición**. Es A13 aplicado al pie de la letra, pero convierte una métrica de «violación de contrato» en ruido para el passthrough y quita cabeceras de caché útiles (limitación 2 de A16). **Pregunta:** ¿se amplía la allowlist para el passthrough, o el descarte de esas cabeceras deja de contar como violación?
2. **`jsonb` normaliza.** Una función que devuelva `jsonb` en `JSON_CLOB` reordena claves y espacios: el gateway no reserializa, pero el motor sí. La guía indica usar `json`.
3. **Límite de respuesta en PostgreSQL.** pgx materializa la fila completa antes de devolverla: el límite de 32 MB se verifica **después** de leer, no durante (A42 pide cortar durante la lectura). Oracle (LOB) y HTTP sí cortan durante la lectura.
4. **`FECHA_HORA` en PostgreSQL** llega como `timestamptz`, que no conserva el desplazamiento (limitación del tipo del motor, no del conector); el instante es exacto.

## Supuestos (a revisar)

| Tema | Supuesto |
|---|---|
| **Convención del wildcard en HTTP** | La operación de un servicio wildcard termina en `/**` (validado por R5 en ambos sentidos). A15 pone la detección en el conector, pero la `Solicitud` no dice si el servicio es wildcard |
| Método hacia el upstream | El de la petición del consumidor |
| `detalles_conexion` HTTP | `base`, `credencial` (→ `Authorization: Bearer`), `cabeceras` fijas, `pool.max_abiertas` (→ `MaxConnsPerHost`), `pool.factor_cola`, `verificacion.ruta` (2xx = DECLARADO), `recuperacion` |
| `detalles_conexion` PostgreSQL | `conexion.cadena` (URL/DSN pgx) + `usuario` + `clave`; `pool.max_abiertas`, `min_abiertas`, `vida_maxima_s`, `factor_cola`; `retorno.salida_*` y `clave_*` como en Oracle |
| Reintento del passthrough con cuerpo | Solo sin cuerpo: un flujo no se puede reenviar con garantías |
| Cabeceras en el passthrough | Se reenvían todas las del consumidor salvo las de conexión, `Authorization`, `Host` y `Content-Length`; las constantes declaradas prevalecen |
| Runtime en PostgreSQL | Incluye la transferencia de la fila (llega con el resultado, es devolución del control por el driver, A28) |

## Pendientes

- Pregunta del hallazgo 1 (allowlist en passthrough).
- El conector HTTP no implementa `InformanteOcupacion` (el `Transport` no expone ocupación); la cola sí aplica.
