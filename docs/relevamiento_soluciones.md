# Relevamiento de soluciones existentes

Insumo para el capítulo 2 (Trabajos relacionados) y la sección 1.6.4 (Alternativas consideradas) del libro. Responde al §2.3.1 del anteproyecto: relevar Kong, ORDS y MuleSoft en siete dimensiones y ubicar la propuesta en el espacio de soluciones. Fuentes consultadas el 05/12/2026; las referencias están al final.

## Alcance y método

- **Relevamiento documental.** Las tres soluciones se relevaron sobre su documentación oficial. El anteproyecto preveía además aplicar un **caso de prueba común** (exponer un procedimiento almacenado) a las tres. Ese caso **no se ejecutó**. Ver «Pendiente: caso de prueba empírico» al final.
- **Las siete dimensiones del anteproyecto:** tipos de fuente, extensibilidad, definición de servicios, responsabilidad de ejecución, capacidades transversales, infraestructura y licencia, y esfuerzo de exponer un procedimiento.
- **Ampliación documental.** Durante el relevamiento aparecieron cinco soluciones que comparten categoría con las tres principales, pero que son relevantes para delimitar la propuesta: Apache APISIX, PostgREST, Microsoft Data API builder, WSO2 Micro Integrator y Hasura DDN. Se analizan más brevemente. **Hasura DDN es el antecedente más cercano** en la forma de organizar conectores, y conviene tratarlo explícitamente en la defensa.

---

## 1. Matriz comparativa: Kong, ORDS y MuleSoft frente a Singularity

| Dimensión | Kong Gateway | Oracle REST Data Services (ORDS) | MuleSoft Anypoint (Mule 4) | Singularity Gateway |
|---|---|---|---|---|
| **Tipos de fuente nativos** | Backends HTTP, gRPC y TCP/TLS (proxy). Ninguna base de datos como destino | Oracle Database. MySQL solo para «REST-enabled SQL» y con restricciones (en OCI, o con pool y driver agregado) | Catálogo amplio de conectores: bases por JDBC (Database Connector), HTTP, colas, SaaS | Oracle, PostgreSQL y HTTP, cada uno con su conector |
| **Mecanismo de extensibilidad** | **Plugins**. Lua es nativo; Go, JavaScript y Python corren como *plugin servers* en procesos aparte, comunicados por socket Unix | No es extensible a otros motores. Se extiende con PL/SQL dentro de la base | **Conectores** desarrollados con el Mule SDK (Java) y flujos | **Conector por tipo de fuente**, en proceso, detrás de un contrato de 4 operaciones. Se compila en el binario (A8, A17) |
| **Definición de servicios** | Declarativa para el enrutamiento (servicios, rutas, plugins), por Admin API o YAML (modo sin base). La lógica de negocio queda fuera | Declarativa: AutoREST sobre tablas, vistas, procedimientos y paquetes, o módulos con *handlers* (SQL o PL/SQL) | **Desarrollo**: flujos en Anypoint Studio, transformación con DataWeave y despliegue de una aplicación Mule | Declarativa: fila en el catálogo (fuente, servicio, parámetros), con ABM visual. Sin código por servicio (A1, A2) |
| **Responsabilidad de ejecución** | Proxy: no ejecuta lógica de negocio. La ejecución es del backend HTTP | **Delegada al motor**: el procedimiento corre en Oracle | **Propia**: el runtime Mule ejecuta flujos, transformaciones y orquestación. La fuente aporta los datos | **Delegada al runtime nativo** de cada fuente. El núcleo no interpreta la respuesta (A5, A16) |
| **Capacidades transversales** | Autenticación (JWT, key-auth, OAuth2; OIDC solo en Enterprise), cuotas, observabilidad (Prometheus, OpenTelemetry), por plugins | OAuth2 (*client credentials*, código de autorización), roles y privilegios por módulo o recurso; JWT de proveedores externos | Políticas de API Manager (autenticación, cuotas, SLA), monitoreo de Anypoint | JWT RS256 validado localmente, *grant* explícito, cuotas, vocabulario de errores cerrado, slog + OpenTelemetry + Prometheus (A10, A11, A26, A28–A33) |
| **Infraestructura y licencia** | OSS con licencia Apache 2.0. PostgreSQL como almacén, o modo sin base. Enterprise con licencia comercial | Java (Jetty embebido en modo *standalone*, o en un servidor de aplicaciones). **Sin costo adicional con una licencia de Oracle Database**, pero solo útil con Oracle | Runtime Java. Suscripción comercial **por vCore** (medido por el pico horario) o por *Mule Credits*. Precio solo por cotización | Un binario Go (imagen Debian slim, 346 MB) más PostgreSQL de configuración. Sin licencias |
| **Exponer un procedimiento almacenado** | **No es posible directamente**: hace falta un servicio intermedio (un *wrapper*) que llame al procedimiento y exponga HTTP. Kong solo lo publica | Directo: AutoREST del procedimiento o un *handler* PL/SQL. Una llamada a `ORDS.ENABLE_OBJECT` o un formulario de SQL Developer Web | Un flujo con *listener* HTTP, la operación *Stored procedure* del Database Connector (`{ call proc(:p1, …) }`, **sin argumentos por nombre**) y DataWeave para armar la respuesta | Alta en el catálogo: fuente, servicio con `operacion` y forma de retorno (`TERNA` o `JSON_CLOB`), y parámetros. Argumentos por nombre (R8, A41) |

