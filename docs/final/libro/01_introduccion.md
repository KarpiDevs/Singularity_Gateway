# 1. Introducción

Las organizaciones que operan sistemas desde hace años acumulan lógica de negocio en lugares de naturaleza muy distinta: procedimientos almacenados en bases Oracle, funciones en PostgreSQL, servicios HTTP propios o de terceros. Cuando esa lógica tiene que ponerse a disposición de aplicaciones web, móviles o de otros sistemas, la práctica habitual es construir, para cada servicio, una API que lo envuelva. Cada una de esas API vuelve a resolver lo mismo: autenticación, autorización, control de tráfico, manejo de errores y observabilidad.

Este trabajo propone y evalúa otra forma de resolver el problema. **Singularity Gateway** es un gateway de integración que expone servicios de fuentes heterogéneas bajo un único contrato. No reimplementa la lógica de cada fuente: deriva la ejecución al runtime nativo que ya la contiene. Lo que es común a todas las fuentes —autenticación, autorización, cuotas, validación de parámetros, modelo de errores y observabilidad— se resuelve una sola vez, en un núcleo independiente del tipo de fuente. Lo específico de cada tipo vive en un conector, y publicar un servicio nuevo sobre un tipo ya soportado es una fila en un catálogo, no un desarrollo.

El punto de partida es **api-helios**, la capa de integración que hoy expone más de cien servicios PL/SQL en producción. api-helios muestra que el modelo de despacho por configuración funciona; su análisis mostró también por qué no se puede generalizar tal como está: su núcleo vive dentro de Oracle.

El documento se organiza así. El resto de este capítulo plantea el problema, los objetivos, la hipótesis con su criterio de aceptación, el alcance y el antecedente de api-helios. El capítulo 2 presenta el marco teórico, la estrategia de búsqueda bibliográfica, los antecedentes y la brecha que motiva la propuesta. El capítulo 3 describe por separado la metodología de desarrollo (tres releases, registro de decisiones de arquitectura y verificación) y el diseño experimental de la evaluación, con sus variables, controles y amenazas a la validez. El capítulo 4 presenta el diseño del modelo y el capítulo 5 su implementación, incluido el repositorio del proyecto. El capítulo 6 reúne los resultados de las pruebas funcionales, de estrés y de seguridad, el caso de prueba con ORDS y la comparación con la línea base de producción, y cierra con la discusión de los resultados. El capítulo 7 presenta las conclusiones, los aportes, las limitaciones y el trabajo futuro. Los anexos contienen el registro de decisiones con su ubicación en el código, las resoluciones tomadas durante la implementación, la matriz de pruebas de seguridad, las instrucciones para reproducir las pruebas, la guía de operación, la trazabilidad de requerimientos, un glosario y la autorización de la organización para usar las métricas de api-helios.

## 1.1. Planteamiento del problema

Cuando una organización necesita exponer una fuente de datos o de lógica a través de un gateway, la práctica habitual es construir una API intermedia específica para esa fuente. Cada integración nueva implica un desarrollo propio que replica autenticación, observabilidad, control de tráfico y transformación de datos. El resultado es un conjunto de componentes con comportamientos, contratos y ciclos de vida distintos entre sí, aunque todos resuelven el mismo problema de fondo.

Esta dispersión tiene un costo operativo concreto. Desplegar y monitorear componentes heterogéneos exige tratar cada uno según su propia configuración, y cualquier cambio de alcance general —una política de autenticación, un esquema de trazas— obliga a intervenir cada componente por separado, en lugar de una sola vez sobre un núcleo común.

Los gateways relevados resuelven el escenario solo en parte. Fueron concebidos para backends HTTP, típicamente microservicios. Cuando la fuente no encaja en ese supuesto —un procedimiento almacenado, por ejemplo— la extensión queda a cargo de plugins o de servicios intermedios desarrollados a medida, lo que reintroduce la fragmentación que se buscaba evitar. En el otro extremo, las plataformas de integración relevadas que sí cubren fuentes heterogéneas lo hacen ejecutando la lógica de integración dentro de su propio runtime, que hay que desarrollar, desplegar y licenciar.

