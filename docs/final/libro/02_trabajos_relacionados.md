# 2. Marco teórico y estado del arte

Este capítulo separa tres cosas. La sección 2.1 documenta cómo se buscaron las fuentes. La sección 2.2 presenta el **marco teórico**: los conceptos y fundamentos sobre los que se apoya el diseño y la evaluación. La sección 2.3 reúne los **antecedentes**: la literatura reciente y las soluciones existentes que resuelven problemas parecidos. Las secciones 2.4 y 2.5 comparan esas soluciones y delimitan la **brecha** que motiva la propuesta.

## 2.1. Estrategia de búsqueda

La revisión combinó dos tipos de fuentes, con criterios distintos.

**Literatura académica.** Se buscó en Google Scholar, ACM Digital Library, IEEE Xplore, SpringerLink, ScienceDirect y arXiv, con cadenas como `"API gateway" AND (performance OR benchmark)`, `microservices AND (security OR observability) AND "systematic"`, `"performance variability" AND cloud AND benchmark` y `"robust scale" OR "interquartile range"`. El período principal fue 2013–2026; se admitieron obras anteriores cuando son la referencia original de un concepto (por ejemplo, Little, 1961; Jain, 1991). Se incluyeron estudios revisados por pares, especificaciones normativas (RFC de la IETF) y libros de referencia; se excluyeron artículos de difusión, publicaciones sin revisión y estudios de rendimiento encargados por un fabricante. La selección se hizo por título y resumen, y después por lectura del texto.

**Documentación de productos.** Para cada solución relevada se consultó la documentación oficial vigente en diciembre de 2026, que es la fuente primaria de sus capacidades. Cada documento se cita por separado en la lista de referencias, con la versión cuando la documentación la declara. Para ORDS se aplicó además un caso de prueba práctico (secciones 3.3.6 y 6.5).

## 2.2. Marco teórico

### 2.2.1. API gateway y plataformas de integración

El **API gateway** es el patrón de un único punto de entrada que se interpone entre los consumidores y un conjunto de servicios, y concentra las responsabilidades transversales: enrutamiento, autenticación, control de tráfico y observabilidad (Newman, 2021; Richardson, 2018). Montesi y Weber (2016) lo describen junto con otros patrones de la arquitectura de microservicios, como el *circuit breaker* y el descubrimiento de servicios, y Aksakalli et al. (2021) lo identifican, en una revisión sistemática, entre los patrones de comunicación más frecuentes. Una **plataforma de integración**, en cambio, conecta sistemas distintos componiendo y transformando mensajes, en la tradición de los patrones de integración empresarial (Hohpe y Woolf, 2003).

La distinción importa para este trabajo: un gateway **enruta y aplica políticas**; una plataforma de integración **ejecuta lógica** de integración en su propio runtime. Singularity se ubica deliberadamente del lado del gateway, pero con fuentes que no son servicios HTTP.

### 2.2.2. Arquitectura de conectores

La idea de un adaptador por tipo de recurso, detrás de un contrato común, tiene un antecedente formal en la **J2EE Connector Architecture** (Sun Microsystems, 2003). Esa especificación separa al servidor de aplicaciones, que provee los servicios transversales (transacciones, seguridad, *pooling*), de los *resource adapters*, que encapsulan el acceso a cada sistema de información. La biblioteca estándar de Go tiene un caso más cercano: el paquete `database/sql` es un contrato de controladores con pool de conexiones, sobre el que cada motor provee su driver (The Go Authors, s. f.-a).

Hay dos formas de alojar los conectores:

- **En el mismo proceso.** No agrega comunicación entre procesos, pero exige compilar o desplegar el conector junto con la plataforma.
- **En procesos separados.** Permite agregar conectores sin recompilar la plataforma y aísla sus fallas, a cambio de una comunicación entre procesos (por socket o por red) en cada petición.

La elección entre ambas es, por eso, un compromiso entre extensibilidad en tiempo de ejecución y sobrecarga por petición.

### 2.2.3. Autenticación y autorización con tokens

