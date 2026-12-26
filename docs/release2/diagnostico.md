# Release 2 · Diagnóstico de cierre

**Fecha del diagnóstico:** 10/10/2026 · **Commit:** `5375465` (único commit del repositorio, 28/09/2026) · **Árbol de trabajo:** sin cambios en código respecto del commit (solo `dev.env` y `herramientas/tokens/prueba/clave_privada.pem` sin seguimiento).

**Fuente normativa:** `docs/decisiones_arquitectura.md` (la tarea y el plan la nombran `docs/decisiones.md`; ese archivo no existe). Resoluciones con el autor R1–R14 en `CLAUDE.md`.

**Convención de estado:** ✅ hecho · 🟡 parcial o pendiente de confirmación · ⏳ abierto / falta · ⛔ descartado.

> Este documento es el **Paso 1** de la tarea: no se modificó código. El Paso 2 espera la confirmación del autor.

---

## 0. Resultado real de los comandos

Go no está instalado en el host: todo corrió en el contenedor `golang:1.26-bookworm` (`go version go1.26.8 linux/arm64`) mediante `scripts/go.sh`, sobre Docker Desktop (Apple Silicon).

| Comando | Resultado | Detalle |
|---|---|---|
| `go build ./...` | ✅ exit 0 | — |
| `go vet ./...` | ✅ exit 0 | Sin hallazgos |
| `golangci-lint run ./...` | ⏳ **no ejecutado** | Herramienta no instalada en el host ni configurada en el repositorio. Dos intentos fallaron por la red: la imagen `golangci/golangci-lint:v2.5.0` no pudo descargarse de Docker Hub (`EOF` en `auth.docker.io`) y la compilación desde el proxy de Go quedó detenida descargando dependencias durante ~1 h, y se canceló. ⏳ PENDIENTE: correrlo con red estable (`golangci-lint run ./...`, v2.x) |
| `go test -race -count=1 ./...` (unitarios) | ✅ exit 0 | 106 tests de nivel superior, 129 contando subtests; 0 fallas, 0 omitidos |
| `go test -tags integracion -race -count=1 ./...` (integración) | ✅ exit 0 | 133 tests de nivel superior, 189 contando subtests; 0 fallas, 0 omitidos. PostgreSQL 17 y Oracle Free 23 reales (testcontainers). Duró ~41 min (03:39 → 04:20), casi todo arranque de contenedores |
| Cobertura combinada, unitarios (`-coverpkg=./internal/...`) | 66,9 % de sentencias de `internal/...` | Ver §5 |
| Cobertura combinada, unitarios + integración | 85,2 % de sentencias de `internal/...` | Ver §5 |

**Incidencias de entorno durante la corrida** (no son fallas del código, pero condicionan la reproducción):

- Docker Hub devolvió `EOF` de forma intermitente. La reconstrucción de la imagen `pruebas` (`make integracion`) falló al resolver `debian:bookworm-slim`; la suite de integración corrió con la imagen `singularity-pruebas:latest` ya presente en caché (construida hace dos semanas con el mismo Dockerfile; aporta solo Go + Instant Client, el código se monta). Es decir: **`make integracion` tal cual no completó; el paso de tests de ese target sí**.
- `golangci-lint` no está instalado ni hay `.golangci.yml` en el repositorio, y no pudo obtenerse (ver tabla). El CI (`.github/workflows`) **no** ejecuta `golangci-lint` ni `govulncheck`, aunque la tabla de stack de la Entrega 1 lo promete (ver §3, C9).
- La corrida de integración se hizo con `-race` y `-coverpkg`. `TestClobSalidaGrande` imprimió latencias de 4 a 5 veces las de Release 1 (p. ej. 1 MB: gateway propio p50 44,9 ms frente a 10,8 ms en `fase7.md`). **No son mediciones válidas**: la instrumentación de cobertura y del detector de carreras domina. No deben citarse.