El desafío, entonces, no es sumar un punto de entrada más, sino definir un modelo de integración en el que la heterogeneidad de las fuentes sea parte del diseño y no una excepción a cubrir caso por caso, y en el que el componente intermedio no se convierta en una plataforma de ejecución paralela.

## 1.2. Justificación

La justificación tiene tres partes.

**Hay evidencia de que el modelo funciona en un tipo de fuente.** api-helios atiende en producción unos 4,7 millones de solicitudes por día sobre 68 servicios activos, con los servicios definidos por configuración y la ejecución delegada en PL/SQL. El modelo de despacho por configuración no es una hipótesis: es una práctica en uso para un tipo de fuente.

**Esa evidencia no se puede generalizar tal como está.** El despachador de api-helios es un paquete PL/SQL: el enrutamiento y el registro de tipos viven dentro de uno de los runtimes que debería unificar. No se puede despachar hacia PostgreSQL o hacia un servicio HTTP desde un paquete PL/SQL sin hacer de Oracle una dependencia obligatoria de toda petición. Generalizar el modelo exige extraer el despachador a una capa neutral respecto del runtime (sección 1.6.3).

**El costo de la capa importa.** Una capa de integración que unifica fuentes pero agrega una latencia comparable a la de las propias fuentes no es una mejora. Por eso el trabajo no se limita a construir el gateway: mide su sobrecarga de procesamiento, separada del tiempo de las fuentes, y la contrasta con la latencia que hoy observan los consumidores de api-helios.

## 1.3. Objetivos

### 1.3.1. Objetivo general

Diseñar e implementar un modelo unificado de gestión de fuentes de servicios heterogéneas mediante una arquitectura de conectores que derive la ejecución al runtime nativo de cada fuente, validando su viabilidad y su rendimiento a partir de la evolución de api-helios.

### 1.3.2. Objetivos específicos

1. Analizar las soluciones de API gateway y de integración existentes y sus mecanismos de extensibilidad, para identificar sus limitaciones frente a la integración de fuentes heterogéneas.
2. Relevar métricas de rendimiento de api-helios en producción (volumen, servicios, latencia, tasa de error y concurrencia) como línea base empírica.
3. Diseñar el contrato de conectores que unifique el despacho de solicitudes hacia runtimes nativos distintos: Oracle (PL/SQL), PostgreSQL y HTTP.
4. Implementar el núcleo del gateway y los conectores sobre ese contrato.
5. Evaluar el rendimiento, la capacidad y la seguridad del prototipo, y contrastar su sobrecarga con la línea base relevada.

## 1.4. Hipótesis y criterio de aceptación

**Hipótesis.** Una arquitectura de conectores que deriva la ejecución al runtime nativo de cada fuente permite exponer fuentes de servicios heterogéneas bajo un contrato único, sin introducir una degradación significativa del rendimiento frente a la línea base relevada en producción.

**Qué se mide.** La degradación se mide sobre la **sobrecarga de procesamiento del gateway** (en adelante, *sobrecarga*): el tiempo total de cada petición menos el tiempo que la fuente tarda en ejecutar la operación y menos la espera por una conexión. La separación la hacen cuatro marcas de tiempo que toma el conector con reloj monótono (sección 4.9). Medir el tiempo total no serviría: incluiría el tiempo de ejecución en la fuente, que es el mismo bajo cualquier capa de integración.

**Qué significa «degradación significativa».** La palabra *significativa* no se usa en sentido estadístico: no hay una prueba de hipótesis ni un nivel de significación. En este trabajo, una degradación es significativa si se distingue de la variación habitual del rendimiento de producción. En concreto, si la sobrecarga p95 del gateway no es menor que el margen de variabilidad del p95 diario de api-helios, que se define en el criterio de aceptación.