Conviene distinguir tres especificaciones que se nombran juntas. **JWS** (*JSON Web Signature*) define cómo firmar un contenido (Jones et al., 2015a). **JWE** (*JSON Web Encryption*) define cómo cifrarlo (Jones y Hildebrand, 2015). Un **JWT** (*JSON Web Token*) es un conjunto de afirmaciones (*claims*) que se transporta como JWS o como JWE (Jones et al., 2015b); las claves públicas para verificarlo se publican como un conjunto **JWK Set** (Jones, 2015). Este trabajo usa JWT firmados (JWS), no cifrados: el contenido del token es legible, pero no se puede alterar sin invalidar la firma.

En OAuth 2.0 hay dos formas de validar un token de acceso (Hardt, 2012): localmente, verificando la firma con la clave pública del emisor, o por introspección, consultando al servidor de autorización en cada petición (Richer, 2015). El perfil de JWT para tokens de acceso (Bertocci, 2021) y las buenas prácticas de JWT (Sheffer et al., 2020) recomiendan, entre otras cosas, no aceptar el algoritmo que declara el propio token y rechazar el algoritmo `none`. Las categorías de riesgo de OWASP API Security Top 10 (OWASP Foundation, 2023) —autorización a nivel de objeto, autenticación defectuosa, consumo irrestricto de recursos, entre otras— sirven como lista de comprobación para las pruebas de seguridad de una API.

### 2.2.4. Observabilidad

La observabilidad de un sistema distribuido se apoya en tres señales: **registros** de eventos, **métricas** agregadas y **trazas** que siguen una petición a través de los componentes (Beyer et al., 2016; Sigelman et al., 2010). **OpenTelemetry** es la especificación abierta que unifica la emisión de métricas y trazas (OpenTelemetry, s. f.), y **Prometheus** es un sistema de monitoreo que recolecta métricas por consulta periódica a cada proceso y define un formato de exposición textual muy difundido (Prometheus Authors, s. f.). Li et al. (2022) muestran, en un relevamiento industrial, que el trazado de microservicios se organiza en etapas de registro, recolección, procesamiento, almacenamiento y análisis, y que su costo de recolección es una preocupación práctica de las organizaciones.

Dos principios de esa literatura guían el diseño:

- **La latencia se informa en percentiles, no en promedios.** El promedio oculta las peticiones lentas, que son las que determinan la experiencia del consumidor (Beyer et al., 2016; Dean y Barroso, 2013).
- **Las métricas no deben llevar etiquetas de alta cardinalidad.** Cada combinación de etiquetas es una serie temporal, y un identificador por petición las multiplicaría sin límite.

### 2.2.5. Evaluación de rendimiento

La evaluación sigue cinco principios de la literatura de análisis de rendimiento (Gregg, 2020; Jain, 1991):

- **Modelo de carga abierto.** En un modelo cerrado, cada cliente espera la respuesta antes de enviar la siguiente petición, así que un sistema lento recibe menos carga. Eso subestima la latencia de cola justo cuando el sistema se degrada: es la llamada *omisión coordinada*. Schroeder et al. (2006) muestran que los dos modelos dan resultados distintos y que el abierto representa mejor a un servicio con muchos clientes independientes. El generador k6 ofrece ejecutores de tasa de llegada que implementan un modelo abierto (Grafana Labs, s. f.).
- **Latencia de cola.** En un servicio que atiende muchas peticiones, el comportamiento del percentil alto determina la experiencia (Dean y Barroso, 2013).
- **Ley de Little.** La cantidad *media* de peticiones en el sistema es la tasa *media* de llegada por el tiempo *medio* de permanencia, L = λW, medidos sobre el mismo sistema y el mismo período (Little, 1961). La ley vincula medias, no percentiles ni máximos.
- **Los percentiles no se suman ni se restan.** El p95 de una diferencia no es la diferencia de los p95. Si una cantidad se obtiene restando dos tiempos, se calcula para cada observación y el percentil se toma sobre esos valores individuales.
- **Variabilidad y repeticiones.** El rendimiento medido varía entre corridas y entre máquinas, incluso con la misma configuración (Leitner y Cito, 2016; Laaber et al., 2019). Kalibera y Jones (2013) proponen decidir el número de repeticiones a partir de la variabilidad observada en cada nivel del experimento y reportar intervalos en lugar de valores únicos.

### 2.2.6. Estadística robusta y equivalencia