Evidencia cruda: `bin/cover_unit.out`, `bin/cover_integ.out` (ignorado por git) y los logs de la sesión.

---

## 1. Matriz de componentes de Release 2

Alcance según la Entrega 1 §5 y §6 y la tarea.

| Componente de R2 | Decisiones | Estado | Evidencia (archivo, test) | Qué falta |
|---|---|---|---|---|
| **Autenticación** local del token | A10, A12, A25, A37, A44 §1 | ✅ | `internal/nucleo/auth/validar.go`, `jwks.go` · `auth.TestAutenticarAdversos`, `TestToleranciaReloj`, `TestCargarJWKSRechazos`, `despacho_test.TestAdversosHTTP` | Solo `RS256` admitido (supuesto de fase 5). Verificación externa: que el emisor real publique `kid`/`alg` e incluya `client_id` o `azp` (§8, A37) |
| **Autorización** por grant | A11, A25, A37 | ✅ | `auth.Autorizar` · `auth.TestAutorizar`, `despacho_test.TestSinGrantHTTP` | — |
| **Observabilidad: corte de latencia** | A28 | ✅ | `internal/contrato/grabador.go` · `contrato_test.TestGrabadorDescomposicion`, `TestGrabadorSaturacionSinRuntime`, `TestGrabadorNoNegativo`, `despacho_test.TestCorteA28` | Desagregar ~1,5 ms de gateway propio con Oracle (pendiente de fase 8) |
| **Observabilidad: métricas y etiquetas** | A29, A30, A31 | 🟡 | `internal/observabilidad/metricas.go` · `TestBuckets`, `TestMetricas` | El conector HTTP no implementa `InformanteOcupacion`: no hay métricas de ocupación/cola para fuentes HTTP (A29). Revisión única de buckets después de la primera corrida de carga (A30) |
| **Observabilidad: log por petición** | A32 | ✅ | `observabilidad/peticion.go`, `eventos.go` · `despacho_test.TestPeticionCompletadaSiempre` | — |
| **Observabilidad: trazas** | A33 | ✅ | `observabilidad/trazas.go` · `TestMuestreoIgnoraMarcaEntrante`, `TestSpansDesdeMarcas`, `BenchmarkCostoTrazado` | Medición del costo del trazado con k6 sobre la imagen (Release 3) |
| **Control de tráfico** (rate limiting) | A34 | ✅ | `internal/nucleo/cuotas/cuotas.go` · `TestVentanaDeslizanteAproximada`, `TestRetryAfterRespetado`, `TestParesIndependientes`, `TestDesalojo`, `TestConcurrencia` (con `testing/synctest`), `despacho_test.TestCuotaHTTP` | — |
| **Propagación de identidad** | A35, A14 | 🟡 | `internal/nucleo/extraccion/extraccion.go`; `conector/http/http.go:314` (no reenvía `Authorization`) · `despacho_test.TestParametrosAlConector` (`consumidor.id` → `PARAM_DB`), `TestTokenSubObligatorio` (403), `http_test.TestPassthrough` (token no reenviado) | Sin test de un parámetro `CONTEXTO` con destino `HEADER` en el conector HTTP ni de la regla 1 de A35 (cabecera entrante homónima eliminada). Hoy se cumple por construcción —el modo estructurado no reenvía cabeceras no declaradas (`TestInvocacionEstructurada`)—, pero no hay test que lo afirme para `CONTEXTO` |
| **Conector PostgreSQL** | A20, A26, A27, A28, R5–R8 | ✅ | `internal/conector/postgres/postgres.go` (422 líneas) · unitarios `TestTraducirSQLState`, `TestSentenciaSinConcatenarValores`, `TestValidarServicio`; integración `TestVerificacionYTerna`, `TestTraduccion`, `TestJSONClobYCuerpo`, `TestFechas`, `TestArgumentoOpcionalAgregado`, `TestSaturacion` | Corte del límite de 32 MB **durante** la lectura (hoy después: contradicción C1). Cobertura unitaria sola: 18,1 % (sube a 76,1 % con integración) |
| **Conector HTTP** | A14, A15, A20, A28, A38, R9, R10 | 🟡 | `internal/conector/http/http.go` (456 líneas) · `TestInvocacionEstructurada`, `TestPassthrough`, `TestRedireccionNoSeSigue`, `TestConexionRechazada` (2 intentos → 503), `TestFallaDespuesDeEscribir` (sin reenvío), `TestTiempoAgotadoYLimite`, `TestVerificacion`, `TestValidarServicio` | `InformanteOcupacion` (A29). Test que provoque el **reintento interno del `Transport`** (conexión reutilizada cerrada por el servidor) y verifique `intentos` (§8, A38): el conteo por `GetConn` está implementado pero no probado en ese caso. Pregunta abierta sobre A13 en passthrough (C3) |
| **Registro de los conectores nuevos** | A8 | ✅ | `cmd/gateway/main.go:24-26` (imports en blanco) | — |
| **Pruebas funcionales por conector** | §6 Entrega 1 | ✅ | Ver filas de PostgreSQL y HTTP | — |
| **Integración extremo a extremo** | §6 Entrega 1 | 🟡 | `fase10.md` registra un humo manual «desde la imagen» con las tres fuentes `DISPONIBLE`; `abm_integracion_test.TestFlujoCompletoYSnapshot` y `catalogo.TestLeerSemillaYConstruir` cubren base → snapshot | **No hay test automatizado** que levante gateway + catálogo + fuentes reales y haga peticiones HTTP. El humo de `fase10.md` no está en un script del repositorio: no es reproducible tal cual |
| **Capacidades transversales sobre cualquier conector** | §6 Entrega 1; A10–A11, A28–A34 | 🟡 | Todo el pipeline (`despacho_test`) se prueba contra `internal/pruebas/conectorfalso`. Argumento estructural: el núcleo no importa ningún conector (verificado, §4) | Falta un test que ejercite autenticación, cuota y `peticion_completada` **sobre PostgreSQL y HTTP reales** (por ejemplo, tabla de casos parametrizada por tipo de fuente). Sin él, «funciona sobre cualquier conector» es un argumento, no una prueba |
| **Regresión sobre Oracle** | A39, A41 | ✅ | `oracle_integracion_test.go`: 10 tests (21 con subtests) en verde en esta corrida; `oracle_test.go`: 12 unitarios | Las latencias de `TestClobSalidaGrande` de esta corrida no son válidas (ver §0). `OBJETO` y `legacy_dispatch` siguen bloqueados por api-helios (fase 7.2) |
| **Recarga atómica: snapshot inválido no interrumpe** | Bloque A, A23, A24, A44 §2 | ✅ | `ciclo_test.TestRecargaRechazadaConservaAnterior` (candidato inválido rechazado, el anterior sigue vigente y ejecuta, no se persiste, evento ERROR, rechazo visible en estado), `TestRecargaConPeticionEnCurso` (la petición vieja termina contra la instancia vieja), `snapshot_test.TestConstruirRechazaCandidatoInvalido`, `catalogo.TestFuenteDespublicadaRechazaSnapshot` | Lo verifican tests secuenciales con conector falso. No hay prueba bajo **carga concurrente** por HTTP mientras se rechaza una recarga (encaja en las pruebas de estrés de Release 3) |

