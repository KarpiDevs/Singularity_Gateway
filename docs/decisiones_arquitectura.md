# Singularity Gateway — Documento unificado de decisiones de diseño (alcance: todo el desarrollo, Releases 1–3)

**Documento de consolidación técnica · versión unificada**
San Lorenzo — 09/2026 · Facultad Politécnica, Universidad Nacional de Asunción
Brian Nicolás Duré Aquino — Licenciatura en Ciencias Informáticas

> Unifica en un único documento: *Singularity Gateway — Decisiones de diseño, evaluación de stack y funcionamiento del core* (A1–A9 y bloques A–F), *Decisiones de Release 1* (A10–A24), *continuación A25–A27* y *continuación A28–A38*. Las correcciones que las continuaciones enunciaban sobre decisiones anteriores **ya están integradas en el texto** (ver §12), y las tablas de valores por defecto, estado de temas y verificaciones se consolidaron en una sola versión. Aunque las decisiones A10–A38 se registraron bajo el nombre «Decisiones de Release 1» —porque se tomaron durante la fase de diseño—, cubren el sistema completo: la columna *Release* del mapa de §5 indica en qué release se implementa cada bloque. Es un documento de trabajo interno: complementa al Anteproyecto y a la Entrega 1 de Proyecto II, no los reemplaza.
>
> **Convención de estado:** ✅ decidido · 🟡 recomendado, pendiente de confirmación explícita · ⏳ abierto · ⛔ descartado.

---

## Índice

**Parte I — Encuadre, stack y flujo del core**
1. Resumen de decisiones previas para planificación (A1–A9, stack)
2. Evaluación de Go para el proyecto
3. Definición del flujo del Core Gateway
4. Bloques y funcionamiento del sistema (A–F)

**Parte II — Decisiones de diseño A10–A38 (registradas durante Release 1, aplican a todo el desarrollo)**
5. Mapa de decisiones por bloque
- A10 Validación local del token · A11 Autorización por grant explícito · A12 Emisor central único · A13 Allowlist general de cabeceras
- A14 Wildcard restringido a fuentes HTTP · A15 Parámetros estructurados al conector · A16 Envelope y códigos de estado · A17 `traducirError`
- A18 Validación del envelope en el núcleo · A19 Resultados no incrementales · A20 Inicialización ansiosa · A21 Degradación por fuente
- A22 Descriptor de fuente y secretos · A23 Reconstrucción total en la recarga · A24 Liberación por drenaje
- A25 Algoritmos, claves, audiencia y reloj · A26 Formato de error y vocabulario · A27 Límite de cola por fuente
- A28 Corte gateway / runtime · A29 Etiquetas y señales · A30 Histogramas y buckets · A31 `version_snapshot` · A32 Log estructurado · A33 Muestreo de trazas
- A34 Rate limiting · A35 Propagación de identidad · A36 Despublicación de fuente · A37 Audiencia y claim identificador · A38 Reintentos HTTP

**Parte III — Consolidados y anexos**
6. Ajustes al esquema de configuración
7. Valores por defecto del core
8. Verificaciones de implementación
9. Estado de temas
10. Anexo — Decisiones superadas
11. Anexo — Correcciones pendientes sobre el anteproyecto y la Entrega 1
12. Anexo — Registro de correcciones integradas
13. **Pendientes para iniciar el desarrollo**

---

## 1. Resumen de decisiones previas para planificación

### 1.1. Encuadre y modelo

| Tema | Estado | Definición |
|---|---|---|
| Título y alcance | ✅ | *Singularity Gateway: Modelo Unificado para Gestión de Fuentes de Servicios Heterogéneos mediante Ejecución Derivada al Runtime Nativo*. 6 meses, 1 integrante. |
| Modelo arquitectónico | ✅ | Arquitectura de conectores. El gateway **no ejecuta lógica propia**: traduce, invoca y despacha al runtime nativo de cada fuente bajo un contrato único. |
| Eje de extensión | ✅ | Pasó de "lenguajes soportados" a **"tipos de fuente soportados"**. Un conector por tipo de fuente, no un wrapper por servicio. |
| Alternativas descartadas | ⛔ | **Plugins políglotas** (proceso externo por lenguaje) y **WASM**: ambas colapsaban en reinventar un FaaS, inabordable en una tesis de grado y contradictorias con el principio de capa delgada. |
| Rol de api-helios | ✅ | Evidencia empírica del modelo (100+ servicios en producción) y antecedente directo del conector Oracle. |
| Contratos | ✅ | Dos: **declarativo** (definición de fuentes y servicios) y **de ejecución** (`inicializar / ejecutar / traducirError / liberar`). |

### 1.2. El hallazgo que reencuadró la tesis

Al revisar api-helios en detalle apareció el punto que sostiene ahora la argumentación central:

> **El core de api-helios vive dentro de Oracle.** El paquete PL/SQL que centraliza y despacha según tablas de configuración es *lógica de gateway*, no de fuente: es enrutamiento (Capa 2) y registro de tipos (Capa 3) implementados adentro de uno de los runtimes que debería unificar.

De ahí se sigue la razón **estructural** por la que api-helios no puede generalizarse: no se puede despachar hacia PostgreSQL, hacia un servicio HTTP o hacia un proveedor de inferencia desde un paquete PL/SQL sin convertir a Oracle en dependencia obligatoria de todo request — exactamente lo contrario de lo que se propone.

**Consecuencia:** Singularity Gateway no *envuelve* a api-helios; **le extrae el despachador a una capa neutral respecto del runtime**. Lo que queda del lado de Oracle son las funciones específicas, que pasan a ser las *operaciones* del conector Oracle.

### 1.3. Decisiones técnicas firmes (A1–A9)

**A1 · Lenguaje del core: Go.** Reemplaza la idea original de Spring Boot. Ver justificación completa en §2.
**Plan B declarado:** .NET 9 (ODP.NET gestionado, oficial de Oracle). Solo aplica si falla el spike de Oracle, cosa que A3 vuelve poco probable.

**A2 · Contrato de ejecución: el envelope HTTP de api-helios, generalizado.**
La terna `codigo_http` + `cabeceras` + `respuesta` **es** el contrato unificado. No se diseña desde cero: ya está validado en producción sobre 100+ servicios.

| Fuente | Cómo produce el envelope |
|---|---|
| Oracle / PL-SQL | Parámetros OUT del procedimiento |
| PostgreSQL | Función que retorna la misma terna |
| HTTP | Ya *es* una respuesta HTTP |
| LLM | Mapeo directo de status + headers + body |

Consecuencia: el gateway no interpreta el resultado, **lo pasa**. Es la expresión más fuerte del principio de delegación — hasta el modelado de la respuesta queda del lado del runtime nativo. Impacto documental: la Fase 3 deja de ser "diseñar un contrato" y pasa a ser "formalizar y generalizar un contrato ya validado en producción".

**A3 · El conector Oracle no recibe object TYPE.** Se interpone un wrapper PL/SQL con tres parámetros OUT escalares:

```sql
PROCEDURE ejecutar(
    p_operacion   IN  VARCHAR2,
    p_parametros  IN  CLOB,
    p_codigo      OUT NUMBER,
    p_cabeceras   OUT CLOB,
    p_respuesta   OUT CLOB
);
```

Razón: los object types son donde `go-ora` es menos maduro y donde `godror` obliga a cgo. Los parámetros OUT con CLOB están sólidamente soportados en **ambos** drivers. Un wrapper de ~10 líneas saca los UDT del camino crítico y neutraliza casi por completo el riesgo del driver.

**A4 · Errores fuera de banda.** Excepciones vía `RAISE_APPLICATION_ERROR` en el rango **ORA-20000..20999**, mapeadas en `traducirError` del conector. **No** se usa un envelope tipo `{"status":…, "data":…}` dentro del JSON, porque obligaría al gateway a parsear la respuesta.

> *Precisado por A16 y A26:* excepción del rango reservado → `400` fijo, `codigo` `FALLO_SERVICIO`, texto en `detalles`; cualquier otra excepción del motor → `502`, sin detalle al consumidor.

**A5 · Pass-through opaco de la respuesta.** El cuerpo se maneja como `json.RawMessage`: **el gateway nunca deserializa el payload de negocio**. Si se parsea para re-mapear salida, se pierde el beneficio completo del diseño. Aplica también al detalle interno del error: el mensaje nativo del runtime va a `slog`, nunca al JSON de respuesta (requisito de 2.3.5 del anteproyecto).

**A6 · El conector Oracle soporta dos modos de invocación**, declarados por configuración:
- `legacy_dispatch` — invoca el paquete core actual, que resuelve el despacho internamente.
- `direct` — invoca la función específica, con la configuración ya resuelta en memoria por el gateway.

Doble propósito: habilita el diseño experimental de A7 y permite migrar los 100+ servicios de forma **incremental** en lugar de big bang.

**A7 · La Fase 4 se parte en dos experimentos**, cada uno con una sola variable, para evitar el confounder de comparar arquitectura + lenguaje + contrato todo junto.

| Experimento | Brazos | Qué aísla |
|---|---|---|
| **1 — Costo de la capa de integración externa** | Java + paquete core **vs.** Go + paquete core, invocando el mismo paquete con el mismo contrato | Únicamente la capa externa. No requiere migrar nada. |
| **2 — Costo del despacho dentro de la base** | (a) Go → paquete core → función específica (comportamiento actual, con sus SELECTs) · (b) Go → función específica, config resuelta en memoria · (c) Go → paquete core con **toda** la configuración cacheada en PL/SQL | Qué parte de la mejora viene de cachear y qué parte de sacar el despacho de la base |

El brazo (c) blinda la conclusión: sin él, cabe la objeción de que "esto se arreglaba cacheando mejor en PL/SQL, no cambiando de arquitectura". Si resulta que la mayor parte de la mejora viene de cachear, ese también es un resultado válido y desplaza el argumento hacia el eje estructural, que es el más sólido.

> **Dato de entrada confirmado:** el paquete core actual cachea algunas cosas pero otras las resuelve por `SELECT` en cada request. El costo real no está en la latencia del SELECT (tabla chica, índice primario, buffer cache caliente) sino en que **cada request consume una sesión de base de datos para resolver metadatos de enrutamiento**. Por eso el efecto **no aparece en el p50**: aparece en el gráfico latencia-vs-concurrencia y en el punto de ruptura (2.3.6). Medir con concurrencia creciente, no en un punto puntual.
>
> Detalle a verificar: el caché por estado de paquete es **por sesión**, así que con pool de conexiones el hit rate depende de la rotación del pool (`SetConnMaxLifetime`, crecimiento y contracción). El caché actual puede estar rindiendo bastante menos de lo que se asume.

**A8 · Extensibilidad: registro en tiempo de compilación.** Conectores que se auto-registran vía `init()`, con import en blanco desde `main`. Agregar un conector = paquete nuevo + una línea de import + rebuild, con el núcleo intacto.
- El paquete `plugin` de la stdlib queda **descartado**: solo Linux/macOS, exige versión idéntica de Go y de toda dependencia compartida, no permite descargar.
- Conectores fuera de proceso vía gRPC (modelo de los plugin runners de Kong y APISIX) se documentan como **alternativa evaluada y trabajo futuro**: dan extensibilidad en runtime y aislamiento de fallas, al costo de un salto de red que degradaría justamente la métrica que el trabajo defiende.
- **Enunciar con precisión en el documento:** *"sin tocar el núcleo" no es lo mismo que "sin recompilar"*. Si no se dice explícitamente, un evaluador va a atacar la afirmación de extensibilidad.

**A9 · Persistencia de la configuración: base de datos, no YAML.** Ver §3, Bloque A, punto 4. Esta decisión se tomó después del anteproyecto y ya está reflejada en la Entrega 1 (§4.1).

### 1.4. Estado del stack (versión vigente)

| Área | Decisión vigente | Nota |
|---|---|---|
| Lenguaje / runtime | Go (mínimo 1.22, target 1.26) | ✅ |
| Enrutamiento HTTP | `net/http` stdlib (`http.ServeMux`) | ✅ Reemplaza a `chi` |
| Driver Oracle | Abierto — decisión por spike (`godror` vs `go-ora`) | ⏳ Semana 1 de Release 1 |
| Driver PostgreSQL | `pgx` | ✅ Doble rol: base de config + fuente externa |
| Config del gateway | PostgreSQL dedicada + snapshot inmutable en memoria | ✅ Reemplaza a YAML + `viper` |
| Autenticación | `golang-jwt/jwt` | ✅ Validación local, firma asimétrica (`RS256`), `kid`, `aud` por entorno, `client_id` (A10, A12, A25, A37) |
| Rate limiting | **Implementación propia**: ventana deslizante con contador aproximado, local por réplica | ✅ A34 (reemplaza a `golang.org/x/time/rate`) |
| Redis | `go-redis`, **fuera del hot path** | ✅ Solo rate limiting distribuido futuro (A34). La invalidación entre réplicas se resuelve por polling (Bloque A) |
| Observabilidad | `log/slog` + OpenTelemetry Go + `client_golang` | ✅ |
| Testing | `testing` + `httptest` + `testcontainers-go` + `testing/synctest` + `-race` | ✅ |
| Calidad / seguridad | `go vet`, `golangci-lint`, `govulncheck` | ✅ |
| Carga | k6 | ✅ |
| Infraestructura | Docker multi-stage + Docker Compose, Linux | ✅ Kubernetes descartado por sobre-ingeniería |
| Conector LLM | Proveedor sin definir | ⏳ Release 3 · modo no incremental (A19) |

### 1.5. Pendiente crítico de planificación

**Las métricas crudas de api-helios** (RPS, p50/p95/p99, tasa de error, cantidad de servicios, volumen de solicitudes, antigüedad en producción). Sin esto, la Fase 2 y el objetivo específico de línea base no tienen sustento. Es lo que más tiempo y acceso a producción va a exigir, así que conviene resolverlo temprano en Release 1.

---

## 2. Evaluación de Go para el proyecto

**Conclusión:** Go es una buena elección, probablemente la mejor para *esta* arquitectura en particular — con un riesgo concreto que debe resolverse en la primera semana, antes de escribir una sola línea del core.

### 2.1. Por qué Go encaja con la tesis (y no solo "porque es rápido")

**1. La filosofía del lenguaje refuerza la tesis.** La hipótesis sostiene que el gateway *traduce e invoca, pero no ejecuta lógica propia*. Go es un lenguaje deliberadamente pequeño, sin ambición de ser una plataforma de ejecución. Java/Spring o .NET empujan culturalmente hacia poner cosas en la capa de integración (interceptores, aspectos, orquestación); Go empuja a lo contrario. Es un argumento defendible ante la mesa: se eligió un runtime cuya minimalidad es coherente con la delimitación arquitectónica.

**2. Las interfaces implícitas son literalmente el contrato de ejecución.** `inicializar / ejecutar / traducirError / liberar` es una interfaz Go de cuatro métodos, y las implementaciones no necesitan declarar que la satisfacen. Además, `database/sql` **ya es** un contrato de conectores con pool: hay un patrón validado en la propia stdlib como antecedente citable.

**3. El modelo de concurrencia es el correcto para un gateway.** Goroutine por request, escritura secuencial sin *coloring* de async/await, y `context.Context` propagando deadline y cancelación hasta adentro del driver. Cuando un consumidor corta la conexión, la cancelación viaja sola hasta el `ExecContext`.

**4. Latencia de cola predecible — y esto importa metodológicamente.** Se mide p95 y p99 del *overhead del gateway*, del orden de microsegundos a pocos milisegundos. Con JVM habría warmup de JIT contaminando las mediciones y pausas de GC del mismo orden de magnitud que la variable a medir. Go 1.26 trae el GC "Green Tea" por defecto, con pausas sub-milisegundo: la variable a medir no queda tapada por el ruido del runtime.

**5. Binario estático y consumo de ~20 MB de RAM** atacan directo el argumento de 2.1.1 sobre costo de infraestructura y fidelidad de ambientes de QA.

### 2.2. El riesgo real: Oracle

Es el punto donde Go es objetivamente más débil que las alternativas, y hay que decirlo sin maquillaje: **Oracle no mantiene un driver oficial para Go.** Java, .NET, Python y Node sí lo tienen.

| | `godror` | `go-ora` (v3) |
|---|---|---|
| Base | ODPI-C / OCI (cgo) | TNS reimplementado en Go puro |
| Requiere Instant Client | Sí, en runtime | No |
| Binario estático | No (`CGO_ENABLED=1`, gcc, cross-compilation complicada) | Sí |
| Cobertura PL/SQL | La más fiel: OUT params, REF CURSOR, colecciones, LOBs | RefCursor, UDT, LOBs, bulk, wallets, tipos 23ai |
| Respaldo | Capa C de Oracle | Un mantenedor principal, ingeniería inversa |
| Imagen resultante | ~150 MB+ (base con Instant Client) | ~15 MB (scratch / distroless) |

**Mitigación en tres capas:**
1. **A3 (wrapper PL/SQL con OUT escalares)** saca los UDT del camino crítico y hace que el spike sea casi seguro exitoso.
2. **Spike de una semana** (semana 1 de Release 1, antes de escribir el core): correr los 8–10 procedimientos más representativos de api-helios — `SYS_REFCURSOR`, associative arrays, tipos `RECORD`, CLOB, `NUMBER` de precisión alta, fechas con timezone, UDT — contra ambos drivers y documentar qué funciona en cada uno. Si algo de la superficie PL/SQL real no funciona, se descubre en la semana 1 y no en el mes 4. **Ese resultado tiene valor de tesis por sí mismo:** es evidencia empírica sobre la madurez del ecosistema.
3. **La propia arquitectura es la mitigación estructural:** el driver queda detrás del conector, así que cambiarlo es un cambio contenido.

El tamaño de imagen resultante, además, es un dato concreto para el argumento de costo de infraestructura de 2.1.1.

### 2.3. Dos objeciones anticipadas para la defensa

**a) "Agregar un conector sin modificar el núcleo" ≠ "sin recompilar".** Ver A8. Debe enunciarse explícitamente en el documento.

**b) Los headers que vienen de la fuente necesitan allowlist.** Si una función PL/SQL puede setear cabeceras arbitrarias, puede setear `Set-Cookie`, CORS o `Cache-Control`. La sección 2.3.5 debería incluir la validación de esos headers en el core: es una superficie de seguridad que hoy no está contemplada y que un evaluador atento va a notar.

### 2.4. Herramientas del ecosistema mapeadas a requisitos del proyecto

| Requisito del anteproyecto | Herramienta |
|---|---|
| Descomposición latencia gateway / runtime (2.3.2.b, 2.3.4) | OpenTelemetry Go: un span para el gateway y un span hijo para el runtime nativo — *exactamente* la separación exigida, sin instrumentación ad-hoc |
| Ocupación del pool de conexiones (saturación, 2.3.2.b) | `db.Stats()` de `database/sql`, sin instrumentar nada |
| Logs estructurados | `log/slog` (stdlib desde 1.21; múltiples handlers en 1.26) |
| Métricas de saturación | Exporter Prometheus de OTel / `expvar` |
| Perfilado bajo carga | `net/http/pprof`, en endpoint separado y protegido |
| Oracle y Postgres reales en tests | `testcontainers-go` (en vez de mocks — el riesgo real está en el driver) |
| Concurrencia determinista en tests | `testing/synctest` (1.25+) |
| Vulnerabilidades de dependencias (2.3.5) | `govulncheck` |
| Cuatro perfiles de estrés (2.3.6) | k6, con `stages` y `scenarios` |

### 2.5. Estructura de proyecto propuesta

```
singularity/
├── cmd/gateway/main.go          # wiring explícito, imports en blanco de conectores
├── internal/
│   ├── core/                    # enrutamiento, despacho, snapshot
│   ├── config/                  # contrato declarativo, carga desde BD
│   ├── middleware/              # auth, observabilidad, rate limit
│   └── observability/
├── connector/
│   ├── connector.go             # el contrato (interfaz + registro)
│   ├── oracle/
│   ├── postgres/
│   ├── http/
│   └── llm/
├── deployments/                 # Dockerfile multi-stage, docker-compose
├── test/k6/
├── go.mod
└── Makefile
```

`internal/` no es solo convención: **el compilador lo impone**. Nada fuera del módulo puede importarlo. Como el gateway es una aplicación y no una librería, casi todo el código vive ahí.

### 2.6. Fricciones esperables del lenguaje

- **`if err != nil` en todos lados.** Verboso a propósito: el manejo de errores es visible en el flujo y no escondido en un `catch` lejano. En una capa de integración es una ventaja.
- **No hay contenedor de DI.** El cableado se hace a mano en `main()`. El grafo de dependencias queda legible y sin reflexión.
- **Sin sobrecarga de funciones ni parámetros por defecto.** Usar el patrón de *functional options* para constructores flexibles.
- **`any` en el resultado genérico.** El `Resultado` maneja tipos dinámicos porque las fuentes son heterogéneas. Es inevitable; acotar la conversión al borde del conector.
- **Genéricos existen pero se usan poco.** No forzar abstracción genérica en el contrato de conectores: la interfaz simple es más idiomática y más legible para el tribunal.

### 2.7. Referencias

- Documentación oficial: https://go.dev/doc/
- Effective Go: https://go.dev/doc/effective_go
- Uber Go Style Guide: https://github.com/uber-go/guide
- Google Go Style Guide: https://google.github.io/styleguide/go/
- Notas de Go 1.26: https://go.dev/doc/go1.26
- godror: https://github.com/godror/godror · go-ora: https://github.com/sijms/go-ora · pgx: https://github.com/jackc/pgx

---

## 3. Definición del flujo del Core Gateway

### 3.1. Punto de partida

El diagrama de secuencia de Eraser ("Resolución de una solicitud en Singularity Gateway") describe 11 pasos, que **no son 11 decisiones independientes**: se agrupan en bloques donde cada uno comparte las mismas definiciones.

```
consumidor > core: GET /clientes/123
core > core: Resolver ruta y obtener conector y operación
core > core: Validar autenticación y autorización
core > core: Aplicar control de tráfico
core > registro: Solicitar implementación por tipo de conexión
registro --> core: Implementación de conector
core > core: Mapear parámetros de entrada
core > conector: ejecutar(operación, parámetros)
conector > conector: Traducir invocación al lenguaje del runtime
conector > runtime: Delegar ejecución
  [ejecución correcta]  runtime --> conector: Resultado nativo
                        conector --> core: Resultado normalizado
                        core > core: Registrar métricas y trazas
                        core --> consumidor: HTTP 200
  [error en el runtime] runtime --> conector: Error nativo
                        conector > conector: traducirError
                        conector --> core: Error en formato común
                        core > core: Registrar métricas y trazas de error
                        core --> consumidor: HTTP de error, sin detalles internos
```

### 3.2. Ajuste acordado sobre el diagrama

> El diagrama muestra *"solicitar implementación por tipo de conexión"* **dentro del flujo de la request**, y eso no es lo que conviene en caliente. La resolución *tipo → implementación* se hace **una sola vez al arranque** (registro de tipos). Lo que el core necesita por request es una **instancia ya inicializada y ligada a una fuente concreta**, con su pool abierto. Resolver el tipo por request implica pagar construcción de conector en cada llamada.

Es un ajuste al **diagrama**, no al modelo. Falta reflejarlo formalmente en la versión de Release 1.

### 3.3. Agrupación en bloques

| Bloque | Pasos | Cubre |
|---|---|---|
| **A — Recepción y resolución de ruta** | 1–2 | Forma de las rutas, estructura del catálogo, precedencia, origen y ciclo de vida de la configuración |
| **B — Políticas transversales** | 3–4 | Modelo de identidad, granularidad de autorización, propagación de identidad al runtime, algoritmo y alcance del rate limiting |
| **C — Registro y ciclo de vida del conector** | 5–6 | Registro de implementaciones, momento de instanciación, pooling |
| **D — Contrato de ejecución** | 7–10 | Mapeo y validación de parámetros, firma de la interfaz, modelo de datos común, timeouts y cancelación |
| **E — Modelo de errores** | 11 | Taxonomía común, traducción desde el runtime, mapeo a códigos HTTP, qué se expone y qué no |
| **F — Observabilidad y monitoreo** | 11 | Qué se mide, dónde se marca el corte gateway/runtime, formato de métricas y trazas, retención |

> **Nota de reorganización:** originalmente E cubría errores *y* observabilidad. Se partió en E y F porque son decisiones de naturaleza distinta. El **contexto de la petición** es la estructura que atraviesa todos los bloques y se consume en F: en A se define como *contenedor* (qué campos tiene, dónde se crea, cómo viaja), y en F se resuelve qué se hace con cada campo.

---

## 4. Bloques y funcionamiento del sistema

### Bloque A — Recepción y resolución de ruta (pasos 1–2) — ✅ CERRADO

| # | Tema | Decisión |
|---|---|---|
| 1 | Fuentes de parámetros | Path, Query, Body, Headers, más dos agregadas: **Contexto de ejecución** (identidad autenticada, IP, request id — los produce el gateway, no el cliente) y **Constantes de configuración** (valores fijos declarados en el servicio). Cookies se tratan como fuente aparte de Headers. Enum final para el Bloque D: `PATH \| QUERY \| HEADER \| BODY \| CONTEXTO \| CONSTANTE`. **Body:** se acepta cualquier tipo de dato. **Matrix params:** fuera de alcance. |
| 2–3 | Algoritmo de resolución y precedencia | **Árbol de segmentos**: el path se parte por `/` y se recorre rama por rama; las ramas principales son los métodos. La precedencia **no es en dos fases planas, es por segmento durante el recorrido**: en cada nodo primero el hijo literal, si falla el paramétrico, con backtracking. Precedencia final: **literal > parámetro > wildcard**. Un mapa exacto queda como atajo de rendimiento (O(1) para ~80% de las rutas); el árbol resuelve el resto en O(profundidad). |
| 4 | Origen y ciclo de vida de la configuración | **Base de datos como fuente de verdad** (habilita el ABM futuro), **no YAML**. La base **no es el camino de lectura**: al arrancar, el core lee el catálogo completo y construye un **snapshot inmutable en memoria** (árbol de rutas ya resuelto), versionado, con **reemplazo atómico de referencia**. Las requests en vuelo terminan con el snapshot viejo; las nuevas toman el nuevo — nunca hay estado intermedio. Existe además un **endpoint administrativo de recarga forzada** (auth propia, fuera del router público) que valida el snapshot completo antes de reemplazar; si falla, se sigue sirviendo el anterior. |
| 5 | Qué produce el paso 2 | Un **único objeto resuelto** por request que arrastra todo lo que consumen los pasos siguientes: id de fuente, tipo de conexión, operación, política de auth, **conjunto de consumidores habilitados** *(sustituye a «roles requeridos»; ver A11 y A25)*, límites de tasa, timeout, mapeo de entrada y de salida. Evita cuatro lookups de la misma configuración en la misma request (pasos 3, 4, 7 y 8). Implica que **el snapshot se construye con joins ya materializados**: el nodo terminal del árbol no guarda un id que haya que ir a buscar, guarda la referencia al objeto ya construido. Cero indirección en caliente. |
| 6 | Contexto de la request | Se crea acá. **Punto crítico:** la descomposición latencia-gateway / latencia-runtime **no sale de restar inicio y fin de la petición** — eso da latencia total. Requiere marcas *adentro* de la delegación: **cuatro marcas tomadas por el conector** en el borde conector–driver (precisado por A28). Para duraciones, **reloj monótono** (un ajuste de NTP en el medio puede dar una duración negativa); wall clock solo para "cuándo", no para "cuánto". |
| 7 | Ruta no encontrada | **404 plano**, sin pistas ni sugerencias de rutas similares. Internamente sí se registra el path intentado (detección de clientes desactualizados y de escaneo). Debe salir por el **mismo camino de error** del Bloque E, no como caso especial. **Método incorrecto sobre una ruta existente: también 404.** |

**Campos del contexto de la petición:**

| Dato | Para qué |
|---|---|
| `request_id` | Correlación. Se toma del header entrante (`X-Request-Id` / `traceparent`) si viene, se genera si no — así encadena con el sistema que llamó |
| `trace_id` / `span_id` | Trazas distribuidas (W3C Trace Context) |
| `t0` monótono | Base de todos los cálculos de duración |
| Identidad | Consumidor resuelto (`consumidor_id`, A11/A37) y sujeto del token (`token.sub`, A35). Sin roles ni scopes (A11). Lo consumen autorización, rate limiting (A34) y la fuente `CONTEXTO` (A35) |
| IP de origen | Auditoría y `peticion.ip` (A35); el rate limiting no es por IP (A34). ⏳ Definir qué proxies se confían para leer `X-Forwarded-For` — si se confía en cualquiera, el header es falsificable |
| `service_id` + `version_snapshot` | Permite atribuir una medición a una configuración concreta. Sin esto, comparar dos corridas de rendimiento no es reproducible. `version_snapshot` nunca es etiqueta de métrica (A31) |
| `fuente_id` + `tipo_conexion` | Dimensiones de las métricas: latencia por tipo de conector es lo que la evaluación necesita |
| `t_pre_conexion` / `t_post_conexion` / `t_pre_runtime` / `t_post_runtime` | **La descomposición** (A28). Las toma el conector, con reloj monótono. Lo central de 2.3.2.b y 2.3.4 |
| Deadline absoluto | Derivado del timeout. Se propaga al conector para que no siga trabajando sobre una request ya abandonada |
| Nro. de intento | `intentos` (1 o 2) del conector HTTP, definido en A38 |

**Detalles adicionales resueltos dentro de A:**
- Indexado del catálogo por `método + patrón de path`.
- Normalización previa: trailing slash y sensibilidad a mayúsculas. **El decode de URL va después de partir en segmentos, nunca antes** — por seguridad: evita que un `%2F` fabrique segmentos falsos. Una barra nunca puede ser un path variable; en query param sí.
- **Detección de ambigüedad de patrones** (`/clientes/{id}` vs `/clientes/{codigo}`): se **rechaza al guardar en el ABM** — cambiar el nombre de la variable no cambia el endpoint, ya existe un servicio con esa ruta. El arranque valida como defensa secundaria.
- Lo que el ABM necesita además: estados (borrador / publicado), validación en el publish, versionado con historial para revertir, y qué pasa si la base no está disponible al arrancar. Para un componente que fronta 100+ servicios: **levantar con el último snapshot bueno persistido en disco**, no arrancar en falla.

**Decisiones dentro de A que nacieron como recomendación (estado actualizado):**

| Tema | Recomendación | Razón |
|---|---|---|
| ✅ Wildcard (`/proxy/**`) — **confirmado en A14** | **Soportarlo, pero solo para el conector HTTP; prohibido en conectores de base de datos** | Es lo que le da sentido al conector HTTP: sin wildcard, exponer una API upstream de 40 endpoints obliga a declarar 40 servicios; con wildcard, uno solo, con auth + rate limiting + observabilidad del gateway aplicados encima. El costo es **contrato débil**: no se sabe qué parámetros acepta, no se valida entrada, no se documenta automáticamente, y solo se aplican políticas por prefijo. En Oracle no tiene sentido — "el resto del path" no mapea a ningún procedimiento. Documentarlo en la tesis como *passthrough explícito con contrato degradado*, no como modo normal de operación: convierte una debilidad potencial en una decisión de alcance argumentada. |
| ✅ Invalidación de snapshot entre réplicas — **adoptado de hecho** (corrección de A10/A11, A31 y corrección de stack lo dan por vigente). Falta fijar el valor de N (§13) | **Polling de columna `version`**, con el endpoint de recarga forzada como escape para el caso urgente | El problema de pub/sub no es la latencia sino que **el fallo es silencioso**: si el mensaje se pierde, cada instancia cree tener la configuración correcta y se terminan sirviendo versiones distintas del catálogo, lo que se descubre cuando un cliente reporta comportamiento intermitente. El polling es autocorrectivo: cualquier desincronización dura como máximo un ciclo. La latencia de propagación no es crítica — no se sincroniza estado transaccional, se publica un servicio nuevo. Implementación trivial: tabla de una fila, `SELECT version FROM catalogo_version` cada N segundos, reconstrucción completa solo si difiere. En reposo, 5 queries cada 15 segundos con cinco instancias: inmedible. **Consecuencia: Redis sale por completo del Bloque A** y reaparece en B, donde sí es la herramienta correcta. |
| 🟡 `multipart/form-data` | **Fuera de alcance del prototipo**, documentado como extensión futura | Arrastra streaming y BLOBs |

> **Valor de tesis del punto 4:** esta decisión es la que hace que "publicar un servicio nuevo" sea un **insert y no un deploy**. Es evidencia directa para el componente de reducción de esfuerzo de la hipótesis, y contrasta fuerte contra Spring Cloud Gateway, donde el mismo cambio implica compilar.

---

### Bloque B — Políticas transversales (pasos 3–4) — ✅ CERRADO

La decisión que bloqueaba el bloque —validación local o delegada del token— se resolvió en **A10** (validación local).

| Tema | Decisión |
|---|---|
| Validación del token | Local (A10). Solo algoritmos asimétricos, `RS256` de referencia; mapa `kid → (clave, algoritmo)`; tolerancia de reloj fija de 30 s; `exp` obligatorio (A25) |
| Emisor y audiencia | Emisor central único (A12). `aud` = identificador lógico por entorno; consumidor identificado por `client_id` (A37) |
| Autorización | Grant explícito por par consumidor–servicio (A11), materializado dentro del objeto resuelto (A25) |
| `401` vs `403` | `401` credencial ausente o inválida; `403` credencial válida sin consumidor habilitado o sin grant (A25) |
| Propagación de identidad | Vocabulario cerrado de origen `CONTEXTO`; el token nunca se reenvía; wildcard no propaga identidad (A14, A35) |
| Rate limiting | Ventana deslizante con contador aproximado, ventana de 1 minuto, estado por `(consumidor_id, service_id)`, local por réplica; `429` + `Retry-After` + `CUOTA_EXCEDIDA` (A34) |
| Redis | Fuera del prototipo; queda como evolución del rate limiting distribuido (A34) |

---

### Bloque C — Registro y ciclo de vida del conector (pasos 5–6) — ✅ CERRADO