Una **medida robusta de dispersión** es la que no se altera mucho por unos pocos valores extremos. El rango intercuartílico (RIQ = Q3 − Q1) lo es: hasta un 25 % de observaciones arbitrarias en cada cola no lo modifica (Huber y Ronchetti, 2009; Rousseeuw y Croux, 1993). Para una distribución normal, el RIQ es igual a 1,349 desviaciones estándar, por lo que **RIQ ÷ 1,349 estima la desviación estándar** cuando los datos son aproximadamente normales, y sigue siendo una medida razonable de la dispersión típica cuando no lo son. Esa es la base del margen de variabilidad del criterio de aceptación (sección 3.3.5).

Mostrar que dos sistemas son **equivalentes** es un problema estadístico distinto de mostrar que difieren. Un procedimiento habitual es el de dos pruebas unilaterales (TOST): se fija de antemano un margen de equivalencia y se rechaza que la diferencia lo supere, en un sentido y en el otro, con un nivel de confianza dado (Schuirmann, 1987). Requiere observaciones de los dos sistemas obtenidas en condiciones comparables. Este trabajo no aplica una prueba de equivalencia: su criterio es operacional (sección 1.4).

### 2.2.7. Registro de decisiones de arquitectura

Un **registro de decisiones de arquitectura** (ADR) documenta cada decisión significativa con su contexto, la decisión tomada y sus consecuencias, en documentos breves y numerados que se conservan junto al código (Nygard, 2011). Bass et al. (2021) ubican esas decisiones como el vínculo entre los atributos de calidad que se persiguen y la estructura del sistema. Este trabajo adopta esa práctica: el diseño se registró en las decisiones A1 a A44 (anexo A).

## 2.3. Antecedentes

### 2.3.1. Estudios recientes relacionados

La literatura reciente sobre gateways y microservicios se concentra en tres líneas que tocan a este trabajo:

- **Patrones y prácticas.** Waseem et al. (2020) relevan, en un mapeo sistemático de 47 estudios, los problemas de implementar arquitecturas de microservicios con DevOps, entre ellos la gestión de la comunicación y del monitoreo. Aksakalli et al. (2021) identifican siete patrones de comunicación en microservicios, entre los que el gateway es uno de los centrales. Ninguno de los dos aborda fuentes que no sean servicios.
- **Seguridad.** Berardi et al. (2022) revisan 290 publicaciones sobre seguridad de microservicios y ubican al gateway como el punto donde se concentran la autenticación y el control de acceso.
- **Observabilidad y medición.** Li et al. (2022) describen cómo las organizaciones instrumentan el trazado en producción. Leitner y Cito (2016) y Laaber et al. (2019) documentan la variabilidad del rendimiento en entornos compartidos, y Kalibera y Jones (2013), cómo diseñar repeticiones para medirla con rigor.

En la búsqueda realizada no se encontraron estudios revisados por pares que compararan, de forma independiente del fabricante, la sobrecarga de gateways frente a fuentes que no son HTTP. Las comparaciones de rendimiento de gateways que aparecieron eran informes encargados por los propios fabricantes, que se excluyeron. Por eso este trabajo mide la sobrecarga de su propia capa y la contrasta con una línea base de producción, en lugar de apoyarse en cifras publicadas por terceros.

### 2.3.2. API gateways extensibles: Kong y Apache APISIX

**Kong Gateway** es una referencia del modelo de gateway extensible por plugins. Es software libre bajo licencia Apache 2.0, con una edición Enterprise de licencia comercial (Kong Inc., s. f.-b). Los plugins se escriben en Lua, que es nativo, o en Go, JavaScript y Python, que corren como procesos aparte comunicados por socket Unix (Kong Inc., s. f.-a). Las capacidades transversales —autenticación por JWT o por clave, OAuth 2.0, cuotas, métricas para Prometheus y OpenTelemetry— se activan por plugin. Kong supone un backend HTTP, gRPC o TCP: no tiene un destino de tipo base de datos. Para exponer un procedimiento almacenado hace falta escribir y operar un servicio intermedio que lo invoque, y Kong solo lo publica.

**Apache APISIX** sigue el mismo modelo, con plugins en Lua dentro del proceso y *plugin runners* para Go, Java y Python, que reciben cada petición por RPC sobre socket Unix (Apache Software Foundation, s. f.). En los dos productos analizados, lo transversal se resuelve para backends HTTP y las fuentes que no lo son quedan fuera; no se generaliza esta observación a otros gateways que no se relevaron.