---

## 2. Definiciones previas a Release 2 (§13.3)

| Definición de §13.3 | ¿La cubre A39–A44? | Estado | Dónde está en el código | Residual |
|---|---|---|---|---|
| Proxies confiables para `X-Forwarded-For` | **A42 §1** | ✅ | `internal/borde/origen.go`, `SING_PROXIES_CONFIABLES` · `TestResolverOrigen`, `TestXFFNoConfiableHTTP` | Valor real: direcciones del balanceador (dato externo) |
| Autenticación de endpoints administrativos | **A42 §3** | ✅ (mecanismo 🟡) | `internal/borde/admin.go` | A42 exige «credencial propia» sin fijar el mecanismo; se implementó `Authorization: Bearer <SING_CREDENCIAL_ADMIN>` con comparación en tiempo constante. Las rutas (`/vitalidad`, `/estado`, `/recarga`…) también son supuesto de fase 4 |
| Límites del servidor HTTP | **A42 §4** | ✅ / 🟡 | `borde.NuevoServidor` · `TestLimitesDelServidor`, `TestCuerpoExcedidoSinLeer` | Cuerpo del 413 (C5) |
| CORS y TLS | **A42 §2 (TLS) y §5 (CORS)** | ✅ TLS · 🟡 CORS | Sin código (TLS termina en el balanceador; no se emiten cabeceras CORS) | A42 §5 decide «no emitir CORS», pero la tabla de ajustes de A43 dice que el punto 5 de A42 «pasa a pendiente explícito» (C6). Depende de que exista un consumidor de navegador |
| Traducción de errores de PostgreSQL | **No** (A39–A44 no la tratan) | ✅ por **R7** y **R8** | `postgres.traducirSQLState` · `TestTraducirSQLState`, `TestTraduccion` | Incorporar R7/R8 al documento normativo |
| Errores y redirecciones del conector HTTP | **No** | ✅ por **R9** y **R10** | `conectorhttp.TraducirError`, `CheckRedirect` · `TestConexionRechazada`, `TestRedireccionNoSeSigue` | Incorporar R9/R10 al documento normativo |
| Snapshot persistido en disco | **A43 §1–4, §6** | ✅ | `internal/nucleo/snapshot/disco.go`, `secretos.go` · `TestPersistirYLeer`, `TestArchivoSinSecretosResueltos`, `TestLeerDescarta`, `ciclo_test.TestArranqueDesdeDisco` | Persistencia del volumen ante reprogramación (despliegue) |
| Intervalo de polling | **A43 §5** (60 s) | ✅ | `internal/nucleo/ciclo/ciclo.go` · `TestPollingSinCambiosYConCambios` | Tiempo real de propagación con varias réplicas (despliegue) |
| Emisor de identidad de desarrollo | **A44 §1** | ✅ | `herramientas/tokens`, `internal/pruebas/tokens`, JWK Set en `herramientas/tokens/prueba/` | — |
| Validaciones asignadas al ABM | **A44 §2–3** | ✅ | `migraciones/esquema/0002_validaciones.sql`, `0003_postgres_r8.sql`; `snapshot/construir.go` · `catalogo.TestTriggersRechazanCatalogoInvalido` | ABM v1 implementado después (R11–R14). Marca de cascada de A36 (🟡) sin crear |