| Tema | Decisión |
|---|---|
| Registro de implementaciones | Al arranque, auto-registro vía `init()` + import en blanco (§3.2, A8) |
| Momento de instanciación | Ansiosa, una instancia por fuente, verificación en dos niveles: base y declarado (A20) |
| Fuente no disponible | Degradación por fuente; estados `DISPONIBLE` / `NO_VALIDADO` / `NO_DISPONIBLE` / `INACTIVO`; reintento programado; reactivación manual (A21) |
| Qué recibe `inicializar` | Descriptor de fuente; referencias `{"$secreto":…}` resueltas por el núcleo (A22) |
| Recarga | Reconstrucción total de conectores; contador de reintentos asociado a la fuente; operación administrativa por fuente (A23) |
| `liberar` | Drenaje por conteo de referencias, acotado al mayor plazo del catálogo (A24) |
| Pooling y límite de cola | Dentro de `detalles_conexion`, opaco para el core; cola = factor 2× sobre el máximo de conexiones (A27) |

---

### Bloque D — Contrato de ejecución (pasos 7–10) — ✅ CERRADO

| Tema | Decisión |
|---|---|
| Entrega de parámetros | Estructurados, sin serializar; cada conector traduce (A15). Columna `destino_parametro` |
| Wildcard | Solo fuentes HTTP, solo parámetros `CONSTANTE`, lógica dentro del conector HTTP (A14, A15) |
| Modelo de datos común | Envelope `codigo_http` + `cabeceras` (`map[string][]string`) + `respuesta` opaca; `500` prohibido para fuentes (A16) |
| Firma de la interfaz | `inicializar / ejecutar / traducirError / liberar`; `traducirError` de invocación interna (A17) |
| Validación del envelope | En el núcleo: allowlist, código de estado, sustitución de cuerpo `5xx` de passthrough (A13, A18) |
| Streaming | Fuera del contrato; LLM en modo no incremental (A19) |
| Timeouts y cancelación | `context.Context` hasta el driver; plazo máximo por defecto 60 s |
| Backpressure | Límite de profundidad de cola por fuente con `503` `SATURACION` (A27) |
| Reintentos de invocación | Solo HTTP, uno, antes de escribir la petición (A38) |

> ⏳ **Residual no cubierto:** reglas de validación y conversión de los parámetros de entrada (`tipo_dato`, obligatoriedad) y el código de error correspondiente. Ver §13.

---

### Bloque E — Modelo de errores (paso 11) — ✅ CERRADO

| Tema | Decisión |
|---|---|
| Códigos de estado y atribución | `500` gateway; `502`/`503`/`504` fuente o capacidad (A16) |
| Formato del cuerpo | `codigo` / `mensaje` / `detalles`; `X-Request-Id` solo en cabecera y en toda respuesta (A26) |
| Vocabulario | Cerrado y propio del núcleo; no se amplía por conector. Incluye `CUOTA_EXCEDIDA` (A26, A34) |
| Rechazos de negocio | Envelope `4xx` con cuerpo opaco; no atraviesan el formato de error del gateway (A26) |
| Excepciones del runtime | Rango `ORA-20000..20999` → `400` con texto en `detalles`; resto → `502` sin detalle (A26) |
| Camino único | `404` de ruta inexistente, errores traducidos y rechazos del core salen por el mismo camino (Bloque A, A26) |

---

### Bloque F — Observabilidad y monitoreo (paso 11) — ✅ CERRADO

| Tema | Decisión |
|---|---|
| Corte gateway / runtime | Cuatro marcas en el conector; gateway propio calculado por petición; criterio de aceptación sobre p95 del gateway propio (A28) |
| Etiquetas y cardinalidad | Métricas solo con valores cerrados; percentiles de evaluación desde el registro por petición (A29) |
| Tipo de métrica | Cuatro histogramas en segundos con buckets explícitos constantes en código (A30) |
| Versión del snapshot | Métrica `gateway.snapshot.version` sin etiquetas; nunca etiqueta (A31) |
| Logs | JSON vía `slog`, catálogo de eventos, `peticion_completada` siempre (A32) |
| Trazas | `TraceIDRatioBased` 10 %, se ignora la marca de muestreo del consumidor, exportación por lotes con descarte (A33) |

---

### 4.1. Ruta crítica (estado actualizado)

Los seis bloques de diseño están cerrados. La ruta original queda así:

1. ~~Resolver la decisión que abre el Bloque B~~ → resuelta en A10.
2. **Correr el spike de drivers Oracle** — ⏳ sin resultado registrado en estos documentos.
3. **Levantar las métricas crudas de api-helios** — ⏳ sin resultado registrado.
4. ~~Confirmar las decisiones 🟡 del Bloque A~~ → wildcard confirmado (A14), polling adoptado; `multipart/form-data` sigue 🟡.
5. ~~Avanzar bloques C → D → E → F~~ → cerrados (A20–A33).

El análisis de lo que falta para iniciar el desarrollo está en **§13**.

---

## 5. Mapa de decisiones por bloque

| Bloque | Decisiones | Release |
|---|---|---|
| Encuadre, stack y contrato | A1–A9 | Transversal |
| A — Recepción y resolución de ruta | Bloque A (§4), A14 | 1 |
| B — Políticas transversales | A10, A11, A12, A25, A34, A35, A37 | 2 |
| C — Registro y ciclo de vida del conector | A20, A21, A22, A23, A24 | 1 |
| D — Contrato de ejecución | A15, A16, A17, A18, A19, A27, A38 | 1–2 |
| E — Modelo de errores | A16, A26 | 1 |
| F — Observabilidad | A28, A29, A30, A31, A32, A33 | 1 |
| Seguridad de cabeceras | A13 | 1 |
| Esquema de configuración | A36, §6 | Diferido (ABM) |

---

## A10 · Validación local del token ✅

### Enunciado

El gateway valida los tokens de los consumidores **localmente**, mediante verificación de firma con material criptográfico que posee de antemano. No consulta a un servicio de identidad externo en el procesamiento de cada solicitud.

### Contexto

El Bloque B (políticas transversales, pasos 3–4 del flujo del core) quedaba bloqueado por esta decisión. Las alternativas consideradas fueron dos:

| Alternativa | Descripción |
|---|---|
| **Validación local** | El gateway verifica la firma del token con la clave pública del emisor y lee los claims por su cuenta. |
| **Delegación a servicio de identidad** | El gateway invoca un endpoint de introspección del proveedor de identidad en cada solicitud, que responde si el token es válido y qué identidad representa. |

### Justificación

**1. Coherencia metodológica con la hipótesis.** El trabajo mide el overhead de latencia atribuible al gateway, del orden de microsegundos a pocos milisegundos (2.3.2.b y 2.3.4 del anteproyecto). Una introspección remota introduce típicamente entre 1 y 5 ms por solicitud, es decir, **un costo mayor que la totalidad de la variable que el estudio busca medir**. La validación delegada haría que el propio mecanismo de autenticación dominara la medición y volviera imposible aislar el costo de la capa de integración.

**2. Coherencia con el principio de capa delgada.** Una dependencia externa en el camino crítico de cada solicitud introduce un punto de falla que no corresponde a ninguna de las fuentes que el gateway unifica. Si el servicio de identidad se degrada, se degradan simultáneamente todos los servicios expuestos, incluso aquellos cuyo runtime nativo opera con normalidad. Esto contradice la delimitación arquitectónica que sostiene la propuesta.

**3. Consistencia con el resto del diseño.** La decisión es análoga a la ya tomada en el Bloque A respecto de la configuración: la base de datos es fuente de verdad pero no está en el camino de lectura, y el core resuelve cada solicitud contra una estructura en memoria. La validación local aplica el mismo criterio a la identidad.

### Consecuencias

- El gateway requiere material de verificación de firma disponible localmente. Ver A12.
- **La revocación de un token no es inmediata:** un token emitido y luego revocado permanece válido hasta su expiración. Esta es la objeción central a la validación local y debe enunciarse explícitamente en la defensa.
- **Mitigación de lo anterior:** la deshabilitación de un consumidor se resuelve contra la tabla de grants (`sing_clientes_servicios.habilitado`) y no contra el token: un token válido de un cliente deshabilitado no accede a ningún servicio. Dado que los grants se materializan en el snapshot, la deshabilitación es efectiva **dentro de la ventana de invalidación del snapshot** —como máximo un ciclo de polling de `sing_catalogo_version`— y de forma inmediata mediante el endpoint administrativo de recarga forzada. Es sustancialmente más rápida que aguardar la expiración del token, pero **no constituye una garantía instantánea y no debe enunciarse como tal** *(redacción corregida)*. La ventana de exposición se acota adicionalmente con tiempos de expiración cortos, que son responsabilidad del emisor.
- El costo del paso 3 del flujo pasa a ser de orden de microsegundos, sin salto de red.

---

## A11 · Autorización por grant explícito ✅

### Enunciado

La autorización se resuelve mediante un **grant explícito por par consumidor–servicio**, materializado en la tabla `sing_clientes_servicios`. No se implementa un modelo de roles ni de scopes.

### Justificación

**1. Auditabilidad directa.** La pregunta operativa relevante —*¿este consumidor puede invocar este servicio?*— se responde con una única fila. Bajo un modelo de roles, la misma pregunta exige resolver la pertenencia del consumidor a un rol y la asignación de ese rol al servicio, con la posibilidad de que un permiso provenga de una combinación no evidente.

**2. Ausencia de consumidor del modelo de permisos.** Ninguna de las fuentes integradas consume roles ni scopes del gateway: el runtime nativo recibe los parámetros mapeados y ejecuta. Modelar una jerarquía de permisos que ningún componente aguas abajo interpreta agregaría superficie sin beneficio.

**3. Escala del caso real.** El escenario de referencia es api-helios, con más de cien servicios y un conjunto acotado de aplicaciones consumidoras. El grant explícito es manejable en ese orden de magnitud.

### Consecuencias

- La identidad del token se resuelve a consumidor mediante los campos `claim_identificador` y `claim_valor` de `sing_clientes`.
- El alta de un consumidor con acceso a N servicios requiere N filas de grant. Es una carga administrativa aceptable a esta escala, resoluble desde el ABM.
- Un modelo de roles queda documentado como **extensión futura**, aplicable si la cantidad de consumidores creciera al punto de volver impracticable la administración fila por fila.

---

## A12 · Emisor central único ✅

### Enunciado

Los tokens son emitidos por un **emisor de identidad central**, común a todos los consumidores. El gateway no admite que cada consumidor firme sus propios tokens con material criptográfico propio.

### Contexto

Resuelta A10, quedaba definir de dónde proviene el material de verificación. Dos modelos posibles:

| Modelo | Implicancia |
|---|---|
| **Emisor central** | Una única clave de verificación, común a todos los consumidores. El consumidor se identifica por claims dentro del token, no por quién lo firmó. |
| **Clave por consumidor** | Cada consumidor emite y firma sus propios tokens. El gateway conserva material de verificación por consumidor. |

### Justificación

**1. Superficie de gestión acotada.** El modelo de clave por consumidor exige gestionar rotación, vencimiento y distribución de material criptográfico por cada uno, multiplicando la superficie operativa y de seguridad por la cantidad de consumidores.

**2. La preocupación por el alta en tiempo de ejecución queda resuelta de todos modos.** El motivo original para considerar la persistencia del material en base de datos era conservar la capacidad de dar de alta consumidores sin redespliegue. Con emisor central esa capacidad se conserva íntegramente: **el consumidor es una fila en `sing_clientes`, y el material de verificación es una configuración global independiente de esa fila.** Dar de alta un consumidor no requiere tocar ninguna clave.

**3. Separación de responsabilidades.** La emisión de identidad queda del lado del proveedor de identidad y no del gateway, coherente con el principio de que el gateway no reimplementa capacidades que otro componente ya provee.

### Consecuencias

- **El material de verificación no se persiste en la base de configuración.** Se resuelve desde el entorno o desde un almacén de secretos, consistente con el criterio ya establecido para las credenciales de conexión de las fuentes (2.3.5 del anteproyecto). Se deja constancia de que una clave pública no requiere confidencialidad sino **integridad**: el riesgo no es su divulgación sino su sustitución, que permitiría a un tercero emitir tokens aceptados por el gateway.
- La columna `emisor` de `sing_clientes` se conserva como validación adicional del claim `iss`, aunque su valor sea homogéneo bajo este modelo. Habilita la incorporación futura de un segundo emisor sin migración de esquema.
- El modelo de clave por consumidor queda documentado como **alternativa evaluada**, aplicable en escenarios de federación con terceros que no compartan proveedor de identidad.

### Pendiente asociado

Los **algoritmos de firma admitidos**, la audiencia (`aud`) esperada y la tolerancia de reloj se definen durante la implementación del core (Objetivo específico 4). Se deja establecido desde ya un criterio de seguridad no negociable: **los algoritmos admitidos se configuran de forma fija y nunca se derivan del encabezado del token recibido.** Aceptar el algoritmo declarado por el propio token es una vulnerabilidad conocida que permite eludir la verificación de firma.

> **Resuelto:** algoritmos, material de verificación y tolerancia de reloj en **A25**; valor de `aud` y claim identificador en **A37**.

---

## A13 · Allowlist general de cabeceras de respuesta ✅

### Enunciado

Las cabeceras devueltas por una fuente dentro del envelope de respuesta se filtran contra una **allowlist de alcance global**, definida en la configuración del core. **No es configurable por servicio ni por fuente**, y por lo tanto no forma parte del catálogo persistido ni es editable desde el ABM.

### Contexto

El envelope unificado (A2) incorpora un componente de cabeceras producido por el runtime nativo. Sin filtrado, una función PL/SQL —o cualquier otra fuente— podría emitir cabeceras con efectos sobre el navegador o sobre intermediarios de red: establecimiento de cookies, relajación de políticas de origen cruzado, o alteración de directivas de caché.

### Justificación

**1. Una garantía de seguridad no debe ser un dato editable.** Si la allowlist fuera configurable por servicio, la propiedad de seguridad dependería de que cada alta en el ABM esté correctamente configurada. Bastaría un servicio mal declarado para abrir la superficie, y el control quedaría sujeto al mismo circuito administrativo que el catálogo, en lugar de constituir una invariante del componente.

**2. Es una propiedad del gateway, no del catálogo.** El filtrado de cabeceras describe el comportamiento del núcleo frente a cualquier fuente, y no una característica de un servicio en particular.

**3. Allowlist y no denylist.** Bajo un esquema de denegación por lista, toda cabecera no contemplada se admite por defecto, de modo que cualquier cabecera nueva ingresa sin revisión previa. La allowlist invierte el criterio: lo no previsto se descarta.

### Contenido de la política

**Cabeceras admitidas** — aquellas que una fuente legítimamente necesita emitir:

- `Content-Type`
- `Location` — respuestas de creación y redirecciones
- `Content-Disposition` — descargas
- Cabeceras con el prefijo de negocio **`X-SyN-`** (ver tabla de prefijos)

**Cabeceras descartadas siempre**, con independencia de lo que la fuente emita:

- `Set-Cookie`
- `Access-Control-Allow-*` y demás cabeceras de origen cruzado
- `Strict-Transport-Security` y demás cabeceras de política de seguridad
- `Authorization`
- Cabeceras de conexión (`Connection`, `Transfer-Encoding`, `Upgrade`), por pertenecer a la conexión y no al mensaje

**Precedencia:** las cabeceras producidas por el propio gateway —correlación, trazas— **no son sobrescribibles por la fuente**. Ante colisión prevalece el valor del gateway y se descarta el de la fuente.

**Prefijos de cabecera** *(definidos con posterioridad; completan el prefijo que A13 dejó pendiente)*:

| Prefijo | Origen | Tratamiento |
|---|---|---|
| `X-SingularityC-` | Producido por el **core** | No atraviesa la allowlist y tiene precedencia. Toda cabecera con este prefijo proveniente de una fuente **se descarta siempre**, de modo que ninguna fuente pueda suplantar una cabecera del gateway. |
| `X-SyN-` | Producido por la **fuente**, contenido de negocio | Admitido por la allowlist. El resto de las cabeceras de fuente no enumeradas continúa descartándose. |

Regla de exclusión mutua: ninguna cabecera de negocio puede comenzar con el prefijo del core.

### Consecuencias

- Incorpora al alcance de las pruebas de seguridad (2.3.5 del anteproyecto) un punto no contemplado en el anteproyecto original, correspondiente a la corrección 5 del Anexo 6 del documento de decisiones previo.
- El descarte de una cabecera se registra en el log estructurado, sin propagarse al consumidor.

---

## A14 · Wildcard restringido a fuentes HTTP ✅

### Enunciado

Un servicio puede declarar una ruta con **wildcard**, mediante la secuencia `**` en el campo `endpoint`. Su uso queda restringido a fuentes de tipo `http` y se valida **por trigger** en la base de configuración. Un servicio wildcard admite exclusivamente parámetros de origen `CONSTANTE`.

### Contexto y propósito

El wildcard responde a un caso concreto del conector HTTP: exponer una API upstream completa a través del gateway sin declarar un servicio por cada endpoint. Una API de cuarenta endpoints se publica con una única fila —por ejemplo `/proxy/erp/**`— y el gateway le aplica encima autenticación, autorización, control de tráfico y observabilidad, reenviando el resto del path sin interpretarlo.

El costo es un **contrato degradado**: el gateway desconoce qué parámetros acepta el upstream, no valida la entrada, no puede documentar el servicio automáticamente, y las políticas solo se aplican por prefijo y no por endpoint individual. Por esa razón se documenta en la tesis como *passthrough explícito con contrato degradado*, y no como modo normal de operación. La formulación importa: convierte una debilidad potencial en una decisión de alcance argumentada.

### Justificación de la restricción a fuentes HTTP

En una fuente de base de datos el wildcard carece de referente. Un procedimiento almacenado tiene nombre y firma fijos, de modo que "el resto del path" no mapea a ninguna operación. La única interpretación posible sería derivar el nombre del procedimiento a invocar a partir del path recibido, lo que equivale a **permitir que el consumidor elija qué código ejecutar en la base de datos**. Esto es precisamente lo que las pruebas de validación de parámetros e inyección (2.3.5 del anteproyecto) buscan impedir.

### Reglas de validación por trigger

1. **Tipo de fuente.** Si el `endpoint` contiene `**`, la fuente asociada debe tener `tipo_fuente = 'http'`. En cualquier otro tipo, el alta o publicación se rechaza.
2. **Posición.** El wildcard solo puede ocupar el último segmento del path. Una construcción como `/proxy/**/facturas` se rechaza: el resto del path se reenvía íntegro, de modo que no puede existir un segmento posterior al comodín.
3. **Unicidad.** Un solo wildcard por `endpoint`.
4. **Parámetros admitidos.** Un servicio wildcard **solo admite parámetros de origen `CONSTANTE`**. Se rechaza la declaración de parámetros de origen `PATH`, `QUERY`, `HEADER`, `BODY` o `CONTEXTO`.

### Interacción con la resolución de rutas

La normalización a `patron_normalizado` debe contemplar la secuencia `**` además de las variables entre llaves.

Se deja constancia de que un wildcard y una ruta específica bajo el mismo prefijo —`/proxy/erp/**` y `/proxy/erp/facturas`— **no colisionan en el índice `uq_servicio_ruta`**, por tratarse de patrones distintos, pero sí se solapan durante la resolución. El comportamiento esperado ya está definido por la precedencia establecida en el Bloque A: **literal > parámetro > wildcard**. La ruta específica resuelve primero y el wildcard captura el resto. Esto debe estar contemplado explícitamente en la construcción del árbol de segmentos y no resultar de un efecto colateral de la implementación.

### Consecuencias

- `sing_servicios_parametros` queda prácticamente sin uso para servicios wildcard, lo cual es coherente con la naturaleza opaca del passthrough.
- **Un servicio wildcard no propaga la identidad autenticada hacia el upstream.** Al excluirse el origen `CONTEXTO`, la API upstream recibe la solicitud sin información sobre el consumidor que la originó: el gateway autentica y autoriza, pero no comunica quién llamó. Es una restricción aceptada de forma deliberada, no una omisión. Si en el futuro se requiriera propagar identidad hacia una fuente HTTP, deberá declararse el servicio de forma explícita —sin wildcard— o revisarse esta decisión. **Confirmado por A35**, que no habilita el origen `CONTEXTO` en servicios wildcard.
- La restricción reside en el trigger y no en la capa de administración, de modo que no depende de la corrección del ABM ni resulta eludible mediante inserción directa por SQL.

---

## A15 · Entrega de parámetros estructurados al conector ✅

### Enunciado

El core entrega al conector los parámetros de la solicitud en **forma estructurada**, sin serializar previamente. Cada conector es responsable de traducirlos al formato que su runtime requiere.

### Justificación

La alternativa considerada era que el core entregara los parámetros ya serializados como JSON, formato que el conector Oracle necesita para el argumento `p_parametros` del wrapper (A3). Se descarta por dos razones:

**1. Impondría la forma de un runtime a todos los demás.** El conector HTTP debe distribuir los parámetros entre la cadena de consulta, las cabeceras, el cuerpo y las variables del path del upstream. Recibir un documento JSON ya armado lo obligaría a deserializarlo para volver a repartirlo, en una conversión sin propósito.

**2. Contradice el principio de delegación.** La serialización es conocimiento específico del runtime destino. Ubicarla en el core es incorporar al núcleo una porción del comportamiento de una fuente concreta, que es exactamente la delimitación que el modelo establece.

### Contenido de la solicitud entregada al conector

| Elemento | Descripción |
|---|---|
| **Operación** | Campo `operacion` del servicio. El core no lo interpreta: en Oracle designa el procedimiento, en HTTP el endpoint upstream, en LLM el modelo. |
| **Modo de invocación** | `legacy_dispatch` o `direct` (A6). Solo lo interpreta el conector Oracle. |
| **Parámetros** | Colección donde cada elemento lleva `nombre_destino`, el valor ya convertido según `tipo_dato`, y `destino_parametro`. |
| **Petición original** | Path remanente, cadena de consulta, cabeceras y cuerpo sin procesar. Requerida únicamente por el passthrough wildcard; los conectores que no la necesitan la ignoran. |

### Ubicación de la lógica de wildcard

La verificación de si un servicio corresponde a un passthrough wildcard **reside dentro del conector HTTP**, no en el core ni como paso común del contrato. Dado que el wildcard está restringido a fuentes de tipo `http` (A14), un conector de base de datos nunca necesita evaluar esa condición. Situar la verificación en el contrato general introduciría en el núcleo un concepto que pertenece a un único tipo de fuente, contradiciendo el criterio de que el core no discrimina por tipo.

Para el core, el passthrough y la invocación estructurada son la misma llamada a `ejecutar`.

### Precisión terminológica

El passthrough constituye un **reenvío de la petición** (proxy inverso), no una redirección. El gateway recibe la solicitud, la reenvía al upstream y devuelve la respuesta como propia. Una redirección HTTP haría que el consumidor accediera directamente al upstream, eludiendo autenticación, control de tráfico y observabilidad, además de requerir acceso de red del que habitualmente no dispone. La distinción debe mantenerse en la redacción del informe.

### Consecuencias

- La columna `destino_parametro` se incorpora al esquema con valores `QUERY | HEADER | BODY | PATH | PARAM_DB`. Ver tabla de ajustes.
- El passthrough hereda las políticas transversales del core: autenticación, autorización, control de tráfico y registro de métricas se aplican antes de la delegación.
- **El cuerpo de la petición se consume una única vez.** Si el core lo lee para mapear parámetros de origen `BODY`, el conector recibiría un flujo agotado. En servicios wildcard la colisión no se produce, dado que A14 admite exclusivamente parámetros de origen `CONSTANTE`. Se deja constancia de que esta compatibilidad es una propiedad deliberada del diseño y no una coincidencia.

---

## A16 · Envelope de respuesta y modelo de códigos de estado ✅

### Enunciado

El envelope de respuesta conserva los tres componentes establecidos en A2 —`codigo_http`, `cabeceras` y `respuesta`—. Las **cabeceras se interpretan**; el **cuerpo permanece opaco**. El código `500` queda **prohibido para toda fuente** y reservado en exclusiva a los fallos de la capa de integración.

### Asimetría entre cabeceras y cuerpo

El gateway interpreta las cabeceras devueltas por la fuente y no interpreta el cuerpo. La asimetría es deliberada y necesaria: la allowlist de A13 no puede aplicarse sobre una estructura no interpretada. El cuerpo, en cambio, se mantiene como `json.RawMessage` conforme a A5, dado que deserializarlo anularía el beneficio central del diseño.

### Representación de las cabeceras

Las cabeceras se representan como **mapa de clave a lista de valores** (`map[string][]string`), y no como mapa de clave a valor único. Fundamento:

**1. Es la representación nativa de la biblioteca estándar.** El tipo `Header` de `net/http` ya tiene esa forma. Un mapa de valor único obligaría a aplanar lo recibido del upstream y a expandirlo al escribir la respuesta, con dos conversiones con pérdida.

**2. El protocolo admite cabeceras repetidas.** Un mapa de valor único descarta las repeticiones **sin producir error**: la última sobrescribe a la anterior y la información se pierde de forma silenciosa.

**3. El passthrough reenvía contenido no controlado.** El comportamiento de una API upstream ajena no está bajo control del proyecto.

### Transporte de cabeceras desde Oracle

El intercambio con el wrapper PL/SQL (A3) es **simétrico**: JSON transportado en CLOB en ambos sentidos.

- **Entrada:** el core construye el documento JSON de parámetros, con las claves tomadas de `nombre_destino`, y lo entrega como CLOB en `p_parametros`.
- **Salida:** el procedimiento construye el JSON de cabeceras del modo que le resulte conveniente y lo deposita como CLOB en `p_cabeceras`. El conector lo interpreta y lo convierte a la representación común.

**Tratamiento de casos límite:** un valor vacío o nulo se interpreta como ausencia de cabeceras y constituye un caso normal, no un error. Un valor malformado sí constituye un fallo del runtime y se procesa mediante `traducirError`.

### Modelo de códigos de estado

| Código | Significado | Origen del fallo |
|---|---|---|
| `500` | Fallo interno de la capa de integración | **Gateway — imputable al componente** |
| `502` | El runtime respondió de forma inválida o incumplió el contrato | Fuente |
| `503` | El runtime no se encuentra disponible, o el gateway rechaza por saturación | Fuente o capacidad |
| `504` | Se agotó el tiempo de espera del runtime | Fuente |

**Valor metodológico.** Esta separación es la que permite que la tasa de error 5xx exigida por 2.3.2.b resulte interpretable sin ambigüedad: **`500` mide la capa de integración; `502`, `503` y `504` miden las fuentes**. Sin la prohibición del `500` para las fuentes, ambas categorías se confundirían en una única métrica y la evaluación de Release 3 no podría atribuir los errores a la capa correspondiente.

**Relación con A4.** Las excepciones deliberadas del rango `ORA-20000..20999` corresponden a condiciones previstas por la aplicación y se traducen a **`400` fijo**, sin derivarse del número de excepción —derivarlo convertiría la numeración en un vocabulario compartido entre procedimiento y gateway—, con `codigo` `FALLO_SERVICIO` y el texto en `detalles` (A26). Únicamente los errores no previstos del motor se traducen a `502`. Los rechazos de negocio con datos estructurados no usan excepciones: viajan como envelope `4xx` con cuerpo opaco (A26).

### Violación del contrato por parte de una fuente

Si una fuente emite `500` pese a la prohibición, el conector lo considera **violación de contrato**: registra el hecho en el log estructurado, dejando constancia tanto del código declarado por el runtime como del emitido por el gateway, y responde `502`. El código original nunca se propaga al consumidor. Sin este registro no sería posible identificar qué operaciones incumplen el contrato.

### Tratamiento del cuerpo en respuestas de error de passthrough

**Ningún cuerpo de respuesta `5xx` originado en un passthrough wildcard llega al consumidor.** El gateway lo sustituye por el formato de error común del modelo de errores, y registra el original en el log estructurado.

**Fundamento.** El pass-through opaco (A5) y la no exposición de detalle interno (2.3.5) coexisten sin conflicto en los servicios declarados, donde el procedimiento se encuentra bajo control del proyecto y por contrato no emite detalle interno. En un passthrough hacia un upstream ajeno esa garantía no existe: una respuesta de error puede incorporar trazas de ejecución, nombres de esquema o versiones de componentes. Ante el conflicto entre ambos principios, prevalece la garantía de seguridad, en tanto el gateway concentra el acceso a la totalidad de las fuentes y una filtración en esta capa afecta a todas ellas.

**Alcance de la excepción.** La sustitución se aplica **exclusivamente a respuestas `5xx` de passthrough**. Las respuestas `2xx`, `3xx` y `4xx` mantienen el cuerpo sin alteración, conforme a A5. La regla se enuncia como excepción acotada y no como facultad general: el gateway no interpreta ni altera el cuerpo de la respuesta, salvo en este caso.

**Correlación para diagnóstico.** El identificador de correlación viaja en las **cabeceras de respuesta** producidas por el gateway, que conforme a A13 no son sobrescribibles por la fuente y sobreviven intactas a un passthrough. Permite que un consumidor informe el identificador y que el cuerpo original del upstream se recupere del log.

### Limitaciones conocidas del passthrough

Se consolidan aquí las tres restricciones acumuladas, a documentar de forma conjunta en el informe como propiedades del *contrato degradado* y no como hallazgos:

1. No propaga la identidad autenticada hacia el upstream (A14).
2. Las cabeceras del upstream se filtran contra la allowlist general, de modo que las no admitidas se descartan aunque el upstream las considere necesarias (A13).
3. El cuerpo de las respuestas `5xx` se sustituye y no llega al consumidor.

---

## A17 · `traducirError` como obligación del conector ✅

### Enunciado

El contrato de ejecución declara **cuatro operaciones**: `inicializar`, `ejecutar`, `traducirError` y `liberar`. Las tres primeras conforman la interfaz de invocación desde el núcleo; `traducirError` constituye la obligación de traducción que cada implementación debe satisfacer **internamente**, y es invocada por la propia implementación de `ejecutar`, no por el core.

### Contexto

El diagrama de secuencia sitúa la traducción de errores dentro del conector, con anterioridad a la devolución del resultado al núcleo. En consecuencia, `ejecutar` devuelve el error ya traducido y el core nunca invoca `traducirError` por su cuenta. Se evaluaron tres alternativas:

| Alternativa | Descripción |
|---|---|
| **(a) Cuatro métodos, `traducirError` de invocación interna** | La interfaz declara las cuatro operaciones. La implementación de `ejecutar` invoca a `traducirError` ante un fallo del runtime. |
| **(b) Tres métodos, traducción como responsabilidad documentada** | La interfaz declara únicamente lo que el core invoca. La traducción se exige en la especificación sin constituir método de la interfaz. |
| **(c) Cuatro métodos, con invocación desde el core** | El conector devuelve el error nativo y el núcleo invoca `traducirError` para traducirlo. |

Se adopta **(a)**.

### Justificación

**1. Concentra la traducción en un punto único y verificable.** Sin el método declarado, el mapeo entre errores nativos y taxonomía común queda disperso a lo largo de la implementación de `ejecutar`, con criterio propio de cada conector. Declarado en la interfaz, cada implementación posee un lugar obligatorio donde esa traducción ocurre.

**2. Habilita la verificación aislada.** El mapeo puede someterse a pruebas unitarias entregando errores nativos representativos —códigos de excepción del motor, agotamiento de tiempo de espera, fallos de conexión— y verificando el resultado, sin necesidad de instanciar la fuente. Con la lógica dispersa dentro de `ejecutar`, la verificación solo resulta posible de extremo a extremo.

**3. Constituye la especificación para implementaciones futuras.** El resultado esperado de Release 1 exige documentar los contratos con el detalle necesario para que una implementación de conector pueda desarrollarse a partir de la especificación. La declaración explícita de `traducirError` establece que toda implementación debe mapear los errores de su runtime a la taxonomía común, y en qué punto hacerlo. Esto es condición para que la prueba de extensibilidad de Release 3 —incorporación del conector LLM— mida el esfuerzo de satisfacer un contrato definido y no de interpretar una recomendación.

### Descarte de la alternativa (c)

Situar la invocación en el núcleo obligaría al core a recibir y manipular errores nativos de cada runtime, que es precisamente lo que el contrato busca evitar. Adicionalmente, incorporaría un paso adicional al camino crítico.

### Asimetría a enunciar explícitamente

`traducirError` no se invoca desde el núcleo, a diferencia de las otras tres operaciones. La asimetría debe enunciarse en el informe y no omitirse: *el contrato declara cuatro operaciones, tres de las cuales conforman la interfaz de invocación desde el núcleo y una constituye la obligación de traducción que cada implementación satisface internamente*. Formulada de este modo, la asimetría es una característica documentada del diseño y no una inconsistencia detectable por el tribunal.

---

## A18 · Validación del envelope en el núcleo ✅

### Enunciado

La verificación del envelope devuelto por un conector se realiza en el **núcleo del gateway**, no en las implementaciones de conector. Comprende el filtrado de cabeceras contra la allowlist (A13), la verificación del código de estado y la sustitución del cuerpo en respuestas de error de passthrough (A16).

### Contexto: distinción entre fallo y envelope no conforme

La ubicación de esta responsabilidad se apoya en una distinción que debe quedar establecida con precisión, dado que determina qué corresponde a `traducirError` y qué no:

| Situación | Qué ocurre | Tratamiento |
|---|---|---|
| **Fallo del runtime** | Excepción del motor, agotamiento del pool, conexión interrumpida, vencimiento del tiempo de espera. El driver devuelve un error y **no existe envelope**. | `traducirError` (A17) |
| **Envelope no conforme** | La ejecución se completa con éxito y el runtime devuelve sus tres componentes correctamente, pero el contenido incumple el contrato —por ejemplo, código `500`—. **No existe error que traducir.** | Validación en el núcleo (esta decisión) |

En el segundo caso no hay fallo desde la perspectiva del driver: la invocación fue exitosa. Lo mismo aplica al passthrough, donde una respuesta `500` del upstream constituye una petición HTTP completada correctamente. Por lo tanto, la conversión a `502` y la sustitución del cuerpo **no son traducción de errores sino validación de un resultado válido cuyo contenido no se ajusta al contrato**.

