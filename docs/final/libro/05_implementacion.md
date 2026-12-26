# 5. Implementación

## 5.1. Stack tecnológico, versiones y elección de Go

La tabla @tab:stack lista las tecnologías del prototipo con las versiones de la versión final. Las corridas de la evaluación (30/10 a 04/12/2026) usaron Go 1.26.8, `golang.org/x/net` v0.58.0 y OpenTelemetry v1.46.0; el 24/12/2026 se actualizaron para corregir las vulnerabilidades conocidas y se repitió la regresión (sección 6.3).

Tabla: Stack tecnológico y versiones de la versión final {#tab:stack}

| Área | Elección | Versión |
|---|---|---|
| Lenguaje | Go | 1.26.12 |
| Servidor HTTP | `net/http` de la biblioteca estándar, sin framework | La de Go 1.26.12; `golang.org/x/net` v0.64.0 |
| Oracle | `godror` (sobre ODPI-C y Oracle Instant Client Basic Light; requiere cgo) | v0.51.5 |
| PostgreSQL (fuente y base de configuración) | `pgx` | v5.11.0 |
| Tokens | `golang-jwt/jwt` | v5.3.1 |
| Observabilidad | `log/slog` (JSON); OpenTelemetry Go; exportador Prometheus | OpenTelemetry v1.47.0; exportador v0.69.0; `client_golang` v1.24.1 |
| Pruebas | `testing`, `httptest`, `testing/synctest`; Testcontainers para Go | `testcontainers-go` v0.44.0 |
| Carga | k6 | 1.0.0 |
| Bases del laboratorio | Oracle Database Free; PostgreSQL; nginx | `gvenzl/oracle-free:23-slim-faststart`; `postgres:17`; `nginx:1.27-alpine` |
| Caso de prueba ORDS | Oracle REST Data Services | 26.3.2 |
| Empaquetado | Docker multi-stage; runtime Debian 12 (bookworm) slim con Instant Client Basic Light | Imágenes base fijadas por digest; Instant Client 23.26.1.0.0; Docker Desktop, linux/arm64 |

Las dependencias externas se limitan a esa lista. Las migraciones de la base de configuración usan un ejecutor propio, con los scripts embebidos en el binario y una tabla de versiones, en lugar de una herramienta externa.

**Por qué Go (A1).** La elección tiene argumentos propios del trabajo, más allá del rendimiento:

- **Su minimalismo es coherente con una capa delgada.** Los ecosistemas de Java con Spring o de .NET facilitan poner lógica en la capa de integración (interceptores, aspectos, orquestación); la biblioteca estándar de Go ofrece lo necesario para un servidor HTTP sin un framework.
- **Las interfaces implícitas son el contrato de ejecución.** Las cuatro operaciones del conector son una interfaz de Go, y el paquete `database/sql` ya es, en la propia biblioteca estándar, un contrato de controladores con pool (The Go Authors, s. f.-a).
- **El modelo de concurrencia encaja con un gateway.** Una gorutina por petición, código secuencial y un `context.Context` que lleva el plazo y la cancelación hasta dentro del driver.
- **La latencia de cola es predecible:** se compila antes de ejecutar, así que no hay calentamiento de un compilador JIT durante la medición, y el recolector de basura es concurrente, con pausas de detención breves (The Go Authors, s. f.-b). Es importante para el método: lo que se mide es una sobrecarga de pocos milisegundos, y el ruido del runtime no debe taparla.

Estos argumentos justifican la elección para este trabajo; no se afirma que Go sea superior a otras plataformas en general.

**El riesgo de Oracle.** Oracle no mantiene un driver oficial para Go. Se eligió `godror`, construido sobre ODPI-C, la capa de acceso de la propia Oracle, que a su vez requiere las bibliotecas de Oracle Instant Client en tiempo de ejecución (Oracle, s. f.-d) (A39). Las contrapartidas son la compilación con cgo, la dependencia de Instant Client y una imagen más grande. La alternativa en Go puro (`go-ora`) quedó documentada. El driver vive detrás del conector, así que cambiarlo es un cambio acotado.

## 5.2. Estructura del proyecto

```
cmd/gateway/              programa principal; cableado explícito; imports en blanco de los conectores
cmd/migrar/               aplica el esquema y las semillas
cmd/abm/                  administración visual del catálogo
cmd/verificar-oracle/     verifica que Instant Client carga dentro de la imagen
internal/contrato/        tipos y contrato de ejecución (solo biblioteca estándar)
internal/configuracion/   variables de entorno, validadas al arranque
internal/catalogo/        lectura del catálogo y ejecutor de migraciones
internal/nucleo/          ruta, auth, cuotas, parámetros, extracción, despacho, envelope,
                          errores, snapshot, fuentes, ciclo, petición
internal/borde/           listeners público y administrativo, límites
internal/observabilidad/  registros, métricas y trazas
internal/conector/        oracle/, postgres/, http/ (uno por tipo) y comun/
internal/abm/             pantallas, repositorio y sesión del ABM
migraciones/              esquema y semillas por entorno
herramientas/             tokens de prueba, percentiles, estrés, seguridad, línea base, libro
```

La tabla @tab:tamano da el tamaño de cada paquete. Es una medida del tamaño del código, no del esfuerzo de desarrollo: el tiempo dedicado a cada parte no se registró.

Tabla: Tamaño del código por paquete (líneas de Go) {#tab:tamano}

| Paquete | Código | Tests |
|---|---|---|
| `contrato` | 752 | 286 |
| `nucleo` | 3.218 | 2.054 |
| `borde` | 450 | 427 |
| `observabilidad` | 707 | 267 |
| `conector/oracle` | 618 | 617 |
| `conector/postgres` | 444 | 322 |
| `conector/http` | 456 | 263 |
| `catalogo` | 278 | 300 |
| `configuracion` | 266 | 99 |
| `abm` | 1.239 | 401 |

Dos reglas de dependencia sostienen las invariantes, y las dos están verificadas por tests: `internal/contrato` importa solo la biblioteca estándar, y `internal/nucleo` no importa ningún conector ni driver. El único lugar que conoce a los conectores es `cmd/gateway/main.go`, con un import en blanco por conector.

## 5.3. Núcleo y borde HTTP

**Borde (A42).** El gateway expone dos listeners:

- Uno **público**, con las rutas del catálogo.
- Uno **administrativo**, en otro puerto y sin publicar, con vitalidad, disponibilidad, estado por fuente, métricas y las operaciones de recarga y reactivación. Estas últimas exigen una credencial propia.

TLS termina en el balanceador. La IP de origen se toma de `X-Forwarded-For` solo si la conexión viene de un proxy declarado como confiable.

El borde aplica límites a cabeceras, cuerpo (10 MiB por defecto) y tiempos de lectura y escritura. Después de las pruebas de estrés se agregó un **presupuesto de bytes de cuerpo en curso** (R15, sección 6.4). Cada petición reserva el tamaño de su cuerpo antes de leerlo; si no hay lugar, se rechaza con 503 sin leer el cuerpo.

**Ruta.** Un árbol de segmentos con un mapa exacto como atajo para las rutas sin parámetros. El decodificado de la URL se hace después de partir en segmentos, para que una barra codificada (`%2F`) no pueda fabricar un segmento.

**Snapshot y ciclo.** El snapshot vigente se publica con un puntero atómico. Un proceso de ciclo hace el sondeo de la versión, construye y valida el candidato, inicializa sus conectores, lo publica y drena la generación anterior. El gestor de fuentes lleva el estado de cada fuente y el reintento programado.

**Parámetros (A40).** Se extraen según su origen y se convierten al tipo declarado: `DECIMAL` sin pasar por punto flotante y fechas con su zona horaria. El cuerpo se verifica por buena formación sin deserializarlo. Una consulta que no se descompone limpia —por ejemplo, con un `;` sin codificar— se rechaza (R18).

**Envelope y errores.** Validación del envelope (A18) y un único camino de error que produce el formato de A26 para todos los rechazos.

## 5.4. Conector Oracle

El conector Oracle **invoca los procedimientos existentes tal como están**, sin instalar ningún objeto en la base (A41). Para cada servicio construye un bloque anónimo con **argumentos por nombre**, como el del ejemplo de la sección 4.10:

```sql
BEGIN FUENTE.PKG_ESTRES.CONSULTAR(P_ID => :e1, P_CODIGO => :s1, P_CABECERAS => :s2, P_RESPUESTA => :s3); END;
```

- **Enlace.** Los valores se enlazan siempre. Lo único que se escribe en el texto es el identificador de la operación (`ESQUEMA.PAQUETE.PROCEDIMIENTO`), validado contra un patrón estricto en el catálogo y en el conector. El enlace por nombre permite agregar argumentos opcionales a un procedimiento sin romper el servicio.
- **Formas de retorno.** `TERNA` (código, cabeceras y cuerpo como parámetros de salida) y `JSON_CLOB` (un único documento). Los nombres de los parámetros de salida son configurables por fuente. La forma `OBJETO` y el modo `legacy_dispatch` quedaron fuera de este trabajo (sección 1.5).
- **Tipos.** `DECIMAL` llega a `NUMBER` sin pérdida (verificado hasta 38 dígitos); `BOOLEANO`, a `BOOLEAN` de PL/SQL; `FECHA_HORA`, a `TIMESTAMP WITH TIME ZONE` con el desplazamiento original; el cuerpo, a un `CLOB` tal como llegó.
- **Respuestas grandes.** La lectura de la respuesta se corta en 32 MiB.
- **Errores.** Una excepción del rango `ORA-20000` a `ORA-20999` da 400 con su texto; cualquier otra, 502 sin detalle. Los códigos de pérdida de conexión (por ejemplo `ORA-03113`, `ORA-03135`, `ORA-01089`) marcan el error como conexión perdida, para la regla de tres fallas (R16).
- **Verificación.** Una operación declarada como método de prueba que se ejecuta al inicializar.

## 5.5. Conectores PostgreSQL y HTTP

Los dos conectores se incorporaron en Release 2, precisamente para comprobar que el modelo se extiende sin tocar el núcleo.

**PostgreSQL.** Invoca funciones por nombre de argumento: `SELECT … FROM fuente.funcion(p_cedula => $1)`. Admite las mismas formas de retorno que Oracle (R8). La clasificación de errores sigue los códigos SQLSTATE de PostgreSQL (PostgreSQL Global Development Group, s. f.): un `RAISE EXCEPTION` sin código (SQLSTATE `P0001`) se trata como mensaje de la aplicación y da 400; cualquier otro error, 502 sin detalle (R7). La sesión terminada por el servidor (SQLSTATE `57P01` a `57P03`), la clase `08` y los cortes de red cuentan como conexión perdida (R16).

**HTTP.** Tiene dos modos:

- **Estructurado:** el servicio declara qué parámetros envía y dónde (ruta, consulta, cabecera o cuerpo), y el gateway envía solo lo declarado.
- **Passthrough** (`/**`, solo para fuentes HTTP, A14): reenvía método, ruta restante, consulta y cuerpo, sin reenviar nunca el token del consumidor. Un cuerpo 5xx del upstream se reemplaza por un error propio.

Ante una falla anterior a enviar la petición (conexión rechazada, DNS, TLS) hace **un único reintento**, y si vuelve a fallar responde 503 (A38, R9). Ante una falla posterior responde 502 sin reintentar, para no ejecutar dos veces la misma operación. Las redirecciones no se siguen: viajan al consumidor (R10).

**Tamaño de la incorporación.** Los dos conectores sumaron **971 líneas** de Go: 417 el de PostgreSQL, 452 el de HTTP y 102 de código compartido, en parte extraído del conector Oracle. A eso se sumaron 503 líneas de tests. Fuera de los conectores, el cambio fue de dos líneas de import en el programa principal, una migración de esquema y la semilla de ejemplo. **El núcleo y el contrato no se modificaron**: se verificó con una huella sha256 de sus 33 archivos, tomada antes y después de la fase. Las líneas de código miden el tamaño del cambio, no el esfuerzo en horas, que no se registró.

## 5.6. Administración del catálogo (ABM)

El ABM es un **binario aparte** (R11), para que el gateway siga sin escribir en la base de configuración. Permite dar de alta, modificar, publicar y despublicar **fuentes, servicios y parámetros** (R12):

- Formulario de conexión por tipo de fuente, con una sección JSON avanzada para lo que el formulario no cubre (R13).
- Tabla editable de parámetros, con sugerencias del vocabulario de `CONTEXTO`.
- Despublicación en cascada con doble confirmación, validada también en el servidor (A36).

**Garantías:**

- **Las reglas las impone la base** (A44): el ABM muestra los rechazos de los *triggers* con un mensaje legible, sin duplicar la validación.
- **Los secretos solo se guardan como referencia**, y solo con el prefijo `SING_SECRETO_` (R17). Un valor literal guardado antes no se muestra nunca.
- **Cada escritura incrementa la versión del catálogo** en la misma transacción: el gateway la aplica en el próximo sondeo, como máximo en 60 segundos.
- **Acceso** con una credencial propia, cookie de sesión `HttpOnly` y `SameSite=Strict`, verificación de origen en los formularios y política de seguridad de contenido (R14).

**Evidencias.** Las figuras @fig:abm-fuentes a @fig:abm-servicio muestran las pantallas principales sobre el catálogo del laboratorio de estrés: la lista de fuentes, el formulario de una fuente Oracle con la clave como referencia y el servicio del ejemplo de la sección 4.10 con su parámetro. Las capturas se tomaron el 24/12/2026 con el ABM compilado desde el código final.

![ABM: lista de fuentes del catálogo del laboratorio](figuras/abm_fuentes.png){#fig:abm-fuentes}

![ABM: formulario de una fuente Oracle, con la credencial como referencia a un secreto](figuras/abm_fuente.png){#fig:abm-fuente}

![ABM: servicio e-consultar con su parámetro de ruta](figuras/abm_servicio.png){#fig:abm-servicio}

**Prueba de uso.** Se cargó desde el ABM una fuente HTTP sobre una API pública con tres servicios, incluido un passthrough. La fuente quedó disponible y el gateway la sirvió con una sobrecarga de unos 0,5 ms para respuestas de 300 KB. No se hizo una evaluación de usabilidad con usuarios; queda como trabajo futuro.

## 5.7. Empaquetado, despliegue y operación

**Imagen.** Construcción en dos etapas: compilación con Go y gcc, y runtime Debian slim con Oracle Instant Client Basic Light. No sirven `scratch`, `distroless/static` ni Alpine, porque Instant Client necesita glibc (A39). La imagen pesa **346 MB en disco y 84,5 MB comprimida** (linux/arm64). El ABM tiene su propia imagen, de 179 MB, sin Instant Client.

**Configuración.** Por variables de entorno con prefijo `SING_`, validadas al arranque (la lista completa con sus valores por defecto está en el anexo E):

- **Obligatorias:** la conexión a la base de configuración, la credencial administrativa, el conjunto de claves públicas del emisor (JWK Set) y la audiencia.
- **Secretos de las fuentes:** son variables con el prefijo `SING_SECRETO_`.

**Despliegue.** La figura @fig:despliegue muestra la arquitectura de despliegue prevista:

- Se publica solo el puerto público; el administrativo queda en la red interna, donde lo consulta Prometheus.
- Las réplicas no comparten estado: cada una tiene su snapshot en memoria y un volumen persistente para el snapshot en disco.
- Se declaran como confiables exactamente las direcciones del balanceador.
- La base de cada fuente debe admitir el doble de sesiones del pool por réplica, porque durante una recarga conviven dos pools.
- La exportación de trazas a un colector OTLP es opcional y no se evaluó en este trabajo.

![Arquitectura de despliegue prevista](figuras/figura_despliegue.png){#fig:despliegue}

**Operación.** Los procedimientos están documentados en el anexo E: publicar un cambio de catálogo, deshabilitar un consumidor, rotar claves y secretos, atender una fuente caída y arrancar en modo degradado desde disco. El estado de cada réplica y de cada fuente se consulta en el endpoint administrativo `/estado`, y una recarga rechazada no es silenciosa: informa la regla violada y las filas.

## 5.8. Repositorio del proyecto

El código fuente, las migraciones, las herramientas de prueba y de evaluación, la documentación de trabajo y las evidencias de la evaluación se conservan en un repositorio Git público:

**https://github.com/KarpiDevs/Singularity_Gateway**

La versión que corresponde a este documento se identifica con la etiqueta `v1.0-libro`. La tabla @tab:repositorio describe su contenido. Cada carpeta corresponde a una parte del trabajo descrita en este documento.

Tabla: Contenido del repositorio {#tab:repositorio}

| Ubicación | Contenido | Dónde se describe |
|---|---|---|
| `cmd/`, `internal/` | Código del gateway, de los conectores, del ABM y de las herramientas de migración y verificación de la imagen | Capítulos 4 y 5 |
| `migraciones/esquema/` | DDL versionado de la base de configuración: tablas, restricciones y *triggers* | Sección 4.3 |
| `migraciones/semillas/` | Catálogos por entorno: desarrollo, estrés, seguridad y caso ORDS | Secciones 3.3 y 4.10 |
| `Dockerfile`, `docker-compose.yml`, `Makefile`, `scripts/` | Construcción de la imagen, laboratorio y comandos de compilación y prueba | Sección 5.7 y anexo D |
| `herramientas/estres/` | Escenarios de k6, preparación del laboratorio, ejecución y validación de corridas, informe | Sección 6.2 y anexo D |
| `herramientas/seguridad/` | Verificación de caja negra (62 casos) | Sección 6.3 y anexo C |
| `herramientas/ords/` | Publicación y carga del caso de prueba con ORDS | Secciones 3.3.6 y 6.5 |
| `herramientas/linea_base/`, `herramientas/percentiles/` | Cálculo de la línea base, de la serie diaria y de los percentiles exactos | Secciones 1.6.2, 3.3.4 y 6.6 |
| `herramientas/libro/` | Generadores de este documento y de sus figuras | — |
| `.github/workflows/` | Integración continua: compilación, análisis estático, pruebas unitarias y de integración, y construcción y verificación de la imagen | Sección 3.2.3 |
| `docs/` | Documentación de trabajo (registro de decisiones A1–A44, documento de cada fase, guías de operación y de alta de servicios) y evidencias de la evaluación: corridas de estrés, verificación de seguridad, caso ORDS y manifiesto de huellas | Anexo D |

Las rutas `docs/…` que citan este documento y sus anexos se refieren a la carpeta del repositorio; el anexo D detalla qué evidencia respalda cada resultado y cómo verificar su integridad. Los datos de producción que usa el trabajo son agregados: histogramas, conteos por servicio y series diarias, sin datos de clientes, cuerpos de peticiones ni credenciales, en los términos de la autorización de la organización (anexo H). Esa autorización limita su uso al tribunal evaluador y a los docentes responsables, por lo que la serie diaria de producción y el tablero de la línea base no se publican en el repositorio. Están en una carpeta de acceso restringido a las cuentas institucionales de la facultad: **https://drive.google.com/drive/folders/1Iwceai4rwTCQiV5U7f6ptmXO9PvSmkeZ**. El tablero va en una copia saneada, con los servicios numerados en lugar de sus nombres internos; las huellas de la serie diaria están en el repositorio para verificar la copia. Los secretos del laboratorio son valores de prueba. La clave privada con la que se firman los tokens de prueba no se versiona: quien clone el repositorio genera un par propio con `go run ./herramientas/tokens -generar`, que reemplaza también el JWK Set de prueba.