Además, §13.3 lista: `Content-Type` del cuerpo de error → **A44 §4** ✅ (`application/json`, `internal/nucleo/errores`); confirmaciones 🟡 menores (`multipart/form-data` fuera de alcance, marca de cascada de A36) → siguen 🟡.

**Lectura de conjunto:** las cuatro definiciones de borde y las cuatro de configuración quedaron cerradas por A42–A44. Las dos de conectores (PostgreSQL y HTTP) **no** las cierra ninguna decisión numerada: se resolvieron con el autor como R7–R10 y viven solo en `CLAUDE.md`. Para la Entrega 2 conviene darles forma de decisión (A45/A46 o una nota en A26/A38).

---

## 3. Contradicciones y tensiones

No se resolvió ninguna: se señalan para decisión del autor.

| # | Entre | Qué se observa | Evidencia | Propuesta (a decidir) |
|---|---|---|---|---|
| C1 | **Código ↔ A42 §4** | A42: «el corte ocurre durante la lectura, sin materializar el excedente». PostgreSQL verifica los 32 MB **después** de que pgx materializa la fila. Oracle y HTTP sí cortan durante la lectura | `postgres.go` (`len(cuerpo) > max` tras `Scan`); `fase10.md`, hallazgo 3 | (a) Documentarlo como limitación del driver en A42; (b) leer el `text` por flujo (`COPY`/cursor) — más código en el conector, sin tocar núcleo |
| C2 | **Código ↔ A41 / invariante 7** | El enlace por nombre escribe en el texto de la sentencia **los nombres de argumento**, no solo la operación. Se validan con patrón estricto, pero el invariante solo exceptúa la operación | `oracle/invocacion.go`, `postgres.sentencia`; `release2810.md`, hallazgo 3 | Ampliar el texto de A41 y del invariante 7 |
| C3 | **A13 ↔ A16 (passthrough)** | Toda respuesta de un upstream estándar trae `Date`, `ETag`, `Last-Modified`…: se descartan y cada petición incrementa `gateway.violaciones_contrato{tipo="cabecera_filtrada"}`. La métrica deja de señalar violaciones reales | `despacho/procesar.go`; `fase10.md`, hallazgo 1 | (a) Allowlist ampliada solo para passthrough; (b) el descarte en passthrough deja de contar como violación |
| C4 | **A15 ↔ A41** | La `Solicitud` no tenía cómo transportar la forma de retorno: se agregó `Solicitud.FormaRetorno`. Tampoco indica si el servicio es wildcard: se adoptó la convención de operación terminada en `/**` | `contrato/contrato.go`; `fase2.md`, `fase10.md` | Registrar ambas como ajuste a A15 |
| C5 | **A26 ↔ A42 §4** | A26: todo error del gateway con un formato y vocabulario cerrado. A42: el 413 está fuera de A26. Implementado **sin cuerpo** | `errores.Escribir413`; `fase4.md` | (a) 413 sin cuerpo (actual); (b) símbolo nuevo en el vocabulario |
| C6 | **A42 §5 ↔ ajustes de A43** | A42 §5 decide no emitir CORS; la tabla de ajustes de A43 dice que el punto pasa a «pendiente explícito» | `decisiones_arquitectura.md` §A42 y §A43 | Confirmar cuál rige |
| C7 | **A16/A18 sin regla para el sustituto** | El código del sustituto de un 5xx de passthrough no está decidido; se implementó 503→`FUENTE_NO_DISPONIBLE`, 504→`TIEMPO_AGOTADO`, resto→`FALLO_SERVICIO` | `nucleo/envelope/envelope.go`; `fase6.md` | Confirmar |
| C8 | **A29 ↔ conector HTTP** | Las métricas de ocupación y cola son por fuente; el conector HTTP no las informa (el `Transport` no expone ocupación) | `contrato.InformanteOcupacion` no implementado en `conectorhttp` | Implementar con contador propio en la cola de A27 (sin tocar núcleo) |
| C9 | **Repositorio ↔ Entrega 1 (stack)** | La Entrega 1 promete en CI `golangci-lint` y `govulncheck`; el workflow solo corre build, vet y test. Tampoco hay `.golangci.yml` | `.github/workflows/ci.yml` | Agregar ambos jobs (Paso 2) |
| C10 | **Documental** | (i) La tarea y el plan citan `docs/decisiones.md`, el archivo es `docs/decisiones_arquitectura.md`. (ii) Las tablas de §8 y §13.3 no incorporan los «ajustes derivados» que A42–A44 ordenan (las verificaciones nuevas no están en §8; §13.3 no marca lo cerrado). (iii) R1–R14 no están en el documento normativo. (iv) `release2810.md` y `abiertos2810.md` dicen «estado al 28/10», pero son del 28/09 (fecha de archivo y de `fase10.md`) | — | Corregir antes de citar en la Entrega 2 |
| C11 | **Repositorio ↔ trazabilidad** | `.gitignore` excluye `docs/` completo: el documento normativo, los `faseN.md` y este diagnóstico **no están versionados**. Además hay un único commit (28/09), posterior a la fase 10 | `.gitignore`; `git log` | Versionar `docs/` (decisión del autor). Afecta la evidencia de la fase 10 (§4) |