### 2.3.3. Plataformas de integración: MuleSoft y WSO2

**MuleSoft Anypoint Platform** es una referencia de las plataformas de integración basadas en conectores. Su catálogo cubre bases de datos por JDBC, HTTP, colas y aplicaciones SaaS. Un servicio se construye como un flujo en Anypoint Studio: un *listener* HTTP, la operación del conector —para un procedimiento, la operación *Stored procedure* del Database Connector (MuleSoft, s. f.-a)— y transformaciones en DataWeave. El runtime de Mule ejecuta esos flujos. Su licencia es una suscripción por capacidad (vCore, medida por el pico horario) cuyo precio se obtiene solo por cotización (MuleSoft, s. f.-b).

**WSO2 Micro Integrator** ocupa el mismo lugar con sus *data services*, que exponen consultas y procedimientos de cualquier base accesible por JDBC como recursos REST, descritos en un archivo de configuración y ejecutados por el runtime de la plataforma (WSO2, s. f.).

### 2.3.4. Motores con conectores nativos: Hasura DDN

En **Hasura DDN**, el motor no conoce ninguna fuente: toda fuente, incluida PostgreSQL, se accede a través de un conector que implementa una especificación abierta (*Native Data Connectors*, NDC) y que corre como un servicio HTTP aparte (Hasura, s. f.). Los conectores empujan el trabajo hacia la fuente; por eso se llaman nativos.

Es el antecedente más cercano a la propuesta en la forma de organizar los conectores, y las diferencias son precisas:

1. Sus conectores corren fuera de proceso, con una comunicación por red en cada petición. Singularity los compila en el mismo proceso para evitar ese costo de comunicación entre procesos, que forma parte de la sobrecarga que el trabajo mide.
2. Su motor planifica y compone consultas sobre un modelo de datos —colecciones, relaciones, composición entre fuentes— y expone GraphQL. Singularity invoca servicios que ya existen en la fuente y no interpreta la respuesta.

### 2.3.5. Ejecución derivada al runtime nativo: ORDS, PostgREST y Data API builder

Un grupo de soluciones comparte con la propuesta el principio de **no reimplementar la lógica de la fuente**: el componente intermedio traduce una petición HTTP en una invocación y la ejecución queda en el motor.

**Oracle REST Data Services (ORDS)** expone objetos de Oracle Database como servicios REST (Oracle, s. f.-a). Un procedimiento se publica de dos maneras: con AutoREST, o con un módulo cuyo *handler* PL/SQL invoca el procedimiento y arma la respuesta. La seguridad se declara con roles, privilegios y clientes OAuth 2.0 (Oracle, s. f.-b). Corre sobre Java, en modo autónomo con Jetty o dentro de un servidor de aplicaciones, y se incluye sin costo adicional con la licencia de Oracle Database (Oracle, s. f.-c). Su límite es de alcance: sirve para Oracle; el soporte de MySQL se limita a consultas SQL y con restricciones.

**PostgREST** hace lo mismo sobre PostgreSQL: expone las funciones como `/rpc/{función}`, con los argumentos por nombre en un objeto JSON, y delega la autorización en los roles de la base (PostgREST, s. f.). En su versión vigente no admite los `PROCEDURE` de PostgreSQL, solo las funciones.

**Microsoft Data API builder** es un motor declarativo que genera API REST y GraphQL sobre varias bases a partir de un archivo de configuración: SQL Server, PostgreSQL, MySQL y Cosmos DB. Es multi-base, pero según su documentación **los procedimientos almacenados solo se admiten en SQL Server**, y de ellos usa solo el primer conjunto de resultados (Microsoft, s. f.). Es un ejemplo de lo difícil que resulta generalizar la invocación de procedimientos entre motores.

## 2.4. Matriz comparativa

La tabla @tab:matriz compara las soluciones relevadas en siete dimensiones. Por su ancho se presenta en una página apaisada.

::: horizontal

