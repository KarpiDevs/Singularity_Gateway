# Singularity Gateway: estado al 28/10

Resumen de lo implementado y verificado entre las fases 0 y 10 del `Plan_Implementacion.md`. El detalle de cada fase está en `docs/faseN.md`; lo que falta, en `docs/abiertos2810.md`.

## Estado por fase

| Fase | Estado | Resultado principal |
|---|---|---|
| 0 · Preparación | ✅ | Módulo Go 1.26, toolchain en Docker, Dockerfile multi-stage con Instant Client, compose, CI |
| 1 · Esquema y migraciones | ✅ | DDL, triggers de A44 §2 (30 casos de rechazo probados), runner de migraciones propio |
| 2 · Contrato | ✅ | `internal/contrato` solo depende de la biblioteca estándar (lo verifica un test) |
| 3 · Snapshot | ✅ | Carga, validación, ciclo de vida, drenaje y persistencia en disco |
| 4 · Borde HTTP | ✅ | Dos listeners, límites de A42, IP confiable, camino único de error |
| 5 · Auth y cuotas | ✅ | JWT local (solo RS256), grants, rate limiting de ventana deslizante |
| 6 · Parámetros y envelope | ✅ | Conversión de A40, allowlist de cabeceras, 500 → 502 |
| 7 · Conector Oracle | 7.1 ✅ · 7.2 ⏳ | `TERNA` y `JSON_CLOB` en modo `direct`, probados contra Oracle Free 23 |
| 8 · Observabilidad | ✅ | Métricas, trazas, `peticion_completada`, herramienta de percentiles |
| 9 · Cierre de Release 1 | ⚠️ | Todo verificado salvo servir un servicio real de api-helios (sin acceso) |
| 10 · Release 2 | ✅ | Conectores PostgreSQL y HTTP sin modificar el núcleo ni el contrato |
| 11 · Release 3 | ⏳ | No iniciada (ver `abiertos2810.md`) |

## Resoluciones tomadas con el autor

Complementan `docs/decisiones_arquitectura.md` y están registradas en `CLAUDE.md`.

| # | Tema | Resolución |
|---|---|---|
| R1 | Versión de Go | Go 1.26 (target de §1.4; `testing/synctest` exige ≥ 1.25) |
| R2 | Dependencias | Stack de §1.4 (`pgx`, `godror`, `golang-jwt`, OpenTelemetry + Prometheus, `testcontainers-go`); migraciones con runner propio |
| R3 | DER | No existe: el DDL se derivó de las decisiones; las columnas inferidas están en `fase1.md` |
| R4 | `modo_invocacion` | Vive en `detalles_conexion`; lo informa el conector en el grabador |
| R5 | Reglas propias de cada tipo | Interfaz opcional `ValidadorServicios`; el núcleo la invoca al construir el snapshot sin saber qué valida |
| R6 | Política de reintento y verificación | El conector informa la política efectiva (`InformantePolitica`); el núcleo no lee `detalles_conexion` |
| R7 | Error de aplicación en PostgreSQL | `RAISE EXCEPTION` sin `ERRCODE` (P0001) → 400 con el mensaje; el resto → 502 |
| R8 | Firma de la terna en PostgreSQL | Mismas formas que Oracle (`TERNA`, `JSON_CLOB`) |
| R9 | Falla de conexión HTTP tras el reintento | 503 `FUENTE_NO_DISPONIBLE` |
| R10 | Redirecciones 3xx del upstream | No se siguen; viajan en el envelope |

## Actualización: ABM (administración visual)

Después del corte se agregó el ABM (R11–R14, `docs/abm.md`): binario aparte con pantallas para fuentes (formulario de conexión por tipo), servicios y parámetros, publicación y despublicación en cascada (A36). Lo cargado desde las pantallas produce un snapshot válido para el gateway (verificado con test de integración).

## Qué hace el sistema hoy

- **Catálogo en PostgreSQL** con validación en dos capas: triggers en la base y revalidación al construir el snapshot. Un candidato inválido se rechaza completo y el anterior sigue sirviendo.
- **Snapshot en memoria** con reemplazo atómico, polling cada 60 s, recarga forzada y persistencia en disco sin secretos resueltos. Si la base de configuración no responde, arranca desde disco en modo degradado.
- **Fuentes** con inicialización en paralelo, verificación en dos niveles, estados (`DISPONIBLE`, `NO_VALIDADO`, `NO_DISPONIBLE`, `INACTIVO`), reintento programado, reactivación manual y drenaje por conteo de referencias.
- **Petición**:
  1. borde (límites, `X-Request-Id`, IP confiable, traza);
  2. ruta (árbol de segmentos, 404 plano);
  3. token local y grant (401/403);
  4. cuota (429 + `Retry-After`);
  5. parámetros (400 antes de tomar conexión);
  6. conector (cuatro marcas de A28);
  7. validación del envelope;
  8. respuesta;
  9. `peticion_completada`.
- **Conectores**:
  - **Oracle** (`godror`): enlace por nombre, `TERNA` y `JSON_CLOB`, cola de A27.
  - **PostgreSQL** (`pgx`): mismas formas.
  - **HTTP**: parámetros por destino, passthrough `/**`, reintento único antes de escribir la petición.