---

## 4. Invariante de la fase 10 (evidencia actual)

**Lo que se puede afirmar con comandos ejecutados hoy:**

| Verificación | Resultado |
|---|---|
| `grep` de imports de `internal/conector`, `pgx`, `godror` o `httptrace` en `internal/nucleo` e `internal/contrato` (sin tests) | Ninguno |
| `contrato_test.TestSoloBibliotecaEstandar` | ✅ pasa |
| `git diff --stat HEAD -- internal/nucleo internal/contrato` | Vacío (sin cambios desde el commit) |
| Archivos `.go` en ambos paquetes | 33 (coincide con los 33 de la huella de `fase10.md`) |
| Huella sha256 actual del conjunto (sha256 de la lista ordenada de sha256 por archivo) | `c9c1f613b12c741d421bbdee257cfafa54e2d17f944eacce0e640a7795474288` |
| Cambios fuera de conectores para incorporar PostgreSQL y HTTP | 2 líneas de import en `cmd/gateway/main.go`, migración `0003_postgres_r8.sql`, semilla `0002_release2.sql`, compose |

**Lo que no se puede reproducir:** el `git diff --stat` «desde el commit anterior a los conectores» que pide la tarea **no existe**: el repositorio tiene un solo commit, creado después de la fase 10. La afirmación «huella sha256 idéntica antes y después» de `fase10.md` no está acompañada del valor de la huella previa. ⏳ PENDIENTE: o se acepta la huella declarada en `fase10.md` como registro de la sesión, o se reconstruye la evidencia (por ejemplo, rehaciendo la historia: commit sin `internal/conector/{postgres,http,comun}` y commit con ellos, y `git diff --stat` entre ambos). A partir de ahora la huella de arriba sirve de línea base.

