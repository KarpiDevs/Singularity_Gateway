# Singularity Gateway

Gateway de integración que expone servicios de múltiples runtimes (Oracle, PostgreSQL, HTTP, LLM) bajo un contrato único, sin interpretar la respuesta de las fuentes. Prototipo de tesis: el código sostiene afirmaciones que se defienden, así que la coherencia con el diseño importa tanto como que funcione.

## Fuente de verdad

`docs/decisiones_arquitectura.md` contiene las decisiones de diseño numeradas (A1–A44), cada una con su justificación. **Es la referencia normativa.** `Plan_Implementacion.md` ordena el trabajo en fases (0–11). Antes de implementar algo, buscá la decisión que lo cubre y seguila.

Reglas de trabajo con ese documento:

- **No inventes lo que no esté decidido.** Si una decisión no cubre el caso, decilo y preguntá. Un supuesto razonable que contradice una decisión es el peor resultado posible acá.
- **Citá la decisión** en el comentario del código cuando implementes algo no obvio: `// A28: la marca la toma el conector, no el núcleo`.
- Si encontrás una **contradicción entre decisiones**, no la resuelvas por tu cuenta: señalala.
- Los supuestos de implementación que tomes (nombres de variables de entorno, formato de un id, etc.) van al `docs/faseN.md` de la fase, en la sección «Supuestos», para que se revisen.

### Resoluciones tomadas con el autor (complementan el documento)

| # | Tema | Resolución | Ajusta a |
|---|---|---|---|
| R1 | Versión de Go | **Go 1.26** (§1.4 «target 1.26»; `testing/synctest` de A34 exige ≥ 1.25); parche fijado en 1.26.12 (R20) | CLAUDE.md anterior (1.23) |
| R2 | Dependencias | Aprobado el stack de §1.4: `pgx/v5`, `godror`, `golang-jwt/jwt/v5`, OpenTelemetry Go + exportador Prometheus / `client_golang`, `testcontainers-go`. Migraciones con **runner propio** (`embed` + tabla de versiones), sin herramienta externa | A44 §3 |
| R3 | DER | No existe DER final (§13.2.2). El DDL se deriva de §6, A14, A31, A34, A35, A40–A44; las columnas inferidas quedan marcadas en `docs/fase1.md` | — |
| R4 | `modo_invocacion` | Vive en `detalles_conexion` (A41). **Lo informa el conector** en el grabador de la petición, igual que las marcas de A28; el núcleo solo lo transporta a métricas, trazas y `peticion_completada`. La `Solicitud` no lo lleva | A15 |
| R5 | Revalidación de reglas propias de un tipo (A44 §2 vs A15) | Interfaz **opcional** `contrato.ValidadorServicios`: el núcleo le pasa cada servicio al construir el snapshot sin saber qué valida; una violación rechaza el candidato. `Conector` sigue con 4 operaciones | A44, A41 («fallo de inicialización del servicio») |
| R6 | Política de reintento/verificación en `detalles_conexion` vs planificador en el núcleo (A21/A22/A23) | El descriptor lleva los **defectos del core**; el conector informa la **política efectiva** por la interfaz opcional `contrato.InformantePolitica`. El núcleo nunca lee `detalles_conexion`; el conector aplica su propio tiempo máximo de verificación | A21, A22 |
| R7 | Error de aplicación en PostgreSQL (§13.3) | `RAISE EXCEPTION` sin `ERRCODE` (SQLSTATE **P0001**) → 400 `FALLO_SERVICIO` con el `MESSAGE` en `detalles`; cualquier otro SQLSTATE → 502 sin detalle | A26 |
| R8 | Firma de la terna en PostgreSQL (§13.3) | **Mismas formas que Oracle**: `TERNA` (OUT `codigo_http`, `cabeceras`, `respuesta`) y `JSON_CLOB` (un único `json`); argumentos por notación nombrada | A41 |
| R9 | Falla de conexión/DNS/TLS HTTP tras el reintento de A38 | 503 `FUENTE_NO_DISPONIBLE` (como la adquisición en Oracle; alimenta la regla de tres fallas) | A38, A41 |
| R10 | Redirecciones 3xx del upstream | **No se siguen**: viajan en el envelope con `Location` | A15, A28 |
| R11 | Ubicación del ABM | **Binario aparte** `cmd/abm` (`internal/abm`): el gateway sigue sin escribir en la base | Bloque A.4 |
| R12 | Alcance del ABM v1 | Fuentes, servicios y parámetros (sin consumidores ni grants) | A36 |
| R13 | `detalles_conexion` en el ABM | Formulario por tipo + sección JSON avanzada; secretos solo como referencia | A22 |
| R14 | Acceso al ABM | Credencial propia `SING_ABM_CREDENCIAL`, sesión con cookie `HttpOnly`/`SameSite=Strict` | A42 |
| R15 | Cuerpos concurrentes (OOM en Release 3) | Presupuesto de bytes de cuerpo **en vuelo** en el borde, `SING_CUERPOS_EN_VUELO_MAX_BYTES` (64 MB, ≥ límite de cuerpo). Reserva el `Content-Length` (o el límite si es chunked) antes de leer; sin lugar → 503 `SATURACION` | A27, A42 §4 |
| R16 | Corte de una conexión ya adquirida (Oracle y PostgreSQL) | Sigue **502** `FALLO_SERVICIO` (resultado incierto, no se reintenta) pero **cuenta para la regla de tres fallas**: `ErrorGateway.ConexionPerdida`, la fija el conector | A41, R9 |
| R17 | Espacio de nombres de secretos | `{"$secreto":…}` solo resuelve nombres `SING_SECRETO_*`; otro nombre → fallo de construcción de la fuente. No separa secretos entre fuentes (limitación documentada) | A22, 2.3.5 |
| R18 | Query que no se descompone (`;` sin codificar, escape inválido) | 400 `PARAMETRO_INVALIDO` con `detalles: "consulta"`, antes de delegar | A40 |
| R19 | Rechazo de cuerpos grandes sin leerlos (R15 y 413) | Se responde y se cierra sin drenar; el cliente puede ver un corte en lugar del 503. **Se documenta** (`docs/operacion.md`: `Expect: 100-continue`), no se cambia | A42 §4 |
| R20 | Vulnerabilidades de la stdlib Go 1.26.8 y `x/net` v0.58.0 (govulncheck) | Durante las corridas de Release 3 no se actualizó. **Revisada el 24/12** (pedido de la revisión del libro): Go **1.26.12**, `x/net` v0.64.0, OpenTelemetry v1.47.0; govulncheck sin hallazgos; regresión repetida (unidad, integración, 62 casos de seguridad, incremental 1,5 CPU) | §1.4 |
| R21 | «Margen de variabilidad» del criterio de aceptación (fijado el 05/12, antes de ver los datos) | **Desvío robusto** (RIQ ÷ 1,349) del p95 diario de api-helios, **solo días hábiles**. Se compara con el propio p95 **global a 1000 rps con 1,5 CPU** (1,60 ms) y también con **registro único** (1,34 ms). Cumple si la sobrecarga es menor en ambos; **no concluyente** si difieren en menos de 1 ms (resolución de las cubetas). Rango, desvío y RIQ se reportan como contexto | Criterio de la Entrega 1; A28 |