### Lectura de la matriz

Las tres soluciones ocupan tres esquinas distintas, y ninguna ocupa la de la propuesta:

| | Una sola clase de fuente | Fuentes heterogéneas |
|---|---|---|
| **Ejecución delegada a la fuente** | **ORDS** (Oracle). También PostgREST (PostgreSQL) | **Singularity** |
| **Ejecución propia de la plataforma** | — | **MuleSoft**. También WSO2 MI |
| **Solo enruta HTTP** | **Kong**. También APISIX | — |

- **ORDS** prueba que delegar la ejecución en el motor funciona y que un servicio puede definirse sin desarrollo intermedio. Su límite es de alcance: un motor.
- **MuleSoft** prueba que un catálogo de conectores puede cubrir fuentes heterogéneas. El costo es que la lógica de integración vive en el runtime de la plataforma, que hay que desarrollar, desplegar y licenciar.
- **Kong** resuelve lo transversal (autenticación, cuotas, observabilidad) con mucha madurez, pero sobre backends HTTP. Para un procedimiento almacenado hace falta escribir y operar un wrapper por servicio, que es exactamente el problema que motiva la tesis (1.1).
- **Singularity** toma de ORDS la delegación, de MuleSoft el conector por tipo de fuente y de Kong lo transversal resuelto una vez. Lo que no hace, a diferencia de MuleSoft: transformar ni orquestar. Por diseño, no interpreta la respuesta (invariante 1).

---

## 2. Otras soluciones relevadas documentalmente

| Solución | Categoría | Qué aporta al análisis | Diferencia con la propuesta |
|---|---|---|---|
| **Apache APISIX** | Gateway HTTP extensible (como Kong) | Lua en proceso; Go, Java y Python como *plugin runners* fuera de proceso, por RPC sobre socket Unix | Igual que Kong: fuentes HTTP. Su modelo de *runners* es la alternativa de «conectores fuera de proceso» descartada en `decisiones_arquitectura.md` §1.3: agrega un salto por petición |
| **PostgREST** | API REST derivada de la base (como ORDS, para PostgreSQL) | Expone funciones como `/rpc/{función}`, con argumentos JSON por nombre. La autorización es la del rol de la base | Un solo motor. En la versión vigente, las funciones sí y los `PROCEDURE` no. Ejecución delegada, igual que la propuesta |
| **Microsoft Data API builder** | Motor declarativo multi-base (REST y GraphQL) | Un archivo de configuración y varias bases: SQL Server, PostgreSQL, MySQL, Cosmos DB | **Procedimientos solo en SQL Server**: en PostgreSQL y MySQL no se admiten. Solo se usa el primer conjunto de resultados. Muestra lo difícil que es generalizar la invocación de procedimientos entre motores |
| **WSO2 Micro Integrator (Data Services)** | Plataforma de integración (como MuleSoft) | Servicios de datos sobre cualquier base JDBC, con parámetros IN/OUT/INOUT para procedimientos y recursos REST declarados | Igual que MuleSoft, el runtime ejecuta y transforma (salida XML, JSON o RDF). Mucho más pesado que un gateway |
| **Hasura DDN** | Motor de API sobre *native data connectors* | **El antecedente más cercano**. El motor no conoce ninguna fuente: todo pasa por conectores que implementan una especificación abierta (NDC), y la ejecución se empuja a la fuente | Tres diferencias: (1) los conectores son **servicios HTTP aparte**, así que hay un salto de red por petición; (2) el motor **planifica e interpreta** consultas (colecciones, relaciones, composición entre fuentes), mientras que Singularity invoca un servicio y no interpreta la respuesta; (3) el modelo es de datos (GraphQL), no de servicios existentes |

**Para la defensa:** la objeción más probable es «¿no es esto Hasura?». La respuesta es que comparten el principio de que el núcleo no conozca la fuente, pero difieren en dónde corre el conector (en proceso, para no pagar un salto de red: la métrica que la tesis defiende) y en qué se expone (servicios ya escritos en la fuente, no un modelo de datos que el motor compone).

---

## 3. Material para cada sección del capítulo 2