### Justificación de la ubicación en el núcleo

**1. Es una invariante del gateway, no un comportamiento por fuente.** El criterio es el mismo que sostiene A13: si cada conector implementara la verificación por su cuenta, una implementación que la omitiera —presente o futura— invalidaría la garantía sin que ello resultara evidente.

**2. La métrica de Release 3 depende de esa invariante.** La atribución de los errores `5xx` a la capa correspondiente (A16) solo es válida si ningún envelope alcanza al consumidor sin haber sido verificado. Ubicada en el núcleo, la garantía es estructural: todo resultado atraviesa la validación, cualquiera sea el conector que lo produjo.

**3. Sostiene el valor de la prueba de extensibilidad.** Un conector nuevo satisface el contrato sin necesidad de reimplementar controles de seguridad, lo que reduce la superficie que una implementación futura podría equivocar.

### Contenido de la validación

Se ejecuta con posterioridad a la recepción del resultado del conector y con anterioridad a la emisión de la respuesta:

1. **Filtrado de cabeceras** contra la allowlist general, con precedencia de las cabeceras producidas por el gateway (A13).
2. **Verificación del código de estado**: si el envelope declara `500`, se registra la violación de contrato en el log estructurado —dejando constancia del código declarado por el runtime y del emitido por el gateway— y se responde `502` (A16).
3. **Sustitución del cuerpo** cuando la respuesta es `5xx` y el servicio corresponde a un passthrough wildcard (A16).

### Consecuencia sobre el objeto resuelto del snapshot

El núcleo requiere conocer si el servicio corresponde a un passthrough para aplicar el punto 3. Esto **no constituye discriminación por tipo de fuente** —criterio que se mantiene vigente— sino la lectura de una propiedad del servicio, resuelta en el objeto del snapshot junto con el resto de la configuración, conforme al punto 5 del Bloque A.

---

## A19 · Contrato acotado a resultados no incrementales ✅

### Enunciado

El contrato de ejecución se delimita a **resultados completos**. El conector LLM se incorpora en modo no incremental: `ejecutar` invoca al proveedor, aguarda la generación y devuelve el envelope conforme a A16. La incorporación de resultados incrementales se documenta como análisis y como línea de trabajo futuro, sin implementarse en el alcance del proyecto.

### Contexto

Las fuentes contempladas presentan modelos de invocación equivalentes en un aspecto: producen un resultado completo y lo devuelven de una vez. Un procedimiento almacenado, una función de PostgreSQL y una respuesta HTTP se ajustan a esa forma. Los proveedores de modelos de lenguaje, en cambio, suelen consumirse de manera incremental mediante eventos enviados por el servidor, entregando la respuesta a medida que se genera.

Se deja constancia de que **el modo no incremental es una modalidad ofrecida por los propios proveedores** y no una limitación impuesta por el proyecto: la solicitud se emite, se aguarda la generación completa y se recibe la respuesta íntegra, lo que se ajusta al envelope sin modificación alguna.

### Por qué el envelope no expresa un resultado incremental

La terna `codigo_http` + `cabeceras` + `respuesta` (A2) describe un resultado **terminado**. No dispone de un componente capaz de representar la continuidad de la emisión, ni de distinguir entre un resultado completo y un fragmento de uno en curso. Incorporar esa noción no constituye la adición de un campo sino la introducción de un segundo modo de resultado en el contrato, que toda implementación debería declarar y todo consumidor del contrato debería contemplar.

### Por qué compromete la validez de la medición

Este es el fundamento principal de la decisión, y no la complejidad de implementación.

La descomposición entre tiempo de gateway y tiempo de runtime exigida por 2.3.2.b y 2.3.4 se apoya en dos marcas temporales, `t_pre_runtime` y `t_post_runtime`, tomadas inmediatamente antes y después de la delegación (Bloque A, punto 6). **Bajo un modelo incremental no existe un `t_post_runtime` único:** existe un primer fragmento, una cantidad indeterminada de fragmentos intermedios y uno final. El tiempo de runtime deja de ser una magnitud y pasa a ser una distribución, de modo que la métrica que sostiene la evaluación quedaría sin definición.

A esto se agrega que la línea base es **enteramente de resultado completo**: api-helios expone procedimientos PL/SQL que devuelven su respuesta de una vez. Una medición sobre un modelo incremental no tendría contra qué contrastarse, con lo cual la comparación de Release 3 perdería su término de referencia.

### Qué requeriría incorporarlo

Se documenta con el detalle necesario para que la extensión resulte abordable en un trabajo posterior:

| Componente | Modificación requerida |
|---|---|
| **Contrato de ejecución** | Incorporación de una noción de resultado incremental, con declaración explícita por parte de cada implementación sobre su soporte. |
| **Núcleo** | Gestión de la conexión abierta durante la emisión, y determinación del momento en que la solicitud se considera concluida. |
| **Observabilidad** | Modelo de trazas distinto: el span de runtime deja de tener un cierre único. Requiere definir qué se mide —tiempo hasta el primer fragmento, tiempo total, intervalo entre fragmentos— y cómo se integra con la métrica de latencia existente. |
| **Validación de envelope (A18)** | El filtrado de cabeceras exige disponer de ellas con anterioridad a la emisión del cuerpo. Bajo un modelo incremental, cabeceras y cuerpo dejan de estar disponibles en el mismo momento, lo que obliga a revisar el punto en que la validación se aplica. |
| **Modelo de errores (Bloque E)** | Un fallo posterior al inicio de la emisión no admite la traducción a un código de estado, dado que este ya fue enviado. |

### Por qué no compromete la prueba de extensibilidad

El conector LLM cumple en el proyecto la función de **fuente no contemplada inicialmente**, incorporada en Release 3 para verificar que una fuente de naturaleza distinta se integra sin modificar el núcleo, registrando el esfuerzo requerido como evidencia del argumento «un conector por tipo de fuente, no un wrapper por servicio».

Esa verificación se cumple íntegramente bajo el modo no incremental. Cabe observar que se cumple **mejor**: si la incorporación del conector LLM exigiera extender el contrato de ejecución, la prueba demostraría lo contrario de lo que se propone demostrar.

### Valor para el informe

La delimitación constituye un **resultado del trabajo y no una carencia**. Un contrato único sobre fuentes heterogéneas se sostiene mientras los modelos de invocación resulten equivalentes; el streaming es el punto donde esa equivalencia se quiebra. Identificar ese límite, explicar su fundamento y precisar qué requeriría levantarlo aporta más que una implementación parcial.

La formulación debe ser precisa: el contrato **se delimita deliberadamente** a resultados no incrementales, y no *únicamente puede* operar sobre ellos. La primera enunciación describe una decisión de alcance argumentada; la segunda, un límite advertido. El criterio es análogo al adoptado para el wildcard en A14.

---

## A20 · Inicialización ansiosa con verificación en dos niveles ✅

### Enunciado

Las instancias de conector se construyen **en su totalidad al arranque**, una por cada fuente configurada en el snapshot, y su inicialización comprende una verificación en dos niveles. El **nivel base** se ejecuta siempre y comprende aquello que cada implementación puede acreditar sin depender de un sistema ajeno. El **nivel declarado** es opcional: si `detalles_conexion` incorpora un objeto de método de prueba, `inicializar` ejecuta la operación allí declarada conforme a sus instrucciones. El resultado de ambos niveles determina el estado de la fuente.

### Contexto

El Bloque C dejó fijado que el registro *tipo → implementación* se resuelve al arranque y que existe una instancia por fuente con su pool abierto, pero no en qué momento se establece la conectividad. La decisión requiere separar dos etapas que el término «inicializar» reúne:

| Etapa | Qué comprende | Costo |
|---|---|---|
| **Construcción de la instancia** | Resolución de la implementación desde el registro, lectura de `detalles_conexion`, resolución de las referencias a secretos, constitución del objeto ligado a la fuente | Sin entrada/salida |
| **Establecimiento de conectividad** | Negociación con el runtime, autenticación y apertura de la primera conexión del pool | Entrada/salida de red; decenas a centenas de milisegundos en Oracle |

La distinción no es teórica: en Go, `sql.Open` **no establece conexión alguna**. Devuelve un descriptor válido sin haber contactado al motor. En ausencia de una decisión explícita, la inicialización resulta perezosa por omisión del driver y no por diseño. Que sea ansiosa exige un acto deliberado.

Se consideraron tres alternativas:

| Alternativa | Descripción |
|---|---|
| **(a) Ansiosa** | Al arranque se construye la instancia y se verifica la conectividad. El gateway no admite tráfico hasta concluir. |
| **(b) Perezosa** | La instancia se construye al arranque; la conectividad se establece en la primera solicitud. |
| **(c) Perezosa completa** | Tanto la construcción como la conectividad ocurren en la primera solicitud. |

La alternativa (c) se descarta por contradecir lo ya establecido —el registro se resuelve al arranque— y por trasladar la resolución de secretos al camino caliente. Se adopta (a), con la incorporación del nivel declarado de verificación.

### Justificación

**1. La conectividad no acredita capacidad de ejecución.** Una comprobación de sesión establece que el host resulta alcanzable y que las credenciales son válidas, pero no que el conector se encuentre en condiciones de servir:

| Nivel | Qué acredita | Qué no detecta |
|---|---|---|
| **Base (sesión)** | Alcance de red y credenciales válidas | Paquete PL/SQL en estado inválido tras una recompilación de dependencias, permiso de ejecución revocado, firma del wrapper modificada, envelope no conforme |
| **Declarado (ejecución)** | El camino completo del contrato: sesión, operación invocable y envelope conforme | — |

El modo de falla intermedio es real en Oracle: un paquete queda inválido por recompilación de un objeto del que depende, la comprobación de sesión continúa resultando exitosa y la totalidad de las solicitudes falla. Una verificación limitada a la conectividad emite una señal de disponibilidad que no se corresponde con la capacidad efectiva de servir. El nivel declarado existe para cerrar esa brecha donde el operador considere que corresponde hacerlo.

**2. Separa el error de configuración de la falla de fuente.** Un secreto ausente, una credencial vencida o un destino mal declarado constituyen fallos del gateway. Bajo un modelo perezoso se manifiestan como un `503` ante el primer consumidor que arriba, y conforme a la taxonomía de A16 ese código se imputa a la fuente. La atribución de errores `5xx` que sostiene la evaluación de Release 3 se degradaría: una clase de fallo del componente quedaría contabilizada como fallo del runtime.

**3. Preserva la propiedad del snapshot.** Con inicialización perezosa, el conjunto de instancias activas deja de quedar determinado en el momento del reemplazo atómico y se puebla con posterioridad, lo que obliga a sostener un registro mutable de instancias junto al snapshot inmutable, con su propia sincronización en el camino de despacho. Es precisamente el tipo de trabajo que el Bloque A retiró del camino caliente al materializar los joins dentro del objeto resuelto.

**4. La profundidad de la verificación es una política operativa y por eso se declara.** El alcance razonable de la comprobación no es homogéneo entre fuentes, ni siquiera dentro de un mismo tipo: una fuente crítica justifica ejercitar el contrato en cada arranque, mientras que en otra la sesión alcanza. Resolver esa graduación dentro de cada implementación la convertiría en comportamiento programado; resolverla por declaración la mantiene como dato de configuración, coherente con el criterio general del modelo.

**5. La primera solicitud no absorbe el establecimiento de sesión.** La apertura de una sesión Oracle se sitúa en el orden de las centenas de milisegundos, tres órdenes de magnitud por encima del overhead que el trabajo mide. Adicionalmente, la ocupación del pool exigida por 2.3.2.b no resulta observable sobre un pool aún inexistente.

### Contenido de cada nivel

**Nivel base.** Se define como aquello que cada implementación puede acreditar sobre sí misma **sin depender de un sistema ajeno**:

| Fuente | Nivel base |
|---|---|
| Oracle | Sesión efectiva contra el motor |
| PostgreSQL | Sesión efectiva contra el motor |
| HTTP | Validez de la dirección base y construcción del cliente, sin tráfico de red |
| LLM | Validez de la configuración del proveedor y construcción del cliente, sin invocación |

La asimetría es deliberada y responde a un motivo preciso: en una fuente HTTP no existe comprobación de conectividad que no consista en solicitar algo a un sistema de terceros. Si el nivel base la exigiera, el gateway no levantaría ante una interrupción ajena, lo que trasladaría a la disponibilidad del componente una falla que no le corresponde. La asimetría reside dentro de las implementaciones —el core invoca `inicializar` y recibe éxito o error, sin discriminar por tipo—, de modo que el criterio de que el núcleo no distingue tipos de fuente se mantiene intacto.

**Nivel declarado.** Se expresa mediante un objeto de método de prueba dentro de `detalles_conexion`, que declara la operación a invocar y sus instrucciones de ejecución. El core no lo interpreta: forma parte de la porción opaca de la configuración, que solo la implementación lee.

| Fuente | Forma del método declarado |
|---|---|
| Oracle | Invocación del wrapper (A3) con la operación indicada |
| PostgreSQL | Invocación de la función indicada |
| HTTP | Solicitud a la dirección de verificación indicada |
| LLM | Invocación mínima al proveedor |

**Los dos niveles no constituyen dos comprobaciones sucesivas.** La ejecución del método declarado requiere una sesión y por lo tanto subsume el nivel base; cuando el método está declarado no se emite una comprobación de sesión adicional.

**Obligación sobre la operación declarada.** El método de prueba se ejecuta en cada arranque de cada réplica, en cada reintento de recuperación y en cada reconstrucción de conectores. En consecuencia, **la operación declarada debe ser idempotente y carecer de efectos sobre el estado de la fuente**. En una fuente de base de datos, declarar allí una operación de negocio produciría escrituras no previstas; en un proveedor de inferencia, costo por invocación. La forma recomendada para fuentes de base de datos es una operación reservada dentro del wrapper, que devuelve un envelope constante sin acceder a ninguna tabla. Se deja constancia de que esta es una **obligación documentada y no una restricción estructural**: el esquema admite declarar cualquier operación, de modo que la garantía depende de la corrección de la configuración. Se acepta como contrapartida de la flexibilidad del mecanismo.

### Resultado de la inicialización

El resultado por fuente se expresa mediante los estados definidos en A21. Una inicialización que supera el nivel base y ejecuta con éxito el método declarado deja la fuente en `DISPONIBLE`; una que supera el nivel base sin método declarado, en `NO_VALIDADO`; y cualquier fallo, en `NO_DISPONIBLE`.

Interesa señalar desde ya una consecuencia sobre la verificación de 2.3.6: **la imposibilidad de resultar no disponible al arranque queda acotada a las fuentes HTTP y LLM que no declaran método de prueba**, dado que su nivel base no involucra tráfico de red. Toda fuente de base de datos es susceptible de fallar la inicialización, con independencia de lo que declare.

### Relación con A13

A13 y A18 establecieron el criterio de que una garantía no debe constituir un dato editable. El nivel declarado de verificación sí lo es, y la aparente simetría debe abordarse de forma explícita.

Ambas no pertenecen a la misma clase de propiedad. La allowlist de cabeceras es una **invariante de seguridad**: si su vigencia dependiera de que cada alta se encuentre correctamente configurada, dejaría de constituir una garantía. La verificación de arranque es una **política operativa por fuente**, y su variabilidad es el requisito antes que el defecto. Adicionalmente, la propiedad que no debe depender de la configuración —que ninguna fuente arranque sin comprobación alguna de aquello que puede comprobarse— queda garantizada por el nivel base, que no es declarable. Lo editable es la profundidad de la verificación, no su existencia.

### Consecuencias

- **Tiempo máximo de verificación por fuente.** Una fuente que no responde ni rechaza dejaría el arranque suspendido de forma indefinida. El valor por defecto reside en la configuración del core y admite ser sobrescrito en `detalles_conexion`.
- **La inicialización se ejecuta en paralelo.** El arranque insume el tiempo de la fuente más lenta y no la suma de todas.
- **El contrato conserva cuatro operaciones.** La verificación ocurre dentro de `inicializar` y no constituye una quinta operación, lo que preserva lo establecido en A17.
- **El envelope producido por el método declarado no atraviesa la validación de A18.** No existe consumidor ni respuesta que emitir; la conformidad la comprueba el propio conector.
- **El precalentamiento se acota a una única conexión verificada**, sin poblar el pool hasta el máximo de conexiones ociosas. Poblarlo por completo multiplica el tiempo de arranque y abre sesiones que el motor cerrará por inactividad.
- **El resultado de cada verificación se registra con su duración** en el log estructurado, distinguiendo el nivel alcanzado. Provee además la semántica natural de un punto de verificación de disponibilidad del gateway, distinto del de vitalidad.
- **Ajuste al esquema:** la nota de la columna `detalles_conexion` incorpora la operación de verificación y su carácter opcional, manteniéndose la columna opaca para el core conforme a lo ya establecido.

---

## A21 · Degradación por fuente y recuperación por reintento programado ✅

### Enunciado

La imposibilidad de inicializar una fuente **no impide el arranque del gateway**. La fuente queda en estado `NO_DISPONIBLE` y el resto del catálogo opera con normalidad. Un proceso programado reintenta la inicialización completa a intervalos regulares; agotada la cantidad de intentos configurada, la fuente pasa a `INACTIVO` y solo puede recuperarse mediante reactivación manual a través de un endpoint administrativo del core.

### Contexto

A20 estableció que las instancias se construyen al arranque con verificación en dos niveles, pero no qué ocurre cuando esa inicialización no prospera. Se consideraron tres alternativas:

| Alternativa | Descripción |
|---|---|
| **(a) Fallo del arranque completo** | Cualquier fuente que no supere su inicialización impide que el gateway levante. |
| **(b) Degradación por fuente** | El gateway arranca, sirve las fuentes que superaron la inicialización y marca las restantes como no disponibles. |
| **(c) Fallo condicionado** | El arranque prospera mientras al menos una fuente resulte operativa. |

Se adopta **(b)**. La alternativa (c) se descarta por carecer de fundamento: no existe razón por la cual cero fuentes operativas constituya una condición de fallo y una de N resulte aceptable. El umbral es arbitrario y no se deriva de ninguna propiedad del modelo.

### Justificación

**1. El radio de impacto es el argumento principal.** El gateway concentra el acceso a la totalidad de las fuentes. Bajo (a), una instancia de base de datos en mantenimiento impediría el arranque de un componente que además atiende PostgreSQL, HTTP y un proveedor de inferencia: la indisponibilidad de una fuente se propagaría a todos los servicios de todas las demás. Es precisamente la propiedad que 2.3.6 del anteproyecto exige verificar que no ocurre, de modo que la alternativa (a) haría que esa verificación fallara por diseño.

**2. Existe precedente en el propio diseño.** El Bloque A resolvió que, ante la indisponibilidad de la base de configuración al arrancar, el gateway levanta con el último snapshot válido persistido en disco antes que fallar. El criterio ya establecido es que un componente que frontea más de cien servicios no arranca en falla por una dependencia caída.

**3. El arranque no constituye un momento privilegiado.** Si una fuente se cae con posterioridad al arranque, no se discute que el gateway deba continuar sirviendo las restantes. Que la caída ocurra momentos antes no altera la naturaleza del problema. Tratar el arranque como un caso especial introduciría una discontinuidad de comportamiento sin fundamento en el modelo.

**4. La recuperación automática es lo que vuelve sostenible la degradación.** La objeción a (b) es que un gateway con parte de sus fuentes caídas arranca sin distinguirse de uno sano. El reintento programado la responde: la fuente no queda en estado degradado de forma indefinida a la espera de una intervención, sino que se reincorpora por sí misma ante una indisponibilidad transitoria, que es el caso frecuente.

### Estados de una fuente

| Estado | Cómo se alcanza | ¿Sirve tráfico? | ¿Entra al reintento? |
|---|---|---|---|
| `DISPONIBLE` | Superó el nivel base y ejecutó con éxito el método de prueba declarado | Sí | — |
| `NO_VALIDADO` | Superó el nivel base y no declaró método de prueba | Sí | — |
| `NO_DISPONIBLE` | Falló la construcción de la instancia, el nivel base, o el método de prueba declarado | No | Sí |
| `INACTIVO` | Se agotó la cantidad de intentos de recuperación | No | No |

**Sobre `NO_VALIDADO`.** Expresa que la fuente opera y que el conector no se encuentra en falla, pero que el contrato no fue ejercitado y por lo tanto no existe evidencia de que la fuente pueda resolver una invocación real. Es un estado de servicio: la fuente atiende solicitudes. La distinción respecto de `DISPONIBLE` reside en el grado de conocimiento acreditado, no en la capacidad de operar.

Se deja constancia de que `NO_VALIDADO` no acredita lo mismo en todos los tipos de fuente: en una fuente de base de datos supone una sesión efectiva contra el motor, mientras que en una fuente HTTP supone únicamente la construcción del cliente, sin tráfico de red (A20). Esta diferencia se registra como *nivel de verificación alcanzado* en el log estructurado y en el punto de verificación de disponibilidad, y no como estado adicional, a fin de no multiplicar la máquina de estados.

**Sobre el fallo del método de prueba declarado.** Conduce a `NO_DISPONIBLE` y no a un estado propio. El fundamento es que el método de prueba es de declaración voluntaria: quien lo declara establece que su fallo constituye señal de indisponibilidad, dado que su propósito es detectar precisamente los casos en que existe sesión pero no capacidad de ejecutar (A20). La consecuencia favorable es que ese fallo ingresa al mecanismo de reintento en lugar de constituir una condición sin vía de recuperación.

### Comportamiento frente a fuentes que no sirven

**Las rutas permanecen en el snapshot.** No se retiran del árbol de segmentos. Retirarlas produciría `404`, y conforme al Bloque A ese código significa que la ruta no existe, lo cual sería inexacto: la ruta existe y la fuente se encuentra caída. La distinción es relevante para el consumidor —un `404` lo conduce a revisar su cliente, un `503` a reintentar— y para la atribución de errores establecida en A16.

**Las solicitudes se responden `503`.** Es el código que A16 reserva para el runtime no disponible, con el fallo imputado a la fuente y no a la capa de integración, de modo que la métrica de tasa de error de Release 3 conserva su interpretabilidad sin requerir tratamiento especial.

**La respuesta se resuelve por cortocircuito.** Una solicitud dirigida a una fuente `NO_DISPONIBLE` o `INACTIVO` no dispara un intento de reconexión: la recuperación es responsabilidad exclusiva del proceso programado y de la reactivación manual. De otro modo, una fuente caída bajo carga generaría un intento de conexión por solicitud, agravando la situación del runtime que se pretende recuperar.

**La instancia existe.** El objeto de conector se encuentra construido y ligado a la fuente; lo que no está acreditado es su conectividad. Esto preserva la propiedad establecida en A20 de que el conjunto de instancias queda determinado en el reemplazo atómico del snapshot, sin necesidad de un registro mutable en paralelo.

### Mecanismo de reintento

**Alcance.** El proceso programado opera **exclusivamente sobre fuentes en `NO_DISPONIBLE`**. No sondea fuentes que se encuentran sirviendo: hacerlo convertiría el mecanismo en una verificación activa de salud, que ejecutaría el método de prueba contra producción de forma indefinida y obligaría a definir el camino inverso —cuántos fallos consecutivos degradan una fuente operativa—, con una máquina de estados considerablemente mayor. La caída posterior al arranque se manifiesta a través del tráfico real, que constituye una señal más fiel que un sondeo. `INACTIVO` es terminal respecto del reintento automático.

**Qué se reintenta.** La **inicialización completa**, en los términos de A20: resolución de las referencias a secretos, lectura de `detalles_conexion`, construcción de la instancia, nivel base y método de prueba declarado. Reintentar únicamente el establecimiento de conexión dejaría sin efecto la corrección de una referencia a secreto ausente, que es un fallo determinista pero externo al gateway y corregible sin redespliegue. Es la razón por la cual ambas clases de fallo —de construcción y de verificación— reciben el mismo tratamiento y no requieren estados distintos. La clase de fallo y su detalle se registran de todos modos en el estado de la fuente, con fines de diagnóstico.

**Parámetros.** El intervalo entre intentos y la cantidad máxima se declaran **por fuente, dentro de `detalles_conexion`**. En ausencia de declaración se aplica el valor por defecto del core: **cinco intentos, uno por minuto.** El intervalo es fijo y no progresivo: con una cantidad acotada de intentos, un intervalo creciente vuelve impredecible la ventana total de recuperación sin producir un ahorro de carga significativo.

La ventana de recuperación automática resultante es el producto de ambos parámetros —cinco minutos bajo el valor por defecto—, y su dimensionamiento debe contrastarse contra la duración típica de una indisponibilidad transitoria de cada fuente. La declaración por fuente es lo que permite ampliarla donde el reinicio del runtime insume más tiempo.

**Reinicio del contador.** Se restablece ante un intento exitoso.

### Interacción con la recarga del snapshot

El contador de intentos **pertenece a la fuente y no a la instancia de conector**, de modo que sobrevive a la reconstrucción de esta última y una recarga no lo restablece. El régimen completo de restablecimiento, y su relación con la reconstrucción de conectores, se establece en A23.

### Reactivación manual

Se resuelve mediante un **endpoint administrativo propio del core**, con autenticación propia y fuera del router público, conforme al criterio ya establecido para el endpoint de recarga forzada. Es **distinto de este último**: la recarga reconstruye el snapshot completo a partir del catálogo, mientras que la reactivación opera sobre una fuente determinada y no altera la configuración. Confundirlos obligaría a reconstruir la totalidad del catálogo para recuperar una sola fuente.

La reactivación restablece el contador y dispara un intento inmediato de inicialización completa.

### Consecuencias

- **El arranque no informa éxito como si fuera completo.** El resumen de inicialización enumera las fuentes por estado, con el motivo del fallo y el nivel de verificación alcanzado en cada caso.
- **El punto de verificación de disponibilidad expone el estado por fuente.** Un procedimiento de despliegue que requiera el comportamiento de la alternativa (a) puede rechazar la promoción de la nueva versión leyendo ese estado, lo que ubica la política de corte en el orquestador y no en el componente.
- **Cada transición de estado se registra** en el log estructurado, con el motivo y el número de intento. Es el insumo para determinar, durante las pruebas de 2.3.6, si una fuente se recuperó por sí misma y en cuánto tiempo.
- **La verificación de 2.3.6 dispone de un procedimiento directo:** interrumpir una fuente, comprobar que las restantes continúan sirviendo, restituirla y comprobar que se reincorpora sin intervención dentro de la ventana configurada.
- **Ajuste al esquema:** `detalles_conexion` incorpora los parámetros de reintento —intervalo y cantidad máxima—, opcionales, manteniéndose la columna opaca para el core conforme a lo ya establecido. Se suma a la operación de verificación ya incorporada por A20.
- **Alternativa evaluada.** Un indicador por fuente que restituya el comportamiento de la alternativa (a) para las fuentes consideradas críticas queda documentado como extensión y **fuera del alcance del prototipo**. La propiedad que el trabajo debe demostrar es la contraria —que la falla de una fuente no compromete a las restantes—, y un mecanismo que permite reintroducir ese acoplamiento agregaría superficie sin aportar a la hipótesis. La política puede implementarse externamente a partir del punto de verificación de disponibilidad.

---

## A22 · Descriptor de fuente y resolución de referencias en el núcleo ✅

### Enunciado

`inicializar` recibe un **descriptor de fuente**, estructura definida por el contrato de ejecución que el core construye a partir de la fila de `sing_fuentes_servicios`, y no la fila misma. Las **referencias a secretos** contenidas en `detalles_conexion` las resuelve el núcleo antes de invocar, mediante una sustitución sintáctica que no interpreta el significado de los campos.

### Contexto

El Bloque C dejó abierto qué recibe `inicializar`. La cuestión comprende dos aspectos independientes: la forma del dato que se entrega, y quién resuelve las credenciales que la configuración referencia pero no contiene.

Sobre lo segundo: por 2.3.5 del anteproyecto las credenciales de las fuentes no se persisten en la base de configuración, sino que se resuelven desde el entorno o desde un almacén de secretos. `detalles_conexion` almacena en su lugar una referencia, de la forma `{"$secreto":"NOMBRE"}`. Entre la lectura de la fila y la apertura de la conexión, esa referencia debe sustituirse por su valor.

| Alternativa | Implicancia |
|---|---|
| **Resolución en el núcleo** | Un único punto de acceso al origen de los secretos y un único lugar donde garantizar que un valor resuelto no se serializa al log. El conector recibe la configuración ya resuelta. |
| **Resolución en el conector** | El núcleo no recorre `detalles_conexion`. Cada implementación repite el acceso al origen de los secretos, y la garantía de no divulgación depende de que cada una la respete. |

### Justificación

**1. La forma del dato no debe atar el contrato al esquema.** Si `inicializar` recibiera la fila tal como la devuelve la consulta, el contrato de ejecución quedaría acoplado al DER: la incorporación de una columna alteraría lo que reciben todas las implementaciones, incluidas las que no la necesitan. El descriptor invierte la dependencia —el core adapta la fila a la estructura que el contrato define— y es además condición para que la especificación del contrato resulte suficiente para desarrollar una implementación sin conocer el esquema, que es un resultado esperado de Release 1.

**2. La resolución de secretos es una capacidad transversal.** Corresponde a la misma categoría que la autenticación, la observabilidad y el control de tráfico: no es conocimiento específico de un runtime sino una responsabilidad del núcleo frente a todas las fuentes. Ubicarla en cada conector la replicaría tantas veces como tipos de fuente existan, y convertiría en responsabilidad de cada implementación futura una garantía de seguridad del componente.

**3. La sustitución sintáctica preserva la opacidad de `detalles_conexion`.** El núcleo recorre la estructura JSON y reemplaza todo objeto cuya única clave sea `$secreto` por el valor correspondiente, **sin interpretar en qué campo se encuentra ni qué representa**. No distingue una contraseña de un token ni de una ruta de credencial. La opacidad establecida —que el core desconoce cómo se conecta cada tipo de fuente— se mantiene: lo que reconoce es una convención de escritura, no una semántica de conexión.

### Contenido del descriptor

| Elemento | Origen |
|---|---|
| Identificador de la fuente | `id_fuente` |
| Tipo de conexión | `tipo_fuente`. Lo consume el registro de tipos; la implementación ya lo conoce |
| Nombre o descripción | Columnas correspondientes. Se emplea en el registro de eventos y en los mensajes de error del propio conector |
| Estado de publicación | Columna correspondiente |
| Detalles de conexión | `detalles_conexion`, **con las referencias ya resueltas** |

Las decisiones de A20 y A21 alojadas dentro de `detalles_conexion` —método de prueba, tiempo máximo de verificación, parámetros de reintento, configuración de pooling— viajan dentro de ese componente y las lee la implementación, no el núcleo.

### Consecuencias

- **La resolución se ejecuta en cada intento de inicialización**, no una única vez al arranque. Es condición de lo establecido en A21: la corrección de una referencia ausente debe surtir efecto en el siguiente reintento sin requerir redespliegue.
- **Un valor resuelto no se registra jamás.** El descriptor no se serializa completo al log estructurado. Los eventos de inicialización registran el identificador de la fuente y el nombre de la referencia, nunca el valor obtenido.
- **Una referencia que no puede resolverse constituye un fallo de inicialización** y deja la fuente en `NO_DISPONIBLE` conforme a A21, sin alcanzar el nivel base de verificación.
- **El descriptor es de solo lectura para el conector.** La implementación no modifica lo recibido; conserva lo que necesite dentro de su propia instancia.

---

## A23 · Reconstrucción total en la recarga y contador asociado a la fuente ✅

### Enunciado

Una recarga del snapshot **reconstruye la totalidad de los conectores**, con independencia de qué haya cambiado en el catálogo. Para la intervención acotada a una fuente existe una **operación administrativa por fuente**, que reconstruye únicamente el conector correspondiente. El **contador de intentos de recuperación pertenece a la fuente y no a la instancia de conector**, de modo que sobrevive a la reconstrucción de esta última.

### Contexto

El Bloque C dejó abierto si una recarga reconstruye todos los conectores o solamente los de fuentes modificadas. A21 agregó a esa decisión un requisito propio: la conservación del contador de reintentos dependía de distinguir unas de otras.

| Alternativa | Implicancia |
|---|---|
| **Reconstrucción total** | Comportamiento uniforme e independiente del contenido del cambio. Reabre todos los pools en cada recarga. |
| **Reconstrucción selectiva** | Evita reabrir pools no afectados. Exige definir qué constituye una modificación y sostener esa comparación como parte del camino de recarga. |

### Justificación

**1. Uniformidad de comportamiento.** Bajo reconstrucción selectiva, el efecto de una recarga depende de qué campo se haya modificado, lo que introduce una clase de comportamiento condicional difícil de verificar: una comparación incorrecta produce una fuente que sigue operando con configuración anterior sin que ello resulte evidente. La reconstrucción total tiene un único comportamiento posible.

**2. La intervención acotada tiene su propia vía.** El costo que motiva la reconstrucción selectiva —reabrir pools de fuentes que no cambiaron— se resuelve por otro camino: cuando la intervención afecta a una sola fuente, se emplea la operación administrativa por fuente en lugar de la recarga completa. La granularidad se obtiene eligiendo la operación, y no incorporando una comparación al interior de la recarga.

**3. El contador no necesita depender de esa comparación.** Asociarlo a la fuente lo independiza por completo del ciclo de vida de la instancia. Es una estructura indexada por identificador de fuente, sostenida por el proceso y no por el conector.

### Restablecimiento del contador

Sustituye lo enunciado en A21 respecto de la conservación por comparación de configuración:

| Situación | Contador |
|---|---|
| Recarga completa del snapshot | **Se conserva.** La instancia se reconstruye, el contador no pertenece a ella |
| Operación administrativa sobre la fuente | **Se restablece**, y se dispara un intento inmediato |
| Intento de inicialización exitoso | **Se restablece** |
| Fuente ausente en el catálogo nuevo | Se descarta junto con el resto de su estado |