---

## 5. Cobertura por paquete (sentencias)

Cobertura combinada (`-coverpkg=./internal/...`): un paquete cuenta como cubierto aunque lo ejercite el test de otro paquete.

| Paquete | Unitarios | Unitarios + integración |
|---|---|---|
| `internal/contrato` | 97,6 % | 97,6 % |
| `internal/nucleo/ruta` | 99,0 % | 99,0 % |
| `internal/nucleo/parametros` · `errores` · `peticion` | 100 % | 100 % |
| `internal/nucleo/auth` | 93,3 % | 93,3 % |
| `internal/nucleo/cuotas` | 90,7 % | 90,7 % |
| `internal/nucleo/ciclo` | 89,5 % | 89,5 % |
| `internal/nucleo/snapshot` | 89,1 % | 89,1 % |
| `internal/nucleo/despacho` | 86,6 % | 86,6 % |
| `internal/nucleo/fuentes` | 86,6 % | 86,6 % |
| `internal/nucleo/extraccion` | 82,6 % | 82,6 % |
| `internal/nucleo/envelope` | 75,0 % | 75,0 % |
| `internal/borde` | 92,2 % | 92,2 % |
| `internal/observabilidad` | 83,9 % | 83,9 % |
| `internal/observabilidad/evaluacion` | 95,8 % | 95,8 % |
| `internal/configuracion` | 75,7 % | 75,7 % |
| `internal/conector/comun` | 92,3 % | 94,9 % |
| `internal/conector/http` | 85,5 % | 85,5 % |
| `internal/conector/oracle` | 55,8 % | 88,3 % |
| `internal/conector/postgres` | 18,1 % | 76,1 % |
| `internal/catalogo` | 0,0 % | 74,6 % |
| `internal/abm` | 16,1 % | 78,1 % |
| **Total `internal/...`** | **66,9 %** | **85,2 %** |