| Sección | Contenido | Referencias |
|---|---|---|
| 2.1 Gateways de integración y API gateways | Patrón API gateway; Kong y APISIX como gateways extensibles por plugins; plataformas de integración (MuleSoft, WSO2) | Richardson 2018; Newman 2021; Montesi y Weber 2016; Hohpe y Woolf 2003; docs de Kong y APISIX |
| 2.2 Arquitectura de conectores | JCA como antecedente del conector por tipo de recurso; Mule SDK; especificación NDC de Hasura; en proceso frente a fuera de proceso | Sun 2003; docs de MuleSoft; Hasura NDC; docs de APISIX |
| 2.3 Ejecución derivada al runtime nativo | ORDS, PostgREST y Data API builder como delegación al motor; límites de cada uno | Docs de ORDS, PostgREST y Data API builder |
| 2.4 Autenticación y autorización con tokens | JWT, JWS y buenas prácticas; validación local frente a introspección; *grant* explícito | RFC 7519, RFC 7515, RFC 8725, RFC 9068, RFC 6749, RFC 7662 |
| 2.5 Observabilidad | Logs, métricas y trazas; OpenTelemetry; percentiles en lugar de promedios | Especificación de OpenTelemetry; Beyer et al. 2016; Sigelman et al. 2010 |
| 2.6 Evaluación de rendimiento | Modelo abierto frente a cerrado y omisión coordinada; latencia de cola; ley de Little; separar el costo propio del de la fuente | Jain 1991; Little 1961; Dean y Barroso 2013; Schroeder et al. 2006; docs de k6; Gregg 2020 |

**Para 2.6, un punto a favor del método.** Las corridas usan los ejecutores de tasa de llegada de k6, que son un **modelo abierto**: la carga no baja cuando el sistema se pone lento. Así se evita la omisión coordinada, que hace que un modelo cerrado subestime la latencia de cola justo cuando el sistema se degrada.

**Sobre benchmarks de gateways:** no se encontró un estudio académico independiente que compare gateways. Los que hay los hicieron o los patrocinaron los propios fabricantes (Tyk; GigaOm, patrocinado por NGINX y por Kong). Conviene citarlos solo para decir eso: no hay una referencia neutral del costo de un gateway, y por eso esta tesis mide el suyo contra la línea base propia.

---

## Pendiente: caso de prueba empírico

El anteproyecto preveía aplicar el mismo caso (exponer un procedimiento almacenado) a las tres soluciones. Con lo que hay en el laboratorio:

| Solución | ¿Factible? | Qué mediría |
|---|---|---|
| **ORDS** | **Sí**: ORDS en Docker contra el Oracle Free del laboratorio, con el mismo `PKG_ESTRES.CONSULTAR` | Esfuerzo de alta y, opcionalmente, latencia con la misma carga k6. Es una comparación directa de delegación frente a delegación |
| **Kong** | Sí, pero el caso consiste en demostrar que hace falta un wrapper | Líneas del wrapper mínimo más configuración de Kong, frente a una fila del catálogo |
| **MuleSoft** | Solo con una prueba de 30 días de Anypoint | Esfuerzo de armar el flujo. No conviene medir rendimiento: la licencia del período de prueba no es la de producción |

Si no se ejecuta, el libro debe decir que el relevamiento fue **documental**, como limitación (9.2).

---

## Referencias

### Libros, artículos y especificaciones

- Beyer, B., Jones, C., Petoff, J., & Murphy, N. R. (Eds.). (2016). *Site Reliability Engineering: How Google Runs Production Systems*. O'Reilly.
- Dean, J., & Barroso, L. A. (2013). The tail at scale. *Communications of the ACM, 56*(2), 74–80.
- Gregg, B. (2020). *Systems Performance: Enterprise and the Cloud* (2.ª ed.). Addison-Wesley.
- Hohpe, G., & Woolf, B. (2003). *Enterprise Integration Patterns*. Addison-Wesley.
- Jain, R. (1991). *The Art of Computer Systems Performance Analysis*. Wiley.
- Little, J. D. C. (1961). A proof for the queuing formula L = λW. *Operations Research, 9*(3), 383–387.
- Montesi, F., & Weber, J. (2016). *Circuit Breakers, Discovery, and API Gateways in Microservices*. arXiv:1609.05830.
- Newman, S. (2021). *Building Microservices* (2.ª ed.). O'Reilly.
- Nygard, M. T. (2018). *Release It!* (2.ª ed.). Pragmatic Bookshelf. *(Bulkheads: aislamiento por fuente, A27.)*
- Richardson, C. (2018). *Microservices Patterns*. Manning.
- Schroeder, B., Wierman, A., & Harchol-Balter, M. (2006). Open versus closed: a cautionary tale. *NSDI '06*.
- Sigelman, B. H., et al. (2010). *Dapper, a Large-Scale Distributed Systems Tracing Infrastructure*. Google Technical Report.
- Sun Microsystems. (2003). *J2EE Connector Architecture Specification, Version 1.5*.
- Taibi, D., Lenarduzzi, V., & Pahl, C. (2019). Continuous architecting with microservices and DevOps: a systematic mapping study.
- IETF. RFC 6749 (OAuth 2.0, 2012); RFC 7515 (JWS, 2015); RFC 7519 (JWT, 2015); RFC 7662 (Token Introspection, 2015); RFC 8725 (JWT Best Current Practices, 2020); RFC 9068 (JWT Profile for OAuth 2.0 Access Tokens, 2021).
- OpenTelemetry. *OpenTelemetry Specification*. https://opentelemetry.io/docs/specs/otel/