De este modo, publicar un servicio no reactiva las fuentes en `INACTIVO`: la reactivación es siempre un acto deliberado sobre una fuente determinada.

### Operación administrativa por fuente

**Es la misma operación que la reactivación manual de A21**, y no un mecanismo adicional. Reconstruye el conector de la fuente indicada a partir del catálogo vigente, restablece el contador y ejecuta la inicialización completa en los términos de A20. Resulta aplicable **cualquiera sea el estado de la fuente**: recupera una fuente en `INACTIVO` y también aplica una modificación de sus datos de conexión sin reconstruir el catálogo completo.

Se mantiene la distinción respecto del endpoint de recarga forzada: la recarga reconstruye el snapshot completo a partir del catálogo; la operación por fuente no altera el snapshot, ya que la información de conectores no forma parte del árbol de rutas resuelto.

### Orden de la recarga

La secuencia queda establecida de forma explícita, dado que su alteración introduce un estado inconsistente:

1. Lectura del catálogo y construcción del snapshot candidato.
2. Validación del snapshot completo (Bloque A: si falla, se conserva el anterior).
3. **Construcción e inicialización de los conectores nuevos**, conforme a A20.
4. Reemplazo atómico de la referencia.
5. Liberación de las instancias anteriores, conforme a A24.

La inicialización precede al reemplazo. En caso contrario, el snapshot entraría en servicio con conectores cuya verificación aún no concluyó, y una solicitud podría alcanzar una instancia sin pool abierto. Una fuente que falle su inicialización **no impide el reemplazo**: queda en `NO_DISPONIBLE` e ingresa al mecanismo de reintento, conforme a A21.

### Consecuencias

- **Toda recarga reabre la totalidad de los pools**, incluidos los de fuentes no involucradas en el cambio. En Oracle es la operación más costosa del ciclo, lo que desaconseja emplear la recarga completa para intervenciones puntuales.
- **Durante la ventana de drenaje coexisten dos juegos de pools.** Ver A24, donde se consolida esta consecuencia y su implicancia de dimensionamiento.
- **El estado por fuente sobrevive a la recarga.** Comprende el contador, la clase del último fallo y el nivel de verificación alcanzado, que son el insumo del punto de verificación de disponibilidad.
- **Ajuste sobre A21.** La sección de interacción con la recarga de A21 queda reemplazada por lo aquí establecido: el contador no se restablece por comparación de configuración, sino que se conserva salvo intervención administrativa explícita o intento exitoso.

---

## A24 · Liberación por drenaje acotado al deadline máximo ✅

### Enunciado

`liberar` **no interrumpe las solicitudes en curso**. Deja de admitir nuevas invocaciones sobre la instancia, aguarda la finalización de las que ya la tomaron y recién entonces cierra las conexiones. La espera se acota al **mayor de los plazos por solicitud configurados en el catálogo**, calculado una única vez al construir el snapshot; vencido ese plazo, el cierre se ejecuta de todos modos.

### Contexto

El Bloque C dejó abierto cuándo se invoca `liberar`. Existen tres disparadores, y el aislamiento respecto de las solicitudes nuevas no se produce del mismo modo en los tres:

| Disparador | Cómo se aíslan las solicitudes nuevas |
|---|---|
| **Apagado** | Requiere rechazo explícito: no existe instancia sucesora |
| **Recarga del snapshot** | Lo resuelve el reemplazo atómico: toda solicitud nueva resuelve contra el snapshot nuevo y sus conectores |
| **Baja de una fuente** | Lo resuelve el catálogo: la fuente despublicada retira sus servicios, y sus rutas dejan de existir en el snapshot nuevo |

En consecuencia, **el rechazo explícito de solicitudes nuevas es propio del apagado**; en los otros dos casos la instancia anterior ya no recibe tráfico por construcción y `liberar` solo debe drenar y cerrar. Enunciarlo así evita incorporar al conector un modo de operación intermedio que solo un disparador necesita.

### Justificación del drenaje

Cerrar el pool de forma inmediata interrumpe solicitudes que se encuentran ejecutando correctamente contra el runtime. El resultado sería un error `5xx` no atribuible a la fuente ni a la solicitud, sino a un acto administrativo del gateway, que conforme a la taxonomía de A16 se contabilizaría como `500` —fallo de la capa de integración— y degradaría la métrica de Release 3 durante toda publicación de catálogo. El drenaje elimina esa clase de error por completo.

### Determinación del fin del drenaje

Se resuelve mediante **conteo de referencias sobre la instancia**: cada solicitud que la toma lo incrementa y lo decrementa al concluir. `liberar` aguarda a que alcance cero o a que venza la ventana.

Se trata de dos operaciones atómicas por solicitud, de costo despreciable frente al resto del despacho, pero constituyen trabajo en el camino caliente y por eso se establecen de forma explícita y no como detalle de implementación.

### Ventana de drenaje

Se adopta el **deadline máximo configurado por solicitud** —precisado como **el mayor de los plazos configurados en el catálogo**, dado que el plazo se configura por servicio— como límite, en lugar de un tiempo de espera propio. El fundamento es que ninguna solicitud legítima puede continuar viva más allá de ese punto: el deadline ya se propaga al conector y al driver conforme a lo establecido en el Bloque D, de modo que una referencia que persiste después de vencido indica una solicitud que no respetó su propia cancelación. Un valor independiente sería un segundo parámetro que expresaría lo mismo, con la posibilidad de quedar desalineado del primero.

Vencida la ventana, el cierre se ejecuta y **se registra el hecho en el log estructurado**, con la cantidad de referencias pendientes. Es una señal de que alguna operación no honra la cancelación, y corresponde tratarla como defecto antes que como condición normal.

### Consecuencias

- **Durante el drenaje coexisten dos juegos de pools.** Combinado con la reconstrucción total de A23, el pico de sesiones contra cada motor durante una recarga es el doble del régimen. El dimensionamiento debe contemplarlo: `max_open × 2 × cantidad de réplicas` debe resultar admisible para el límite de sesiones de cada instancia de base de datos. Es la consecuencia conjunta de A23 y A24, y ninguna de las dos la produce por separado.
- **La ventana de drenaje acota la duración de esa coexistencia**, lo que constituye una razón adicional para no derivarla de un parámetro propio de valor arbitrario.
- **Un plazo atípico extiende la ventana global.** Un único servicio con plazo atípicamente alto extiende la ventana de drenaje de toda recarga y de todo apagado; combinado con A23, el efecto se acumula. Es argumento para revisar plazos atípicos en la administración, no para modificar el mecanismo.
- **`liberar` es idempotente.** Una segunda invocación sobre una instancia ya liberada no produce efecto ni error.
- **El apagado libera todas las instancias en paralelo**, de modo que el tiempo total es el de la más lenta y no la suma.
- **Una instancia en `NO_DISPONIBLE` o `INACTIVO` se libera igual.** Puede tener conexiones abiertas de un intento parcialmente exitoso, y su liberación debe además detener el reintento programado que la tenga asignada.

---

---

## A25 · Validación local del token: algoritmos, material de verificación, audiencia y tolerancia de reloj ✅

### Enunciado

El gateway admite **exclusivamente algoritmos de firma asimétricos**, con `RS256` como algoritmo de referencia, declarados de forma fija en la configuración del core. El material de verificación es un **conjunto de claves públicas del emisor indexadas por `kid`**, precargado en memoria. La audiencia esperada es un **valor fijo del core**. Los claims temporales se evalúan con una **tolerancia de reloj fija y global de 30 segundos**, y el claim `exp` es **obligatorio**.

### Contexto

A10 estableció la validación local y A12 el emisor central único, dejando expresamente pendientes los algoritmos admitidos, la audiencia esperada y la tolerancia de reloj, con un criterio ya fijado: los algoritmos se configuran de forma fija y nunca se derivan del encabezado del token recibido.

### Algoritmos admitidos

Se descartan los algoritmos simétricos. Bajo firma simétrica, verificar y firmar son la misma operación con la misma clave, de modo que el gateway sería un emisor potencial: comprometerlo permitiría forjar identidades para la totalidad de los consumidores. Bajo firma asimétrica el gateway posee únicamente la clave pública, verifica y no puede emitir.

Esto es además lo que vuelve consistente lo enunciado en A12 —que la clave pública requiere integridad y no confidencialidad—: su divulgación no habilita nada, y el riesgo a impedir es su sustitución.

**Ataque que la decisión cierra.** La clave pública es, por definición, conocida. Si el verificador admitiera algoritmos simétricos y tomara el algoritmo del encabezado del token, un tercero podría firmar con `HS256` empleando la clave pública como secreto de firma; un validador que resuelve el algoritmo a partir del token aceptaría ese material. La verificación de 2.3.5 debe incluir este caso, junto con el de un token que declara ausencia de algoritmo.

### Material de verificación y rotación

El emisor sostiene más de un par de claves de forma simultánea por una sola razón: **rotación por solapamiento**. La clave nueva se publica al gateway antes de comenzar a usarse, ambas conviven mientras existan tokens en circulación firmados con la anterior, y recién entonces la anterior se retira. Sin solapamiento, el instante del cambio invalidaría de golpe todos los tokens vigentes.

El claim `kid` del encabezado es el índice que resuelve cuál de las claves verificar. La alternativa —probar cada clave hasta que una valide— multiplica el costo de verificación por la cantidad de claves y no deja registro de cuál resultó vigente.

**Restricción de seguridad sobre `kid`.** El encabezado del token no está verificado en el momento en que `kid` se lee, de modo que su valor lo controla quien emite la solicitud y no el proveedor de identidad. En consecuencia, `kid` se emplea **exclusivamente como clave de búsqueda sobre un mapa precargado en memoria**, y nunca como ruta de archivo, nombre de recurso ni parámetro de consulta. Un `kid` ausente o desconocido rechaza el token sin realizar búsqueda alguna. Es la misma familia de vulnerabilidad que el algoritmo derivado del token.

**Forma del mapa.** La entrada no es `kid → clave` sino **`kid → (clave, algoritmo admitido)`**. El algoritmo se resuelve desde la configuración de la clave y no desde el token, con lo cual la confusión de algoritmos queda cerrada por construcción y no por validación.

**Origen del conjunto.** Se resuelve desde el entorno o desde un almacén de secretos, conforme a A12. La obtención del conjunto desde un endpoint de claves publicado por el emisor queda documentada como **origen alternativo y fuera del alcance del prototipo**; de incorporarse, su acceso se resuelve al arranque y se refresca en segundo plano, nunca en el camino caliente.

### Audiencia

El claim `aud` se valida contra un valor fijo residente en la configuración del core, **no editable desde el catálogo**. Un token sin `aud`, o con una audiencia distinta, se rechaza. Sin esta validación, un token emitido por el mismo emisor para otro sistema resultaría aceptado por el gateway.

Se descarta la audiencia por servicio: replicaría dentro del token la decisión de autorización que A11 ubicó en la tabla de grants, con dos fuentes de verdad para el mismo permiso.

El claim `iss` se contrasta contra `sing_clientes.emisor`, conforme a A12.

### Tolerancia de reloj y claims temporales

**Qué resuelve.** `exp` y `nbf` son instantes absolutos producidos por el reloj del emisor y evaluados contra el reloj del gateway, que son máquinas distintas. Con sincronización sana el desfase es de decenas de milisegundos; con sincronización degradada, de segundos. Sin margen, un token de vida corta contra un gateway adelantado pierde parte de su validez y produce rechazos intermitentes sobre la misma credencial, que es una clase de defecto especialmente costosa de diagnosticar por no ser reproducible.

**Cómo se aplica.** Como margen fijo en la comparación: el token es válido si el instante actual es anterior a `exp` más la tolerancia, y posterior a `nbf` menos la tolerancia.

**Por qué 30 segundos.** Es el orden del desfase que una sincronización degradada produce de forma realista, y resulta despreciable frente a la ventana que A10 ya aceptó. Debe enunciarse de forma explícita que **la ventana efectiva de exposición de un token revocado no es `exp` sino `exp` más la tolerancia**: con 30 segundos, el margen aporta un cinco por ciento sobre una expiración de diez minutos; con valores del orden de los minutos, la tolerancia dejaría de ser un ajuste de reloj para constituir una extensión de la validez.

**Por qué fija y global.** La tolerancia ensancha la ventana de validez y por lo tanto constituye una propiedad de seguridad. Si fuera editable por consumidor, un alta mal configurada bastaría para que ese consumidor operara con tokens vencidos. Se aplica el criterio de A13 y A18.

**`exp` obligatorio.** Se deriva de A10: la validación local acepta que la revocación no sea inmediata, y esa aceptación se sostiene íntegramente en el supuesto de expiraciones cortas. Un token sin `exp` es un token perpetuo y vuelve vacía la mitigación. Se rechaza.

**`nbf` e `iat`.** `nbf` es opcional y, de estar presente, se valida con la misma tolerancia. `iat` no se emplea para validar y solo se registra: una comprobación de antigüedad máxima duplicaría lo que `exp` ya expresa y sobrescribiría la política de vigencia del emisor.

**Nota de consistencia.** Esta evaluación emplea **reloj de pared** y no monótono. No contradice el punto 6 del Bloque A: el criterio allí establecido es reloj de pared para *cuándo* y reloj monótono para *cuánto*. `exp` es un instante absoluto compartido entre dos máquinas, y el reloj monótono carece de referencia común. Las duraciones del gateway continúan midiéndose con reloj monótono. Conviene enunciarlo porque aparenta ser una inconsistencia y no lo es.

### Resolución de la identidad contra el snapshot

La correspondencia entre el token validado y el consumidor se resuelve mediante un **mapa residente en el snapshot en memoria**, indexado por **`(emisor, valor del claim identificador) → consumidor`**, construido a partir de `sing_clientes` en el momento de la carga del catálogo. La base de configuración no se consulta en el camino caliente, conforme al criterio general del Bloque A.

La indexación incluye el emisor y no solo el valor del claim: habilita la incorporación futura de un segundo emisor —prevista en A12— sin que dos emisores distintos que empleen el mismo identificador colisionen, y sin migración de esquema.

El **grant** de A11 se materializa **dentro del objeto resuelto del servicio**, como conjunto de consumidores habilitados, y no como estructura global aparte. Es lo coherente con el punto 5 del Bloque A, que establece joins ya materializados y ausencia de indirección en caliente. Ver la corrección correspondiente sobre el punto 5.

### Distinción entre no autenticado y no autorizado

| Código | Situación |
|---|---|
| `401` | Token ausente, malformado, con firma inválida, con algoritmo no admitido, con `kid` desconocido, vencido, con `aud` o `iss` incorrectos, o sin `exp` |
| `403` | Token válido, pero el consumidor no existe, se encuentra deshabilitado, o carece de grant sobre el servicio invocado |

La distinción sigue la semántica normativa de ambos códigos y no es discrecional: `401` significa ausencia de credencial válida y `403` significa negativa a autorizar una credencial que sí lo es. La denominación histórica de `401` induce a la lectura inversa y debe evitarse.

La consecuencia práctica es la que justifica sostenerla. Un consumidor que recibe `401` sabe que debe renovar su credencial y reintentar; uno que recibe `403` sabe que no debe reintentar, porque la condición requiere una intervención administrativa. Con el mapeo invertido, un token simplemente vencido llevaría al consumidor a abandonar una condición que se resolvía por sí sola, y un consumidor sin grant entraría en un ciclo indefinido de renovación contra el emisor de identidad por una condición que ninguna credencial nueva modifica.

**La opacidad se resuelve en el cuerpo y no en el código.** Ambos casos responden con el formato de error común de A26, sin identificar cuál de las condiciones falló. El código distingue la clase de acción que corresponde al consumidor; el cuerpo no distingue nada. Es el mismo criterio del `404` plano del Bloque A.

### Pendiente asociado

**Resuelto en A37:** audiencia como identificador lógico por entorno; consumidor identificado por el claim `client_id`.

---

## A26 · Formato del cuerpo de error y vocabulario del núcleo ✅

### Enunciado

El gateway emite un **único formato de cuerpo de error**, compuesto por `codigo`, `mensaje` y `detalles`. El vocabulario de `codigo` es **cerrado y propio del núcleo**. Un rechazo de negocio no produce cuerpo de error del gateway: se expresa como envelope con código `4xx` y cuerpo opaco. El identificador de petición viaja **exclusivamente en cabecera de respuesta**.

> **Sustituye** lo acordado con anterioridad respecto del rango `ORA-20000..20999` mapeado a `400` con el texto de la excepción en el campo `mensaje`. Ambas formulaciones no conviven.

### Campos del cuerpo

| Campo | Contenido |
|---|---|
| `codigo` | Símbolo estable del vocabulario cerrado del núcleo |
| `mensaje` | Texto legible, producido por el gateway |
| `detalles` | Información adicional, poblada únicamente en los casos que esta decisión habilita |

**El identificador de petición no integra el cuerpo.** Viaja en la cabecera de respuesta `X-Request-Id`, conforme a A16, que ya establece que la correlación se transporta en las cabeceras producidas por el gateway y que estas no son sobrescribibles por la fuente, de modo que sobrevive intacta incluso a un passthrough donde el cuerpo se sustituye. Se toma del encabezado entrante si viene y se genera si no, conforme al Bloque A.

**Se emite en toda respuesta y no solo en las de error.** Un consumidor que reporta un comportamiento anómalo sobre una respuesta exitosa requiere el mismo identificador para correlacionar. La propiedad corresponde al gateway y no al modelo de errores.

### Dos canales distintos, no dos capas de un mismo vocabulario

| Canal | Quién lo define | Cómo viaja |
|---|---|---|
| **Errores del gateway** | El núcleo, vocabulario cerrado | Cuerpo de error `codigo` / `mensaje` / `detalles` |
| **Rechazos de negocio** | El servicio, vocabulario abierto | Envelope con `codigo_http` `4xx` y `respuesta` opaca (A5, A16) |

Un rechazo de negocio es una ejecución exitosa desde la perspectiva del conector: el runtime devuelve sus tres componentes correctamente y no existe error que traducir. El envelope se transporta sin interpretación, incluido el cuerpo, y **no atraviesa el formato de error del gateway**. Los códigos propios de cada servicio viven en ese cuerpo.

**Consecuencia sobre la prueba de extensibilidad de Release 3.** Dado que el vocabulario del núcleo enumera condiciones de fallo del gateway y no de las fuentes, la incorporación del conector LLM **no lo amplía**: una fuente nueva no introduce condiciones de fallo nuevas del componente. De haberse adoptado un vocabulario extensible por conector, la prueba de extensibilidad habría demostrado lo contrario de lo que se propone demostrar.

### Vocabulario del núcleo

| `codigo` | Situación | HTTP |
|---|---|---|
| `RUTA_INEXISTENTE` | La ruta no existe en el snapshot (Bloque A, 7) | `404` |
| `NO_AUTENTICADO` | Credencial ausente o no válida (A25) | `401` |
| `SIN_PERMISO` | Credencial válida sin grant sobre el servicio (A25) | `403` |
| `CUOTA_EXCEDIDA` | El consumidor excedió su cuota sobre el servicio (A34, incorporado con posterioridad) | `429` |
| `FALLO_SERVICIO` | Excepción no controlada del runtime | `400` / `502` |
| `ENVELOPE_NO_CONFORME` | El runtime incumplió el contrato del envelope (A16, A18) | `502` |
| `FUENTE_NO_DISPONIBLE` | La fuente no se encuentra en estado de servir (A21) | `503` |
| `SATURACION` | Rechazo por capacidad (A27) | `503` |
| `TIEMPO_AGOTADO` | Venció el plazo de espera del runtime | `504` |
| `FALLO_INTERNO` | Fallo de la capa de integración (A16) | `500` |

### Tratamiento de las excepciones del runtime

Toda excepción no controlada produce `FALLO_SERVICIO`, con un **mensaje genérico** que no varía según la excepción. El rango de la excepción determina dos cosas:

| Origen | Código HTTP | `detalles` |
|---|---|---|
| Excepción en rango **`ORA-20000..20999`** | `400` | Se propaga el texto de la excepción |
| Cualquier otra excepción del motor | `502` | **No se propaga.** Solo se registra en el log estructurado |

**Fundamento de la partición del código HTTP.** Una excepción del rango reservado es una condición prevista por la aplicación, imputable a la solicitud; una excepción fuera de ese rango es un fallo no previsto del motor, imputable a la fuente. La distinción no es estética: A16 estableció que la tasa de error `5xx` debe resultar interpretable sin ambigüedad, y si toda excepción deliberada se contabilizara como `502`, la tasa de error atribuida a las fuentes quedaría inflada por rechazos que operaron exactamente como debían. Sobre los más de cien servicios de api-helios, ese ruido no sería marginal.

**Fundamento de la partición de `detalles`.** La sección 2.3.5 del anteproyecto enumera como prohibida la propagación de detalle interno de la fuente, incluyendo estructura de esquemas, trazas del motor y mensajes nativos. El rango reservado es, por convención del propio motor, el espacio de las excepciones definidas por la aplicación: su texto lo escribe quien desarrolla el procedimiento y está dirigido a quien consume el servicio. Fuera de ese rango, el texto es producido por el motor y su propagación incumpliría de forma directa la verificación de 2.3.5.

**Recorte del prefijo.** El driver entrega el texto de la excepción precedido por el identificador del error. El conector lo suprime antes de poblar `detalles`, de modo que el número de excepción interna no alcanza al consumidor.

**La garantía sobre el contenido del texto es una obligación documentada y no una restricción estructural.** El gateway no puede distinguir un mensaje correctamente redactado de uno que incorpore un nombre de esquema, dado que ello exigiría interpretar su contenido. Se aplica la misma fórmula establecida en A20 para la operación de verificación. La documentación dirigida a quienes desarrollan servicios debe establecer expresamente que las excepciones del rango reservado se redactan para el consumidor y no incorporan detalle interno.

**Consecuencia sobre 2.3.5.** El punto de *exposición de información en errores* pasa a verificarse en dos partes con criterios distintos: de forma estructural para todo lo que no corresponde al rango reservado, donde ningún detalle nativo alcanza al consumidor; y por revisión de los mensajes declarados para el rango reservado, donde la garantía no es verificable por comportamiento del gateway. La distinción conviene enunciarla en el informe antes de que resulte observada.

### División por tipo de rechazo

Se enuncia de forma explícita en el informe:

- **Rechazo de negocio con datos estructurados** → envelope `4xx` con cuerpo libre y opaco.
- **Excepción no controlada** → `FALLO_SERVICIO`, con la partición de código y de `detalles` descrita arriba.

Se deja constancia de que el mecanismo de excepción no admite datos estructurados: entrega un número y un texto acotado, sin estructura. Llevar datos estructurados por esa vía exigiría embeber un documento dentro del texto y que el conector lo interpretara, lo que contradice A5.

### Consecuencias

- El formato de error es producido **siempre por el núcleo**, cualquiera sea el conector que originó la condición.
- `traducirError` (A17) mapea contra un conjunto cerrado y no introduce símbolos propios.
- El cuerpo sustituido en respuestas `5xx` de passthrough (A16) adopta este formato.

---

## A27 · Límite de profundidad de cola por fuente ✅

### Enunciado

Cada fuente declara un **límite de profundidad de cola**: la cantidad máxima de solicitudes que pueden permanecer a la espera de una conexión disponible antes de que la fuente rechace de forma explícita con `503` y `codigo` `SATURACION`. El límite se declara dentro de `detalles_conexion`, se expresa como **factor sobre el máximo de conexiones abiertas** del pool, y su valor por defecto es **2×**.

### Contexto

El Bloque D anticipó la combinación de máximo de conexiones abiertas, plazo por solicitud y límite de profundidad de cola con `503` explícito, ligada al criterio de degradación controlada de 2.3.6. Los dos primeros quedaron resueltos; el tercero no había sido definido.

### Justificación

**1. Es la diferencia entre degradación controlada y caída.** Agotado el pool, las solicitudes esperan. Sin tope se acumulan hasta consumir memoria y vencen todas por plazo, que es exactamente el modo de falla que 2.3.6 exige descartar. Con tope, el rechazo es inmediato y explícito.

**2. Expresarlo como factor y no como valor absoluto.** El tope solo tiene sentido en relación con el tamaño del pool. Un valor absoluto queda desalineado en cuanto una fuente modifica su configuración de pooling; un factor se ajusta solo. Un factor pequeño rechaza rápido y produce la degradación controlada buscada; uno grande difiere el rechazo y reproduce el vencimiento masivo que se pretende evitar.

**3. Reside en `detalles_conexion` por coherencia.** La configuración de pooling ya vive allí y es opaca para el core, conforme a A22 y a los ajustes de esquema. El límite de cola pertenece a la misma familia.

### Consecuencias

- **El tope es por fuente.** Una fuente saturada rechaza sin afectar la cola de las restantes, que es la propiedad que 2.3.6 exige verificar.
- **El `503` por saturación lo emite el conector y no el núcleo**, dado que el core no lee `detalles_conexion`. Es consistente con A16, que reserva `503` tanto para fuente no disponible como para rechazo por capacidad.
- El valor por defecto del core aplica a las fuentes que no lo declaren, del mismo modo que los parámetros de reintento de A21.

---

## A28 · Corte entre tiempo de gateway y tiempo de runtime ✅

### Enunciado

El **tiempo de runtime** es el intervalo que transcurre desde que el conector, **con la conexión obtenida y los parámetros enlazados**, entrega la invocación al driver, hasta que el driver le devuelve el control. La **adquisición de conexión** se mide como un segmento propio. El **tiempo de gateway propio** es el total menos el runtime y menos la adquisición de conexión, **calculado por petición**. El criterio de aceptación de Release 3 se evalúa sobre el **p95 del gateway propio**.

### Contexto

El punto 6 del Bloque A estableció que la descomposición exige dos marcas, `t_pre_runtime` y `t_post_runtime`, tomadas «inmediatamente antes y después de la delegación al runtime». La redacción admite dos lecturas: el borde entre el core y el conector, o el borde entre el conector y el runtime. Entre ambos bordes, dentro de `ejecutar`, ocurren operaciones cuya imputación modifica lo que mide el experimento de A7.

La serialización de parámetros es la operación más visible, pero su costo es del orden de los microsegundos. Las que pueden invalidar la comparación son otras dos:

- **La espera por una conexión del pool.** Bajo carga es el segmento dominante, y es precisamente donde se manifiesta el efecto que A7 atribuye al paquete core: cada solicitud consume una sesión para resolver metadatos de enrutamiento. A27 agrega sobre ese tramo una cola que es un mecanismo del gateway, no del motor.
- **La materialización de los CLOB de salida.** Según el driver y el modo de enlace, `p_cabeceras` y `p_respuesta` viajan en la misma respuesta o requieren viajes adicionales. `godror`, `go-ora` y JDBC difieren en este comportamiento.

Si las marcas se tomaran en el core alrededor de `ejecutar`, ambas quedarían imputadas al runtime.

### Criterio

El anteproyecto justifica la separación afirmando que el tiempo del runtime es idéntico bajo ambos modelos. Esa afirmación se adopta como **definición operativa**: se imputa al runtime únicamente lo que es invariante entre los brazos del experimento. Todo lo que depende del lenguaje, del driver, de la configuración del pool o de la forma de invocar se imputa al gateway.

### Imputación de segmentos en el conector Oracle

| Segmento | Dónde ocurre | Imputación |
|---|---|---|
| Enrutamiento, autenticación, rate limiting, mapeo | Core | Gateway propio |
| Serialización de parámetros | Conector | Gateway propio |
| Adquisición de conexión, incluida la cola de A27 | Conector | **Adquisición de conexión** |
| Preparación de la sentencia y enlace de parámetros | Conector | Gateway propio |
| `execute` hasta la devolución del control por el driver | Driver y motor | **Runtime** |
| Materialización de CLOB, parseo de cabeceras, `traducirError` | Conector | Gateway propio |
| Validación de A18 y escritura de la respuesta | Core | Gateway propio |

### Marcas

Se toman cuatro marcas, con reloj monótono conforme al punto 6 del Bloque A:

| Marca | Oracle | HTTP |
|---|---|---|
| `t_pre_conexion` | Antes de solicitar la conexión al pool | `GetConn` de `httptrace` |
| `t_post_conexion` | Conexión obtenida | `GotConn` de `httptrace` |
| `t_pre_runtime` | Parámetros enlazados, inmediatamente antes de `execute` | Inmediatamente después de `GotConn` |
| `t_post_runtime` | Inmediatamente después del retorno de `execute` | Cuerpo de la respuesta leído por completo |

Se requieren cuatro marcas y no tres porque entre `t_post_conexion` y `t_pre_runtime` quedan la preparación y el enlace, que pertenecen al gateway. Tomar `t_post_conexion` como inicio del runtime imputaría el enlace al motor.

En el conector HTTP, el cierre del runtime al leer el cuerpo completo, y no al recibir el primer byte, es coherente con A19: el contrato de ejecución se delimita a resultados completos.

### Descomposición resultante

- **Runtime** = `t_post_runtime − t_pre_runtime`
- **Adquisición de conexión** = `t_post_conexion − t_pre_conexion`
- **Gateway propio** = total − runtime − adquisición de conexión

### Justificación de excluir la adquisición del criterio de aceptación

La adquisición de conexión refleja contención sobre el pool: depende de la concurrencia, del tamaño del pool y de cuánto retiene cada solicitud una sesión. No constituye cómputo de la capa de integración. Incluirla en el criterio mezclaría dos magnitudes de naturaleza distinta y volvería el umbral dependiente de la configuración del pool antes que de la arquitectura.

La exclusión **no retira la adquisición de la evaluación**: se reporta en el gráfico de latencia frente a concurrencia y en el punto de ruptura de 2.3.6, que es donde el efecto descrito en A7 resulta observable.

### Consecuencias

- **Las marcas son obligación del contrato de ejecución.** El core no puede tomarlas, dado que el borde relevante reside dentro de `ejecutar`. Cada conector las registra sobre un grabador que recibe en el contexto de la petición. Es el mismo razonamiento de A17: sin declaración explícita, cada implementación mediría con criterio propio, y la prueba de extensibilidad de Release 3 requiere que el conector LLM sepa en qué punto exacto marcar.
- **Los percentiles no se restan.** p95(total) − p95(runtime) − p95(adquisición) no equivale al p95 del gateway propio, dado que cada percentil proviene de solicitudes distintas; la resta puede incluso resultar negativa. El gateway propio se calcula por petición y el percentil se obtiene sobre esa distribución.
- **El span `adquisicion_conexion` se emite siempre**, aunque su duración sea nula. Emitirlo solo ante espera sesgaría la distribución e impediría observar su crecimiento con la concurrencia.
- **Rechazo por saturación.** Una solicitud rechazada con `SATURACION` (A27) cierra `adquisicion_conexion` con estado de error y **no genera span de runtime**. Queda excluida del cálculo de latencias de runtime y de gateway propio, e incluida en la tasa de error. De lo contrario, la cola rechazada figuraría como runtimes de duración nula y reduciría artificialmente los percentiles.
- **Enlace de CLOB de salida como cadena.** Se recomienda para que viajen en la misma respuesta de `execute`. Si un driver requiere viajes adicionales de todos modos, ese costo corresponde al driver y, en consecuencia, a la capa de integración.
- **La línea base se instrumenta con el mismo corte.** En api-helios se marca antes de `CallableStatement.execute()`, con la conexión obtenida y los parámetros enlazados, e inmediatamente después de su retorno; la adquisición se toma del pool que emplee. Si la línea base marca en otro punto, la comparación de Release 3 carece de validez aunque el prototipo esté correctamente instrumentado.

### Alcance en el experimento 2

En modo `legacy_dispatch`, las consultas de despacho se ejecutan dentro del motor y quedan imputadas al runtime, aunque conceptualmente constituyan lógica de integración. En modo `direct` desaparecen. La invariancia del runtime rige para el experimento 1 y **no para el experimento 2**, donde la variable de interés reside dentro del segmento de runtime.

En el experimento 2 la descomposición cumple la función de **control**: demuestra que el gateway propio se mantiene constante entre los brazos (a), (b) y (c), de modo que la diferencia observada se ubica en el runtime. Debe enunciarse así en 2.3.4 (ver *Correcciones*).

---

## A29 · Etiquetas y reparto de datos entre señales ✅

### Enunciado

Las **métricas** admiten exclusivamente etiquetas cuyos valores pertenecen a un conjunto cerrado por el catálogo o por un vocabulario del núcleo. Las **trazas** y los **logs** admiten identificadores por petición, con exclusión de datos sensibles. Los **percentiles de la evaluación de Release 3 no se calculan desde las métricas**, sino desde el registro por petición definido en A32.

### Contexto: cardinalidad

Una métrica etiquetada se almacena como una serie por cada combinación distinta de valores de sus etiquetas; en un histograma, cada combinación se multiplica además por la cantidad de buckets. Cada serie ocupa memoria en el proceso y en el backend de métricas mientras permanece vigente.

El riesgo no depende de la cantidad de valores de una etiqueta sino de **quién determina esos valores**:

| Clase de etiqueta | Ejemplos | Riesgo |
|---|---|---|
| **Acotada por el catálogo o por un vocabulario** | `service_id`, `fuente_id`, `tipo_conexion`, `codigo` | Controlado: solo crece al publicar configuración |
| **Acotada por el tráfico** | Path crudo, consumidor, IP, `request_id` | Sin cota: cada petición distinta puede crear una serie; un escaneo con rutas inventadas agota el backend |

`fuente_id`, `tipo_conexion`, `modo_invocacion` y el método dependen funcionalmente de `service_id`: cada servicio posee un único valor de cada una. Incorporarlas no multiplica las series y permite agregar por tipo sin cruzar contra el catálogo.

### Regla por señal

| Señal | Admite | No admite |
|---|---|---|
| **Métricas** | Valores cerrados por catálogo o vocabulario | Path crudo, consumidor, IP, `request_id`, `trace_id`, `version_snapshot`, mensaje nativo |
| **Trazas** | Identificadores por petición | Valores de parámetros, valores de cabeceras, secretos, mensaje nativo del runtime |
| **Logs** | Lo anterior y el detalle interno del error (A5), truncado | Valores de parámetros, valores de cabeceras, secretos resueltos (A22), tokens |

