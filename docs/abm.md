# ABM · Administración visual del catálogo

**Estado:** ✅ primera versión · fuentes, servicios y parámetros
**Decisiones:** Bloque A.4, A22, A35, A36, A40, A41, A44 §2 · **Resoluciones:** R11–R14 (en `CLAUDE.md`)

## Uso

```bash
docker compose --profile abm up -d          # http://localhost:8090 · credencial de desarrollo: dev-abm
```

En despliegue: imagen objetivo `abm` del Dockerfile (179 MB, sin Instant Client), variables `SING_CATALOGO_DSN`, `SING_ABM_CREDENCIAL`, `SING_ABM_DIRECCION` (defecto `:8090`) y `SING_ABM_COOKIE_SEGURA=true` detrás de TLS. **No se publica hacia afuera**: es una herramienta interna.

## Ejemplo: fuente HTTP sobre PokeAPI

`herramientas/ejemplos/pokeapi_abm.sh` carga por el ABM una fuente `http` sobre `https://pokeapi.co/api/v2`, con método de prueba `/pokemon/ditto`, tres servicios (`GET /pokemon/{nombre}` con parámetro PATH, `GET /pokemon` con `limite`/`desde` mapeados a `limit`/`offset`, y el passthrough `GET /pokeapi/**`) y los permisos de `app-demo`. Verificado contra la API real: la fuente queda `DISPONIBLE`; `pikachu` responde 200 (runtime ~79 ms, gateway propio ~0,5 ms para 300 KB); un pokémon inexistente devuelve el 404 del upstream con su cuerpo; `limite=abc` da 400 `PARAMETRO_INVALIDO` sin llamar a la API; sin token, 401.

## Pantallas

| Pantalla | Qué permite |
|---|---|
| Ingresar | Credencial (`SING_ABM_CREDENCIAL`) |
| Fuentes | Listado con tipo, estado y servicios publicados; alta eligiendo el tipo |
| Fuente | Nombre, descripción y **formulario de conexión por tipo** (Oracle, PostgreSQL, HTTP) más sección **avanzada** en JSON para lo que el formulario no cubre (p. ej. `retorno`). Publicar / despublicar / eliminar (solo sin servicios). Lista de sus servicios |
| Despublicar fuente | Doble verificación de A36: muestra los servicios publicados que caen en cascada y exige confirmar |
| Servicio | Método, ruta pública, operación, forma de retorno (solo en fuentes de base de datos), cuota, plazo y cuerpo máximo. Publicar / despublicar / eliminar (solo en borrador) |
| Parámetros (en el servicio) | Tabla editable: orden, origen, nombre de origen (con sugerencias del vocabulario de CONTEXTO), destino (según el tipo de fuente), nombre de destino, tipo, obligatorio, valor por defecto |

## Valores por defecto

| Situación | Comportamiento |
|---|---|
| **Alta** de fuente, servicio o parámetro | Los campos vienen cargados con el valor que aplicaría el gateway; si no se cambian, quedan escritos |
| **Edición** de algo existente | Un campo vacío queda vacío y muestra «defecto: X» como indicación; no se escribe nada que nadie eligió. Si el valor difiere del defecto, se indica cuál es |

| Dato | Defecto | Origen del valor |
|---|---|---|
| Intervalo de reintento / intentos de recuperación | 60 s / 5 | `fuentes.DefectosCore` (A21, §7) |
| Tiempo máximo de verificación | 10 s | `fuentes.DefectosCore` (A20). Nota: escrito en la fuente, prevalece sobre `SING_VERIFICACION_TIEMPO_MAX` del gateway |
| Factor de cola | 2 | `fuentes.DefectosCore` (A27) |
| Máx. conexiones | Oracle 10 · PostgreSQL 10 · HTTP 20 | Constantes de cada conector |
| Máx. ociosas / vida máxima (Oracle) | 2 / 900 s | Constantes del conector Oracle |
| Modo de invocación (Oracle) | `direct` | A6, A41 |
| Plazo del servicio / cuerpo máximo | 60 000 ms / 10 MB | `snapshot.PlazoMaximoPorSolicitud`, `configuracion.DefectoCuerpoMaxBytes` |
| Forma de retorno del servicio | La primera admitida por el tipo (`TERNA`) | R8 |
| Orden del parámetro nuevo | Máximo existente + 1 | A40 |