> Las referencias de esta sección salen del conocimiento general, no de la búsqueda de hoy. Antes de entregar, verificá los datos bibliográficos (páginas, ediciones). Taibi et al. 2019 viene del anteproyecto y le falta la revista.

### Documentación de productos (consultada el 05/12/2026)

- Kong: [Developing custom plugins](https://developer.konghq.com/custom-plugins/) · [Plugins en Go](https://developer.konghq.com/custom-plugins/go/) · [Plugins externos (2.8.x)](https://docs.konghq.com/gateway/2.8.x/reference/external-plugins) · [Kong Enterprise](https://docs.jp.konghq.com/gateway/3.9.x/kong-enterprise/) · [Repositorio Kong/kong](https://github.com/Kong/kong) · [Almacén de datos](https://docs.jp.konghq.com/gateway/3.9.x/install/post-install/set-up-data-store/)
- ORDS: [AutoREST (SQL Developer Web 25.2)](https://docs.oracle.com/en/database/oracle/sql-developer-web/25.2/sdweb/autorest-page.html) · [Developing ORDS Applications (23.3)](https://docs.oracle.com/en/database/oracle/oracle-rest-data-services/23.3/orddg/developing-REST-applications.html) · [FAQ (licencia y standalone)](https://www.oracle.com/tools/technologies/faq-rest-data-services.html) · [Configuración, MySQL (25.3)](https://docs.oracle.com/en/database/oracle/oracle-rest-data-services/25.3/ordig/miscellaneous-configuration-options-of-ORDS.html) · [Securing RESTful Web Services](https://docs.oracle.com/en/database/oracle/sql-developer-web/25.1/sdweb/securing-restful-services.html) · [ORDS_SECURITY (25.3)](https://docs.oracle.com/en/database/oracle/oracle-rest-data-services/25.3/orddg/ords_security-pl-sql-package-reference.html)
- MuleSoft: [Database Connector: stored procedure](https://docs.mulesoft.com/db-connector/1.9/database-stored-procedure) · [Parámetros de entrada y salida](https://docs.mulesoft.com/db-connector/latest/database-connector-input-output-parameters) · [Notas de versión del Database Connector](https://docs.mulesoft.com/release-notes/connector/connector-db) · [vCore: uso y tarifas](https://docs.mulesoft.com/general/vcore-pricing-usage-and-rates) · [Precios](https://www.salesforce.com/mulesoft/anypoint-platform/pricing/)
- Apache APISIX: [External Plugin](https://apisix.apache.org/docs/apisix/external-plugin/)
- PostgREST: [Functions as RPC](https://postgrest.org/en/latest/references/api/functions.html)
- Microsoft Data API builder: [Overview](https://learn.microsoft.com/en-us/azure/data-api-builder/overview) · [Stored procedures](https://learn.microsoft.com/en-us/azure/data-api-builder/concept/database/stored-procedures) · [Funcionalidades por base](https://learn.microsoft.com/en-us/azure/data-api-builder/database-specific-features)
- WSO2 Micro Integrator: [Exposing an RDBMS Datasource](https://mi.docs.wso2.com/en/4.2.0/learn/examples/data-integration/rdbms-data-service) · [Query Parameters](https://mi.docs.wso2.com/en/4.2.0/reference/synapse-properties/data-services/query-parameters)
- Hasura DDN: [Connectors](https://hasura.io/docs/3.0/connectors/introduction) · [Especificación NDC](https://hasura.github.io/ndc-spec/specification) · [Consolidated data access with data connectors](https://hasura.io/blog/consolidated-data-access-in-hasura-ddn-with-data-connectors)
- k6: [Open and closed models](https://grafana.com/docs/k6/latest/using-k6/scenarios/concepts/open-vs-closed/) · [constant-arrival-rate](https://grafana.com/docs/k6/latest/using-k6/scenarios/executors/constant-arrival-rate/)
- Benchmarks de fabricantes: [Tyk](https://tyk.io/performance-benchmarks/) · [GigaOm para NGINX](https://www.f5.com/company/blog/nginx/benchmarking-api-management-solutions-nginx-kong-amazon-real-time-apis)
