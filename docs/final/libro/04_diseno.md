# 4. Diseño del modelo

## 4.1. Modelo conceptual

El modelo se describe con cinco conceptos y dos contratos (figura @fig:conceptual):

- Un **consumidor** es una aplicación identificada por el `client_id` de su token.
- Un **servicio** es lo que el consumidor invoca: un método y una ruta pública, con sus parámetros y su cuota. Un consumidor solo puede invocar los servicios sobre los que tiene un permiso explícito.
- Una **fuente** es una instancia concreta de un sistema que ejecuta servicios: una base Oracle, una base PostgreSQL o un servicio HTTP, con su conexión, su pool y su estado. Cada servicio pertenece a una fuente.
- Un **conector** es el componente que sabe hablar con un tipo de fuente. Hay uno por tipo, no uno por servicio.
- El **runtime nativo** es el motor de la fuente, que ejecuta la operación: un procedimiento PL/SQL, una función de PostgreSQL o un servicio HTTP.

El **contrato declarativo** —el catálogo de configuración— describe qué se expone; el **contrato de ejecución** describe cómo el núcleo invoca a un conector. Entre ambos, el **núcleo** resuelve una sola vez lo transversal y devuelve la respuesta de la fuente como un *envelope* sin interpretar su cuerpo.

![Modelo conceptual de Singularity Gateway](figuras/figura_conceptual.png){#fig:conceptual}

## 4.2. Principios e invariantes

El modelo se apoya en una delimitación: **el gateway deriva, traduce y aplica lo transversal; no ejecuta lógica propia.** Cuando la petición corresponde a un procedimiento almacenado, lo ejecuta el motor; cuando corresponde a un servicio HTTP, lo atiende el servicio. El gateway no reimplementa las capacidades de cada runtime, para no convertirse en una plataforma de ejecución paralela que tenga que mantener una porción de la funcionalidad de cada motor que integra.

El **eje de extensión** es el tipo de fuente, no el servicio: se escribe un conector por tipo de fuente, no un *wrapper* por servicio. Exponer un servicio sobre un tipo ya soportado no requiere desarrollo.

De esa delimitación se derivan nueve invariantes. El código las respeta y varias están verificadas por tests:

1. **El núcleo no interpreta el cuerpo de la respuesta.** Nunca lo deserializa, ni siquiera para validarlo. La única intervención es reemplazarlo entero en una respuesta 5xx de passthrough (A5, A16, A18).
2. **El núcleo es independiente del driver y del tipo de fuente.** Todo lo específico vive en el conector. El paquete del contrato depende solo de la biblioteca estándar, y un test lo verifica (A8, A17).
3. **El vocabulario de errores es cerrado.** Un conector nuevo no agrega códigos (A26, A40).
4. **Los errores nativos no llegan al consumidor.** El mensaje del motor va solo al registro; al consumidor le llega el mensaje genérico del gateway, salvo el rango que el procedimiento reserva para la aplicación (A26).
5. **Los secretos nunca se registran ni se persisten resueltos.** En disco y en los registros van las referencias, no los valores (A22, A43).
6. **Las cuatro marcas de latencia las toma el conector**, con reloj monótono, nunca el núcleo (A28).
7. **Los valores de los parámetros se enlazan, nunca se concatenan** a una sentencia. La única excepción es el identificador de la operación en Oracle, validado contra un patrón estricto (A41).
8. **El cuerpo de la petición se valida por buena formación sin deserializarlo** a una estructura (A40).
9. **Una sola línea de registro `peticion_completada` por petición**, siempre, después de escribir la respuesta (A32).

La figura @fig:arquitectura muestra la arquitectura que resulta: lo transversal se resuelve una vez, en el núcleo, para todas las fuentes; lo específico de cada tipo de fuente queda en su conector, detrás del contrato de ejecución, y la ejecución sigue en el runtime nativo.

![Arquitectura en capas de Singularity Gateway](figuras/figura1_arquitectura.png){#fig:arquitectura}

## 4.3. Contrato declarativo y esquema de configuración

El contrato declarativo describe **qué** se expone. Vive en una base PostgreSQL de configuración (A9), no en archivos, para que publicar un servicio sea una inserción y no un despliegue. La tabla @tab:esquema describe sus tablas y la figura @fig:er, sus relaciones.

Tabla: Tablas del esquema de configuración {#tab:esquema}

| Tabla | Contenido |
|---|---|
| `sing_fuentes_servicios` | Una fila por fuente: nombre, tipo (`oracle`, `postgres`, `http`), estado de publicación y `detalles_conexion`, un JSON propio de cada tipo con la conexión, el pool, la verificación y la política de recuperación. Las credenciales se escriben como referencias (`{"$secreto":"SING_SECRETO_…"}`), nunca como valores |
| `sing_servicios` | Una fila por servicio: fuente, método, ruta pública, operación (el procedimiento, la función o la ruta del upstream), forma de retorno, cuota, plazo y cuerpo máximo |
| `sing_servicios_parametros` | El mapeo de cada parámetro: de dónde viene, cómo se llama en la fuente, su tipo y si es obligatorio |
| `sing_clientes` | Los consumidores: nombre, emisor y valor del claim que los identifica |
| `sing_clientes_servicios` | El permiso explícito de cada consumidor sobre cada servicio, con una cuota propia opcional |
| `sing_catalogo_version` | Un contador que se incrementa con cada cambio y que las réplicas consultan para detectar cambios |

![Esquema de la base de configuración (entidad-relación)](figuras/figura_er.png){#fig:er}

**Origen de los parámetros.** Un parámetro puede venir de la ruta (`PATH`), de la consulta (`QUERY`), de una cabecera (`HEADER`), del cuerpo completo (`BODY`), del contexto de la petición (`CONTEXTO`: identidad del consumidor, sujeto del token, identificador e IP de la petición) o de un valor fijo (`CONSTANTE`).

**Tipos de dato.** El catálogo de tipos es cerrado: `CADENA`, `ENTERO`, `DECIMAL`, `BOOLEANO`, `FECHA`, `FECHA_HORA` y `JSON`. Un parámetro de cuerpo toma el cuerpo completo, sin extraer campos, con tipo `JSON` (A40).

**Las reglas las impone la base** (A44): restricciones y *triggers* rechazan las rutas ambiguas, los identificadores de operación inválidos, el uso de *wildcard* fuera de fuentes HTTP (A14), la forma de retorno incompatible con el tipo de fuente o un servicio publicado sobre una fuente en borrador. El núcleo vuelve a validar todo al construir el snapshot, como defensa secundaria.

## 4.4. Contrato de ejecución

El contrato de ejecución describe **cómo** el núcleo invoca a un conector. Es una interfaz con cuatro operaciones (A17), que resume la tabla @tab:operaciones.

Tabla: Operaciones del contrato de ejecución {#tab:operaciones}

| Operación | Qué hace |
|---|---|
| `Inicializar(descriptor)` | Construye la instancia de la fuente y la verifica en dos niveles: el nivel base (lo que el conector puede acreditar por sí mismo, como abrir el pool) y, si la fuente lo declara, un método de prueba que ejecuta una operación real (A20) |
| `Ejecutar(solicitud)` | Traduce la solicitud al lenguaje del runtime, delega la ejecución y devuelve el envelope sin interpretar el cuerpo |
| `TraducirError` | Obligación interna de cada conector: convierte el error nativo en un error del vocabulario cerrado. La invoca el propio `Ejecutar`, no el núcleo |
| `Liberar()` | Deja de admitir invocaciones, espera las que están en curso y cierra las conexiones, con un plazo máximo (A24) |

Los tipos del contrato son los que nombra el diseño:

- **`DescriptorFuente`:** lo que el núcleo entrega al inicializar, con los secretos ya resueltos (A22).
- **`Solicitud`:** la operación y los parámetros ya validados y convertidos, en forma estructurada, sin serializar (A15). Cada conector los traduce a su runtime.
- **`Envelope`:** la respuesta.
- **`ErrorGateway`:** el error traducido, con el código del vocabulario y la causa nativa, que solo va al registro.

Dos interfaces **opcionales** permiten que un conector aporte reglas propias de su tipo sin agregar operaciones al contrato:

- **`ValidadorServicios`** (R5): el núcleo le pasa cada servicio al construir el snapshot, sin saber qué valida.
- **`InformantePolitica`** (R6): informa la política efectiva de reintento y verificación.

**Registro de tipos.** Cada conector se registra por su tipo al cargarse el programa (`init()`), y el programa principal lo importa con un import en blanco (A8). Agregar un tipo de fuente es un paquete nuevo más una línea de import y una recompilación, con el núcleo intacto. *Sin modificar el núcleo no significa sin recompilar*: el registro es en tiempo de compilación.

## 4.5. Flujo de una petición

La resolución tipo → implementación ocurre una vez, al arrancar. En cada petición, el núcleo encuentra una instancia ya inicializada y ligada a una fuente concreta, con su pool abierto.

1. **Borde.** Se toma la marca de inicio con reloj monótono, se asigna el identificador de petición, se determina la IP de origen (solo a través de proxies confiables) y se aplican los límites de tamaño (A42).
2. **Ruta.** Se resuelve sobre un árbol de segmentos con precedencia literal > parámetro > *wildcard*. Si no existe la ruta o el método, se responde 404 sin pistas (Bloque A).
3. **Autenticación.** Se valida el token localmente: 401 si falta o es inválido (A10, A25).
4. **Autorización.** Se verifica el permiso explícito del consumidor sobre el servicio: 403 si no lo tiene (A11).
5. **Cuota.** Se aplica la ventana deslizante por par consumidor–servicio: 429 con `Retry-After` si se excede (A34).
6. **Parámetros.** Se extraen, se validan y se convierten. Si algo es inválido, se responde 400 `PARAMETRO_INVALIDO` antes de tomar una conexión (A40).
7. **Delegación.** Se invoca `Ejecutar` con el plazo de la petición. El conector toma las cuatro marcas, espera una conexión (o rechaza con 503 si la cola está llena, A27), enlaza los parámetros e invoca la operación.
8. **Validación del envelope.** Un código 500 de la fuente se convierte en 502, las cabeceras se filtran contra la lista permitida y, en el passthrough, un cuerpo 5xx se reemplaza (A18).
9. **Respuesta y registro.** Se escribe la respuesta, y recién después se emiten la línea `peticion_completada`, las métricas y la traza, calculadas desde las marcas del conector.

Todos los rechazos, del 404 al 504, salen por el mismo camino de error, con el mismo formato. Los códigos de estado se usan con la semántica que les asigna la especificación de HTTP (Fielding et al., 2022): 401 cuando falta una credencial válida, 403 cuando la credencial es válida pero no alcanza, 429 con `Retry-After`, 502 cuando el sistema del que depende el gateway respondió mal, 503 cuando no puede atender y 504 cuando venció el plazo.

La figura @fig:peticion resume el recorrido y el rechazo posible en cada paso. Los pasos 2 a 6 ocurren en memoria: una petición rechazada ahí no llega a pedir una conexión a la fuente.

![Flujo de una petición y rechazos posibles en cada paso](figuras/figura2_peticion.png){#fig:peticion}

## 4.6. Envelope y modelo de errores

**Envelope.** La respuesta de toda fuente es una terna: **código HTTP, cabeceras y cuerpo** (A2, A16). Es la misma terna que devuelven los procedimientos de api-helios, generalizada: un procedimiento Oracle la produce en sus parámetros de salida, una función PostgreSQL la devuelve como resultado y un servicio HTTP ya es esa terna.

- **Las cabeceras se interpretan**, porque una fuente podría emitir `Set-Cookie`, CORS o directivas de caché. Solo pasan `Content-Type`, `Location`, `Content-Disposition` y las que empiezan con `X-SyN-` (A13).
- **El cuerpo es opaco**: viaja tal cual, sin deserializar.
- **El código 500 está prohibido para las fuentes** y reservado a los fallos del propio gateway, para que un 500 siempre signifique lo mismo.

**Formas de retorno en bases de datos.** Un procedimiento puede devolver la terna como tres parámetros de salida (`TERNA`) o como un único documento JSON (`JSON_CLOB`) (A41, R8). Los dos conectores de base de datos admiten las mismas formas.

**Formato de error.** Los errores del gateway tienen un único formato —`codigo`, `mensaje` y `detalles`— y el identificador de petición viaja en una cabecera de toda respuesta (A26). La tabla @tab:errores lista el vocabulario.

Tabla: Vocabulario cerrado de errores {#tab:errores}

| Código | HTTP | Cuándo |
|---|---|---|
| `RUTA_INEXISTENTE` | 404 | No hay servicio para la ruta y el método |
| `NO_AUTENTICADO` | 401 | Token ausente o inválido |
| `SIN_PERMISO` | 403 | Consumidor sin permiso, o sin un dato de identidad obligatorio |
| `CUOTA_EXCEDIDA` | 429 | Cuota del consumidor superada |
| `PARAMETRO_INVALIDO` | 400 | Parámetro ausente, de tipo inválido, cuerpo mal formado o consulta que no se descompone |
| `FALLO_SERVICIO` | 400 / 502 | 400 con el mensaje de la aplicación (rango reservado); 502 sin detalle para cualquier otro error del motor |
| `ENVELOPE_NO_CONFORME` | 502 | La fuente violó el contrato (un 500, una respuesta mayor al límite) |
| `FUENTE_NO_DISPONIBLE` | 503 | La fuente está fuera de servicio |
| `SATURACION` | 503 | El pool y su cola están llenos, o no hay presupuesto para el cuerpo |
| `TIEMPO_AGOTADO` | 504 | Venció el plazo de la petición |
| `FALLO_INTERNO` | 500 | Falla del gateway |

**Rechazos de negocio.** Un rechazo de negocio no es un error del gateway: la fuente devuelve un envelope con su código 4xx y su cuerpo, que llega intacto al consumidor. Si el procedimiento prefiere una excepción, el rango reservado para la aplicación (`ORA-20000` a `ORA-20999` en Oracle, `RAISE EXCEPTION` sin código en PostgreSQL, R7) llega como 400 `FALLO_SERVICIO` con su texto en `detalles`. Cualquier otro error del motor llega como 502 sin detalle, y su mensaje queda solo en el registro.

## 4.7. Autenticación, autorización y cuotas

**Autenticación.** El consumidor presenta un JWT firmado (JWS) emitido por un **emisor central único** (A12). El gateway lo valida **localmente**, con las claves públicas del emisor cargadas al arranque como un JWK Set e indexadas por `kid` (A10, A44). El algoritmo lo fija la configuración, nunca el token, y solo se admiten algoritmos asimétricos, con RS256 como referencia (A25). Se exige el vencimiento, se verifica la audiencia (un identificador lógico por entorno) y se admite una tolerancia de reloj de 30 segundos. El consumidor se identifica por el claim `client_id`; el claim `sub` queda para el usuario final (A37). No se admiten tokens cifrados (JWE).

La validación local evita una consulta de red por petición, que se sumaría a la latencia medida. Su costo es que un consumidor deshabilitado conserva un token válido hasta su vencimiento; se mitiga con tokens de vida corta y con la recarga forzada del catálogo.

**Autorización.** Un **permiso explícito por par consumidor–servicio** (A11), sin roles ni *scopes*. Ya viene resuelto dentro del objeto que produce la ruta, así que no requiere consultas.

**Propagación de identidad.** Si un servicio necesita saber quién lo invoca, lo declara como parámetro `CONTEXTO`, desde un vocabulario cerrado: consumidor, sujeto del token, identificador, IP e instante de la petición. **El token nunca se reenvía** a la fuente (A35).

**Cuotas.** Cada servicio declara una cuota por consumidor, que el permiso puede reemplazar. Se controla con una **ventana deslizante de un minuto con contador aproximado**, por par consumidor–servicio, local a cada réplica (A34). Se aplica después de autorizar y antes de tocar la fuente, para que una petición rechazada no le genere carga. Como el contador es local, con N réplicas detrás del balanceador un consumidor puede llegar a N veces su cuota; las cuotas distribuidas quedaron fuera del alcance (sección 1.5).

## 4.8. Snapshot, ciclo de vida de fuentes y degradación

**Snapshot.** La base de configuración es la fuente de verdad, pero no el camino de lectura. Al arrancar, el núcleo lee el catálogo completo y construye un **snapshot inmutable en memoria**, con el árbol de rutas ya resuelto y cada servicio ligado a su fuente, sus parámetros y sus consumidores habilitados. El snapshot se reemplaza de forma atómica: las peticiones en curso terminan con el anterior y las nuevas toman el nuevo, sin estado intermedio.

**Propagación de cambios.** Cada réplica consulta el contador de versión cada 60 segundos y reconstruye todo si cambió (A43). Se eligió el sondeo y no la publicación de eventos porque **una notificación perdida falla en silencio**, mientras que el sondeo se corrige solo en un ciclo. Hay además una recarga forzada administrativa. Una recarga que no valida se rechaza, y el gateway sigue sirviendo con el snapshot anterior.

**Arranque degradado.** Cada réplica persiste en disco el snapshot resuelto, con los secretos sin resolver. Si la base de configuración no responde al arrancar, levanta con ese archivo si tiene menos de 24 horas (A43).

**Ciclo de vida de las fuentes.** Las instancias de conector se construyen todas al arrancar, una por fuente, en paralelo (A20). El resultado de la verificación fija el estado de cada fuente (A21), según la tabla @tab:estados; la figura @fig:estados muestra las transiciones entre estados.

Tabla: Estados de una fuente {#tab:estados}

| Estado | Significado | ¿Sirve? |
|---|---|---|
| `DISPONIBLE` | Superó el nivel base y el método de prueba | Sí |
| `NO_VALIDADO` | Superó el nivel base, sin método de prueba declarado | Sí |
| `NO_DISPONIBLE` | Falló; un proceso programado reintenta la inicialización | No: 503 `FUENTE_NO_DISPONIBLE` |
| `INACTIVO` | Se agotaron los reintentos; requiere reactivación manual | No |

![Estados de una fuente y sus transiciones](figuras/figura_estados.png){#fig:estados}

**Degradación por fuente.** Una fuente que no puede inicializarse **no impide el arranque**: queda fuera de servicio y el resto del catálogo funciona. Durante la operación, **tres fallas de conexión consecutivas** pasan una fuente a `NO_DISPONIBLE` (A41). Una falla aislada no basta, porque suele ser una conexión vieja del pool que el propio pool descarta. Las fallas de ejecución no cambian el estado: el motor respondió. El corte de una conexión ya tomada cuenta como falla de conexión, aunque al consumidor le llegue un 502 porque el resultado es incierto (R16).

**Aislamiento entre fuentes.** Cada fuente tiene su propio pool y una cola de espera acotada, de dos veces el máximo de conexiones (A27). Cuando la cola se llena, la fuente rechaza de inmediato con 503 `SATURACION`, en lugar de acumular peticiones que terminarían por vencimiento del plazo. Una fuente saturada o caída no consume recursos de las demás: es el patrón de compartimentos estancos (*bulkhead*) (Nygard, 2018).

**Recarga y liberación.** Una recarga reconstruye todos los conectores (A23). Los anteriores se liberan por drenaje: dejan de recibir peticiones, esperan a que terminen las que tienen y cierran, con el plazo máximo del catálogo como tope (A24).

La figura @fig:arranque reúne el arranque y la recarga: el arranque degradado desde el disco, la inicialización de las fuentes y el reemplazo atómico de la generación vigente.

![Arranque y recarga de la configuración](figuras/figura3_arranque_recarga.png){#fig:arranque}

## 4.9. Observabilidad y corte de latencia

**Corte de latencia.** El conector toma cuatro marcas con reloj monótono (A28), que la tabla @tab:marcas ubica para cada tipo de conector.

Tabla: Marcas de latencia según el tipo de conector {#tab:marcas}

| Marca | Oracle / PostgreSQL | HTTP |
|---|---|---|
| `t_pre_conexion` | Antes de pedir la conexión al pool | Al pedir la conexión |
| `t_post_conexion` | Con la conexión obtenida | Con la conexión obtenida |
| `t_pre_runtime` | Con los parámetros enlazados, justo antes de ejecutar | Inmediatamente después |
| `t_post_runtime` | Cuando el driver devuelve el control | Con el cuerpo de la respuesta leído completo |

Con ellas se calcula, por petición:

- **Runtime** = `t_post_runtime − t_pre_runtime`: lo que tarda la fuente.
- **Adquisición** = `t_post_conexion − t_pre_conexion`: la espera por una conexión, incluida la cola.
- **Sobrecarga** = total − runtime − adquisición: lo que cuesta la capa.

La figura @fig:latencia muestra la descomposición. Las marcas las toma el conector y no el núcleo porque, si se tomaran alrededor de la llamada a `Ejecutar`, la espera de conexión, el enlace de parámetros y la lectura de los resultados quedarían imputados a la fuente. El criterio es imputar al runtime solo lo que sería idéntico bajo cualquier capa de integración. La espera de conexión se informa aparte porque depende del tamaño del pool y de la concurrencia, no de la arquitectura.

![Descomposición de la latencia de una petición](figuras/figura_latencia.png){#fig:latencia}

**Registro por petición.** Cada petición produce exactamente una línea JSON `peticion_completada` (A32), con el servicio, la fuente, el tipo de conector, el código, el modo de invocación, la versión del catálogo y los tres tiempos. Se emite después de escribir la respuesta, para no sumar su costo a la latencia. De esas líneas se calculan los percentiles de la evaluación, sobre todas las peticiones (A29).

**Métricas.** Cuatro histogramas en segundos —total, sobrecarga, runtime y adquisición—, con límites de cubeta fijos en el código (A30). Además: estado de cada fuente, ocupación del pool y rechazos. Solo llevan etiquetas de valores cerrados (servicio, fuente, tipo de conector, código), para no multiplicar las series. La versión del catálogo es una métrica propia y nunca una etiqueta (A31). Se exponen en el formato de Prometheus en el listener administrativo.

**Trazas.** OpenTelemetry, con muestreo del 10 % decidido al inicio de la petición. Se continúa el `trace_id` entrante pero no la decisión de muestreo del consumidor, y la exportación se hace por lotes, por OTLP, descartando si la cola se llena (A33).

**Mismo nombre en todas las señales.** Un mismo dato se llama igual en registros, métricas y trazas (`service_id`, `fuente_id`, `tipo_conexion`, `codigo`, `modo_invocacion`), para poder cruzarlos.

## 4.10. Ejemplo transversal

Para unir las piezas de este capítulo, se sigue un servicio real del laboratorio, el de registro único, desde su alta hasta su registro.

**1. Alta en el catálogo.** El servicio se declara con tres filas, sin código (extracto de la semilla de las pruebas de estrés, con la referencia al secreto ya renombrada al prefijo de R17):

```sql
-- Fuente (detalles_conexion abreviado; la clave es una referencia, nunca un valor)
INSERT INTO sing_fuentes_servicios (nombre, tipo_fuente, estado, detalles_conexion)
VALUES ('oracle-estres', 'oracle', 'PUBLICADO',
  '{"conexion": {"cadena": "oracle:1521/FREEPDB1", "usuario": "fuente",
                 "clave": {"$secreto": "SING_SECRETO_ORACLE_ESTRES_CLAVE"}},
    "pool": {"max_abiertas": 10, "factor_cola": 2},
    "verificacion": {"operacion": "FUENTE.PKG_ESTRES.SALUD", "forma_retorno": "TERNA"}}');
-- Servicio
INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno, estado)
VALUES (…, 'e-consultar', 'GET', '/e/clientes/{id}', 'FUENTE.PKG_ESTRES.CONSULTAR', 'TERNA', 'PUBLICADO');
-- Parámetro: el segmento {id} de la ruta, como ENTERO, al argumento P_ID
INSERT INTO sing_servicios_parametros (id_servicio, orden, origen_parametro, nombre_origen,
       nombre_destino, destino_parametro, tipo_dato, obligatorio)
VALUES (…, 1, 'PATH', 'id', 'P_ID', 'PARAM_DB', 'ENTERO', true);
```

Junto con el permiso del consumidor en `sing_clientes_servicios`, la semilla incrementa la versión del catálogo; cada réplica lo detecta en el siguiente sondeo y construye un snapshot nuevo.

**2. El procedimiento, tal como está en la base.** El gateway no instala nada: invoca este procedimiento existente, que devuelve la terna en tres parámetros de salida.

```sql
PROCEDURE CONSULTAR(P_ID IN NUMBER, P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB) IS
BEGIN
  P_CABECERAS := '{"Content-Type":"application/json"}';
  SELECT JSON_OBJECT('id' VALUE ID, 'cedula' VALUE CEDULA, 'estado' VALUE ESTADO RETURNING CLOB)
    INTO P_RESPUESTA FROM T_ESTRES_CLIENTES WHERE ID = P_ID;
  P_CODIGO := 200;
EXCEPTION
  WHEN NO_DATA_FOUND THEN P_CODIGO := 404; P_RESPUESTA := '{"error":"CLIENTE_NO_ENCONTRADO"}';
END;
```

**3. La petición.** Un consumidor envía `GET /e/clientes/123` con su token. El núcleo resuelve la ruta en el árbol del snapshot, valida el token con la clave pública del emisor, verifica el permiso, aplica la cuota y convierte `123` a `ENTERO`. Si el consumidor hubiera enviado `/e/clientes/abc`, la petición terminaría aquí con 400 `PARAMETRO_INVALIDO`, sin tocar la base.

**4. La delegación.** El conector Oracle toma `t_pre_conexion`, obtiene una conexión del pool (`t_post_conexion`), arma el bloque anónimo con argumentos por nombre y enlaza el valor (`t_pre_runtime`):

```sql
BEGIN FUENTE.PKG_ESTRES.CONSULTAR(P_ID => :e1, P_CODIGO => :s1, P_CABECERAS => :s2, P_RESPUESTA => :s3); END;
```

Cuando el driver devuelve el control toma `t_post_runtime` y entrega al núcleo el envelope: código 200, cabeceras `{"Content-Type":"application/json"}` y el cuerpo, sin leerlo.

**5. La respuesta.** El núcleo verifica que el código no sea 500, deja pasar `Content-Type` por estar en la lista permitida y escribe la respuesta con el cuerpo intacto.

**6. El registro.** Después de responder, emite una única línea. Esta es una línea real de la corrida sostenida del 04/12/2026, abreviada:

```json
{"evento":"peticion_completada","request_id":"14efc94bf2fb85955d0abcf3156fefcc",
 "service_id":"11","fuente_id":"5","version_snapshot":2,"metodo":"GET",
 "ruta_patron":"/e/clientes/{id}","codigo_estado":200,"tipo_conexion":"oracle",
 "modo_invocacion":"direct","duracion_total_ns":3916792,"duracion_runtime_ns":1232083,
 "duracion_adquisicion_ns":49333,"duracion_gateway_propio_ns":2635376,"bytes_respuesta":48}
```

La sobrecarga de esta petición es 3,917 − 1,232 − 0,049 = 2,635 ms; era la primera petición de la corrida, todavía sin calentamiento. Los percentiles de la evaluación se calculan sobre ese campo de todas las líneas de una corrida (sección 3.3.4).