`cmd/*` y `herramientas/*` no tienen tests (0 %). `internal/pruebas/*` son auxiliares de prueba y no se listan.

---

## 6. Verificaciones de §8 que dependen del código

| Verificación (§8 y las que A42–A44 ordenan sumar) | Estado | Evidencia |
|---|---|---|
| Límite de cardinalidad del SDK de OpenTelemetry fijado explícitamente (A29) | ✅ | `observabilidad/metricas.go:90` (`WithCardinalityLimit`, `SING_METRICAS_LIMITE_CARDINALIDAD`, 2000 por defecto). Sin test específico del límite |
| `sing_catalogo_version.version` entero creciente (A31) | ✅ | `bigint` con `CHECK (version >= 0)` (`0001_tablas.sql`) y trigger `tr_version_monotona` que rechaza decrementos (`0002_validaciones.sql`) |
| Reintento automático del `Transport` reflejado en `intentos` y marcas (A38) | 🟡 | Conteo por `httptrace.GetConn` (`http.go:195`). `TestConexionRechazada` prueba 2 intentos del reintento explícito; **no hay test del reintento interno del `Transport`** |
| `X-Forwarded-For` no confiable descartado; admin no expuesto (A42) | ✅ | `TestXFFNoConfiableHTTP`, `TestAdminNoExpuestoEnPublico` |
| Arranque desde disco; archivo truncado; sin secretos resueltos (A43) | ✅ | `TestArranqueDesdeDisco`, `TestLeerDescarta`, `TestArchivoSinSecretosResueltos` |
| Reglas de A44 §2 expresables como triggers | ✅ | `TestTriggersRechazanCatalogoInvalido` (integración); la no expresable (convertibilidad del defecto) en `TestConstruirRechazaCandidatoInvalido` |
| Consumo de memoria con cuerpos cerca del límite bajo carga (A42) | ⏳ | Pruebas de estrés (Release 3) |
| Propagación de una deshabilitación con varias réplicas; persistencia del volumen (A43) | ⏳ | Requieren despliegue |
| Restantes de §8 sobre api-helios | 🟡 | **No dependen del código.** La línea base está relevada (artifact «Línea base de api-helios», 01/08–30/09/2026; `Metricas api-helios/*.xlsx`): registro por petición confirmado. Corte de A28 en producción **no viable** (el log solo tiene inicio y fin): hay que instrumentar api-helios en el entorno del experimento. Registro sincrónico y antes/después de responder: en curso. Hit rate del caché PL/SQL e identidad del usuario final: pendientes. `client_id`/`azp`: depende del emisor real |

---

## 7. Propuesta de trabajo para el Paso 2 (a confirmar)

Ordenada por lo que pide la Entrega 1 §6 y sin tocar `internal/nucleo` ni `internal/contrato`:

1. **Test extremo a extremo automatizado** (build tag `integracion`): catálogo PostgreSQL + fuente PostgreSQL + upstream `httptest`, gateway en proceso, peticiones HTTP reales. Cubre la fila «integración e2e».
2. **Transversales sobre cada conector**: en ese mismo test, tabla por tipo de fuente con 401, 403, 429 + `Retry-After`, 200 y una línea `peticion_completada` por petición con `tipo_conexion` correcto.
3. **A35 en HTTP**: test de `CONTEXTO` → `HEADER` con cabecera entrante homónima que no debe llegar.
4. **A38**: test del reintento interno del `Transport` (servidor que cierra una conexión reutilizada).
5. **A29 en HTTP**: `InformanteOcupacion` sobre la cola de A27 (bloqueado solo si el autor prefiere no hacerlo).
6. **CI**: jobs de `golangci-lint` (con `.golangci.yml` mínimo) y `govulncheck` (C9).
7. **C1** (límite de PostgreSQL), **C3** (A13 en passthrough), **C5** (413), **C6** (CORS), **C7** (sustituto 5xx) y **C11** (versionar `docs/`): esperan decisión; no se implementan sin ella.