- **Observabilidad**:
  - métricas en segundos con los buckets de A30 y la versión como gauge sin etiquetas;
  - trazas con muestreo propio del 10 %;
  - log JSON con el catálogo de eventos de A32;
  - `herramientas/percentiles`, que descarta corridas inválidas (A31, A32).
- **Administración** en puerto separado: vitalidad, disponibilidad, estado, métricas, recarga, reactivación y pprof (este último con credencial y deshabilitado por defecto).

## Criterios del plan verificados

Cada criterio de las fases 1 a 8 y de la 10 tiene su test. Los más relevantes para la defensa:

- `internal/contrato` no importa nada fuera de la biblioteca estándar.
- Los casos adversos de 2.3.5 dan 401: algoritmo `none`, `HS256` con la clave pública, `kid` desconocido, `exp` vencido, `aud` ajeno. Un token válido sin grant da 403.
- `%2F` no fabrica segmentos, `X-Forwarded-For` de un origen no confiable se descarta y las rutas administrativas no responden en el listener público.
- Un cuerpo mal formado da 400 sin tomar conexión, un `DECIMAL` de 38 dígitos llega intacto a Oracle y a PostgreSQL, y una fuente que devuelve 500 produce 502.
- Una recarga con petición en curso deja terminar la petición vieja contra su instancia. El archivo persistido no contiene secretos.
- Oracle real:
  - CLOB de salida de 1, 5 y 10 MB;
  - CLOB de entrada de más de 32 KB con UTF-8 multibyte;
  - `ORA-20001` → 400 y `ORA-00942` → 502;
  - `db.Stats()` refleja la ocupación bajo concurrencia;
  - un argumento opcional agregado no rompe el enlace.
- Corte de A28: propio + runtime + adquisición = total, dentro de la latencia medida desde fuera del handler.
- **Extensibilidad**: agregar PostgreSQL y HTTP no cambió ni una línea de `internal/nucleo` ni de `internal/contrato` (huella sha256 idéntica antes y después).
- Extremo a extremo desde la imagen, con las tres fuentes `DISPONIBLE` por su método de prueba declarado.

## Mediciones

| Dato | Valor |
|---|---|
| Imagen (linux/arm64) | 346 MB en disco / 84,5 MB comprimida |
| CLOB de salida en Oracle, gateway propio p50 / p95 | 1 MB: 10,8 / 14,0 ms · 5 MB: 43,4 / 59,0 ms · 10 MB: 83,5 / 89,5 ms |
| Costo del trazado (benchmark del pipeline) | 0 %: 43,2 µs/op · 10 %: 45,1 µs/op (+4,5 %) · 100 %: 51,4 µs/op |
| Esfuerzo de Release 2 | PostgreSQL 417 líneas, HTTP 452, código compartido 102, tests 503; fuera de los conectores, 2 líneas en `main` y 1 migración |

Son mediciones de laboratorio (Apple Silicon, Docker Desktop). No reemplazan la evaluación de Release 3.

## Hallazgos para el informe

1. **Materialización de CLOB.** En el perfil de consulta de conjunto domina el gateway propio: con 10 MB es unas tres veces el runtime, y el p95 llegó a superar el último bucket de 250 ms. Conviene reportar el gateway propio por tamaño de respuesta.
2. **`FECHA_HORA` con `godror`.** Enlazada como `time.Time`, pierde el desplazamiento del consumidor. Se corrigió enlazando texto con `TO_TIMESTAMP_TZ`.
3. **Nombres de argumento concatenados.** El enlace por nombre también escribe en el texto de la sentencia los nombres de argumento, no solo la operación (tensión con A41 y el invariante 7). Se validan contra un patrón estricto, pero el texto de la tesis debe ampliarse.
4. **Muestreo por `trace_id`.** Las corridas de carga necesitan un `trace_id` distinto por petición; con uno fijo, el 10 % muestrea todo o nada.
5. **Ruido de A13 en el passthrough.** Cada respuesta de un upstream estándar descarta `Date`, `Server`, `ETag` y `Last-Modified`, y cuenta como violación de contrato.
6. **`jsonb` en PostgreSQL** normaliza el documento; la guía indica usar `json`. **pgx** materializa la fila antes de devolverla: el límite de 32 MB se verifica después de leer, no durante la lectura.

## Documentación producida

`CLAUDE.md` · `docs/avance.md` · `docs/fase0.md` a `docs/fase10.md` · `docs/guia_servicios.md` (para quienes desarrollan servicios) · `docs/operacion.md` (procedimientos operativos) · `docs/diagramas.md` (diagramas de 2.3.3 rehechos, en Mermaid).

## Cómo reproducir

```bash
make build && make test          # compilación, vet y tests unitarios
make integracion                 # PostgreSQL + Oracle reales (testcontainers)
make imagen                      # imagen y su tamaño
docker compose --profile oracle --profile upstream up -d   # entorno de desarrollo
go run ./herramientas/tokens -client_id app-demo           # token de prueba (vía ./scripts/go.sh)
```