## Invariantes que no se negocian

1. **El núcleo no interpreta el cuerpo de la respuesta.** Nunca se deserializa, ni para validar. La única intervención admitida es la sustitución completa en respuestas 5xx de passthrough (A5, A16, A18).
2. **El núcleo no conoce ningún driver ni tipo de fuente.** Todo lo específico vive detrás del contrato, en `internal/conector/<tipo>`. `internal/contrato` depende solo de la biblioteca estándar (A8, A17) — lo verifica un test.
3. **El vocabulario de errores es cerrado.** No se amplía por conector. Un conector nuevo no agrega símbolos (A26, A40).
4. **Los errores nativos no llegan al consumidor.** El mensaje del motor va a `slog` y solo a `slog`; al consumidor va el mensaje genérico del gateway, salvo el rango reservado de la aplicación (A26, 2.3.5).
5. **Los secretos nunca se registran ni se persisten resueltos.** En disco y en log van las referencias, no los valores (A22, A43).
6. **Las cuatro marcas de latencia las toma el conector**, con reloj monótono, nunca el núcleo (A28).
7. **Los valores de parámetros se enlazan, nunca se concatenan** a una sentencia. La única excepción es el identificador de la operación en Oracle, que se valida contra un patrón estricto (A41).
8. **El cuerpo de la petición se valida por buena formación sin deserializar a estructura** (A40).
9. **Una sola línea `peticion_completada` por petición**, siempre, después de escribir la respuesta (A32).

## Stack

- Go 1.26 (parche 1.26.12, imágenes base fijadas por digest en el Dockerfile), `CGO_ENABLED=1` (godror requiere cgo e Instant Client en runtime — A39)
- Base de configuración: PostgreSQL (`pgx/v5`)
- Observabilidad: `log/slog` en JSON, OpenTelemetry (métricas y trazas), exportación Prometheus
- Sin framework web: `net/http` de la biblioteca estándar
- Imagen: multi-stage, runtime Debian slim (glibc) + Instant Client Basic Light. Nada de `scratch`, `distroless/static` ni Alpine (A39)

