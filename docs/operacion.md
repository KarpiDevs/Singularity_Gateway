# Procedimientos operativos

Derivados de A10, A21, A23, A25, A42, A43 y A44. El listener administrativo (puerto 9090 por defecto) **no se publica**; las operaciones mutantes exigen `Authorization: Bearer $SING_CREDENCIAL_ADMIN`.

## Despliegue

| Requisito | Por qué |
|---|---|
| Publicar solo el puerto público (8080) | A42 §3 |
| Volumen persistente por réplica en `SING_SNAPSHOT_RUTA` (defecto `/var/lib/singularity/snapshot.json`) | Sin él no hay arranque degradado (A43 §6) |
| `SING_PROXIES_CONFIABLES` = exactamente las direcciones del balanceador | Único control contra la falsificación de `peticion.ip` (A42 §1–2) |
| TLS termina en el balanceador | El tramo balanceador–gateway es de red, no cifrado de aplicación (A42 §2) |
| Sesiones por base: `max_abiertas × 2 × réplicas` | Durante una recarga coexisten dos pools hasta 60 s (A23, A24) |
| Variables obligatorias: `SING_CATALOGO_DSN`, `SING_CREDENCIAL_ADMIN`, `SING_JWKS`, `SING_AUDIENCIA` | Sin ellas el proceso no arranca |
| Secretos de fuente como variables con el nombre de la referencia, **siempre con el prefijo `SING_SECRETO_`** (`{"$secreto":"SING_SECRETO_ORACLE_HELIOS_CLAVE"}` → `SING_SECRETO_ORACLE_HELIOS_CLAVE`). Otro nombre deja la fuente `NO_DISPONIBLE` (clase `construccion`) | A22, R17 |
| `SING_CUERPOS_EN_VUELO_MAX_BYTES` (defecto 64 MB, ≥ `SING_CUERPO_MAX_BYTES`): suma de cuerpos entrantes en curso. Dimensionar con ~3× por cuerpo dentro de la memoria del contenedor | R15 |

Aplicar el esquema y las semillas: `migrar -dsn … [-semillas <entorno>]` (incluido en la imagen). Es idempotente.

## Publicar un cambio de catálogo

1. Insertar/actualizar filas (los triggers validan, A44 §2).
2. `UPDATE sing_catalogo_version SET version = version + 1;`
3. Las réplicas lo aplican en **hasta 60 s** (A43 §5). Para aplicarlo ya: `POST /recarga` en cada réplica.
4. Verificar en `GET /estado`: `version_snapshot` nueva y `ultimo_rechazo` vacío. **Una recarga rechazada no es silenciosa**: `ultimo_rechazo.violaciones` trae la regla y las filas; el snapshot anterior sigue sirviendo.

## Deshabilitar un consumidor

1. `UPDATE sing_clientes SET habilitado = false WHERE …;` (o el grant en `sing_clientes_servicios`) e incrementar la versión.
2. **`POST /recarga` en todas las réplicas.** Sin ese paso la deshabilitación demora hasta un ciclo de polling (60 s), y un token ya emitido sigue siendo válido hasta su `exp` + 30 s (A10, A25, A43).

## Rotar la clave de verificación de tokens

La rotación es por solapamiento y **exige reiniciar las réplicas** (A44 §1): las claves se leen una sola vez.

1. Agregar la clave nueva al JWK Set (`SING_JWKS`), conservando la anterior.
2. Reinicio escalonado de las réplicas. El arranque falla si el JWK Set es inválido: se detecta en la primera réplica.
3. Recién entonces el emisor empieza a firmar con la clave nueva.
4. Cuando expiren los tokens firmados con la anterior, quitarla y reiniciar de nuevo.

## Fuente caída

- `GET /estado` muestra el estado por fuente (`DISPONIBLE`, `NO_VALIDADO`, `NO_DISPONIBLE`, `INACTIVO`), el intento y la clase del último fallo.
- `NO_DISPONIBLE`: el gateway reintenta solo (5 intentos, uno por minuto, o lo declarado en `detalles_conexion.recuperacion`). Mientras tanto sus servicios responden `503 FUENTE_NO_DISPONIBLE` y el resto del catálogo sirve (A21).
- `INACTIVO`: se agotaron los reintentos. Corregir la causa y `POST /fuentes/{id}/reactivar`. Una recarga del catálogo **no** reactiva una fuente `INACTIVO` (A23).
- Cambio de datos de conexión de una sola fuente: `POST /fuentes/{id}/reactivar` después de actualizar la fila y la versión; evita reabrir todos los pools.

## Arranque degradado desde disco

Si la base de configuración no responde al arrancar (o su catálogo no valida), la réplica levanta con el último snapshot persistido si tiene **menos de 24 h** (A43).

- `GET /estado` → `"origen": "disco"`; el log registra el evento `arranque` con la antigüedad.
- La réplica sirve normalmente y `GET /disponibilidad` responde 200: no se la retira del balanceo.
- Cuando la base vuelve, el polling reconstruye y el origen pasa a `base` sin intervención.
- Incidente prolongado con un snapshot de más de 24 h: arrancar con `SING_SNAPSHOT_IGNORAR_ANTIGUEDAD=true`. Queda registrado en ERROR y visible en `/estado` (`antiguedad_anulada`). **Riesgo:** consumidores deshabilitados y servicios despublicados en ese intervalo siguen vigentes.
- Sin base y sin archivo válido, el proceso **no arranca** (es la conducta correcta: sin catálogo respondería 404 a todo).

## Sondas y diagnóstico

| Ruta | Credencial | Uso |
|---|---|---|
| `GET /vitalidad` | No | El proceso responde |
| `GET /disponibilidad` | No | Hay snapshot cargado; no depende del estado de las fuentes |
| `GET /estado` | No | Origen, versión, recargas, estado por fuente |
| `GET /metricas` | No | Prometheus |
| `POST /recarga` | Sí | Recarga forzada |
| `POST /fuentes/{id}/reactivar` | Sí | Operación por fuente |
| `/debug/pprof/*` | Sí | Solo con `SING_PPROF_HABILITADO=true` |

## Corridas de evaluación (Release 3)

- Sin recargas durante la corrida; `herramientas/percentiles -esperadas N` descarta la corrida si hay más de una versión o si las líneas no coinciden con las peticiones enviadas (A31, A32).
- `trace_id` distinto por petición: el muestreo decide por `trace_id` (A33).

## Consumidores que envían cuerpos grandes (R15)

Cuando la suma de cuerpos en curso supera `SING_CUERPOS_EN_VUELO_MAX_BYTES`, el gateway responde 503 `SATURACION` **sin leer el cuerpo y cierra la conexión**, igual que con el 413. Un cliente que todavía está enviando puede ver la conexión cortada (`connection reset`, `broken pipe`) en lugar del 503. Es el comportamiento elegido (no se drena el cuerpo). Recomendación para los consumidores de cuerpos de más de ~1 MB:

- enviar `Expect: 100-continue`: el cliente no envía el cuerpo hasta que el gateway lo pide, y recibe el 503 limpio;
- tratar un corte de conexión durante el envío como un 503 y reintentar con espera, no de inmediato.