**Por qué se compara la sobrecarga con la variación de la latencia total.** La sobrecarga es lo único que la capa agrega al camino de una petición: el tiempo de la fuente y la espera por una conexión existen bajo cualquier capa de integración. El consumidor percibe la latencia total, y esa latencia ya varía de un día hábil a otro sin que nada cambie en la capa. Si lo que agrega el gateway es menor que esa variación, el consumidor no puede distinguirlo de ella en el p95 diario. Por eso el criterio compara dos cantidades en milisegundos —lo que agrega la capa y lo que varía el p95 de producción— y no los tiempos totales de los dos sistemas, que medirían las fuentes y no las capas (sección 6.6).

**Las dos partes de la hipótesis.** La hipótesis hace dos afirmaciones, y cada una se evalúa de una forma distinta:

- **Exponer fuentes heterogéneas bajo un contrato único.** No tiene un umbral numérico. Se sostiene con la evidencia de viabilidad y de extensibilidad: tres tipos de fuente con modelos de invocación distintos —procedimientos de Oracle, funciones de PostgreSQL y servicios HTTP— se sirven con el mismo contrato de cuatro operaciones y pasan sus pruebas funcionales contra bases reales (sección 6.1), y los conectores de PostgreSQL y HTTP se agregaron sin modificar el núcleo ni el contrato (sección 6.8).
- **Sin una degradación significativa del rendimiento.** Se evalúa con el criterio de aceptación.

**Criterio de aceptación.** La hipótesis se acepta si la sobrecarga del gateway en el percentil 95 queda dentro del margen de variabilidad de la línea base. Los términos se fijaron antes de conocer la variabilidad de producción (resolución R21, anexo B):

- **Margen de variabilidad:** el desvío robusto del p95 diario de api-helios —rango intercuartílico dividido por 1,349—, calculado solo sobre días hábiles. Se eligió una medida robusta para que un día atípico (un cierre de mes, un incidente) no ensanche el margen, y días hábiles porque la carga del laboratorio reproduce la mezcla de servicios del horario hábil. Su fundamento está en la sección 3.3.5.
- **Sobrecarga global:** **1,60 ms**, el p95 de las 80.003 peticiones del escalón de 1000 peticiones por segundo de la carga incremental, con la mezcla de los tres perfiles y 1,5 CPU, la cuota de una réplica de api-helios.
- **Sobrecarga de registro único**, el perfil del 85,7 % del tráfico: **1,34 ms**, el p95 de las 925.754 peticiones de ese perfil en la carga sostenida, de 600 peticiones por segundo durante 30 minutos con 2 CPU.
- **Veredicto:** se cumple si la sobrecarga es menor que el margen en los dos casos. Si margen y sobrecarga difieren en menos de 1 ms —la resolución de la medición de producción— el resultado se declara no concluyente.

**Condiciones de carga de las dos cifras.** Las dos cifras salen de corridas distintas. La global se midió en el escalón de 1000 peticiones por segundo con los recursos de una réplica de producción: una tasa superior al pico de producción, con la misma cuota de CPU. La de registro único sale de la carga sostenida, la corrida más larga y con más observaciones de ese perfil, que mide el costo de cada perfil sin la variación propia de una meseta de 90 segundos. R21 fijó las dos cifras antes de conocer el margen, y por eso se mantienen. Como control, en el mismo escalón de 1000 peticiones por segundo con 1,5 CPU de la cifra global, la sobrecarga p95 del registro único fue de **1,61 ms** (68.597 peticiones), y de 1,62 ms en la repetición con la versión final (sección 6.2.7). También queda muy por debajo del margen: el veredicto no depende de la corrida de la que se tome la cifra.

**Lo que juega a favor del criterio.** En lo que se puede controlar, las condiciones del laboratorio son más exigentes que la demanda de producción contra la que se compara:

- **La tasa.** 1000 peticiones por segundo sobre una sola instancia es 1,9 veces el pico de producción de las dos réplicas juntas (518 rps) y unas 11 veces su promedio en horario hábil (88,6 rps). Si el balanceador reparte el pico en partes iguales, cada réplica atiende unos 260 rps: el escalón medido es casi cuatro veces esa carga.
- **Los recursos.** La cifra global se midió con 1,5 CPU, la cuota de una sola réplica, sin la segunda que tiene producción.
- **La observabilidad incluida.** La sobrecarga medida incluye el registro de cada petición, las métricas y el trazado de una de cada diez peticiones.
- **El veredicto no depende de la tasa elegida.** En todo el tramo atendido, de 100 a 1300 rps y con 1,5 o 2 CPU, la sobrecarga p95 más alta fue de 2,59 ms, a 1300 rps en la repetición con la versión final (secciones 6.2.1 y 6.2.7). A 100 rps fue de 1,98 ms, más que a 1000 rps, algo que se atribuye, sin haberlo medido, a la gestión de frecuencia de la CPU con poca carga. Todas quedan por debajo del margen de 8,52 ms por más de 5,9 ms.

Lo que juega en contra —el hardware distinto y las fuentes del laboratorio, más rápidas que las de producción— se trata en las secciones 3.4 y 7.3. La tabla @tab:condiciones-criterio reúne las condiciones de cada cifra.