Los defectos del núcleo se leen de sus constantes. Los de cada conector se repiten en el ABM, que no puede importar el conector Oracle (requiere cgo), y **cada conector tiene un test** (`TestDefectosCoincidenConABM`) que falla si dejan de coincidir.

Al hacerlo se corrigió un error de los conectores Oracle y PostgreSQL: una `verificacion` sin `operacion` (por ejemplo, solo con el tiempo máximo) invalidaba la configuración. Ahora sin operación no hay método de prueba y la fuente queda en el nivel base.

## Garantías

- **Las reglas las impone la base** (A44 §2): el ABM no valida por su cuenta lo que ya validan los triggers. Muestra sus rechazos con un mensaje legible (ambigüedad de rutas, identificador de operación, publicación con la fuente en borrador, vocabulario de CONTEXTO, parámetro BODY, etc.).
- **Secretos solo como referencia** (A22): el campo de clave o credencial guarda `{"$secreto":"NOMBRE"}` y rechaza lo que no parece un nombre de variable. Un valor literal guardado antes **no se muestra jamás** (la pantalla avisa que existe) y se conserva al guardar si no se reemplaza.
- **Cada escritura incrementa `sing_catalogo_version`** en la misma transacción: el gateway la aplica en el próximo sondeo (≤ 60 s) o de inmediato con `POST /recarga`.
- **Despublicación en cascada** (A36): una única transacción; la lista confirmada se valida en el servidor contra la vigente (`FOR UPDATE`) y se rechaza si cambió.
- **Acceso**: credencial comparada en tiempo constante; cookie de sesión `HttpOnly` y `SameSite=Strict` (8 h, en memoria); los POST exigen que `Origin`/`Referer` sean el propio sitio; `Content-Security-Policy` y `X-Content-Type-Options`.
- **El gateway no cambia**: no escribe en la base, no conoce al ABM. El conocimiento de los formularios por tipo vive en el ABM, fuera del núcleo.

## Verificación

- `internal/abm/abm_integracion_test.go` (PostgreSQL real): acceso y CSRF; flujo completo fuente → servicio → parámetros → publicar, **y el gateway construye un snapshot válido con lo cargado desde las pantallas**; rechazos de trigger visibles (operación inválida, ambigüedad, CONTEXTO fuera del vocabulario, publicar con fuente en borrador); secretos (literal no mostrado y conservado, valor rechazado como referencia); cascada con lista desactualizada rechazada sin efectos y con lista correcta aplicada.
- `internal/abm/detalles_test.go`: ida y vuelta formulario ↔ `detalles_conexion` sin pérdida; validaciones del formulario.
- Humo en compose: las 11 pantallas responden 200 y se renderizan completas sobre la semilla dev.

## Supuestos y límites de esta versión

| Tema | Decisión |
|---|---|
| Tipos con formulario | `oracle`, `postgres`, `http` (fijos en el ABM). Un tipo nuevo necesita su formulario |
| Tipo de una fuente | No se cambia desde la pantalla después del alta |
| Sesiones | En memoria: reiniciar el ABM obliga a ingresar de nuevo; una sola credencial compartida (sin usuarios individuales) |
| Auditoría | Los campos `modificado_por` registran el usuario de base del ABM, no la persona |
| Edición de algo publicado | Se aplica en el próximo sondeo: no hay versionado con reversión (diferido, §9.3) |
| Sin límite de intentos de ingreso | Aceptable en red interna; a revisar si el ABM se expone más |
| Fuera de esta versión | Consumidores y grants (`sing_clientes`, `sing_clientes_servicios`), aplicar la recarga en las réplicas desde la pantalla, marca de cascada para republicar (A36 🟡) |