En trazas y logs las restricciones responden a **seguridad**, no a cardinalidad: una traza o un log no se acumula en series. En trazas se registra el **patrón de ruta** y no el path resuelto, dado que un path como `/clientes/{cedula}` contiene un dato personal.

### Tratamiento de rutas sin servicio

- Una ruta inexistente se etiqueta con el valor centinela **`sin_ruta`**, nunca con el path intentado.
- Un servicio wildcard se etiqueta con su `service_id`, nunca con el path remanente.
- El path intentado se registra únicamente en el log (A32).

### Métricas de latencia y tráfico

| Métrica | Tipo | Etiquetas |
|---|---|---|
| `http.server.request.duration` | Histograma | `service_id`, `tipo_conexion`, `clase_estado` |
| `gateway.propio.duracion` | Histograma | `service_id`, `tipo_conexion`, `modo_invocacion`, `clase_estado` |
| `gateway.runtime.duracion` | Histograma | `service_id`, `tipo_conexion`, `modo_invocacion`, `clase_estado` |
| `gateway.adquisicion_conexion.duracion` | Histograma | `fuente_id`, `tipo_conexion`, `resultado` (`obtenida` / `saturacion`) |
| Peticiones | Contador | `service_id`, `tipo_conexion`, `codigo_estado`, `codigo` |

**La adquisición de conexión se etiqueta por fuente y no por servicio.** El pool es uno por fuente y lo comparten todos sus servicios; la espera depende de la contención sobre ese pool y no de la operación invocada.

**`clase_estado` (`2xx`, `4xx`, `5xx`) en histogramas y código exacto solo en el contador.** Un `401` resuelto en fracciones de milisegundo, mezclado con solicitudes exitosas, reduce los percentiles. Separar por clase evita el sesgo sin multiplicar las series por cada código posible.

**`codigo` es admisible por ser un vocabulario cerrado.** A26 estableció que el vocabulario del núcleo no se amplía por conector. De haberse adoptado un vocabulario extensible, esta etiqueta no podría existir.

### Métricas de estado y saturación

| Métrica | Tipo | Etiquetas | Origen |
|---|---|---|---|
| Estado de la fuente | Gauge, 1 en el estado vigente | `fuente_id`, `estado` | A21 |
| Intentos de recuperación | Contador | `fuente_id`, `resultado` | A21 |
| Conexiones abiertas, en uso y ociosas | Gauge | `fuente_id` | `db.Stats()` |
| Profundidad de cola | Gauge | `fuente_id` | A27 |
| Recargas de snapshot | Contador | `resultado` (`aplicada` / `rechazada`) | Bloque A, punto 4 |
| `gateway.snapshot.version` | Gauge sin etiquetas | — | A31 |
| Violaciones de contrato | Contador | `service_id`, `tipo` (`estado_500`, `cabecera_filtrada`) | A13, A16, A18 |
| Rechazos por cuota | Contador | `service_id`, `alcance` (`servicio` / `par`) | A34 |
| `gateway.reintentos` | Contador | `fuente_id`, `resultado` (`exito` / `fallo`) | A38 |
| CPU, memoria, goroutines, recolector | Colectores estándar de Go | — | Release 3 |

El contador de rechazos por cuota indica mediante `alcance` qué cuota se aplicó **sin identificar al consumidor**; la identificación se registra en el log.

### Trazas

| Span | Atributos |
|---|---|
| **gateway** (padre) | `request_id`, `http.request.method`, `http.route` (patrón), `http.response.status_code`, `service_id`, `fuente_id`, `tipo_conexion`, `modo_invocacion`, `version_snapshot`, identificador del consumidor, `codigo` ante error |
| **adquisicion_conexion** | `fuente_id`, `resultado`, profundidad de cola al ingresar, `intentos` (A38) |
| **runtime** | `fuente_id`, `tipo_conexion`, `operacion`, `db.system.name` o `server.address` según el tipo, `codigo` ante error |

### Justificación de separar la evaluación de las métricas

Un histograma no conserva los valores individuales, sino conteos por rango. El percentil se estima interpolando dentro del bucket donde cae, bajo el supuesto de que las observaciones se reparten de forma uniforme en ese rango; el error posible alcanza el ancho del bucket. El gateway propio se estima del orden de un milisegundo o inferior, y el overhead que Release 3 busca demostrar es de ese mismo orden: el error de interpolación puede resultar comparable a la diferencia buscada, con un error distinto en la línea base.

La separación asigna a cada instrumento un uso:

- **Histogramas:** operación y monitoreo continuo. Aproximados, agregables entre réplicas, de bajo costo.
- **Registro por petición:** evaluación de Release 3, con percentiles exactos.

Como consecuencia, las métricas no necesitan incorporar etiquetas por eventual necesidad de la evaluación.

### Consecuencias

- **Límite de cardinalidad del SDK configurado explícitamente.** El SDK de métricas de OpenTelemetry colapsa las combinaciones que exceden un límite por métrica en un atributo de desborde. Debe fijarse de forma explícita para que el crecimiento del catálogo no degrade las métricas sin aviso.
- **Volumen estimado** en A30.

---

## A30 · Tipo de métrica y buckets ✅

### Enunciado

Las latencias se exponen como **histogramas**, en **cuatro métricas separadas** —total, gateway propio, runtime y adquisición de conexión—, expresadas **en segundos**. Cada métrica declara un **juego explícito de límites de bucket**, compartido por todos los servicios y tipos de conector, con **espaciado multiplicativo**. Los límites son **constantes en código** y se revisan una única vez después de la primera corrida de carga.

### Histograma y no *summary*

Un *summary* calcula los percentiles dentro de cada proceso, y los percentiles no se agregan: no es posible obtener el p95 del conjunto de réplicas a partir del p95 de cada una. Un histograma expone conteos por rango, que sí se suman entre réplicas y entre servicios.

### Métricas separadas y no etiqueta `segmento`

Una etiqueta debe separar dimensiones que tenga sentido volver a sumar. Sumar `service_id` produce el total del gateway, que es un dato real. Sumar sobre una etiqueta `segmento` **duplica el conteo de peticiones**, dado que cada petición se registró una vez como gateway propio y otra como runtime; el resultado aparenta validez sin serlo.

Adicionalmente, la adquisición de conexión se etiqueta por fuente (A29) y no podría compartir métrica con las restantes.

### Latencia total

Se expone por tres motivos: es la magnitud que percibe el consumidor y sobre la que se alerta en operación; corresponde a la métrica estándar `http.server.request.duration` de las convenciones semánticas de OpenTelemetry; y no puede reconstruirse desde los segmentos, dado que los percentiles no se suman (A28).

### Justificación de buckets explícitos

Los límites por defecto del SDK de OpenTelemetry —0, 5, 10, 25, 50, 75, 100, 250, 500, 750, 1.000, 2.500, 5.000, 7.500 y 10.000— están concebidos para milisegundos. Con la unidad en segundos, el primer bucket abarcaría de 0 a 5 segundos, y la totalidad del gateway propio, de la adquisición y de la mayor parte del runtime caería en él. **Definir los límites no es un refinamiento sino una condición para que las métricas resulten utilizables.**

### Semántica de los límites

- Cada bucket incluye su límite superior y los conteos son acumulativos: el bucket «hasta X» cuenta toda observación menor o igual a X.
- **Por debajo del primer límite**, la estimación supone un reparto uniforme entre cero y ese límite.
- **Por encima del último límite**, la observación cae en el bucket `+Inf`. Si el percentil solicitado cae en `+Inf`, `histogram_quantile` **devuelve el último límite finito**, subestimando sin aviso. En consecuencia, el último límite debe superar todo valor legítimo.
- **El conteo en un límite es exacto**, aunque el percentil sea aproximado. La proporción de peticiones menores a un límite se obtiene sin interpolación.

### Criterios de ubicación

1. **Espaciado multiplicativo.** La calidad de la estimación depende de la proporción entre límites consecutivos y no de su ancho absoluto. Con proporciones de 2 a 2,5, el histograma detecta con seguridad cambios de dos a tres veces, que es lo que el monitoreo requiere.
2. **Un único juego por métrica.** El percentil agregado se obtiene sumando conteos límite por límite; servicios o tipos de conector con límites distintos no pueden sumarse. En consecuencia, el juego de runtime debe servir simultáneamente a una consulta Oracle de milisegundos y a una inferencia LLM de decenas de segundos.
3. **Cierre en el plazo máximo por solicitud**, de 60 segundos, para total, runtime y adquisición.

### Límites por métrica (en milisegundos para su lectura; en segundos en el código)

**Gateway propio**

> 0,05 · 0,1 · 0,25 · 0,5 · 1 · 2,5 · 5 · 10 · 25 · 50 · 100 · 250

Se extiende hasta 250 ms porque el gateway propio incluye la materialización de CLOB, y en el perfil de consulta de conjunto con respuestas de varios megabytes puede superar los 50 ms.

**Runtime**

> 1 · 2,5 · 5 · 10 · 25 · 50 · 100 · 250 · 500 · 1.000 · 2.500 · 5.000 · 10.000 · 25.000 · 60.000

Mantiene la serie 1–2,5–5 en toda la escala, sin saltos superiores a 2,5 veces en la zona donde se ubicará el conector LLM.

**Adquisición de conexión**

> 0,01 · 0,025 · 0,05 · 0,1 · 0,25 · 0,5 · 1 · 2,5 · 5 · 10 · 25 · 50 · 100 · 250 · 500 · 1.000 · 2.500 · 5.000 · 10.000 · 25.000 · 60.000

Admite más límites por etiquetarse por fuente. El primer límite distingue la conexión libre inmediata de la existencia de espera, que es la señal de contención que requiere A7.

**Total**

> 0,25 · 0,5 · 1 · 2,5 · 5 · 10 · 25 · 50 · 100 · 250 · 500 · 1.000 · 2.500 · 5.000 · 10.000 · 25.000 · 60.000

Incorpora dos límites inferiores respecto de runtime para las respuestas `401`, `403` y `404`, que se resuelven sin runtime en fracciones de milisegundo.

### Volumen estimado

Con 120 servicios, 3 clases de estado y 10 fuentes, contando `+Inf`, suma y conteo:

| Métrica | Límites | Series |
|---|---|---|
| Total | 17 | 120 × 3 × 20 ≈ 7.200 |
| Gateway propio | 12 | 120 × 3 × 15 ≈ 5.400 |
| Runtime | 15 | 120 × 3 × 18 ≈ 6.500 |
| Adquisición | 21 | 10 × 2 × 24 ≈ 480 |

Aproximadamente **19.600 series por réplica** en el peor caso. Una combinación solo existe si fue observada, por lo que el volumen efectivo es menor.

### Consecuencias

- **Plazos por servicio no alineados con un límite.** Un servicio con un plazo que no coincide con ningún límite no permite contar con exactitud los vencimientos desde el histograma. No se fuerzan los plazos a los límites: la cuenta exacta se obtiene del contador de peticiones con `codigo` `TIEMPO_AGOTADO`.
- **Observaciones en `+Inf` del gateway propio se tratan como anomalía.** No corresponde extender el rango, sino investigar: indican trabajo impropio de una capa delgada.
- **Los límites son constantes en código**, no configuración. Un cambio produce datos con buckets distintos antes y después, que no se combinan; durante un despliegue gradual, réplicas con juegos distintos tampoco se suman correctamente. Un límite configurable por fuente rompería la agregación.
- **Un test verifica que el último límite de total, runtime y adquisición coincida con el plazo máximo por solicitud**, de modo que un cambio de ese plazo evidencie la desalineación.
- **Revisión única tras la primera corrida de carga**, antes de acumular datos históricos que se pretenda conservar. Todo cambio posterior se documenta como decisión.
- **Riesgo de unidad.** La métrica se expresa en segundos: 0,05 ms se declara como `0.00005`. Es el error de implementación más probable.

### Alternativa evaluada

**Histogramas exponenciales.** OpenTelemetry admite histogramas que generan sus límites en progresión geométrica sin declaración previa, con error relativo uniforme. Se descartan para el prototipo por dos motivos: exigen soporte específico del backend y del formato de exportación, y sus límites no son elegibles, de modo que un umbral de interés no coincide necesariamente con uno de ellos. Dado que A29 retira la evaluación de los histogramas, la precisión adicional no resulta imprescindible.

---

## A31 · `version_snapshot` fuera de las métricas ✅

### Enunciado

`version_snapshot` **no se emplea como etiqueta de ninguna métrica**. Se expone como la métrica **`gateway.snapshot.version`**, sin etiquetas, cuyo valor es el número de versión vigente. La versión es un **entero monótono creciente**. Permanece como atributo en trazas, logs y en el registro por petición.

### Contexto

El punto 6 del Bloque A incorporó `version_snapshot` al contexto de la petición para **atribuir cada medición a una configuración concreta**: dos corridas de carga entre las cuales cambió el catálogo no son comparables.

### Justificación

**1. Cada recarga crearía un juego completo de series.** El SDK retiene en memoria toda combinación observada hasta el reinicio del proceso, y Prometheus mantiene indexadas las series abandonadas durante horas. La creación y abandono continuo de series es de las cargas más costosas para el backend, y con un ABM que publica con frecuencia el crecimiento es acumulativo. Toda consulta que atravesara una recarga debería además agregar descartando la versión.

**2. La versión es global al catálogo.** `sing_catalogo_version` es una única columna para todo el catálogo. Publicar un servicio incrementa la versión y generaría series nuevas para la totalidad de los servicios, aunque ninguno de los restantes haya cambiado. La etiqueta no expresaría un cambio en el servicio medido.

**3. El objetivo original se cumple por otros medios.** La atribución de mediciones se resuelve en el registro por petición, que es la fuente de la evaluación (A29, A32).

### Métrica de versión

Una única serie por réplica que no cambia de identidad; lo que cambia es su valor. Permite:

- **Visualizar las recargas** como escalones, superponibles a los gráficos de latencia.
- **Detectar réplicas desincronizadas.** La decisión de polling del Bloque A establece que una desincronización dura como máximo un ciclo. Si la diferencia entre la versión máxima y la mínima entre réplicas persiste más de un ciclo, una réplica no está recargando. Detecta también una réplica que arrancó con el último snapshot persistido en disco y quedó rezagada.

Ambos usos requieren que la versión sea un entero creciente.

### Consecuencias

- **Las corridas de carga se ejecutan sin recargas.** Se verifica que todas las filas de `peticion_completada` de una corrida registren la misma versión. Ante más de una, la corrida se descarta.
- Complementa al contador de recargas de A29: la versión indica qué catálogo está vigente y el contador cuántas veces se intentó cambiarlo y con qué resultado.

### Alternativa descartada

**Atributo de recurso de OpenTelemetry.** Se asocia a todas las métricas del proceso sin multiplicar series, pero se fija al arrancar el proceso y no admite cambios, mientras que el snapshot se reemplaza en caliente.

---

## A32 · Formato del log estructurado y catálogo de eventos ✅

### Enunciado

El log estructurado se emite en **JSON, una línea por evento**, mediante `log/slog`. **Un mismo dato conserva el mismo nombre en métricas, trazas y logs.** Todo evento incluye un conjunto fijo de campos comunes y un campo `evento` como identificador estable. Los niveles se asignan según **quién debe actuar**. El evento **`peticion_completada` se emite siempre**, una vez por petición, con posterioridad a la escritura de la respuesta.

### Nombres de campo

La coincidencia de nombres entre señales permite trasladar un valor observado en un gráfico a una búsqueda en logs sin traducción. Se conservan los nombres de A29: `service_id`, `fuente_id`, `tipo_conexion`, `codigo`.

### Campos comunes