Tabla: Matriz comparativa con soluciones existentes {#tab:matriz}

| Dimensión | Kong Gateway / APISIX | MuleSoft Anypoint / WSO2 MI | Hasura DDN | ORDS / PostgREST | Data API builder | Singularity Gateway |
|---|---|---|---|---|---|---|
| Tipos de fuente | Backends HTTP, gRPC, TCP | Catálogo amplio (JDBC, HTTP, colas, SaaS) | Las que tengan un conector NDC | Una base: Oracle o PostgreSQL | SQL Server, PostgreSQL, MySQL, Cosmos DB | Oracle, PostgreSQL, HTTP |
| Extensibilidad | Plugins (Lua; Go, JS y Python fuera de proceso) | Conectores (Mule SDK, Java) | Conectores fuera de proceso, por especificación abierta | No extensible a otros motores | Motores fijos | Un conector por tipo, en proceso, detrás de un contrato de cuatro operaciones |
| Definición de servicios | Declarativa para el enrutamiento; la lógica queda fuera | Desarrollo de flujos o *data services* | Declarativa sobre un modelo de datos | Declarativa (AutoREST, módulos o funciones) | Declarativa (archivo de configuración) | Declarativa: una fila en el catálogo |
| Responsabilidad de ejecución | Proxy; ejecuta el backend HTTP | Propia del runtime de la plataforma | El motor planifica; la fuente ejecuta | Delegada al motor | Delegada al motor; procedimientos solo en SQL Server | Derivada al runtime nativo; el cuerpo de la respuesta no se interpreta |
| Capacidades transversales | Por plugins | Políticas de la plataforma | Del motor (autorización por modelo) | OAuth 2.0 o roles de la base | Roles y proveedores de identidad | En el núcleo: JWT local, permiso explícito, cuotas, errores cerrados, observabilidad |
| Infraestructura y licencia | Apache 2.0 (ediciones comerciales) | Java; suscripción por vCore / licencia comercial o abierta | Servicio y conectores; licencia según edición | Java / Haskell; incluido con Oracle / MIT | .NET; MIT | Un binario Go y PostgreSQL de configuración; sin licencias |
| Exponer un procedimiento | Requiere un servicio intermedio | Flujo o *data service* | Según el conector | Directo, en su único motor | Solo en SQL Server | Alta en el catálogo, en Oracle o PostgreSQL |

:::

La tabla @tab:ubicacion resume la ubicación de cada solución según dos ejes: si la ejecución queda en la fuente o en la plataforma, y si cubre una o varias clases de fuente.

Tabla: Ubicación de la propuesta según la clase de fuente y la responsabilidad de ejecución {#tab:ubicacion}

| Responsabilidad de ejecución | Una sola clase de fuente | Fuentes heterogéneas |
|---|---|---|
| **Delegada en la fuente** | ORDS, PostgREST | Hasura DDN (fuera de proceso, sobre un modelo de datos); Data API builder (procedimientos solo en SQL Server); **Singularity** |
| **Propia de la plataforma** | — | MuleSoft, WSO2 |
| **Solo enruta HTTP** | Kong, APISIX | — |

## 2.5. Brecha

Entre las soluciones relevadas, ORDS y PostgREST muestran que delegar la ejecución en el motor funciona, pero cada una sirve para un motor. MuleSoft y WSO2 muestran que un catálogo de conectores cubre fuentes heterogéneas, a costa de ejecutar la lógica en su propio runtime. Kong y APISIX resuelven lo transversal con madurez, pero sobre backends HTTP. Hasura DDN separa el motor de las fuentes mediante conectores, pero fuera de proceso y sobre un modelo de datos que el motor compone; Data API builder es multi-base, pero no generaliza la invocación de procedimientos.

La brecha que aborda este trabajo es, entonces, acotada: **en las soluciones analizadas no se encontró una que combine (a) la invocación de servicios ya existentes en fuentes heterogéneas —procedimientos, funciones y servicios HTTP—, (b) la ejecución derivada al runtime nativo sin interpretar la respuesta y (c) las capacidades transversales resueltas una sola vez en un núcleo independiente del tipo de fuente, con conectores en el mismo proceso.** Tampoco se encontró una medición independiente de la sobrecarga que una capa así agrega. Singularity toma de ORDS la delegación, de MuleSoft el conector por tipo de fuente y de Kong lo transversal resuelto una vez; y no hace lo que hacen MuleSoft o Hasura: no transforma, no orquesta ni compone consultas.