Tabla: Condiciones de carga de las cifras del criterio de aceptación {#tab:condiciones-criterio}

| Condición | Sobrecarga global | Sobrecarga de registro único (R21) | Registro único en el escalón de 1000 rps (control) |
|---|---|---|---|
| Sobrecarga p95 | **1,60 ms** | **1,34 ms** | 1,61 ms |
| Escenario | Carga incremental, escalón de 1000 rps | Carga sostenida | Carga incremental, escalón de 1000 rps |
| Tasa ofrecida | 1000 rps, modelo de carga abierto | 600 rps, modelo de carga abierto | 1000 rps, modelo de carga abierto |
| CPU del gateway | 1,5 CPU, la cuota de una réplica | 2 CPU | 1,5 CPU |
| Ventana medida | 80 s: la meseta de 90 s sin sus primeros 10 s | Los 30 minutos completos | Los mismos 80 s de la cifra global |
| Peticiones medidas | 80.003, sin rechazos | 925.754 de registro único, de 1.080.001 | 68.597 |
| Perfiles incluidos | Los tres: 85,7 % registro único, 9,6 % escritura y 4,7 % conjunto | Solo registro único | Solo registro único |
| Corrida | `20261204-004940-incremental` | `20261204-013226-sostenida` | `20261204-004940-incremental` |
| Repetición con la versión final (24/12/2026) | 1,61 ms | No se repitió | 1,62 ms |

Las tres cifras comparten el resto de las condiciones: el mismo equipo y la misma imagen del 04/12/2026, 512 MiB de memoria sin *swap*, registro completo, métricas y trazado del 10 %, y Oracle Free 23 con un pool de 10 conexiones y hasta 20 peticiones en espera (sección 3.3.2 y anexo D). Del lado de producción, el margen se calculó sobre 42 días hábiles del 02/08 al 30/09/2026, con el p95 diario de las dos réplicas (sección 6.6).

Es un **criterio operacional**: compara una cantidad medida en el laboratorio con la variación habitual de producción. No es una prueba estadística de equivalencia entre los dos sistemas, que exigiría medir ambos en las mismas condiciones y fijar de antemano un umbral de equivalencia y un nivel de confianza (sección 2.2.6).

**Qué significa aceptar la hipótesis y qué no.** La tabla @tab:alcance-hipotesis delimita el alcance de la aceptación.

Tabla: Qué significa y qué no significa aceptar la hipótesis {#tab:alcance-hipotesis}

| Aspecto | Significa | No significa |
|---|---|---|
| Contrato único | Tres tipos de fuente con modelos de invocación distintos se sirven con el mismo contrato, y dos de ellos se agregaron sin modificar el núcleo | Que el modelo valga para cualquier tipo de fuente: las fuentes con estado de sesión o con respuestas incrementales no se ensayaron |
| Latencia que agrega la capa | La sobrecarga p95 (1,60 y 1,34 ms) es menor que la variación típica del p95 diario de producción (8,52 ms), con más de 1 ms de diferencia | Que la sobrecarga sea nula: existe, y se mide |
| Relación con api-helios | La capa pesa entre el 1 % y el 2 % del p95 que hoy observa un consumidor de api-helios | Que el gateway sea más rápido o más lento que api-helios: la sobrecarga de api-helios no se conoce |
| Fuerza de la conclusión | Se cumple un criterio operacional fijado antes de conocer los datos, y se sostiene en todo el tramo atendido y en el análisis de sensibilidad | Una equivalencia estadística: no hay intervalo de confianza ni una prueba como TOST |
| Validez externa | Vale para la cuota de CPU de una réplica de producción y para la mezcla de servicios de la línea base | Que las cifras absolutas se trasladen a producción: el procesador y las fuentes son distintos |

**Resultado.** El criterio **se cumple** en los dos casos: el margen de variabilidad es de 8,52 ms tanto para el tráfico global como para el registro único, más de cinco veces la sobrecarga, incluida la del registro único medida en las condiciones de la cifra global. El cálculo, la fuente de los datos y sus salvedades están en la sección 6.6.

## 1.5. Alcance

**Incluye:**

- El núcleo del gateway: enrutamiento, autenticación y autorización, cuotas, validación de parámetros, envelope de respuesta, modelo de errores, ciclo de vida de las fuentes y observabilidad.
- Tres conectores: Oracle (PL/SQL), PostgreSQL y HTTP.
- Una herramienta de administración visual del catálogo (ABM) para fuentes, servicios y parámetros.
- La línea base de api-helios en producción y la evaluación del prototipo: pruebas funcionales, de estrés y de seguridad, y comparación con la línea base.

**Decisiones de alcance tomadas durante el proyecto:**

- **El conector específico para modelos de lenguaje (LLM) pasó a una etapa posterior de mejoras.** El anteproyecto lo incluía. Los proveedores de modelos de lenguaje se consumen hoy mediante una API REST sobre HTTP, por lo que la invocación de un modelo puede publicarse como un servicio más del conector HTTP, con el mismo contrato, autenticación, cuotas y observabilidad que el resto; durante el desarrollo se priorizó, entonces, la evaluación. Un conector propio para LLM queda como trabajo futuro, para lo que el conector HTTP no cubre: las respuestas incrementales (*streaming*, A19) y el tratamiento específico de cada proveedor (sección 7.4).
- **La comparación con api-helios se hace contra su línea base de producción.** Reproducir api-helios en el laboratorio exigía replicar dos bases de datos además de la aplicación. La comparación usa, entonces, el registro de producción como referencia y mide la sobrecarga del gateway en el laboratorio (sección 6.6).
- **El conector Oracle implementa el modo de invocación directa.** El modo que invoca el paquete despachador de api-helios (`legacy_dispatch`, A6) y la forma de retorno basada en un tipo objeto requieren definiciones de api-helios que no estuvieron disponibles.
- **El relevamiento de soluciones existentes es documental**, con un caso de prueba práctico sobre ORDS (secciones 3.3.6 y 6.5).

## 1.6. Antecedentes: api-helios

### 1.6.1. Descripción de api-helios

api-helios es la capa de integración que expone como servicios HTTP los procedimientos PL/SQL de las aplicaciones de la organización. Tiene más de cien servicios catalogados (122 al momento del relevamiento, 68 con tráfico en el período medido) y corre en dos réplicas, cada una con 1,5 CPU y 4 GiB de memoria (reserva igual al límite) y sin autoescalado.

Su modelo es el que este trabajo toma como punto de partida:

- **Los servicios se definen por configuración**, en tablas: una ruta, el procedimiento que la atiende y el mapeo de parámetros.
- **La ejecución se delega en PL/SQL.** El procedimiento devuelve una terna —código HTTP, cabeceras y cuerpo— que api-helios transforma en la respuesta. Esa terna es el antecedente directo del envelope de Singularity (A2).
- **Cada petición se registra en una tabla** de la base, con su inicio y su fin.

### 1.6.2. Línea base de rendimiento en producción

La línea base se construyó sobre el registro por petición de api-helios entre el 01/08/2026 y el 30/09/2026: 61 días completos, ambas réplicas. La organización autorizó el uso de estas métricas operativas con fines académicos, en forma agregada y sin identificadores internos ni datos de clientes (anexo H). La latencia es fin menos inicio de cada petición. Los percentiles se calcularon sobre un histograma de cubetas logarítmicas construido con cada observación individual, con un error máximo de 0,1 ms por debajo de 10 ms y de 1 ms hasta 1 s, porque ordenar 285 millones de filas no era viable.

Cada servicio se clasificó en uno de tres perfiles, porque mezclarlos esconde comportamientos distintos: **registro único** (una consulta que devuelve un dato puntual), **conjunto de resultados** (una consulta que devuelve una lista) y **escritura** (una operación que modifica datos).

Tabla: Volumen y forma de la carga de api-helios (01/08 al 30/09/2026) {#tab:volumen}

| Dato | Valor |
|---|---|
| Solicitudes en el período | 285.295.597 |
| Promedio por día | 4,68 millones |
| Servicios con tráfico | 68 de 122 catalogados |
| Promedio en horario hábil | 88,6 solicitudes por segundo |
| Pico en un segundo | 518 solicitudes por segundo (29/09, 14:29:28) |
| Máximo de solicitudes simultáneas (01/09) | 112 |

El tráfico sigue la jornada completa y está muy concentrado: dos servicios suman el 40 % de las solicitudes, y los diez más usados, el 79 %. La tabla @tab:composicion muestra cómo se compone el total: los tres perfiles cubren 53 servicios; el resto son 15 servicios sin perfil, con muy poco tráfico, y pedidos a rutas inexistentes.

Tabla: Composición del total de solicitudes de la línea base {#tab:composicion}

| Componente | Servicios | Solicitudes | % del total |
|---|---|---|---|
| Tres perfiles clasificados (tabla @tab:latencia-perfiles) | 53 | 284.789.904 | 99,82 % |
| Servicios sin perfil asignado | 15 | 3.314 | 0,001 % |
| Pedidos a rutas inexistentes | — | 502.379 | 0,18 % |
| **Total** | **68** | **285.295.597** | **100 %** |

Tabla: Latencia de api-helios por perfil {#tab:latencia-perfiles}

| Perfil | Servicios | Solicitudes | % | p50 | p95 | p99 |
|---|---|---|---|---|---|---|
| Registro único | 26 | 244.453.293 | 85,7 % | 30,7 ms | 74,9 ms | 123,3 ms |
| Conjunto de resultados | 9 | 13.012.942 | 4,6 % | 98,7 ms | 149,0 ms | 214,8 ms |
| Escritura | 18 | 27.323.669 | 9,6 % | 44,9 ms | 82,0 ms | 149,5 ms |
| **Global** | **68** | **285.295.597** | **100 %** | **33,3 ms** | **94,4 ms** | **141,8 ms** |

Los porcentajes de los perfiles se calculan sobre el total global, por lo que suman 99,9 %; la diferencia son las dos últimas filas de la tabla @tab:composicion. La fila global incluye todas las solicitudes, también las de los servicios sin perfil y las rutas inexistentes. La media global de latencia, estimada sobre el mismo histograma, es de unos 43 ms.

**Respuestas.** El 93,56 % de las solicitudes terminó en 2xx, el 6,33 % en 4xx y el 0,11 % en 5xx. Los 4xx son mayormente respuestas de negocio emitidas a propósito por los servicios, y los 5xx se concentran en pocos servicios.

**Costo mínimo de la capa.** Los 502.379 pedidos a rutas inexistentes, que api-helios rechaza sin ejecutar ningún servicio, tuvieron un p50 de 2,8 ms, un p95 de 5,6 ms y un p99 de 18,0 ms (calculados sobre los 502.366 que tienen inicio y fin registrados). Es la mejor referencia disponible del costo de la capa por sí sola.

**Qué no registra api-helios.** Su registro guarda solo el inicio y el fin de cada petición, así que no permite separar su sobrecarga del tiempo de ejecución en la base. Además, la primera de sus dos escrituras de registro ocurre 0,8 ms después del inicio, dentro de la latencia medida: el registro es sincrónico y forma parte del tiempo de cada petición.

### 1.6.3. El despachador vive dentro de Oracle

El análisis de api-helios mostró el punto que reencuadró el trabajo. El paquete PL/SQL que centraliza las peticiones y las despacha según las tablas de configuración es **lógica de gateway, no de fuente**: es enrutamiento y registro de tipos implementados dentro de uno de los runtimes que el modelo debería unificar.

De ahí se sigue por qué api-helios no se puede generalizar: no se puede despachar hacia PostgreSQL, hacia un servicio HTTP o hacia un proveedor de inferencia desde un paquete PL/SQL sin convertir a Oracle en una dependencia obligatoria de cada petición.

Tiene además un costo dentro de Oracle. Para cada petición, el despachador resuelve metadatos de enrutamiento y escribe el registro, lo que ocupa una sesión de la base para trabajo que no es de la fuente.

La consecuencia de diseño es que **Singularity no envuelve a api-helios: le extrae el despachador a una capa neutral respecto del runtime.** Lo que queda del lado de Oracle son los procedimientos específicos, que pasan a ser las operaciones del conector Oracle. El gateway los invoca tal como están, sin instalar ningún objeto en la base (A41).

### 1.6.4. Alternativas consideradas

Antes de fijar el modelo se evaluaron y descartaron varias alternativas (tabla @tab:alternativas).

Tabla: Alternativas consideradas y motivo del descarte {#tab:alternativas}

| Alternativa | Por qué se descartó |
|---|---|
| **Envolver api-helios** con una capa externa que lo invoque | Conserva el despachador dentro de Oracle: no resuelve la generalización a otros tipos de fuente |
| **Plugins políglotas**: un proceso externo por lenguaje que ejecuta lógica propia | Termina reinventando una plataforma de funciones como servicio (FaaS), contradice el principio de capa delgada y excede el alcance |
| **Módulos WebAssembly** cargados en el gateway | Mismo problema: convierte al gateway en un entorno de ejecución de lógica de terceros |
| **Conectores fuera de proceso** (gRPC), como los *plugin runners* de Kong y APISIX | Dan extensibilidad en tiempo de ejecución y aislamiento de fallas, pero agregan una comunicación entre procesos en cada petición, que incrementa justamente la sobrecarga que el trabajo mide. Quedan como trabajo futuro (A8) |
| **Paquete `plugin` de Go** para cargar conectores en caliente | Solo funciona en Linux y macOS, exige versiones idénticas de Go y de todas las dependencias, y no permite descargar un plugin (A8) |
| **Configuración en archivos YAML** | Reemplazada por una base de configuración con snapshot en memoria: publicar un servicio pasa a ser una inserción y no un despliegue, y habilita la administración visual (A9) |
| **Java con Spring o .NET** como plataforma del núcleo | Go se eligió por la coherencia de su minimalismo con una capa delgada, por su modelo de concurrencia y por evitar el calentamiento de un compilador JIT durante la medición (A1, sección 5.1). No se afirma que sea superior en general; .NET quedó como plan alternativo |

La alternativa elegida —un núcleo neutral con un conector compilado por tipo de fuente— se desarrolla en los capítulos 4 y 5.