| Campo | Contenido |
|---|---|
| `time` | Reloj de pared, RFC 3339 con milisegundos |
| `level` | `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `evento` | Nombre estable del evento |
| `request_id`, `trace_id`, `span_id` | Vacíos en eventos ajenos a una petición |
| `service_id`, `fuente_id` | Vacíos cuando no aplican |
| `version_snapshot` | Siempre presente |

`evento` y el mensaje de `slog` se distinguen deliberadamente: el mensaje admite redacción libre y puede modificarse; `evento` constituye un contrato y no se modifica.

### Niveles

| Nivel | Significado | Ejemplos |
|---|---|---|
| `ERROR` | Defecto del gateway o incumplimiento de contrato; requiere corrección | Violación de contrato, cierre forzado de conector, recarga rechazada |
| `WARN` | Anomalía de una fuente o de un cliente, sin defecto del gateway | Error del runtime, cabeceras descartadas, fuente `NO_DISPONIBLE` |
| `INFO` | Funcionamiento normal | Petición completada, recarga aplicada, fuente recuperada |

Las respuestas `401`, `403`, `404` y `429` no constituyen advertencias: son respuestas correctas del gateway a peticiones inválidas y se registran en `INFO` dentro de `peticion_completada`. De lo contrario, un escaneo saturaría el log con advertencias no accionables.

### Catálogo de eventos

| Evento | Nivel | Origen | Campos específicos |
|---|---|---|---|
| `peticion_completada` | `INFO` | A29, A32 | Ver tabla siguiente |
| `error_runtime` | `WARN` | A5, A17 | `operacion`, `codigo`, `codigo_nativo`, `mensaje_nativo` |
| `cabeceras_descartadas` | `WARN` | A13 | `operacion`, `nombres` |
| `violacion_contrato` | `ERROR` | A16, A18 | `operacion`, `tipo`, `codigo_declarado`, `codigo_emitido` |
| `respuesta_upstream_sustituida` | `WARN` | A16 | `codigo_upstream`, `cuerpo_original` |
| `verificacion_fuente` | `INFO` / `WARN` | A20 | `nivel_alcanzado`, `resultado`, `duracion_ns`, `clase_fallo`, `referencia_secreto` |
| `transicion_estado_fuente` | `INFO` / `WARN` | A21 | `estado_anterior`, `estado_nuevo`, `motivo`, `intento` |
| `cierre_forzado_conector` | `ERROR` | A24 | `referencias_pendientes`, `ventana_ns` |
| `recarga_snapshot` | `INFO` / `ERROR` | Bloque A, punto 4 | `version_anterior`, `version_nueva`, `resultado`, `duracion_ns`, `motivo_rechazo` |

**Cabeceras descartadas.** Se agrupan en un único evento por petición y se registran solo sus nombres. El valor de una cabecera como `Set-Cookie` puede constituir una credencial de sesión.

**Truncado.** `mensaje_nativo`, `cuerpo_original` y `path_intentado` se truncan a una longitud fija. A5 admite el detalle nativo en el log, pero un cuerpo de error upstream puede ocupar megabytes y ciertos mensajes de motor incluyen los valores que originaron el fallo; el truncado acota volumen y exposición.

**Referencia a secreto.** Se registra el nombre de la referencia, nunca el valor resuelto (A22).

**Ruta inexistente.** No constituye un evento separado. Se registra como `peticion_completada` con `service_id` = `sin_ruta` y el campo `path_intentado`. Cada petición produce exactamente una línea de este evento, de modo que contar líneas equivale a contar peticiones.

### `peticion_completada`

Es simultáneamente el registro por petición que A29 establece como fuente de la evaluación y el log de acceso del componente.

| Campo | Contenido |
|---|---|
| `metodo`, `ruta_patron` | Patrón de ruta, no path resuelto |
| `path_intentado` | Solo si `service_id` = `sin_ruta` |
| `codigo_estado`, `codigo` | |
| `consumidor_id`, `ip_origen` | Identificador del consumidor (A37) e IP resuelta según proxies confiables |
| `tipo_conexion`, `modo_invocacion` | |
| `duracion_total_ns` | |
| `duracion_gateway_propio_ns` | Calculado por petición (A28) |
| `duracion_runtime_ns` | Omitido si no existió runtime |
| `duracion_adquisicion_ns` | Omitido si no intervino conector |
| `intentos` | Omitido si no intervino conector (A38) |
| `bytes_respuesta` | Explica diferencias del gateway propio entre perfiles de carga |

**Se registran duraciones y no marcas.** Las lecturas de reloj monótono carecen de significado absoluto: no son comparables entre procesos ni convertibles a un instante. La resta se efectúa dentro del proceso.

**Un segmento inexistente se omite y no se registra como cero.** Un rechazo por `SATURACION` carece de runtime; registrarlo como cero lo incorporaría a los percentiles como un runtime instantáneo, que es el error que A28 excluye.

### Justificación de emitir `peticion_completada` siempre

Se evaluaron tres alternativas:

| Alternativa | Motivo de descarte |
|---|---|
| **Solo en modo evaluación** | Release 3 mediría una configuración distinta de la desplegada. Además, un componente que atiende más de cien servicios requiere un log de acceso para responder consultas operativas sobre peticiones concretas. |
| **Muestreado** | Impide verificar la integridad de una corrida contra la cantidad de peticiones enviadas, y reduce los datos disponibles precisamente en los percentiles altos. |
| **Siempre** | Adoptada, con las condiciones siguientes. |

### Condiciones

1. **Emisión posterior a la escritura de la respuesta**, fuera de las marcas. La serialización del evento no puede integrar el gateway propio que el mismo evento reporta.
2. **Integridad verificable por corrida.** La cantidad de líneas `peticion_completada` de una corrida debe coincidir con las peticiones registradas por la herramienta de carga. Ante discrepancia, la corrida se descarta.
3. **Log equivalente en la línea base.** api-helios ya emite un log final por petición, lo que satisface la condición en lo principal. La equivalencia requiere además conocer si su escritura es sincrónica o asincrónica y si ocurre antes o después de responder (ver *Verificaciones de implementación*).

### Riesgo declarado

La escritura a la salida estándar es sincrónica. Bajo carga elevada, si el destino se retrasa, la goroutine que escribe se bloquea. No afecta la latencia de la petición ya respondida, pero puede afectar el throughput. Si la primera corrida lo evidencia, la mitigación es un escritor con buffer, que introduce la posibilidad de pérdida de líneas; la condición 2 es la que la detecta.

---

## A33 · Muestreo de trazas ✅

### Enunciado

Las trazas se muestrean **por proporción al inicio de la petición**, con el muestreador `TraceIDRatioBased` y una **proporción inicial del 10%**, configurable. Se **continúa el `trace_id` entrante**, pero **se ignora la marca de muestreo del consumidor**. La exportación se realiza **por lotes con descarte** al llenarse la cola. No se implementa muestreo al final de la petición.

### Contexto

Crear un span, cargarle atributos, cerrarlo y exportarlo ocurre dentro del gateway propio definido en A28. Con trazado del cien por ciento, ese costo integra la métrica sobre la que se evalúa el criterio de aceptación.

### Funcionamiento

La decisión se toma al inicio de la petición en función del `trace_id`, de modo que dos componentes con la misma proporción deciden lo mismo sobre la misma traza. Una petición no muestreada conserva su `trace_id`, que se propaga y figura en `peticion_completada`; lo que no existe son los spans exportados. Un span no muestreado tiene un costo marginal.

Consecuencia operativa: un `trace_id` presente en un log puede carecer de traza. Es esperable y no constituye un error.

### Justificación

**1. Marca de muestreo del consumidor.** La cabecera `traceparent` incluye una marca que solicita el muestreo de la traza. El comportamiento habitual es respetarla para no fragmentar trazas. Pero el gateway se ubica en el borde: un consumidor externo podría activarla en todas sus peticiones, **forzar trazado del cien por ciento** y multiplicar el costo de trazado del componente y el volumen enviado al backend. Continuar el `trace_id` y decidir el muestreo de forma propia preserva la correlación sin ceder a un tercero el control del costo. W3C Trace Context admite este comportamiento.

**2. Exportación por lotes con descarte.** El procesador por lotes acumula spans en una cola y los exporta en segundo plano; al llenarse, descarta en lugar de bloquear la petición. La pérdida de trazas no afecta ninguna medición. Se establece la asimetría: **las trazas pueden perderse; `peticion_completada` no** (A32).

**3. Sin muestreo al final de la petición.** Trazar todos los errores y una proporción de los éxitos requiere decidir al final, lo que exige un componente intermedio que retenga las trazas completas. No resulta necesario: los errores se registran íntegramente en el catálogo de eventos de A32, con `trace_id`.

### Costo del trazado en Release 3

Release 3 mide la configuración desplegada, por lo que las corridas se ejecutan con la proporción de producción. Dado que la línea base probablemente no emite trazas, el prototipo asumiría un costo ausente en ella. En lugar de ignorarlo, **se mide por separado**: sobre una misma operación se ejecuta una corrida con muestreo del 0% y otra con la proporción configurada. La diferencia en el gateway propio es el costo de la instrumentación.

El informe separa así tres magnitudes: el costo de la arquitectura, el costo de observarla y el comportamiento de la línea base.

### Consecuencias

- Si en el futuro un sistema interno de confianza requiere trazas continuas, la marca entrante podrá respetarse únicamente para orígenes confiables, con el mismo criterio de proxies confiables del Bloque A.
- El valor de la proporción es operativo y no afecta el diseño.

### Alternativa evaluada

**Muestreo al final de la petición** mediante OpenTelemetry Collector. Se documenta como alternativa: agrega infraestructura sin cubrir una necesidad no satisfecha por los logs.

---

## A34 · Rate limiting: alcance y algoritmo ✅

### Enunciado

La cuota declarada en el servicio constituye el **valor por defecto para cada consumidor**; la cuota del par consumidor–servicio lo **reemplaza** para ese consumidor. El control se efectúa mediante **ventana deslizante con contador aproximado**, con **ventana fija de un minuto** para todo el gateway. El estado se identifica por el par **`(consumidor_id, service_id)`**, es **local a cada réplica** y el límite configurado se interpreta **por réplica**. El rechazo responde **`429`** con `Retry-After` y el código **`CUOTA_EXCEDIDA`**.

### Contexto

El esquema ya soportaba cuota por servicio y cuota por par consumidor–servicio, con precedencia de esta última. Restaba definir el algoritmo. La tabla de stack preveía `golang.org/x/time/rate`, que implementa token bucket.

### Función del mecanismo

El gateway ya dispone de protección de capacidad mediante A27, que rechaza con `503` `SATURACION` al llenarse la cola de una fuente. Esa protección no distingue consumidores: un consumidor que emite un volumen excesivo llena la cola y los restantes consumidores de la fuente reciben `503`, que es lo que 2.3.5 exige descartar.

| Mecanismo | Protege | Pregunta que responde |
|---|---|---|
| A27 · Cola por fuente | La fuente | ¿Tiene la fuente capacidad en este momento? |
| Rate limiting | A los consumidores entre sí | ¿Este consumidor excede lo que le corresponde? |

### Alcance: cuota por servicio como valor por defecto

La expresión «cuota por servicio» admitía dos lecturas:

| Lectura | Significado |
|---|---|
| **A · Valor por defecto por consumidor** | La cuota del servicio se aplica a cada consumidor sin cuota propia; la del par la reemplaza. |
| **B · Techo agregado** | La cuota del servicio es el total admitido entre todos los consumidores. |

Se adopta la **lectura A**, por tres motivos:

1. **Es la única coherente con la noción de precedencia.** Bajo la lectura B no existe reemplazo sino dos límites aplicados de forma conjunta.
2. **Un techo agregado duplicaría la función de A27** con menor precisión: A27 mide la capacidad real del pool y no un valor fijado manualmente.
3. **Un techo agregado reproduce el problema que se busca evitar:** un consumidor que lo agota bloquea a los restantes.

### Algoritmos evaluados

| Criterio | Ventana fija | Deslizante con registro | Deslizante aproximada | Token bucket |
|---|---|---|---|---|
| Estado por par | 2 valores | Hasta N marcas | 3 valores | 2 valores |
| Pico en un intervalo corto | Hasta 2× el límite, concentrado en el borde | El límite exacto | Controlado, liberación gradual | La ráfaga configurada |
| Ráfaga configurable | No | No | No | Sí |
| Liberación de bloqueados | Simultánea al cambiar de ventana | Gradual | Gradual | Gradual |

**Ventana fija.** Descartada. Admite hasta el doble del límite en un intervalo de segundos alrededor del borde de la ventana, y libera simultáneamente a todos los consumidores bloqueados al iniciar la ventana siguiente.

**Ventana deslizante con registro completo.** Descartada. Conserva una marca por petición; con cuotas altas, el estado por par crece en proporción y cada petición debe depurar las marcas vencidas, trabajo que se imputa al gateway propio.

**Token bucket.** Evaluado y no adoptado. Separa ritmo y ráfaga como parámetros, pero agrega un parámetro de configuración que el caso de uso no requiere.

**Ventana deslizante con contador aproximado.** Adoptada. Conserva el conteo de la ventana actual y el de la anterior, y estima el uso de los últimos sesenta segundos ponderando la anterior por la fracción aún comprendida: a los quince segundos de la ventana actual, la estimación es `anterior × 0,75 + actual`.

### Garantía efectiva

Debe enunciarse con precisión para no sobrevenderla. El contador aproximado supone que las peticiones de la ventana anterior se repartieron de forma uniforme. Si un consumidor concentra su cuota al final de una ventana, la ponderación decreciente admite nuevas peticiones mientras aquellas siguen comprendidas en los últimos sesenta segundos. **En el peor caso, el total en un minuto real se aproxima al doble de la cuota.**

La diferencia respecto de la ventana fija es la forma del exceso: en la ventana fija puede concentrarse en dos segundos; en la aproximada se libera de forma gradual a lo largo del minuto. **El pico instantáneo queda controlado aunque el total no sea exacto.** La ráfaga queda implícitamente fijada en la cuota: un consumidor inactivo puede emitir su cuota completa de forma inmediata.

### Ventana única de un minuto

- **Toda cuota se expresa en peticiones por minuto.** Contratos por hora o por día quedan fuera del mecanismo.
- **Evita que ventanas largas amplifiquen el peor caso:** con una cuota horaria, un consumidor podría emitir la cuota completa de una hora en segundos.
- **Cuotas altas admiten picos altos.** Una cuota de 6.000 por minuto permite ese volumen en pocos segundos tras un período inactivo. La protección de la fuente frente a ese pico corresponde a A27.

### Réplicas

El estado reside en memoria de cada proceso. Con varias réplicas detrás de un balanceador, cada una controla únicamente la porción del tráfico que recibe. Se evaluaron tres alternativas:

| Alternativa | Evaluación |
|---|---|
| **Estado compartido en Redis** | Exacta, pero agrega un viaje de red por petición dentro del gateway propio, entre 0,5 y 2 ms sobre una magnitud estimada inferior al milisegundo, que es lo que la Entrega 1 descartó. Obliga además a definir el comportamiento ante indisponibilidad de Redis: rechazar todo convierte un componente auxiliar en punto de falla de la totalidad de los servicios; admitir todo suprime el control durante la falla. |
| **Local con cuota dividida por réplicas** | Sin latencia adicional, pero aproximada: supone reparto uniforme del tráfico de cada consumidor entre réplicas. Con conexiones persistentes, un consumidor asociado a una réplica es rechazado por debajo de su cuota. Requiere actualizar el divisor al cambiar la cantidad de réplicas. |
| **Local con cuota por réplica declarada** | **Adoptada.** El valor configurado es por réplica y el techo efectivo es la cuota por la cantidad de réplicas. |

Justificación de la alternativa adoptada:

1. **No afecta el camino caliente** que mide Release 3.
2. **Satisface la verificación de 2.3.5:** un consumidor que excede su cuota queda limitado sin afectar a los restantes, con independencia de que el techo sea por réplica.
3. **Es predecible:** un techo conocido resulta más explicable que rechazos por debajo de la cuota.

### Posición en el camino de la petición

El control se ubica **después de la autenticación y la autorización y antes del conector**. El par requiere `consumidor_id`, disponible recién tras validar el token. Una petición rechazada con `401`, `403` o `404` no incrementa contadores.

### Rechazo

- **`429` con `Retry-After`.** El valor se despeja del instante en que la estimación desciende por debajo de la cuota. Es aproximado, por partir del mismo supuesto de reparto uniforme, y **se redondea hacia arriba** para que un consumidor que lo respeta no reciba un nuevo `429`.
- **Nuevo código `CUOTA_EXCEDIDA`** en el vocabulario del núcleo (ver *Correcciones sobre A26*).

### Consecuencias

- **Implementación propia.** `golang.org/x/time/rate` implementa token bucket y deja de emplearse (ver *Corrección sobre la tabla de stack*). La implementación depende del tiempo y se prueba con `testing/synctest`.
- **Estructura particionada.** La estructura que asocia pares con contadores se accede desde todas las peticiones concurrentes. Un único cerrojo global convertiría el control en cuello de botella bajo la concurrencia que A7 mide. Se particiona en fragmentos con cerrojo propio.
- **Recarga del snapshot.** La cuota vigente se compara en cada petición; una recarga que modifica una cuota rige desde la petición siguiente sin actualizar contadores.
- **Desalojo.** Un par sin uso durante dos ventanas completas tiene ambos contadores en cero, estado idéntico al de un par recién creado. Se elimina a los **dos minutos** de inactividad sin alterar el comportamiento.
- **Observabilidad.** El contador de rechazos de A29 registra `alcance` según se haya aplicado la cuota del servicio o la del par. El consumidor figura en `peticion_completada` con `codigo` `CUOTA_EXCEDIDA`.
- **Esquema.** La cuota es un único valor numérico por minuto. No se requiere columna de ráfaga.

### Limitaciones declaradas

- **Peticiones sin credencial válida no atraviesan el control**, dado que no existe consumidor al cual atribuirlas. Un tercero sin token puede generar carga sobre la validación de tokens. Un límite por IP previo a la autenticación queda **fuera del alcance** y se asigna a la capa de red.
- **La cuota no es exacta entre réplicas.**

### Evolución

**Estado compartido en Redis**, con dos claves por par, incremento atómico y vencimiento automático. La semántica del contador aproximado se conserva sin cambios.

---

## A35 · Propagación de identidad hacia el runtime ✅

### Enunciado

El gateway define un **vocabulario cerrado de origen** para los parámetros `CONTEXTO`. El **nombre de destino** lo declara cada servicio mediante el mapeo existente de `sing_servicios_parametros`. **No se exponen claims arbitrarios del token** y **el token original no se reenvía** al runtime.

### Contexto

El mecanismo existía mediante la fuente de parámetros `CONTEXTO`. Restaba definir qué campos de la identidad validada se propagan y bajo qué nombres. A14 ya estableció que un servicio wildcard no propaga identidad.

### Dos nombres distintos

La expresión «bajo qué nombres» comprende dos cuestiones:

| Nombre | Qué es | Quién lo define |
|---|---|---|
| **De origen** | Cómo un servicio refiere un dato del contexto al declarar un parámetro `CONTEXTO` | El gateway |
| **De destino** | Cómo recibe el runtime ese dato: clave del JSON en Oracle o cabecera en HTTP | Cada servicio, mediante `nombre_destino` y `destino_parametro` |

El gateway no impone nombres al runtime, lo cual es coherente con el principio de delegación: un procedimiento existente que espera un parámetro con un nombre propio lo continúa recibiendo con ese nombre.

### Niveles de identidad

| Nivel | Qué es | Origen | Garantía |
|---|---|---|---|
| **Consumidor** | La aplicación que invoca | Fila de `sing_clientes`, resuelta por el gateway (A11, A12, A37) | Siempre presente en una petición autenticada |
| **Sujeto del token** | Lo que el emisor declaró en los claims | Claim `sub` firmado | Depende del emisor |

El primero lo **resuelve** el gateway; el segundo solo lo **transporta**. El gateway garantiza que el emisor firmó el claim, no su significado.

### Vocabulario de origen

| Nombre de origen | Contenido | Siempre presente |
|---|---|---|
| `consumidor.id` | Identificador interno del consumidor en `sing_clientes` | Sí |
| `consumidor.nombre` | Nombre del consumidor | Sí |
| `peticion.id` | `request_id` | Sí |
| `peticion.ip` | IP de origen, resuelta según proxies confiables | Sí |
| `peticion.instante` | Instante de recepción, reloj de pared | Sí |
| `token.sub` | Claim `sub` del token | No |

### Justificación del vocabulario cerrado

**1. Validación al publicar.** Un servicio que declara un nombre inexistente se rechaza en el ABM y no falla en la primera petición.

**2. Desacople respecto de la forma del token.** Si un servicio pudiera leer cualquier claim, un cambio del emisor en la estructura de sus tokens rompería servicios sin que el gateway lo detectara. Con vocabulario cerrado, ese cambio se absorbe en un único punto del core. Un claim nuevo se incorpora ampliando el vocabulario.

**3. Suficiencia verificada.** api-helios recibe actualmente la identidad del usuario final, y el vocabulario definido cubre la información requerida.

### Reglas de seguridad

**1. Un valor de `CONTEXTO` no puede ser sobrescrito por el consumidor.** Si un servicio HTTP propaga un dato de contexto como cabecera, el gateway **elimina toda cabecera entrante con ese mismo nombre** antes de construir la petición al upstream. De lo contrario, un consumidor podría suplantar a otro frente al upstream. La colisión de destinos dentro del JSON ya la impide `uq_param_destino`; la de cabeceras entrantes requiere esta regla.

**2. El token original no se reenvía.** La audiencia del token es el gateway (A25): un upstream que lo aceptara estaría aceptando tokens no emitidos para él. Un upstream comprometido obtendría además credenciales reutilizables contra el gateway hasta su expiración. Se propagan valores, no credenciales.

**3. El runtime confía en el gateway y no en el valor.** Un procedimiento que recibe `consumidor.id` no puede verificarlo. Se declara como **supuesto de despliegue**: en Oracle, el usuario de conexión del gateway es el único con permiso de ejecución sobre el wrapper; en HTTP, el upstream no es alcanzable sin atravesar el gateway. Es una cuestión de red fuera del alcance, que el informe debe enunciar.

**4. Mismo mapeo parametrizado.** Los valores de contexto se integran al JSON de `p_parametros` o a la cabecera de destino como cualquier otro parámetro, sin camino especial, y quedan comprendidos en la verificación de inyección de 2.3.5.

### Ausencia de `token.sub`

- **Parámetro obligatorio ausente:** la credencial es válida pero insuficiente para el servicio. Se responde **`403` `SIN_PERMISO`**, sin ampliar el vocabulario de A26.
- **Parámetro opcional ausente:** se **omite** del JSON o de las cabeceras; no se envía vacío. Es el mismo criterio de A32: ausente no equivale a vacío.

### Consecuencias

- **Servicios wildcard no propagan identidad**, conforme a A14 (ver *Correcciones*).
- **Diferencia respecto de la línea base a documentar.** Si api-helios toma la identidad del usuario final de una cabecera o del cuerpo enviados por la aplicación consumidora, la migración de esos servicios no debe mapearla con origen `HEADER` o `BODY`, dado que constituiría un dato controlado por quien invoca. Se mapea con `token.sub`, lo que requiere que la aplicación obtenga tokens con el usuario en `sub`. Constituye una mejora de seguridad respecto de la línea base y debe enunciarse como tal.

### Extensión documentada

**`CLIENT_IDENTIFIER` de Oracle.** Establecido por llamada, expone la identidad en la auditoría del motor y en `V$SESSION` sin que el procedimiento reciba parámetros. Se documenta como extensión por dos motivos: con pool de conexiones, una sesión que no se restablece al devolverse transfiere la identidad a la petición siguiente; y su incorporación modificaría lo que mide el experimento 1 respecto de la línea base.

---

## A36 · Despublicación de una fuente con servicios publicados ✅ (implementación diferida)

### Enunciado

Despublicar una fuente **despublica en cascada** todos sus servicios publicados, en **una única transacción**, sujeto a un esquema de **doble verificación** en el front del ABM cuya confirmación **se valida también en el backend**.

### Contexto

El comportamiento no se implementa en el prototipo porque el ABM está fuera del alcance. Se fija el criterio para que su construcción no requiera redescubrir las implicancias, del mismo modo que el versionado por fuente.

### Alternativas evaluadas

| Alternativa | Evaluación |
|---|---|
| **Rechazar** | Exige despublicar primero cada servicio. Seguro, pero laborioso ante fuentes con muchos servicios. |
| **En cascada** | **Adoptada.** El riesgo de acción masiva inadvertida se resuelve con la doble verificación. |
| **Servicios huérfanos** | **Descartada.** Los servicios responderían `503` `FUENTE_NO_DISPONIBLE`, código que A21 reserva para una fuente existente e indisponible y que A16 imputa a la fuente. Contaminaría la tasa de error de Release 3 con errores de configuración, e induciría a los consumidores a reintentar indefinidamente. |

### Condiciones

**1. La confirmación se valida en el backend.** Si la operación del ABM pudiera invocarse de forma directa, una llamada ajena a la interfaz despublicaría en cascada sin verificación. La operación recibe como parámetro **la lista de servicios cuya despublicación se confirmó** y se rechaza si no coincide con la lista vigente.

Esto resuelve además una condición de carrera: entre la presentación de la lista al usuario y su confirmación, otro usuario puede publicar un servicio nuevo sobre la misma fuente. Sin esta validación se despublicaría un servicio no confirmado.

**2. Transacción única.** La fuente y sus servicios se despublican conjuntamente o no se despublica ninguno. Un estado intermedio reproduciría los servicios huérfanos.

**3. Defensa secundaria al construir el snapshot.** Un servicio publicado que referencia una fuente no publicada provoca el rechazo de la recarga, que continúa sirviendo el snapshot anterior y se registra en `recarga_snapshot` con `motivo_rechazo`. Es el mismo patrón en dos niveles que la detección de ambigüedad de rutas del Bloque A.

### Transición en el gateway

No se requieren mecanismos nuevos:

- **Las peticiones en curso** concluyen con el snapshot anterior y su conector, por reemplazo atómico y drenaje (A24).
- **El contador de recuperación de A21**, que pertenece a la fuente, se elimina en la construcción del snapshot siguiente.
- **Los contadores de rate limiting** de los servicios despublicados se desalojan a los dos minutos (A34).
- **Las rutas desaparecen del árbol**, y una petición posterior recibe `404` `RUTA_INEXISTENTE`, que es correcto: el servicio ya no existe.

### Mitigación recomendada 🟡

Dado que el versionado con reversión está diferido, republicar implica hacerlo servicio por servicio. Se recomienda **marcar los servicios despublicados por cascada con la fuente que la originó**, de modo que al republicar la fuente el ABM ofrezca restaurarlos conjuntamente. Requiere una columna y no el versionado completo.

---

## A37 · Audiencia esperada y claim identificador del consumidor ✅

### Enunciado

El valor de `aud` es un **identificador lógico por entorno** y no una URL. El consumidor se identifica por el claim **`client_id`**; el claim `sub` queda reservado para el usuario final conforme a A35. La columna `claim_identificador` de `sing_clientes` se conserva por fila, con `client_id` como valor por defecto.

### Contexto

A25 estableció que la audiencia es un valor fijo del core, sin definir cuál. A11 resolvió la identidad mediante `claim_identificador` y `claim_valor`, sin fijar el nombre del claim.

### Justificación: audiencia

**1. Distinta por entorno.** Si el emisor central es compartido entre entornos, un token emitido para pruebas sería aceptado en producción bajo una audiencia única. Con audiencias como `singularity-gateway-prod` y `singularity-gateway-test`, se rechaza. Si el emisor ya está separado por entorno, la medida no tiene costo y cubre un eventual cambio.

**2. Identificador lógico y no URL.** Una URL cambia al trasladar el despliegue de dominio y obligaría a reconfigurar la audiencia de todos los consumidores en el emisor.

### Justificación: claim identificador

RFC 9068, perfil JWT para tokens de acceso, define `client_id` como el claim que identifica a la aplicación, y establece que `sub` identifica a la aplicación cuando no existe usuario y al usuario cuando existe. Identificar al consumidor por `sub` haría que un mismo claim significara dos cosas según el tipo de token. A35 ya asignó `sub` al usuario final; `client_id` mantiene separadas ambas identidades.

### Consecuencias

- `claim_identificador` se conserva por fila, con el mismo criterio con que A12 conservó `emisor`: admite un segundo emisor con otra convención sin migración de esquema.
- Debe verificarse que el emisor actual incluya `client_id`; algunos proveedores emplean `azp` con el mismo propósito (ver *Verificaciones de implementación*).

---

## A38 · Reintentos de invocación hacia fuentes HTTP ✅

### Enunciado

El conector HTTP **reintenta únicamente ante fallas ocurridas antes de escribir la petición**, con **un único reintento**, **dentro del deadline** de la petición, contabilizado dentro de **`adquisicion_conexion`**. El campo **`intentos`** se registra **siempre** en `peticion_completada` cuando intervino un conector.

### Contexto

A21 define reintentos de **recuperación de fuente**. Los valores por defecto de A25–A27 establecieron que los reintentos de invocación son de otra naturaleza y que reemitir solicitudes hacia un runtime en dificultad multiplica su carga. El contexto de la petición reservaba desde el Bloque A el campo de número de intento.

### Restricciones que determinan la decisión

**1. Reintentar después del envío rompe A28.** Una petición enviada, fallida y reenviada produce dos intervalos de runtime; `t_pre_runtime` y `t_post_runtime` dejan de constituir un par único, del mismo modo que en el análisis de resultados incrementales de A19.

**2. Reintentar después del envío puede duplicar efectos.** Si el upstream recibió y procesó una petición cuya respuesta se perdió, reenviarla ejecuta la operación dos veces. El gateway desconoce si la operación es idempotente.

### Regla

Una falla al establecer la conexión o al negociar TLS implica que el upstream no recibió nada: reintentar es seguro para cualquier método. Como no existió intervalo de runtime, el reintento queda comprendido en `adquisicion_conexion` sin alterar A28.

| Situación | Reintento |
|---|---|
| Falla de conexión o de TLS, antes de escribir la petición | **Sí**, una vez, si resta tiempo hasta el deadline |
| Respuesta `5xx` | No |
| Plazo agotado | No |
| Conexión interrumpida después de escribir la petición | No |

### Registro de intentos

**`intentos` en `peticion_completada`, siempre presente cuando intervino conector.** Valor `1` sin reintento, `2` con reintento. Se prefiere un conteo antes que un indicador binario porque refleja lo ocurrido y se conserva sin cambio de tipo si se habilita la extensión de reintentos posteriores al envío.

Es coherente con A32: toda petición que alcanzó el conector tuvo al menos un intento, de modo que `1` es un valor real y no una medición ausente. El campo **se omite** cuando no intervino conector —respuestas `401`, `403`, `404` y `429`—, igual que `duracion_adquisicion_ns`.

**No se emplea como etiqueta de histograma**, dado que duplicaría las series (A29). Se expone el contador **`gateway.reintentos`** por `fuente_id` y `resultado`. Se etiqueta por fuente porque una falla de conexión es propiedad del upstream; su incremento suele anticipar la transición de una fuente HTTP a `NO_DISPONIBLE`.

**En la traza**, `intentos` es atributo del span `adquisicion_conexion`.

### Consecuencias

- **Reintentos automáticos de `net/http` incluidos en el conteo.** El `Transport` de `net/http` reintenta por cuenta propia en ciertos casos, como una conexión reutilizada cerrada por el servidor. Mediante `httptrace` se detecta más de un intento de conexión dentro de una misma petición, y debe reflejarse en `intentos` y en las marcas. De lo contrario, el campo resultaría inexacto precisamente en el caso que registra.
- **Tratamiento en Release 3.** Las peticiones con `intentos` mayor a 1 se reportan por separado: su adquisición incluye una conexión fallida, y mezclarlas inflaría la espera de conexión con fallas de red que no constituyen contención.
- **El valor de 5 reintentos de A21 no se aplica a este mecanismo.**

### Extensión documentada

**Reintentos posteriores al envío para métodos idempotentes**, configurables por servicio.

---

## A39 · Driver Oracle: `godror` ✅
 
### Enunciado
 
El conector Oracle se implementa sobre **`godror`**, driver `database/sql` construido sobre **ODPI-C**, la capa de acceso de Oracle. La decisión se adopta **por criterio de madurez de la vía de acceso**, sin spike comparativo. Se asumen como contrapartida la compilación con **cgo**, la dependencia de **Oracle Instant Client** en tiempo de ejecución y el mayor tamaño de imagen. `go-ora` queda documentado como **alternativa evaluada**.
 
### Contexto
 
§1.4 y §2.2 dejaron el driver abierto, sujeto a un spike de una semana sobre los procedimientos más representativos de api-helios. A3 redujo posteriormente la superficie que el conector necesita a tipos nativos: `VARCHAR2` y `CLOB` de entrada, `NUMBER` y dos `CLOB` de salida, sin object types. Con esa reducción, el spike dejó de ser determinante para la **viabilidad** del lenguaje —ambos drivers soportan parámetros OUT con CLOB— y quedó acotado a diferencias de **rendimiento y correctitud en el manejo de LOB**, pooling y opciones de conexión.
 
### Alternativas evaluadas
 
| Alternativa | Implicancia |
|---|---|
| **(a) `godror`** | Acceso mediante ODPI-C y las bibliotecas cliente de Oracle. Requiere `CGO_ENABLED=1`, compilador C e Instant Client en runtime. Imagen con base glibc e Instant Client. |
| **(b) `go-ora`** | Protocolo TNS reimplementado en Go puro. Binario estático, imagen mínima. Manejo de LOB, pooling y errores del motor resueltos por una implementación independiente, con un mantenedor principal. |
| **(c) Decidir mediante spike** | Evidencia empírica comparativa. Requiere acceso y tiempo de Release 1 que no están disponibles para esta tarea. |
 
### Justificación
 
**1. El camino crítico del contrato es el manejo de LOB.** A3 transporta la respuesta completa en `p_respuesta`, y A28 prevé respuestas de varios megabytes en el perfil de consulta de conjunto. La materialización de CLOB forma parte de «gateway propio» en el corte de A28, de modo que su eficiencia incide directamente en la métrica que el trabajo defiende. Se prioriza la vía cuyo manejo de LOB descansa en las bibliotecas cliente de Oracle.
 
**2. Delegación coherente con el principio del modelo.** El gateway delega en el runtime nativo la ejecución y el modelado de la respuesta (A2). Delegar el acceso al motor en la capa cliente del propio fabricante es consistente con ese principio: el conector no asume la responsabilidad de reimplementar el protocolo de la fuente.
 
**3. Cobertura de las opciones de conexión de producción.** Las opciones que admite OCI —cadenas Easy Connect, descriptores completos, TLS, wallet y cifrado nativo de red— quedan disponibles sin depender de su reimplementación. Esto reduce el riesgo de que la configuración de la base de api-helios resulte incompatible con el conector.
 
**4. El riesgo del cambio queda contenido.** El driver reside exclusivamente dentro de `connector/oracle` (§2.2, mitigación 3). Una eventual migración a `go-ora` no afecta al núcleo ni al contrato de ejecución.
 
### Descarte de la alternativa (b)
 
Su ventaja principal —binario estático e imagen mínima— es real y se registra como costo asumido. No se descarta por inviabilidad técnica, sino porque la ventaja operativa no compensa trasladar el manejo de LOB, del que depende el camino crítico, a una implementación independiente sin evidencia comparativa que lo respalde.
 
### Consecuencias
 
- **Compilación.** `CGO_ENABLED=1` y compilador C en la etapa de build. La compilación cruzada no se contempla; el binario se construye para la plataforma de destino.
- **Imagen.** Dockerfile multi-stage: etapa de build con Go y gcc; etapa de runtime con base glibc mínima e **Instant Client Basic Light**, suficiente con juego de caracteres `AL32UTF8`. Se descartan `scratch`, `distroless/static` y bases musl.
- **Integración continua.** Los tests unitarios del núcleo no requieren Instant Client, siempre que `godror` permanezca aislado en `connector/oracle`. El job de integración del conector sí lo requiere.
- **Costo de infraestructura (2.1.1).** El tamaño de imagen se registra con el valor medido al construirla, en reemplazo del estimado de §2.2. Se presenta como contrapartida explícita de esta decisión.
- **Pool de conexiones.** `godror` puede operar con el pool de sesiones de ODPI-C además del pool de `database/sql`. Debe fijarse cuál gobierna la ocupación, porque de ello depende la lectura de saturación (2.3.2.b) y el experimento 2 de A7.
- **A1 · Plan B.** .NET 9 deja de estar condicionado al resultado de un spike y se conserva únicamente como alternativa documentada.
- **Verificaciones trasladadas.** Lo que el spike debía cubrir se incorpora al test de integración del conector Oracle previsto en el plan de pruebas de Release 1 (ver *Verificaciones de implementación*).
### Verificaciones de implementación
 
| Verificación | Motivo | Origen |
|---|---|---|
| CLOB de salida de 1, 5 y 10 MB, enlazados como cadena: latencia p50/p95 y cantidad de viajes de red | Su materialización integra «gateway propio» en el corte de A28 | A3, A28 |
| CLOB de entrada mayores a 32 KB y contenido UTF-8 multibyte en ambos sentidos | Ausencia de truncamiento o corrupción de caracteres | A3, A15 |
| Extracción del texto de excepciones `ORA-20000..20999` y recorte del prefijo | Población de `detalles` sin exponer el número de excepción | A26 |
| Qué pool gobierna la ocupación (`database/sql` u ODPI-C) y que `db.Stats()` la refleje | Lectura de saturación y experimento 2 | A7, 2.3.2.b |
| Compatibilidad con la configuración de conexión de la base de producción (TLS, wallet, cifrado nativo) | Viabilidad del conector contra el entorno real | A22 |
 
### Extensión documentada
 
**Comparación empírica `godror` / `go-ora`** sobre el wrapper de A3, con foco en CLOB grandes, pooling y tamaño de artefacto. Se registra como trabajo futuro: su resultado aportaría evidencia sobre la madurez del ecosistema Go para Oracle sin afectar al modelo arquitectónico.
 
---

## A40 · Validación y conversión de parámetros de entrada ✅

### Enunciado

La **validación y conversión de los parámetros de entrada se ejecuta en el núcleo**, antes de la delegación. El catálogo de `tipo_dato` es **cerrado**: `CADENA`, `ENTERO`, `DECIMAL`, `BOOLEANO`, `FECHA`, `FECHA_HORA` y `JSON`. Un parámetro de origen `BODY` toma **el cuerpo completo, sin extracción de campos**, y se declara con `tipo_dato = 'JSON'`. Los parámetros presentes en la petición y no declarados en el catálogo **se ignoran**. El incumplimiento produce **`400` con `codigo` `PARAMETRO_INVALIDO`**, símbolo que se incorpora al vocabulario del núcleo.

### Contexto

Los Bloques A y D dejaron establecido que el objeto resuelto arrastra el mapeo de entrada y que el core entrega al conector los parámetros ya convertidos según `tipo_dato` (A15), sin definir el catálogo de tipos, las reglas de obligatoriedad y valor por defecto, el direccionamiento dentro del cuerpo ni el código de error correspondiente. Era el residual declarado del Bloque D y el bloqueante §13.2.4.

### Ubicación de la validación

Se ejecuta en el **núcleo**, con anterioridad a invocar al conector. El fundamento es el de A18: es una invariante del gateway y no un comportamiento por fuente. Si cada conector validara por su cuenta, una implementación que lo omitiera —presente o futura— abriría el hueco precisamente en la superficie que las pruebas de validación de parámetros e inyección de 2.3.5 buscan cubrir, sin que ello resultara evidente.

Que ocurra antes de la delegación tiene una consecuencia deseable sobre la medición: un rechazo por parámetro inválido **no consume conexión del pool ni genera span de runtime**, del mismo modo que el rechazo por saturación de A27. Queda íntegramente imputado a gateway propio, que es donde corresponde.

### Catálogo de `tipo_dato`

| `tipo_dato` | Representación admitida en la petición | Cómo viaja al conector |
|---|---|---|
| `CADENA` | Texto | `string` |
| `ENTERO` | Entero con signo, 64 bits | `int64` |
| `DECIMAL` | Numérico decimal | **Cadena**, no punto flotante (ver más abajo) |
| `BOOLEANO` | `true` / `false` | `bool` |
| `FECHA` | `AAAA-MM-DD` | Fecha sin hora |
| `FECHA_HORA` | RFC 3339 con desplazamiento obligatorio | Instante con zona |
| `JSON` | Documento JSON completo | Sub-documento sin reserializar |

**`DECIMAL` se transporta como cadena.** Un decimal convertido a punto flotante de doble precisión pierde dígitos antes de llegar al motor, y el destino habitual es `NUMBER` de Oracle, que admite 38 dígitos significativos. La pérdida sería silenciosa y el gateway estaría alterando el dato que dice no interpretar.

**El desplazamiento horario es obligatorio en `FECHA_HORA`.** Sin él, la conversión depende de la zona del proceso, que no es la misma en el contenedor, en la estación de desarrollo y en la base.

**El catálogo es cerrado y se materializa como restricción en el esquema**, no como convención de la capa de administración: un tipo no previsto debe rechazarse en el alta, incluso ante inserción directa por SQL.

### Origen `BODY`: cuerpo completo, sin extracción

Un servicio declara **a lo sumo un parámetro de origen `BODY`**, con `tipo_dato = 'JSON'`, que toma el cuerpo de la petición tal como llegó. **No se admite el direccionamiento de campos dentro del cuerpo**, ni plano ni por expresión de ruta.

**Fundamento principal: evitar un ciclo de conversiones sin propósito.** El wrapper de A3 recibe los parámetros como documento JSON en CLOB. Extraer campos del cuerpo en el núcleo implicaría parsear el documento, desarmarlo, volver a serializar sus partes dentro del JSON de parámetros y que el PL/SQL lo parseara otra vez. Cuatro conversiones sobre el mismo documento, de las cuales tres son evitables, y cuyo costo se imputa íntegramente a gateway propio en el corte de A28.

**Fundamento derivado: simetría del tratamiento del cuerpo.** El gateway no interpreta el cuerpo de la respuesta (A5) y tampoco reparte el de la petición. Se sostiene la misma afirmación en ambos sentidos, lo que fortalece el argumento de delegación en lugar de obligar a explicar una asimetría.

**El conector embebe el cuerpo como sub-documento, sin reserializarlo.** Viaja como fragmento JSON ya formado dentro del documento de parámetros. La forma concreta de ese documento corresponde al contrato del conector Oracle (§13.2.5).

**Restricción heredada.** Un servicio wildcard no declara parámetros de origen `BODY`: solo admite `CONSTANTE` (A14). La compatibilidad con el consumo único del cuerpo se mantiene sin cambios.

### Verificación de buena formación del cuerpo

Cuando el servicio declara un parámetro de origen `BODY`, el núcleo **verifica que el cuerpo sea JSON bien formado antes de delegar**. La verificación es de buena formación, no de estructura: no se valida esquema, ni tipos de campos, ni presencia de claves.

**Fundamento.** Sin esta verificación, un cuerpo mal formado produce una excepción al parsearlo dentro del motor. Si esa excepción cae fuera del rango reservado de la aplicación, el gateway responde `502` (A26) y atribuye a la fuente un error que es del cliente. A16 estableció que la tasa de error `5xx` debe resultar interpretable sin ambigüedad; sobre más de cien servicios, esa atribución equivocada no sería marginal.

**Costo asumido y cómo se acota.** La verificación obliga a leer el cuerpo completo en memoria y recorrerlo, y ese costo se imputa a gateway propio, que es la magnitud del criterio de aceptación. Se acota de dos maneras: se emplea un recorrido de validación que no construye estructuras intermedias —no una deserialización a mapa—, y rige el límite de tamaño máximo de cuerpo del servidor, que debe fijarse junto con el resto de los límites del borde HTTP. La verificación **no se ejecuta cuando el servicio no declara parámetro de cuerpo**.

**`Content-Type`.** Se exige `application/json` cuando el servicio declara parámetro de origen `BODY`. Otro valor produce `400` con `PARAMETRO_INVALIDO`. `multipart/form-data` permanece fuera de alcance, conforme a lo ya establecido.

### Obligatoriedad y valor por defecto

| Situación | Resultado |
|---|---|
| El parámetro llega y convierte | Se emplea el valor convertido |
| El parámetro llega y no convierte al `tipo_dato` | `400` `PARAMETRO_INVALIDO` |
| No llega y declara `valor_defecto` | Se emplea el defecto, convertido con las mismas reglas |
| No llega, es obligatorio y no declara `valor_defecto` | `400` `PARAMETRO_INVALIDO` |
| No llega, no es obligatorio y no declara `valor_defecto` | El parámetro no viaja al conector |

**El `valor_defecto` se almacena como texto y se convierte al construir el snapshot**, no en cada petición. Un defecto que no convierte constituye **fallo de validación del snapshot**: conforme al Bloque A, el snapshot candidato se rechaza y se conserva el anterior. De este modo, un defecto mal declarado se detecta en la recarga y no en producción.

**Un parámetro ausente y no obligatorio no viaja**, en lugar de viajar con valor nulo. Un argumento ausente y un argumento presente con valor nulo son condiciones distintas para el runtime, y la diferencia le pertenece a él.

### Parámetros no declarados

Los parámetros presentes en la petición que no figuran en el catálogo del servicio **se descartan en silencio**. No se reenvían al runtime ni producen rechazo.

**Fundamento.** Es lo que convierte al catálogo en una allowlist efectiva: al runtime llega exactamente lo declarado, y ningún dato no previsto alcanza la fuente. Rechazar con error tendría la ventaja de advertir al consumidor sobre un cliente desactualizado, pero rompería consumidores existentes que hoy envían campos adicionales sin consecuencia, y convertiría cada agregado de campo del lado del cliente en una falla.

**Queda constancia en el log**, no en la respuesta: el evento de la petición registra la cantidad de parámetros descartados, dato que permite detectar clientes desactualizados sin exponer al consumidor qué acepta el servicio. **No se registran sus nombres ni sus valores**, que son contenido no controlado.

### Código de error y cuerpo

Se incorpora al vocabulario del núcleo (A26):

| `codigo` | Situación | HTTP |
|---|---|---|
| `PARAMETRO_INVALIDO` | Parámetro obligatorio ausente, no convertible al `tipo_dato` declarado, o cuerpo no admisible | `400` |

**Por qué un símbolo nuevo y no `FALLO_SERVICIO`.** Este último significa que el runtime falló, y en este caso el runtime nunca se invocó. Emplearlo haría indistinguibles dos condiciones de atribución opuesta: una imputable a la solicitud y anterior a la delegación, y otra imputable a la ejecución.

**No contradice el carácter cerrado del vocabulario.** A26 estableció que el vocabulario no se amplía **por conector**, porque enumera condiciones de fallo del gateway y no de las fuentes. `PARAMETRO_INVALIDO` es una condición del gateway, la produce el núcleo y es idéntica para todos los tipos de fuente. La prueba de extensibilidad de Release 3 conserva su valor: incorporar el conector LLM sigue sin ampliar el vocabulario.

**Contenido de `detalles`: el nombre del parámetro, nunca su valor.** El nombre lo declara el catálogo del propio servicio y es público para quien lo consume; no constituye detalle interno de la fuente en los términos de 2.3.5. El valor, en cambio, puede ser un dato personal, y devolverlo lo reflejaría de vuelta al cliente. Un servicio con quince parámetros sería indepurable sin el nombre.

**Un único error por petición.** Se informa el primer parámetro que falla, en el orden declarado del catálogo, y no la lista completa. Enumerar todos los incumplimientos entrega a un tercero el mapa de lo que el servicio espera de cada campo.

### Consecuencias

- **El cuerpo se consume una única vez** y, cuando existe parámetro de origen `BODY`, lo consume el núcleo. El conector recibe el documento ya leído, no el flujo. Sin parámetro de cuerpo declarado, el flujo permanece intacto para el passthrough (A15).
- **El tipo del valor entregado al conector queda acotado** a `string`, `int64`, `bool`, los tipos de fecha y el fragmento JSON. Un conector que reciba un tipo fuera de ese conjunto está ante un fallo propio de la capa de integración y responde `FALLO_INTERNO`.
- **Ajuste al esquema.** `sing_servicios_parametros` incorpora la restricción de `tipo_dato`, la marca de obligatoriedad y `valor_defecto` como texto. Se agregan reglas por trigger, en el mismo criterio que A14: a lo sumo un parámetro de origen `BODY` por servicio; un parámetro de origen `BODY` debe declarar `tipo_dato = 'JSON'`; ningún parámetro de origen `BODY` en servicios wildcard.
- **La validación del contenido del cuerpo corresponde al runtime.** El gateway verifica buena formación y nada más. Debe enunciarse explícitamente al describir las pruebas de 2.3.5: los parámetros escalares declarados se validan en el núcleo, y el contenido del documento lo valida quien lo consume.
- **Guía para quienes desarrollan servicios.** Se incorpora que el procedimiento es responsable de validar la estructura del cuerpo y de elevar sus rechazos dentro del rango `ORA-20000..20999`, para que se traduzcan a `400` y no a `502` (A26).
- **Límite de tamaño de cuerpo.** Pasa de ser un endurecimiento deseable a un requisito de esta decisión, dado que el cuerpo se lee completo en memoria para verificarlo. Se fija junto con los demás límites del servidor HTTP.

### Verificaciones de implementación

| Verificación | Motivo | Origen |
|---|---|---|
| Costo de la verificación de buena formación sobre cuerpos de 1, 5 y 10 MB | Se imputa a gateway propio, que es la magnitud del criterio de aceptación | A28, A40 |
| Cómo recibe el wrapper un valor `BOOLEANO` y un `DECIMAL` en cadena | Oracle no dispone de tipo booleano nativo en versiones anteriores a 23ai | A40 |
| Cuántos servicios de api-helios mapean campos del cuerpo a argumentos escalares | Determina el esfuerzo de migración que introduce la ausencia de extracción | A40 |
| Que api-helios acepte hoy parámetros no declarados sin rechazarlos | Confirma que descartar en silencio no altera el comportamiento observado por los consumidores actuales | A40 |

### Extensiones documentadas

- **Direccionamiento de campos dentro del cuerpo**, mediante JSON Pointer (RFC 6901), para fuentes HTTP que requieran repartir un valor del cuerpo hacia la cadena de consulta, una cabecera o el path del upstream. Se descarta en el prototipo por ausencia de caso de uso en la línea base y por la superficie sintáctica que agrega.
- **Validación de esquema del cuerpo** declarada en el catálogo, que trasladaría al gateway una verificación hoy delegada al runtime. Requeriría revisar su compatibilidad con el principio de delegación antes de adoptarse.

---

### Ajustes derivados en el documento unificado

| Ubicación | Cambio |
|---|---|
| §4, Bloque D | Retirar el residual «⏳ reglas de validación y conversión de los parámetros de entrada»: queda cerrado por A40 |
| §4, Bloque E · Vocabulario | Incorporar `PARAMETRO_INVALIDO` |
| A26 · Vocabulario del núcleo | Agregar la fila `PARAMETRO_INVALIDO` → `400` |
| A15 · Contenido de la solicitud | Precisar que un parámetro de origen `BODY` transporta el cuerpo completo y que el núcleo ya lo leyó |
| §6 · Ajustes al esquema | Incorporar restricción de `tipo_dato`, obligatoriedad, `valor_defecto` y las tres reglas por trigger |
| §8 · Verificaciones | Incorporar las cuatro verificaciones de A40 |
| §9.4 · Extensiones | Incorporar direccionamiento por JSON Pointer y validación de esquema del cuerpo |
| §13.2 · Bloqueante 4 | Cerrado por A40 |
| §13.3 · Límites del servidor | El tamaño máximo de cuerpo pasa a ser requisito de A40 |

---

## A41 · Contrato del conector Oracle sin objetos instalados en la fuente ✅

> **Revisa A3.** Se suprime el wrapper PL/SQL. Ambas formulaciones no conviven.

### Enunciado

El conector Oracle **invoca los procedimientos existentes tal como están** y no requiere instalar ningún objeto en la base de la fuente. La traducción entre el contrato de ejecución y la forma nativa de cada procedimiento —enlace de parámetros de entrada y lectura de la terna de salida— reside **dentro del conector Oracle**, no en el núcleo. El conector admite **tres formas de retorno** declaradas en la configuración del servicio: objeto, terna nativa y documento JSON en CLOB.

### Contexto: por qué se revisa A3

A3 interpuso un wrapper PL/SQL con parámetros OUT de tipos nativos porque los procedimientos de api-helios devuelven la terna como **object type**, y los object types eran el punto débil de `go-ora` y el motivo por el que `godror` obligaba a cgo. La decisión era una mitigación del riesgo de driver.

A39 fijó `godror`, con lo cual el costo de cgo ya está asumido y ODPI-C lee object types sin dificultad. El wrapper deja de resolver un problema técnico y pasa a ser únicamente un costo: un paquete instalado, versionado y desplegado en cada esquema de fuente.

| Alternativa | Implicancia |
|---|---|
| **(a) Conservar el wrapper** | Conector mínimo, sobre tipos nativos. Exige desplegar un objeto en cada fuente. La afirmación de que el gateway no modifica las fuentes queda con una excepción, y la incorporación de una fuente nueva incluye un paso dentro de una base ajena. |
| **(b) Sin wrapper** | No se instala nada. La traducción del tipo nativo vive en el conector, que es donde el modelo ubica el conocimiento específico de la fuente. Acopla el conector a la forma del tipo y a `godror`. |

### Justificación

**1. Es la afirmación fuerte del modelo.** «El conector se adapta a la fuente tal como está» sostiene mejor la hipótesis que «la fuente se adapta al conector». Con wrapper, la prueba de extensibilidad de Release 3 mediría el esfuerzo de satisfacer un contrato **más** el de desplegar un artefacto en el sistema ajeno; sin wrapper, mide solo lo primero.

**2. El acoplamiento queda contenido donde corresponde.** Depender de `godror` y de la forma del object type es conocimiento específico de la fuente, y A8 ya establece que el driver vive detrás del conector. El núcleo no incorpora nada: sigue tratando con `DescriptorFuente`, `Solicitud` y `Envelope`.

**3. Elimina una dependencia operativa del cronograma.** Con wrapper, cada fuente que se incorpore requiere una intervención en una base que el proyecto no administra, con su propio circuito de aprobación y despliegue.

### Consecuencia asumida

Un procedimiento cuya salida no se ajuste a ninguna de las tres formas admitidas **no es migrable sin modificar la fuente**. Se acepta de forma deliberada: el conjunto de formas cubre lo relevado y se amplía agregando una forma al conector, no un objeto a la base.

### Formas de retorno admitidas

Se declaran por servicio, dado que dependen del procedimiento y no de la base.

| Forma | Qué devuelve el procedimiento | Lectura |
|---|---|---|
| `OBJETO` | Un OUT de tipo objeto con los tres componentes como atributos | El conector lee los atributos por nombre |
| `TERNA` | Tres OUT nativos: `NUMBER` y dos `CLOB` | Enlace directo |
| `JSON_CLOB` | Un OUT `CLOB` con un documento que contiene los tres componentes | El conector lee el documento; el cuerpo se extrae **sin reserializar** |

**Los nombres de atributos y de claves se declaran en `detalles_conexion` de la fuente**, con valores por defecto. La convención suele ser uniforme dentro de una misma base, y ubicarla en la fuente evita repetirla en cada servicio.

**En `JSON_CLOB`, el cuerpo no se deserializa.** Se toma como fragmento ya formado y se traslada al envelope, conforme a A5 y A16.

### Entrada: enlace de parámetros

**Los parámetros se enlazan por nombre, no por posición.** El `nombre_destino` de cada parámetro (A15) es el nombre del argumento del procedimiento. El enlace posicional obligaría a declarar el orden exacto en el catálogo y rompería ante el agregado de un argumento opcional en la fuente.

**El parámetro de origen `BODY` se enlaza como `CLOB`** con el cuerpo tal como llegó (A40). No se arma ningún documento envolvente para los parámetros escalares: cada uno viaja a su argumento.

**Documento con secciones.** Cuando un procedimiento recibe todos sus datos como un único argumento `CLOB` en lugar de argumentos nombrados, el conector construye:

```json
{
  "parametros": { "p_cedula": "1234567", "p_monto": "150000.50" },
  "cuerpo": { "items": [] }
}
```

Sin metadatos: la identidad viaja exclusivamente como parámetros declarados de origen `CONTEXTO` (A35), y abrir un segundo canal la duplicaría. Un parámetro ausente y no obligatorio **no aparece** como clave (A40). `DECIMAL` y las fechas viajan como cadena.

### Identificación de la operación y superficie de inyección

`operacion` contiene el identificador PL/SQL calificado del procedimiento —esquema, paquete y nombre—. El conector construye un bloque anónimo con enlaces para todos los valores; **ningún valor de parámetro se concatena al texto de la sentencia**.

El identificador de la operación sí se concatena, dado que un nombre de objeto no es enlazable. Por lo tanto:

- El conector **valida el identificador contra un patrón estricto** antes de construir el bloque: hasta tres componentes separados por punto, cada uno un identificador PL/SQL válido. Un valor que no lo cumpla es fallo de inicialización del servicio, no un error en tiempo de petición.
- La misma restricción se materializa **por trigger en el catálogo**, con el criterio de A14: no depende de la corrección del ABM ni es eludible por inserción directa.

Este punto debe enunciarse explícitamente al describir las pruebas de inyección de 2.3.5: es la única porción del texto de la sentencia que no proviene de un enlace, y está acotada por dos controles independientes.

### Verificación del nivel declarado (A20)

Sin wrapper no existe operación reservada. El **método de prueba se declara en `detalles_conexion`** y nombra una **operación existente de la propia fuente**, que debe ser idempotente y sin efectos. Si la fuente no declara ninguna, la fuente queda en `NO_VALIDADO`, que ya es un estado de servicio previsto.

Es la consecuencia directa de no instalar nada: la verificación del nivel declarado depende de que la fuente ya ofrezca algo verificable. El nivel base —sesión efectiva contra el motor— no cambia.

### Traducción de errores

`TraducirError` mapea contra el vocabulario cerrado de A26, sin introducir símbolos propios.

| Condición nativa | `codigo` | HTTP | `detalles` |
|---|---|---|---|
| Excepción en rango `ORA-20000..20999` | `FALLO_SERVICIO` | `400` | Texto de la excepción, recortado su prefijo |
| Cualquier otra excepción del motor | `FALLO_SERVICIO` | `502` | No se propaga; queda en el log |
| Vencimiento del plazo, cancelación del contexto, `ORA-01013` | `TIEMPO_AGOTADO` | `504` | — |
| Cola de espera del pool excedida (A27) | `SATURACION` | `503` | — |
| Falla de conexión, escucha o red al adquirir | `FUENTE_NO_DISPONIBLE` | `503` | — |
| Falla de red durante la ejecución | `FALLO_SERVICIO` | `502` | — |
| Tipo de parámetro no contemplado, configuración ilegible | `FALLO_INTERNO` | `500` | — |

**El recorte del prefijo es responsabilidad del conector**, para que `detalles` no exponga el número de excepción (A26).

**Transición de estado ante fallas de conexión.** Una falla de conexión en una petición **no marca la fuente como `NO_DISPONIBLE` de inmediato**: se requieren tres fallas consecutivas de adquisición. Una falla aislada suele ser una conexión del pool caída que el propio pool descarta, y degradar la fuente entera por ese caso produciría falsos positivos y ruido en las métricas de estado de A21. Las fallas de **ejecución** nunca alteran el estado de la fuente: el motor respondió.

### Esquema de `detalles_conexion` para fuentes Oracle

Opaco para el núcleo (A22). Solo los datos de conexión son obligatorios; el resto toma valores por defecto del core.

```json
{
  "conexion": {
    "cadena": "host:1521/servicio",
    "usuario": "SINGULARITY",
    "clave": { "$secreto": "ORACLE_HELIOS_CLAVE" }
  },
  "pool": {
    "max_abiertas": 20,
    "max_ociosas": 5,
    "vida_maxima_s": 900,
    "factor_cola": 2
  },
  "retorno": {
    "tipo_objeto": "HELIOS.T_RESPUESTA",
    "atributo_codigo": "CODIGO_HTTP",
    "atributo_cabeceras": "CABECERAS",
    "atributo_respuesta": "RESPUESTA"
  },
  "verificacion": {
    "operacion": "HELIOS.PKG_SALUD.ESTADO",
    "forma_retorno": "OBJETO",
    "tiempo_maximo_s": 5
  },
  "recuperacion": { "intervalo_s": 30, "intentos_maximos": 10 },
  "modo_invocacion": "legacy_dispatch"
}
```

### Modo de invocación declarado por fuente

`modo_invocacion` es propiedad de la fuente y no del servicio. Consecuencias:

- **El experimento 2 requiere dos filas de fuente sobre la misma base**, una en cada modo. Cada brazo tiene su propio pool, lo que aísla mejor la medición: la contención de un brazo no alcanza al otro.
- **La migración incremental se conserva** moviendo el `fuente_id` de cada servicio de una fila a la otra. La granularidad por servicio de A6 se obtiene por esa vía y no por una columna adicional.
- **Durante la migración conviven dos pools contra la misma base**, lo que debe contemplarse al dimensionar sesiones y al leer las métricas de adquisición, que se etiquetan por `fuente_id` (A29).

### Consecuencias

- **A3 queda sustituida.** Las menciones al wrapper en §1.3, §2.2 y en el resto del documento se reemplazan por esta decisión.
- **El conector Oracle crece en código**, y ese crecimiento es un dato de la evaluación, no un costo oculto: es lo que cuesta adaptarse a una fuente sin modificarla.
- **La materialización del object type se imputa a gateway propio** (A28), del mismo modo que la de los CLOB.
- **`forma_retorno` se incorpora al esquema** como columna del servicio, con restricción sobre los tres valores admitidos.
- **La guía para quienes desarrollan servicios** deja de pedir un wrapper y pasa a documentar: elevar los rechazos en el rango `ORA-20000..20999`, validar la estructura del cuerpo, y ofrecer una operación idempotente para el método de prueba.

### Verificaciones de implementación

| Verificación | Motivo | Origen |
|---|---|---|
| Lectura del object type con `godror`: atributos, nulos y CLOB dentro del objeto | Es la sustitución completa del wrapper y el camino crítico del conector | A41 |
| Costo de materializar el objeto frente a la terna nativa, con respuestas de 1, 5 y 10 MB | Se imputa a gateway propio, magnitud del criterio de aceptación | A28, A41 |
| Uniformidad del tipo de retorno entre los procedimientos de api-helios | Determina si `forma_retorno` varía por servicio o es constante por fuente | A41 |
| Existencia de una operación idempotente utilizable como método de prueba | De ella depende alcanzar `DISPONIBLE` en lugar de `NO_VALIDADO` | A20, A41 |
| Comportamiento de `godror` ante un argumento opcional agregado en la fuente, con enlace por nombre | Verifica que el enlace nominal tolere la evolución del procedimiento | A41 |

### Pendientes de dato para completar esta decisión

1. **Definición del object type**: esquema, nombre y atributos con sus tipos, y si el procedimiento lo devuelve como OUT único.
2. **Firma del punto de entrada del paquete core** para `legacy_dispatch`: nombre, parámetros y cómo recibe la ruta o el identificador del servicio.

---

### Ajustes derivados en el documento unificado

| Ubicación | Cambio |
|---|---|
| §1.3 · A3 | Reemplazar por remisión a A41: sin wrapper; el conector lee la forma nativa |
| §1.3 · A2 | Precisar que la terna se lee de la forma nativa del procedimiento, en tres variantes |
| §2.2 · Mitigaciones | Retirar el wrapper como mitigación; la mitigación vigente es que el driver vive detrás del conector |
| §4, Bloque C | `detalles_conexion` de Oracle: incorporar `retorno`, `verificacion.operacion` y `modo_invocacion` |
| §6 · Ajustes al esquema | Incorporar `forma_retorno` por servicio y el trigger de validación del identificador de operación |
| §8 · Verificaciones | Incorporar las cinco verificaciones de A41 |
| §10 · Decisiones superadas | Agregar: «wrapper PL/SQL con OUT nativos → lectura directa de la forma nativa (A41)», motivo: A39 hizo disponible el manejo de object types y el wrapper pasó a ser solo un objeto instalado en la fuente |
| §13.2 · Bloqueante 5 | Cerrado por A41, salvo los dos pendientes de dato |

---

## A42 · Borde HTTP: límites, exposición y confianza en la red ✅

### Enunciado

El gateway expone **dos listeners**: uno público, con las rutas del catálogo, y uno **administrativo en puerto separado**, no publicado, que concentra métricas, vitalidad, disponibilidad, estado por fuente y operaciones administrativas; estas últimas exigen credencial propia. **TLS termina en el balanceador** y el gateway atiende en claro dentro del segmento interno. `X-Forwarded-For` se interpreta **únicamente si el par pertenece a una lista explícita de rangos confiables**. El cuerpo entrante se limita a **10 MB**, con anulación por servicio, y la respuesta aceptada desde una fuente a **32 MB**.

### Contexto

§13.3 agrupaba cuatro definiciones de borde sin cubrir: proxies confiables, protección de los endpoints administrativos y de diagnóstico, límites del servidor HTTP y la posición de CORS y TLS. A40 convirtió el límite de cuerpo en requisito: el núcleo lee el cuerpo completo en memoria para verificar su buena formación, de modo que sin límite el consumo de memoria queda determinado por el cliente.

---

### 1. Confianza en la red y dirección de origen

**Se declara una lista explícita de rangos CIDR confiables.** Solo si la conexión proviene de uno de ellos se interpreta `X-Forwarded-For`; en caso contrario se emplea la dirección de la conexión y la cabecera se descarta.

**Algoritmo:** se recorre la cadena **de derecha a izquierda** y se toma el primer valor que no pertenece a la lista de confiables. Tomar el primer elemento por la izquierda es el error habitual: ese valor lo controla íntegramente el cliente.

**Lista vacía:** se ignora la cabecera. El comportamiento por defecto es el seguro, y no el permisivo.

**Fundamento.** La dirección de origen no es solo un dato de auditoría: `peticion.ip` es un parámetro de origen `CONTEXTO` que viaja a las fuentes (A35). Una dirección falsificable ingresaría a la lógica de negocio de sistemas ajenos, y el gateway sería el responsable de haberla avalado. Alimenta además `ip_origen` en `peticion_completada` (A32).

**`X-Forwarded-Proto`** se interpreta bajo la misma condición de confianza y es la única fuente de verdad sobre si el consumidor empleó transporte cifrado, dado que la conexión al gateway es en claro.

### 2. Terminación TLS

**TLS termina en el balanceador.** El gateway atiende en claro dentro del segmento interno.

**Consecuencias que deben enunciarse en el informe, no omitirse:**

- La verificación de transporte cifrado de 2.3.5 se satisface en el tramo consumidor–balanceador. El tramo balanceador–gateway queda dentro del perímetro y su protección es de red, no de aplicación. Debe documentarse como límite del alcance y no presentarse como cifrado extremo a extremo.
- **La línea base de api-helios debe medirse en la misma condición.** Si la línea base se midiera con terminación TLS en el propio proceso y el prototipo sin ella, la comparación de 2.3.4 atribuiría al diseño una diferencia que corresponde al manejo de TLS.
- La lista de rangos confiables del punto 1 debe contener exactamente las direcciones del balanceador. Es el único control que impide falsificar el origen, dado que el gateway ya no distingue quién se conecta por características del transporte.

### 3. Exposición de endpoints

| Listener | Contenido | Protección |
|---|---|---|
| **Público** | Rutas del catálogo | Autenticación de consumidor (A25) |
| **Administrativo** | Métricas, vitalidad, disponibilidad, estado por fuente (A21) | Puerto no publicado; sin credencial |
| **Administrativo** | Recarga forzada, operación por fuente (A23), `pprof` | Puerto no publicado **más credencial propia** |

**Por qué un listener separado y no un prefijo de ruta.** Un prefijo depende de que la publicación del puerto sea correcta y de que ninguna regla del balanceador lo exponga por error; el puerto separado hace que la exposición sea una decisión de red explícita. Evita además que una ruta administrativa pueda colisionar con un patrón del catálogo.

**Credencial solo para las operaciones mutantes.** La recarga forzada y la operación por fuente cambian el estado del proceso, y su exposición involuntaria dentro de la red permitiría a cualquier componente interno provocar recargas o desactivar fuentes. Las lecturas se dejan sin credencial para no entorpecer el raspado de métricas y las sondas del orquestador, cuyo acceso ya está acotado por la red.

**`pprof` permanece deshabilitado por defecto** y se habilita por variable de entorno. Es valioso para el análisis de Release 3, y expuesto es a la vez fuga de información y vector de denegación de servicio, dado que un perfil de larga duración consume recursos del proceso.

**Las sondas de vitalidad y disponibilidad responden distinto.** La vitalidad refleja que el proceso responde. La disponibilidad refleja que existe snapshot cargado; **no depende del estado de las fuentes**: un gateway con fuentes en `NO_DISPONIBLE` sigue sirviendo el resto del catálogo, y marcarlo como no disponible lo retiraría del balanceo por un problema ajeno.

### 4. Límites del servidor

| Límite | Valor | Fundamento |
|---|---|---|
| Cuerpo entrante | **10 MB**, con anulación por servicio | A40 lo lee completo en memoria |
| Lectura de cabeceras | **5 s** | Protección ante *slowloris*; Go no fija ninguno por defecto |
| Conexión ociosa | **60 s** | Liberación de conexiones inactivas |
| Lectura de cuerpo y escritura de respuesta | **Sin límite propio del servidor** | Se delega en el plazo por solicitud (ver abajo) |
| Respuesta aceptada desde una fuente | **32 MB** | Debe superar el perfil de consulta de conjunto de A28 |

**Los 10 MB son un techo, no un valor recomendado.** Cada petición en curso con cuerpo puede retener ese volumen en memoria; con concurrencia elevada, el producto determina el consumo del proceso. **Cada servicio debería declarar el límite acorde a su caso**, y el valor global existe para acotar lo no declarado. Esta relación entre límite, concurrencia y memoria del contenedor debe verificarse en las pruebas de estrés de 2.3.6, particularmente en el perfil de carga sostenida.

**Por qué no se fijan `ReadTimeout` ni `WriteTimeout`.** Ambos son absolutos desde el inicio de la conexión y no distinguen entre un cliente lento y una operación legítimamente prolongada. Con un plazo máximo por solicitud de 60 segundos ya definido y propagado por contexto hasta el driver, fijarlos crearía **dos vencimientos en competencia**, y el del servidor cortaría la escritura a mitad de la respuesta sin producir un cuerpo de error interpretable. El plazo por solicitud es el único mecanismo de vencimiento, y es el que se traduce a `TIEMPO_AGOTADO` (A26).

**Superar el límite de respuesta produce `ENVELOPE_NO_CONFORME` en `502`.** Es una respuesta que el contrato no admite, del mismo modo que un código `500` emitido por una fuente (A16, A18). El corte ocurre durante la lectura, sin materializar el excedente.

**Superar el límite de cuerpo entrante produce `413`.** Es el único punto donde el gateway responde un código fuera de lo previsto en A26, y corresponde: el rechazo ocurre antes de resolver el servicio, y `PARAMETRO_INVALIDO` describiría mal una condición de tamaño de transporte.

### 5. CORS

**El gateway no emite cabeceras CORS ni atiende peticiones *preflight*.** Los consumidores son servidor a servidor. Es coherente con A13, que ya descarta las cabeceras CORS emitidas por las fuentes: emitirlas el gateway y descartarlas de las fuentes serían criterios contradictorios sobre el mismo mecanismo.

**Punto a confirmar.** Si existiera un consumidor de navegador —una aplicación web que invoque el gateway directamente—, esta decisión debe revisarse antes de Release 2. En ese caso, las cabeceras se emitirían con origen declarado por servicio, nunca con comodín.

---

### Consecuencias

- **El binario abre dos puertos** y el despliegue debe publicar solo el público. Es un requisito de despliegue, no una recomendación.
- **La credencial administrativa** se resuelve desde el entorno o el almacén de secretos, con el mismo criterio que las credenciales de fuente (2.3.5), y nunca se registra en el log.
- **El límite por servicio se incorpora al esquema** como columna del servicio, opcional, con el global como defecto.
- **La medición de la línea base queda condicionada** por la posición de TLS, conforme al punto 2.
- **Las pruebas de 2.3.5 incorporan** la verificación de que los endpoints administrativos no son accesibles desde el listener público y de que `X-Forwarded-For` proveniente de un origen no confiable se descarta.

### Verificaciones de implementación

| Verificación | Motivo | Origen |
|---|---|---|
| Direcciones efectivas desde las que llega el tráfico del balanceador, para poblar la lista de confiables | De ella depende que `peticion.ip` no sea falsificable | A35, A42 |
| Consumo de memoria bajo carga sostenida con cuerpos cercanos al límite | El producto límite × concurrencia determina el dimensionamiento del contenedor | 2.3.6, A42 |
| Tamaño real de la mayor respuesta observada en api-helios | Confirma que 32 MB supera el perfil legítimo | A28, A42 |
| Condición de TLS bajo la que se mide la línea base | Evita atribuir al diseño una diferencia de manejo de TLS | 2.3.4, A42 |
| Existencia de consumidores de navegador en la línea base | Determina si la ausencia de CORS es sostenible | A13, A42 |

### Extensiones documentadas

- **mTLS entre balanceador y gateway**, que trasladaría la identificación del par del nivel de red al de transporte y permitiría prescindir de la lista de rangos confiables.
- **Cabeceras CORS por servicio**, si se incorporan consumidores de navegador.

---

### Ajustes derivados en el documento unificado

| Ubicación | Cambio |
|---|---|
| §4, Bloque A · Contexto de la petición | Retirar el ⏳ de proxies confiables: resuelto por A42 |
| §6 · Ajustes al esquema | Incorporar el límite de cuerpo por servicio |
| §7 · Valores por defecto | Incorporar los límites del punto 4 y el puerto administrativo |
| §8 · Verificaciones | Incorporar las cinco verificaciones de A42 |
| §9.4 · Extensiones | Incorporar mTLS y CORS por servicio |
| §13.3 · Seguridad y borde HTTP | Cerrado por A42 |
| 2.3.4 | Registrar la condición de TLS como variable controlada de la comparación |
| 2.3.5 | Incorporar la verificación de aislamiento del listener administrativo y del descarte de `X-Forwarded-For` no confiable |

---

## A43 · Snapshot persistido en disco y propagación del catálogo ✅

### Enunciado

Cada réplica escribe en disco **el snapshot ya resuelto**, con las referencias a secretos **sin resolver**, tras aceptar un snapshot válido. Ante una base de configuración no disponible al arrancar, la réplica levanta con ese archivo si **su antigüedad no supera el máximo admitido**; superado ese plazo, el arranque falla. La detección de cambios se efectúa por consulta a `sing_catalogo_version` cada **60 segundos**.

### Contexto

El Bloque A estableció que un componente que fronta más de cien servicios debe levantar con el último snapshot bueno en lugar de arrancar en falla, sin definir formato, ubicación, momento de escritura, verificación de integridad ni interacción con la inicialización de conectores. Era el residual de §13.3 con mayor alcance, dado que afecta el arranque.

---

### 1. Contenido del archivo

Se persiste **el snapshot resuelto**: el catálogo ya indexado por método y patrón, con los objetos de servicio, sus parámetros, las fuentes y los consumidores, en la forma en que el núcleo los consume.

**Las referencias a secretos se escriben sin resolver.** En disco queda `{"$secreto":"NOMBRE"}`, y la resolución contra el entorno o el almacén ocurre **en cada arranque y en cada intento de inicialización**, conforme a A22. Persistir un valor resuelto contradiría de forma directa la verificación de gestión de credenciales de 2.3.5 y convertiría un volumen en un depósito de secretos.

**No se persiste estado de ejecución**: ni el estado operativo de las fuentes (A21), que se determina inicializando, ni los contadores de cuota (A34), que son locales a la réplica y de ventana de un minuto.

**Encabezado del archivo:**

| Campo | Para qué |
|---|---|
| `version_formato` | Un binario que no reconoce el formato descarta el archivo en lugar de interpretarlo mal |
| `version_catalogo` | Valor de `sing_catalogo_version` con el que se construyó; permite comparar al reconectar |
| `version_snapshot` | Identificador interno, para atribuir una medición a una configuración concreta |
| `generado_en` | Marca de tiempo de reloj de pared, base del control de antigüedad |
| `hash` | Resumen del cuerpo, para detectar un archivo truncado o alterado |

`generado_en` es uno de los pocos usos legítimos del reloj de pared: responde «cuándo», no «cuánto».

### 2. Momento y forma de la escritura

**Se escribe al aceptar un snapshot válido**, no en cada ciclo de polling ni al arrancar. Un snapshot candidato rechazado por validación no se persiste jamás: el archivo contiene, por construcción, únicamente configuraciones que el gateway aceptó.

**La escritura es atómica**: archivo temporal en el mismo directorio y renombrado sobre el definitivo. Una escritura directa interrumpida por un reinicio dejaría un archivo truncado, es decir, destruiría el último snapshot bueno justo en el escenario que el mecanismo intenta cubrir.

**Cada réplica escribe su propio archivo**, sin directorio compartido. Réplicas con snapshots de versiones distintas son una condición normal y transitoria; un archivo compartido introduciría contención y escrituras concurrentes sin aportar nada.

### 3. Arranque desde disco

Orden de arranque:

1. Se intenta construir el snapshot desde la base de configuración. Si responde, el archivo no interviene.
2. Si no responde, se lee el archivo. Se descarta si el formato no se reconoce, si el resumen no coincide o si **la antigüedad supera el máximo admitido**.
3. Con snapshot válido, se resuelven los secretos y **se inicializan los conectores del modo habitual** (A20): nivel base y, si la fuente lo declara, nivel declarado. El origen de la configuración no altera la verificación; una fuente que no verifique queda en `NO_DISPONIBLE` como en cualquier arranque.
4. Sin snapshot utilizable, **el arranque falla**. Es la conducta correcta: un proceso que levanta sin catálogo respondería `404` a todo el tráfico y el balanceador lo tomaría por sano.

**Máximo de antigüedad: 24 horas por defecto**, configurable. Un snapshot antiguo es configuración obsoleta servida como vigente: un consumidor deshabilitado seguiría habilitado y un servicio despublicado seguiría respondiendo. El plazo acota cuánto tiempo puede un control de seguridad quedar desactualizado.

**Anulación operativa explícita.** Una variable de entorno permite arrancar con un snapshot que excede el plazo. Existe para el incidente prolongado en el que servir configuración vieja es preferible a no servir, y su uso queda registrado como evento de arranque y visible en el endpoint de estado. La decisión es de quien opera, en el momento, y no un comportamiento por defecto.

### 4. Modo degradado

Una réplica que arrancó desde disco **sirve tráfico normalmente**, con dos diferencias: no puede recargar hasta que la base responda, y la condición es **explícita**. Se registra un evento de arranque con el origen del snapshot y su antigüedad, y el endpoint de estado del listener administrativo expone el origen —base o disco—, la versión y la antigüedad.

**La sonda de disponibilidad sigue respondiendo afirmativamente**, conforme a A42: hay snapshot cargado y el gateway atiende. Retirar la réplica del balanceo la dejaría sin tráfico exactamente cuando el mecanismo existe para que lo siga atendiendo.

**Al restablecerse la base**, el ciclo de polling reconstruye el snapshot, lo valida, lo aplica y lo persiste. El modo degradado termina sin intervención.

### 5. Propagación de cambios: 60 segundos

El polling de `sing_catalogo_version` se fija en **60 segundos**.

**Consecuencia que debe enunciarse.** Ese intervalo es la ventana de propagación en el peor caso, y alcanza también a los controles de seguridad: **una deshabilitación de consumidor (A10) puede tardar hasta un minuto** en aplicarse en todas las réplicas, igual que un cambio de cuota (A34) o una despublicación. Con varias réplicas, cada una tiene su propio ciclo, de modo que durante ese minuto pueden coexistir dos configuraciones.

**La recarga forzada de A23 es la respuesta operativa** cuando un cambio debe aplicarse de inmediato. Vive en el listener administrativo y exige credencial (A42). Que el intervalo sea de un minuto y no de cinco segundos hace que este endpoint deje de ser una comodidad y pase a ser el camino previsto para todo cambio urgente, lo que debe constar en el procedimiento de deshabilitación de un consumidor.

### 6. Ubicación y alcance real del mecanismo

El archivo vive en una ruta configurable que **debe sobrevivir al contenedor**. En un despliegue en contenedores, una réplica programada en un nodo nuevo, sin volumen, no dispone de archivo, y el mecanismo no interviene.

**Esto acota qué cubre y qué no**, y conviene enunciarlo sin adornos: cubre el reinicio del proceso y de la réplica sobre un volumen que persiste; no cubre la programación en un nodo sin ese volumen. El escenario adverso —caída de la base de configuración coincidiendo con un despliegue— queda fuera del alcance salvo que el volumen persista.

---

### Consecuencias

- **El despliegue requiere un volumen persistente por réplica.** Es requisito, no recomendación: sin él, la decisión del Bloque A queda sin efecto.
- **Un cambio de formato del snapshot invalida los archivos existentes**, que se descartan por `version_formato`. Durante un despliegue con binarios de versiones distintas, conviven archivos de ambos formatos, y cada réplica descarta el que no reconoce.
- **La resolución de secretos permanece por fuente:** si falta un secreto al arrancar, esa fuente queda en `NO_DISPONIBLE` y el resto del catálogo sirve.
- **Valores por defecto a incorporar en §7:** intervalo de polling 60 s, antigüedad máxima 24 h, ruta del archivo.
- **El procedimiento de deshabilitación de un consumidor incorpora la recarga forzada**, dado que en caso contrario la propagación puede demorar un minuto.

### Verificaciones de implementación

| Verificación | Motivo | Origen |
|---|---|---|
| Arranque con la base apagada y archivo válido: el catálogo sirve y el estado indica origen disco | Es el escenario que motiva la decisión | A43 |
| Archivo truncado a mitad de escritura: se descarta por resumen y no se interpreta parcialmente | La escritura atómica es la defensa; hay que verificarla | A43 |
| Que el archivo persistido no contenga ningún valor de secreto resuelto | Verificación de 2.3.5 sobre gestión de credenciales | A22, 2.3.5 |
| Tiempo efectivo de propagación de una deshabilitación de consumidor con varias réplicas | Determina la ventana real del control de A10 | A10, A43 |
| Persistencia del volumen ante reinicio y ante reprogramación de la réplica | Define qué escenarios cubre realmente el mecanismo | A43 |

### Extensiones documentadas

- **Notificación activa de cambios de catálogo**, que reemplazaría al polling y llevaría la propagación a segundos sin consultas periódicas. Se descarta en el prototipo por la infraestructura adicional que requiere.
- **Snapshot compartido entre réplicas**, en un almacén común, que cubriría la programación en nodos sin volumen.

---

### Ajustes derivados en el documento unificado

| Ubicación | Cambio |
|---|---|
| §4, Bloque A | Reemplazar «levantar con el último snapshot bueno persistido en disco» por remisión a A43 |
| §7 · Valores por defecto | Incorporar intervalo de polling, antigüedad máxima y ruta del archivo |
| §8 · Verificaciones | Incorporar las cinco verificaciones de A43 |
| §9.4 · Extensiones | Incorporar notificación activa y snapshot compartido |
| §13.3 · Configuración y operación | Cerrados el snapshot en disco y el intervalo de polling |
| A10 | Precisar que la ventana de propagación es el intervalo de polling y que la aplicación inmediata requiere recarga forzada |
| A42 · punto 5 (CORS) | Pasa a pendiente explícito, con las restricciones ya identificadas: el preflight llega sin credencial y debe exceptuarse del `404` por método |

---

## A44 · Claves de verificación, validaciones del catálogo, siembra y `Content-Type` de error ✅

### Enunciado

El conjunto de claves públicas de A25 se carga como **JWK Set en una variable de entorno**, se valida y se indexa al arranque. Las validaciones que el diseño había asignado al ABM se implementan **en la base mediante restricciones y triggers**, y el núcleo las **revalida al construir el snapshot** como defensa secundaria. El catálogo del prototipo se siembra con **scripts SQL versionados**. El cuerpo de error de A26 se emite como **`application/json`**.

### Contexto

§13.3 dejaba abiertos cuatro residuales de configuración y contrato visible: el formato de carga del conjunto de claves y el emisor de los entornos del prototipo, el destino de las validaciones asignadas al ABM junto con la carga del catálogo, y el `Content-Type` del cuerpo de error. Ninguno altera decisiones vigentes; los cuatro condicionan código de Release 1.

---

### 1. Conjunto de claves de verificación

**Formato: JWK Set**, en una variable de entorno, conforme al origen que A12 y A25 ya fijaron (entorno o almacén de secretos). La obtención desde un endpoint JWKS del emisor permanece fuera de alcance y documentada como extensión.

**Fundamento del formato.** A25 exige un mapa `kid → (clave, algoritmo)`. Un JWK transporta `kid` y `alg` dentro de la propia clave, de modo que el mapa se construye sin metadata paralela. Con PEM, esa correspondencia habría que transportarla aparte —en nombres de archivo o en variables adicionales— y una desincronización entre clave y algoritmo declarado degradaría silenciosamente la defensa contra la confusión de algoritmos.

**Que la variable sea visible no es un riesgo**, y conviene decirlo explícitamente: el material es público por definición y A12 ya estableció que requiere integridad y no confidencialidad. El riesgo a controlar es su **sustitución**, que es idéntico en variable o en archivo y se gobierna con los permisos del despliegue.

**Validación al arranque.** El conjunto se parsea, se valida y se indexa antes de admitir tráfico. Se **rechaza el arranque** si el documento no parsea, si no contiene ninguna clave utilizable, si alguna clave es simétrica, si declara un algoritmo fuera de los admitidos o si dos claves comparten `kid`. Un gateway que levanta con material de verificación inválido aceptaría o rechazaría tokens de forma imprevisible; es preferible que no levante.

**Las claves se leen una sola vez, al arrancar.** Ni el ciclo de polling ni la recarga forzada de A23 las recargan: ese mecanismo gobierna el catálogo, no el material criptográfico. **Una rotación exige reiniciar las réplicas**, lo cual es compatible con la rotación por solapamiento de A25, dado que la clave nueva se publica antes de usarse y ambas conviven. Debe constar en el procedimiento de rotación.

**Emisor de los entornos del prototipo.** Se emplea un **generador de tokens propio** —una utilidad que firma con la clave de prueba— junto con un JWK Set fijo versionado con las pruebas. Dado que JWKS está fuera de alcance, un proveedor completo en el entorno de desarrollo no ejercitaría ninguna integración adicional: las claves se leerían igualmente de la configuración. El generador hace reproducibles los casos adversos de 2.3.5: algoritmo `none`, firma simétrica con la clave pública como secreto, `kid` desconocido, `exp` vencido y `aud` ajeno.

### 2. Validaciones del catálogo

**Doble capa: restricciones y triggers en la base, revalidación al construir el snapshot.**

| Regla | Origen | Dónde |
|---|---|---|
| Ambigüedad de patrones de ruta | Bloque A | Índice único sobre método y patrón normalizado |
| Derivación del patrón normalizado | Bloque A | Trigger |
| Vocabulario cerrado de origen `CONTEXTO` | A35 | Restricción sobre el nombre de origen |
| A lo sumo un parámetro de cuerpo por servicio; exige tipo JSON y origen nominal nulo | A40 | Trigger |
| Convertibilidad del valor por defecto | A40 | Revalidación del snapshot (no expresable en la base) |
| Servicios wildcard: solo parámetros constantes | A14 | Trigger |
| Identificador de operación en fuentes Oracle | A41 | Trigger |
| Forma de retorno según el tipo de fuente | A41 | Trigger |
| Publicación de un servicio cuya fuente no está publicada | A21, A23 | Trigger |

**Por qué las dos capas y no una.** La base es el único punto que no se puede eludir: el ABM no existe todavía, la siembra se hace por SQL y la operación puede insertar directamente. Pero hay reglas que la base no puede expresar —la convertibilidad de un valor por defecto a su tipo declarado es la más clara, porque depende de la misma lógica de conversión que el núcleo aplica en tiempo de ejecución— y la validación del snapshot ya existe por el Bloque A. La segunda capa no duplica trabajo: **cubre lo no expresable y protege ante un catálogo alterado sin los triggers activos**, por ejemplo tras una restauración.

**Qué ocurre ante una violación detectada al construir el snapshot.** El candidato se rechaza íntegramente y se conserva el snapshot anterior, conforme al Bloque A. Se registra un evento con la regla violada y las filas implicadas, y la condición se expone en el endpoint de estado: una recarga rechazada en silencio dejaría al operador convencido de haber publicado un cambio que no está vigente.

**Al arrancar**, un catálogo que no valida se trata como base no utilizable: se recurre al snapshot persistido en disco conforme a A43, y si no hay uno válido, el arranque falla. El criterio es el mismo de A43: es preferible no levantar a servir configuración que el gateway considera inválida.

### 3. Siembra del catálogo

**Scripts SQL versionados**, aplicados con una herramienta de migraciones, separados en dos conjuntos: **esquema** —tablas, restricciones, triggers— y **semillas** por entorno. Las semillas de prueba se versionan junto con las pruebas.

**Fundamento.** Las corridas de 2.3.4 y 2.3.6 solo son comparables entre sí si el catálogo es idéntico. Un catálogo cargado a mano no es reproducible, y una diferencia de configuración entre dos corridas se confundiría con una diferencia de rendimiento. Es también lo que permite versionar el catálogo junto con el código que lo consume.

**Toda semilla concluye incrementando `sing_catalogo_version`**, para que las réplicas en ejecución detecten el cambio en el ciclo siguiente.

### 4. `Content-Type` del cuerpo de error

**`application/json`**, con la forma `codigo` / `mensaje` / `detalles` de A26.

**Por qué no `application/problem+json`.** El tipo de medio de RFC 9457 conlleva nombres de campo propios —`type`, `title`, `status`, `detail`—. Adoptarlo de verdad implicaría renombrar los campos de A26 y perder `codigo`, que es el símbolo del vocabulario cerrado y el elemento sobre el que el consumidor programa. Declarar `problem+json` conservando los nombres actuales sería peor: anunciar conformidad con una norma que no se cumple, y un cliente que la asuma leería campos ausentes.

**Se aplica a todo cuerpo de error producido por el gateway.** No alcanza a los rechazos de negocio, que viajan como envelope con cuerpo opaco y conservan el `Content-Type` declarado por la fuente (A5, A26).

**Extensión documentada:** adopción de `problem+json` con los nombres de la RFC, que corresponde evaluar si el gateway pasa a exponerse a consumidores externos a la organización.

---

### Consecuencias

- **El arranque tiene tres condiciones de fallo explícitas:** material de verificación inválido (esta decisión), ausencia de snapshot utilizable (A43) y catálogo que no valida junto con disco no utilizable.
- **La rotación de claves requiere reinicio**, e integra el procedimiento operativo junto con la recarga forzada de A23 para cambios de catálogo.
- **Los triggers se incorporan al DDL** conforme a la tabla del punto 2, y el repositorio incorpora el esquema y las semillas como migraciones versionadas.
- **El generador de tokens es artefacto de prueba**, no del gateway, y no se distribuye en la imagen.

### Verificaciones de implementación

| Verificación | Motivo | Origen |
|---|---|---|
| Límite de tamaño de variable de entorno del entorno de despliegue frente a un JWK Set durante una rotación | Un conjunto truncado impediría el arranque | A44 |
| Que el emisor real publique `kid` y `alg` en cada clave | El mapa de A25 depende de ambos | A25, A44 |
| Que las reglas de la tabla del punto 2 sean expresables como triggers en PostgreSQL | Las no expresables deben quedar únicamente en la validación del snapshot | A44 |

---

### Ajustes derivados en el documento unificado

| Ubicación | Cambio |
|---|---|
| A25 · Material de verificación | Precisar el formato JWK Set en variable de entorno, la validación al arranque y que la rotación exige reinicio |
| A26 · Formato del cuerpo de error | Incorporar `application/json` como tipo de medio |
| §6 · Ajustes al esquema | Incorporar los triggers de la tabla del punto 2 |
| §7 · Valores por defecto | Incorporar la variable del conjunto de claves |
| §8 · Verificaciones | Incorporar las tres verificaciones de A44 |
| §9.4 · Extensiones | Incorporar `problem+json` |
| §13.3 | Cerrados el emisor de identidad, las validaciones del ABM, la siembra y el `Content-Type` del cuerpo de error |

---

## 6. Ajustes al esquema de configuración

Decisiones menores resueltas durante la revisión del DER, sin categoría de decisión arquitectónica.

| Tema | Decisión |
|---|---|
| **Columna `destino_parametro`** | Se incorpora a `sing_servicios_parametros`, simétrica a `origen_parametro`, con valores `QUERY \| HEADER \| BODY \| PATH \| PARAM_DB`. Mientras `origen_parametro` indica de dónde se toma el valor, `destino_parametro` indica dónde se coloca en el runtime. Es necesaria porque `nombre_destino` por sí solo resuelve el caso de base de datos —donde el único destino posible es una clave del JSON de parámetros— pero no el de HTTP, donde un mismo parámetro puede dirigirse a la cadena de consulta, a una cabecera, al cuerpo o al path del upstream. Habilita además el mapeo cruzado: un valor recibido como cabecera del consumidor puede emitirse como parámetro de consulta hacia el upstream. Se valida por trigger que `PARAM_DB` corresponda a fuentes `oracle` o `postgres` y los restantes valores a fuentes `http`. |
| **Semántica del valor `PARAM_DB`** | Es el único valor de `destino_parametro` que no designa una ubicación sino un tipo de runtime, dado que en una fuente de base de datos existe un único destino posible. Se documenta explícitamente en la nota de la columna: *«destino del parámetro en el runtime; `PARAM_DB` designa una clave del documento JSON de parámetros de la función o procedimiento, mientras que los restantes valores designan la ubicación dentro de la petición HTTP construida hacia el upstream»*. Sin esa aclaración, la lectura del esquema induce a interpretarlo como un tipo de fuente y no como un destino. |
| **Clave primaria de `sing_servicios_parametros`** | Pasa de `(id_servicio, nombre_origen)` a **`(id_servicio, origen_parametro, nombre_origen)`**. La clave anterior impedía declarar un mismo nombre proveniente de dos orígenes distintos —por ejemplo `token` en cabecera y `token` en cuerpo, mapeados a destinos diferentes—, caso legítimo que el esquema rechazaba. El índice único `uq_param_destino` sigue cubriendo la restricción relevante: dos parámetros no pueden colisionar en la misma clave del JSON de salida. |
| **`nombre_origen` en parámetros de tipo `CONSTANTE`** | Un parámetro constante no proviene de ninguna fuente externa: su valor se declara en `valor_defecto`. En consecuencia `nombre_origen` carece de referente, pero sigue siendo obligatorio por integrar la clave primaria. **Convención:** se completa con el mismo valor que `nombre_destino`, y el core ignora el campo para ese origen. Documentar en la nota de la columna. |
| **`detalles_conexion`** | Se conserva como `json`. Es opaco para el core: solo lo lee la implementación de conector, al arranque y en cada reintento de inicialización (A21). Además de los datos de conexión y del pooling, aloja el **objeto de método de prueba** (A20) y los **parámetros de reintento** —intervalo y cantidad máxima— (A21), ambos opcionales. |
| **Configuración de pooling** | Reside dentro de `detalles_conexion` (`SetMaxOpenConns`, `SetMaxIdleConns`, `SetConnMaxLifetime`). Decisión intencional: los parámetros de pool son específicos del tipo de conector y su interpretación corresponde a la implementación, no al core. |
| **Consistencia de estados entre fuente y servicio** | Se valida por trigger: **un servicio no puede alcanzar estado `PUBLICADO` si su fuente no se encuentra `PUBLICADO`.** El comportamiento inverso se resuelve en **A36**: despublicación en cascada, en transacción única, con doble verificación validada en backend (implementación diferida con el ABM). |
| **Límite de profundidad de cola** | Dentro de `detalles_conexion`, como factor sobre el máximo de conexiones abiertas (A27). |
| **Cuota de rate limiting** | Un único valor numérico, en peticiones por minuto, por servicio y por par consumidor–servicio; sin columna de ráfaga (A34). |
| **`sing_catalogo_version.version`** | Entero monótono creciente (A31). |
| **`sing_clientes.claim_identificador`** | Se conserva por fila, con `client_id` como valor por defecto (A37). |
| 🟡 **Marca de despublicación en cascada** | Columna recomendada en servicios que registra la fuente que originó la cascada, para restaurarlos juntos al republicar (A36). |

---

## 7. Valores por defecto del core

Los parámetros por fuente (reintentos, verificación, cola) se sobrescriben en `detalles_conexion`; los marcados como no sobrescribibles son constantes del core.

| Parámetro | Valor | Origen |
|---|---|---|
| Intervalo entre reintentos de recuperación | 1 minuto | A21 |
| Cantidad máxima de reintentos de recuperación | 5 (solo recuperación de fuente) | A21 |
| Tiempo máximo de verificación por fuente | **10 segundos** | A20 |
| Plazo máximo por solicitud | **60 segundos** · determina la ventana de drenaje y el último bucket | Bloque D, A24, A30 |
| Factor de profundidad de cola | **2× el máximo de conexiones abiertas** | A27 |
| Tolerancia de reloj | **30 segundos**, no sobrescribible | A25 |
| Ventana de rate limiting | **1 minuto**, no sobrescribible | A34 |
| Desalojo de contadores de rate limiting inactivos | **2 minutos** | A34 |
| Proporción de muestreo de trazas | **10 %**, configurable | A33 |
| Reintentos de invocación HTTP | **1**, solo antes de escribir la petición | A38 |
| Truncado de `mensaje_nativo`, `cuerpo_original` y `path_intentado` | **2 KB** | A32 |
| Límites de bucket por métrica | Constantes en código, no sobrescribibles | A30 |
| Audiencia esperada | Identificador lógico por entorno | A37 |
| Claim identificador por defecto | **`client_id`** | A37 |
| Intervalo de polling de `sing_catalogo_version` | ⏳ **Sin valor fijado** (el diseño usa 15 s como ejemplo) | Bloque A |

**Sobre el tiempo máximo de verificación.** Se fija en 10 segundos y no en un valor mayor porque el establecimiento de una sesión se sitúa en el orden de las centenas de milisegundos, y A20 introdujo la inicialización en paralelo precisamente para que el arranque insuma el tiempo de la fuente más lenta. Un valor alto permitiría que una fuente que no responde ni rechaza retrasara el arranque completo.

**Sobre el plazo máximo por solicitud.** Con la corrección sobre A24, este valor determina la ventana de drenaje. En consecuencia, una recarga puede sostener **dos juegos de pools abiertos durante hasta un minuto**. El dimensionamiento que A24 ya exige —máximo de conexiones abiertas por dos por cantidad de réplicas— tiene esa duración como ventana máxima, y debe contrastarse contra el límite de sesiones de cada instancia de base de datos.

**Sobre la cantidad de reintentos.** El valor de 5 corresponde a la **recuperación de fuente** de A21. No se establece como constante universal: reintentos de otra naturaleza —por ejemplo, la reemisión de una solicitud hacia una fuente HTTP— multiplicarían la carga sobre un runtime que ya se encuentra en dificultad. El contexto de la petición ya reserva el campo de número de intento para ese caso, que queda definido en A38.

---

## 8. Verificaciones de implementación

No constituyen decisiones de diseño, pero condicionan la validez de la evaluación o la corrección de la implementación.

| Verificación | Motivo | Origen |
|---|---|---|
| Si el log final por petición de api-helios es sincrónico o asincrónico | Un appender asincrónico en la línea base frente a escritura sincrónica en el prototipo imputaría a la arquitectura un costo de registro | A32 |
| Si api-helios escribe el log antes o después de responder | Escrito antes, integra la latencia total medida en la línea base | A32 |
| Que la instrumentación de api-helios pueda marcar con el corte de A28, incluida la lectura de CLOB y la adquisición del pool | Sin corte equivalente, la comparación de Release 3 carece de validez | A28 |
| Límite de cardinalidad del SDK de OpenTelemetry, fijado explícitamente | Evitar colapso silencioso de combinaciones | A29 |
| Que `sing_catalogo_version.version` sea entero creciente | Requisito de la métrica de versión y de la detección de réplicas desincronizadas | A31 |
| Que el emisor incluya `client_id`, o si emplea `azp` | Resolución del consumidor | A37 |
| Si api-helios toma la identidad del usuario final del token o de datos enviados por la aplicación | Determina si la migración constituye una mejora de seguridad a documentar | A35 |
| Comportamiento de reintento automático del `Transport` de `net/http` | Debe reflejarse en `intentos` y en las marcas | A38 |
| Hit rate real del caché por estado de paquete del core de api-helios bajo pool de conexiones | El caché es por sesión y depende de la rotación del pool; puede rendir menos de lo supuesto en A7 | A7 |

---

## 9. Estado de temas

### 9.1. Temas resueltos (historial de la tabla *Abierto*)

| Tema | Resuelto en |
|---|---|
| Validación local vs. delegada del token | A10 |
| Algoritmos de firma admitidos, `aud` esperada, tolerancia de reloj | A25 |
| Formato del cuerpo de error expuesto al consumidor | A26 |
| Distinción entre `4xx` y `5xx` en el modelo de errores | A26 |
| Prefijo de negocio de la allowlist de cabeceras | Prefijos `X-SyN-` / `X-SingularityC-` (en A13) |
| Límite de profundidad de cola | A27 |
| Ambigüedad de la ventana de drenaje | Precisión sobre A24 |
| Corte entre tiempo de gateway y tiempo de runtime | A28 |
| Etiquetas de métricas y cardinalidad de `service_id` | A29 |
| Tipo de métrica y buckets | A30 |
| `version_snapshot` como etiqueta | A31 |
| Formato del log estructurado y campos comunes | A32 |
| Muestreo de trazas | A33 |
| Algoritmo y alcance del rate limiting | A34 |
| Propagación de identidad hacia el runtime | A35 |
| Comportamiento al despublicar una fuente con servicios publicados | A36 |
| Valor de `aud` y nombre del claim identificador | A37 |
| Reintentos de invocación hacia fuentes HTTP | A38 |
| Streaming del conector LLM | A19 |

### 9.2. Abiertos

**Según el registro de decisiones, no quedan temas de diseño abiertos para ninguno de los tres releases**; restan las verificaciones de §8. El análisis de §13 identifica, sin embargo, definiciones de implementación que ninguna decisión cubre.

### 9.3. Diferidos con criterio definido

| Tema | Estado | Nota |
|---|---|---|
| Streaming del conector LLM | ⏳ Diferido | Resuelto por A19: el contrato se delimita a resultados no incrementales y la extensión queda documentada como trabajo futuro, con el detalle de los componentes que requerirían modificación. |
| **Versionado por fuente con historial de reversión** | ⏳ Diferido | El criterio quedó definido —la unidad de publicación es la fuente, y cada publicación genera una captura del estado previo a la que se puede volver— pero su implementación se pospone. `sing_catalogo_version` **se conserva sin cambios**, con alcance global: cumple una función distinta (invalidación del snapshot entre réplicas) y un contador por fuente obligaría a cada réplica a consultar N contadores en lugar de uno. Al retomarse, considerar que el índice único de ambigüedad de rutas (`uq_servicio_ruta`) es global: revertir una fuente a una versión anterior puede colisionar con rutas publicadas entretanto por otra fuente, de modo que la reversión debe validar el catálogo completo resultante antes de aplicarse, y rechazarse íntegramente ante conflicto. |
| Implementación del ABM, incluida la despublicación en cascada de A36 y su mitigación 🟡 | ⏳ Diferido | Criterio definido en A36. |
| `multipart/form-data` | 🟡 Fuera de alcance recomendado | Arrastra streaming y BLOBs (Bloque A). |

### 9.4. Extensiones y alternativas evaluadas (trabajo futuro)

| Tema | Origen |
|---|---|
| Conectores fuera de proceso vía gRPC | A8 |
| Modelo de roles | A11 |
| Clave de verificación por consumidor / federación | A12 |
| Obtención de claves desde endpoint JWKS del emisor | A25 |
| Resultados incrementales (streaming) en el contrato | A19 |
| Indicador de fuente crítica que impide el arranque | A21 |
| Histogramas exponenciales | A30 |
| Muestreo al final de la petición (OpenTelemetry Collector) | A33 |
| Rate limiting distribuido en Redis y límite por IP previo a la autenticación | A34 |
| `CLIENT_IDENTIFIER` de Oracle | A35 |
| Reintentos posteriores al envío para métodos idempotentes | A38 |

---

## 10. Anexo — Decisiones superadas

Registro explícito de definiciones que aparecen en documentos o sesiones anteriores y **ya no están vigentes**, para evitar arrastrarlas por error.

| Decisión anterior | Reemplazo vigente | Motivo |
|---|---|---|
| Core en **Spring Boot / Java** | **Go** | §2.1 |
| Router **`chi`** | **`net/http` stdlib** (`ServeMux` con pattern matching desde 1.22) | Sumar un framework diluye el argumento de "capa delgada" que sostiene la tesis |
| Configuración en **YAML + `viper`** | **PostgreSQL como fuente de verdad + snapshot inmutable en memoria** | Con YAML, publicar un servicio exige tocar un archivo versionado y redesplegar — la misma fricción operativa que el proyecto busca reducir |
| Driver Oracle **`godror`** fijado | **Abierto, decisión por spike** (`godror` vs `go-ora`) | El trade-off cgo/tamaño de imagen vs. madurez de tipos no se puede resolver sin evidencia sobre la superficie PL/SQL real |
| Rate limiting con **`redis_rate`** desde el inicio | **`golang.org/x/time/rate`** en memoria (luego también superado, ver fila siguiente) | Redis en el hot path suma 0.5–2 ms de red a la métrica que se está midiendo |
| Redis para **invalidación por pub/sub** | **Polling de columna `version`** (adoptado) | El fallo de pub/sub es silencioso; el polling es autocorrectivo |
| Registro de conectores por **carga dinámica** | **`init()` + import en blanco + recompilación** | El paquete `plugin` de la stdlib es inutilizable en producción |
| **Plugins políglotas** / **WASM** | **Arquitectura de conectores** | Ambos colapsan en reinventar un FaaS |
| Rate limiting con **`golang.org/x/time/rate`** (token bucket) | **Implementación propia de ventana deslizante con contador aproximado**, local por réplica (A34) | El token bucket agrega un parámetro de ráfaga que el caso no requiere |
| **Roles / scopes** en el modelo de identidad y en el objeto resuelto | **Grant explícito** por par consumidor–servicio (A11), materializado como conjunto de consumidores habilitados | Ningún runtime consume roles; auditabilidad directa |
| `ORA-20000..20999` → `400` con el texto en `mensaje` | `FALLO_SERVICIO`, `400` fijo, texto en `detalles` (A26) | Separación de vocabulario del núcleo y texto de la aplicación |
| Deshabilitación de consumidor **inmediata** | Efectiva dentro de un ciclo de polling, o inmediata por recarga forzada | Los grants viven en el snapshot, no se consultan en caliente |
| Contador de reintentos conservado **por comparación de configuración** (A21) | Contador **asociado a la fuente**, conservado en toda recarga (A23) | Evita comportamiento condicional en la recarga |
| **Dos marcas** alrededor de la delegación | **Cuatro marcas tomadas por el conector** (A28) | Separar adquisición de conexión y enlace de parámetros del runtime |
| Ventana de drenaje = «deadline máximo por solicitud» | **Mayor plazo configurado en el catálogo** (corrección de A24) | El plazo se configura por servicio |

---

## 11. Anexo — Correcciones pendientes sobre el anteproyecto y la Entrega 1

1. **Secciones 1.4 y 2.1.2** — la frase *"y de hecho este es el conector Oracle de Singularity Gateway"* es técnicamente falsa: un gateway en Go no puede contener un componente Java. Reformular: api-helios es la **validación en producción del modelo** y el **antecedente directo** del conector Oracle.
2. **Sección 2.1.2** — incorporar el argumento estructural de §1.2: el modelo fue validado en producción, pero su mecanismo unificador quedó implementado dentro de uno de los runtimes que debía unificar, y esa es la razón por la que no puede extenderse a fuentes heterogéneas. Este trabajo lo extrae a una capa neutral respecto del runtime.
3. **Sección 2.3.3** — la Fase 3 deja de ser "diseñar un contrato" y pasa a ser **"formalizar y generalizar un contrato ya validado en producción"** (A2).
4. **Sección 2.3.4** — reflejar la partición en dos experimentos con una sola variable cada uno (A7), y la exigencia de medir con **concurrencia creciente**, no en un punto puntual.
5. **Sección 2.3.5** — agregar la **validación por allowlist de los headers devueltos por la fuente** (§2.3.b).
6. **Diagramas de 2.3.3** — además del cambio YAML → snapshot ya previsto en la Entrega 1 (§4.2), corregir el paso 5 del diagrama de secuencia: la resolución tipo → implementación es de arranque, no por request (§3.2).
7. **Sección de extensibilidad** — enunciar explícitamente que *"sin tocar el núcleo" no equivale a "sin recompilar"* (A8), y documentar los conectores fuera de proceso vía gRPC como alternativa evaluada y trabajo futuro.
8. **Sección 2.3.4 — invariancia del runtime.** La afirmación de que el tiempo de runtime es constante entre mediciones rige para el **experimento 1** y no para el **experimento 2**, donde en `legacy_dispatch` el runtime incluye las consultas de despacho. Incorporar además: definición del gateway propio y exclusión de la adquisición de conexión del criterio de aceptación (A28); función de control de la descomposición en el experimento 2; percentiles desde registros por petición y no desde histogramas (A29); medición separada del costo del trazado (A33); descarte de corridas con más de una versión de snapshot (A31) o con discrepancia entre líneas registradas y peticiones enviadas (A32).
9. **Sección 2.3.5** — incluir los casos de confusión de algoritmo (`HS256` con la clave pública y token sin algoritmo) y `kid` manipulado (A25); y la verificación de exposición de información en errores en dos partes: estructural fuera del rango reservado y por revisión de mensajes dentro de él (A26).
10. **Entrega 1, tabla de stack** — la justificación de rate limiting («token bucket en memoria») se actualiza a ventana deslizante con contador aproximado (A34); Redis deja de figurar para invalidación entre réplicas.

---

## 12. Anexo — Registro de correcciones integradas

Las continuaciones A25–A27 y A28–A38 incluían secciones de *Correcciones sobre decisiones anteriores*. En este documento **ya están aplicadas sobre el texto original**; se listan para trazabilidad.

| Corrección | Dónde se aplicó |
|---|---|
| Deshabilitación de consumidor no inmediata (señalada sobre A11; el texto estaba en A10) | A10, Consecuencias |
| «Roles requeridos» → conjunto de consumidores habilitados | Bloque A, punto 5 |
| Rango `ORA-20000..20999` → `400` fijo | A16, Modelo de códigos de estado |
| Ventana de drenaje = mayor plazo del catálogo | A24, Enunciado, Ventana y Consecuencias |
| Prefijos `X-SingularityC-` y `X-SyN-` | A13, Contenido de la política |
| Cuatro marcas tomadas por el conector; número de intento | Bloque A, punto 6 y tabla de contexto |
| Wildcard no propaga identidad, confirmado | A14, Consecuencias |
| `CUOTA_EXCEDIDA` en el vocabulario del núcleo | A26, Vocabulario |
| Tabla de stack: rate limiting y Redis | §1.4 |
| Sección 2.3.4 del anteproyecto | §11, punto 8 |
| Pendientes asociados de A12 y A25 | Marcados como resueltos |
| Bloques B–F de «pendiente» a «cerrado» | §4 |

---

## 13. Pendientes para iniciar el desarrollo

> Análisis elaborado sobre los cuatro documentos unificados. Puede haber resultados (spike, relevamiento, DER) registrados en otros materiales que no forman parte de esta consolidación: donde se indica «sin registro», conviene verificar antes de darlo por pendiente.

> **Alcance:** este análisis cubre todo el desarrollo. Los pendientes se ordenan por el momento en que bloquean: arranque (§13.2), Release 2 (§13.3) y validez de la evaluación de Release 3 (§13.4).

### 13.1. Veredicto

**El diseño está en condiciones de pasar a desarrollo.** Los seis bloques del flujo están cerrados, las continuaciones declaran que Release 1 no tiene decisiones de diseño abiertas, y las correcciones cruzadas son consistentes entre sí una vez integradas.

**El arranque, sin embargo, no está totalmente despejado.** Hay cinco definiciones de implementación que el registro no cubre y que conviene cerrar en los primeros días, porque condicionan código que después sería caro rehacer (§13.2). El resto puede resolverse en paralelo durante Release 1 y antes de Release 2 (§13.3). Por otro lado, hay dependencias externas que no bloquean escribir código pero sí la validez de la evaluación de Release 3, y cuanto antes empiecen mejor (§13.4).

**Nota de calendario:** la Entrega 1 fija Release 1 para el 05/09/2026. En los documentos no hay registro del spike de drivers ni del relevamiento de la línea base, que estaban planificados para la primera semana de ese release. Si efectivamente no se hicieron, el cronograma ya está desplazado.

### 13.2. Bloqueantes de arranque

| # | Pendiente | Por qué bloquea | Referencia |
|---|---|---|---|
| 1 | **Resultado del spike `godror` vs `go-ora`** | Sin registro. Condiciona el conector Oracle, el Dockerfile (cgo e Instant Client o binario estático), la imagen base y el pipeline de build. El plan B (.NET 9) cambiaría el lenguaje completo. | §1.4, §2.2 |
| 2 | **DDL consolidado del esquema de configuración** | Las decisiones modifican el esquema en muchos puntos (`destino_parametro`, nueva PK de parámetros, triggers de A14 y de estados, `version` entera, cuotas, plazo por servicio, marca de cascada 🟡), pero ninguno de los documentos contiene el DER o el DDL final. El snapshot se construye con joins materializados sobre ese esquema: es la base de todo el core. | §6, A14, A31, A34, A36 |
| 3 | **Especificación formal del contrato en Go** | Está descrito conceptualmente, pero faltan las firmas concretas: tipos del descriptor (A22), de la solicitud (A15), del envelope (A16), del error común (A17/A26) y del grabador de las cuatro marcas (A28). Es entregable de Release 1 y precondición del conector Oracle y de la prueba de extensibilidad. | A15–A18, A22, A28 |
| 4 | **Validación y conversión de parámetros de entrada** | Ninguna decisión define: el catálogo de valores de `tipo_dato` y sus reglas de conversión; la obligatoriedad y el uso de `valor_defecto`; cómo se direcciona un campo dentro de `BODY` (nivel superior, anidado, qué `Content-Type` se admiten); y **qué responde el gateway ante un parámetro faltante o mal tipado**. El vocabulario cerrado de A26 no tiene símbolo para ese caso, así que requiere una decisión explícita (por ejemplo `400` con un nuevo `PARAMETRO_INVALIDO`) antes de implementarlo. | Bloque A.1, Bloque D, A26 |
| 5 | **Contrato concreto del conector Oracle** | Falta el esquema JSON de `detalles_conexion` para Oracle (claves de conexión, pooling, método de prueba, reintentos, factor de cola, tiempo de verificación), el nombre de la operación reservada de verificación del wrapper (A20) y la firma del paquete core de api-helios en modo `legacy_dispatch` (cómo recibe operación y parámetros). Sin esto no se puede escribir el conector de Release 1. | A3, A6, A20, A21, A27 |

### 13.3. Definiciones faltantes antes de Release 2

No impiden empezar el core mínimo, pero ninguna decisión las cubre y afectan componentes de Release 2.

**Seguridad y borde HTTP**

- **Proxies confiables para `X-Forwarded-For`.** El Bloque A pide definirlos explícitamente y nunca se resolvió. De eso dependen `peticion.ip` (A35), `ip_origen` en `peticion_completada` (A32) y la auditoría.
- **Autenticación de los endpoints administrativos.** La recarga forzada y la operación por fuente tienen «autenticación propia, fuera del router público», pero el mecanismo no está definido. Lo mismo aplica a la exposición y protección de `/metrics`, `pprof` y los puntos de vitalidad y disponibilidad (rutas y formato del estado por fuente de A21).
- **Límites del servidor HTTP.** No hay definición de tamaño máximo del cuerpo de la petición, timeouts de lectura de cabeceras (protección ante *slowloris*) ni tamaño máximo de respuesta aceptado desde una fuente (A28 menciona CLOB de varios megabytes).
- **CORS y TLS.** A13 descarta las cabeceras CORS emitidas por las fuentes, pero no se define si el gateway atiende *preflight* o si los consumidores son exclusivamente servidor a servidor. Tampoco dónde termina TLS, que 2.3.5 verifica como «transporte cifrado».

**Conectores de Release 2**

- **Traducción de errores de PostgreSQL.** A26 define la partición `400`/`502` solo para el rango `ORA-20000..20999`. Falta el equivalente en PostgreSQL (qué `SQLSTATE` o convención de `RAISE EXCEPTION` se considera error de aplicación) y la firma exacta de la función que devuelve la terna.
- **Traducción de errores del conector HTTP.** No está definido qué código produce una conexión rechazada, un fallo de DNS o de TLS tras agotar el reintento de A38 (`503` o `502`), ni si se siguen redirecciones `3xx` del upstream o se devuelven al consumidor.

**Configuración y operación**

- **Snapshot persistido en disco.** El Bloque A establece arrancar con «el último snapshot bueno persistido en disco» ante la caída de la base de configuración, pero no hay diseño: formato, ubicación, momento de escritura, verificación de integridad y su interacción con A20 al inicializar conectores.
- **Intervalo de polling de `sing_catalogo_version`.** El mecanismo quedó adoptado, pero el valor no figura en los valores por defecto (§7). También condiciona la ventana de deshabilitación de consumidores (A10).
- **Emisor de identidad para desarrollo y pruebas.** A12 y A25 definen el modelo, pero no qué proveedor se usa en los entornos del prototipo ni el formato de carga del conjunto de claves (PEM o JWK, variable de entorno o archivo).
- **Validaciones que se asignaron al ABM.** El ABM está fuera de alcance, pero la ambigüedad de rutas (Bloque A) y el vocabulario cerrado de `CONTEXTO` (A35) se validan «al guardar en el ABM». Hay que decidir si pasan a triggers o a la validación del snapshot, y cómo se carga el catálogo del prototipo (scripts SQL de semilla).
- **Confirmaciones 🟡 menores.** `multipart/form-data` fuera de alcance y la columna de marca de cascada de A36.
- **`Content-Type` del cuerpo de error.** No está fijado (`application/json` o `application/problem+json`). Es menor, pero forma parte del contrato visible del consumidor.

### 13.4. Dependencias externas para la validez de la evaluación

No bloquean escribir código, pero tienen plazos largos y dependen de accesos a producción. Conviene iniciarlas ya.

- **Métricas crudas de api-helios** (§1.5): sin ellas no hay línea base ni objetivo específico 2.
- **Las nueve verificaciones de §8**, en particular que la instrumentación de api-helios pueda marcar con el corte de A28. Sin corte equivalente, la comparación de Release 3 no es válida aunque el prototipo esté bien instrumentado.
- **Brazo (c) del experimento 2** (A7): requiere construir una variante del paquete core con toda la configuración cacheada en PL/SQL. No hay registro de quién la desarrolla ni cuándo, y necesita acceso a la base.
- **Proveedor del conector LLM**: sin definir, pero recién se necesita en Release 3.

### 13.5. Deuda documental (no bloquea)

- Aplicar al anteproyecto y a la Entrega 1 las diez correcciones de §11.
- Rehacer los diagramas de 2.3.3 (snapshot en memoria y registro de tipos al arranque).
- Redactar la documentación dirigida a quienes desarrollan servicios: obligación de que el método de prueba sea idempotente (A20) y de que los mensajes del rango reservado no incluyan detalle interno (A26).