**No agregues dependencias fuera de R2 sin preguntar.** Cada una hay que justificarla en el informe.

## Estructura

```
cmd/gateway/              main; cableado explícito; imports en blanco de los conectores
cmd/verificar-oracle/     herramienta de imagen: comprueba que Instant Client carga (fase 0)
cmd/migrar/               aplica esquema y semillas
cmd/abm/                  administración visual del catálogo (R11); imagen objetivo `abm`
internal/abm/             pantallas, repositorio y sesión del ABM; conoce los tipos de fuente (el núcleo no)
internal/contrato/        tipos y contrato de ejecución; solo stdlib
internal/configuracion/   variables de entorno del proceso, validadas al arranque
internal/catalogo/        lectura del catálogo desde PostgreSQL y runner de migraciones
internal/nucleo/          snapshot, enrutamiento, auth, cuotas, parámetros, envelope, errores
internal/borde/           servidor público y administrativo, límites (A42)
internal/observabilidad/  slog, métricas y trazas (A28–A33)
internal/conector/        oracle/, postgres/, http/ — uno por tipo
migraciones/esquema/      DDL versionado (tablas, restricciones, triggers)
migraciones/semillas/     semillas por entorno; toda semilla incrementa sing_catalogo_version
herramientas/tokens/      generador de tokens de prueba; no entra en la imagen (A44)
docs/                     decisiones, faseN.md, avance.md
```

## Convenciones

- **Identificadores de dominio en español**, igual que el diseño: `Solicitud`, `Envelope`, `ErrorGateway`, `CodigoError`, `DescriptorFuente`. Así el código y el informe nombran las mismas cosas. El resto del código, en Go idiomático.
- Nombres de campos de log/métrica/traza idénticos entre señales (A32): `service_id`, `fuente_id`, `tipo_conexion`, `codigo`, `modo_invocacion`.
- Errores envueltos con `%w`; el error nativo viaja en `ErrorGateway.Causa`.
- Nada de `panic` fuera de la inicialización del programa (el registro duplicado de un conector en `init()` sí entra en pánico).
- Duraciones con reloj monótono (`time.Now()` + `time.Since`/`Sub`); reloj de pared solo para «cuándo» (A25, Bloque A.6).
- Métricas en **segundos**; buckets como constantes en código (A30).
- Tests con la biblioteca estándar; sin framework de aserciones. Lo que depende del tiempo, con `testing/synctest`.
- Tests de integración (base real, Instant Client) detrás del build tag `integracion`.

## Comandos

Go no está instalado en el host: todo corre en el contenedor `golang:1.26` mediante `scripts/go.sh` (o `make`).

```bash
make build        # go build ./... && go vet ./...
make test         # go test -race ./...
make integracion  # go test -tags integracion ./... (levanta contenedores)
make imagen       # docker build; registra el tamaño de imagen
make dev-up       # docker compose up -d (PostgreSQL de configuración)
./scripts/go.sh <args>   # cualquier comando go dentro del contenedor
```

## Flujo por fases

- Se trabaja en el orden de `Plan_Implementacion.md`. Cada fase cierra con `docs/faseN.md`: qué se hizo, cómo se verificó el criterio de terminación, supuestos, pendientes y preguntas abiertas.
- `docs/avance.md` lleva el estado corto de todas las fases: es lo que lee una sesión nueva antes de empezar.
- Si el criterio de terminación de una fase no puede verificarse (falta de acceso, dependencia externa), se dice explícitamente en su `faseN.md`; no se da por cumplido.

## Fuera de alcance por ahora

No implementes sin que te lo pidan: CORS (diferido, A42 §5), streaming (A19), conector LLM (pasó a la fase de «mejoras»; ya no es Release 3), ABM más allá de R12 (consumidores, grants, versionado con reversión), rate limiting distribuido, obtención de claves por JWKS remoto, `multipart/form-data`.

## Pendientes conocidos

- Conector Oracle: faltan la definición del object type de api-helios y la firma del paquete core para `legacy_dispatch` (A41). Implementar primero `direct` con formas de retorno `TERNA` y `JSON_CLOB`.
- Proveedor del conector LLM: sin definir (fase de mejoras, fuera de Release 3).
- Release 3 = estrés, seguridad, comparativa con la línea base e informe. La comparativa usa los datos del laboratorio frente a la línea base de producción: api-helios no se puede levantar en esta máquina (ver `docs/fase11.md`).
