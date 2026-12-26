# PROYECTO II

**Singularity Gateway: Modelo Unificado para Gestión de Fuentes de Servicios Heterogéneos mediante Ejecución Derivada al Runtime Nativo**

Entrega 2 — Release 2: Gateway funcional

San Lorenzo — 10 · 2026
Facultad Politécnica — Universidad Nacional de Asunción
Brian Nicolás Duré Aquino

---

## Alcance de esta entrega

Esta entrega reúne dos trabajos. El primero es la **línea base de rendimiento de api-helios**, la capa de integración que hoy está en producción y contra la que se va a comparar el gateway. El segundo es el **Release 2** del plan de la Entrega 1, que comprende:

1. **Core completo**: autenticación y autorización, observabilidad y control de tráfico.
2. **Conector PostgreSQL**.
3. **Conector HTTP**.
4. **Pruebas funcionales internas de cada conector**.

Cada punto se explica a continuación: qué hace, cómo se resolvió y dónde está en el código. Las referencias del tipo A28 o R7 remiten al documento de decisiones de arquitectura, donde está la justificación de cada una.

**Fechas.** El código de Release 2 quedó terminado el 28/09/2026, antes de la fecha planificada (08/10/2026). Las pruebas se ejecutaron el 10/10/2026.

---

## 1. Línea base de api-helios

### a. Para qué sirve

La hipótesis del proyecto es que un gateway que deriva la ejecución al runtime nativo de cada fuente puede unificar el acceso sin agregar una sobrecarga significativa. Para afirmar eso hace falta un punto de comparación medido, no supuesto: cuánto tarda hoy, en producción, la capa de integración que el gateway busca reemplazar. Ese punto de comparación es api-helios.

El criterio de aceptación definido en la Entrega 1 es que **la sobrecarga del gateway en el p95 quede dentro del margen de variabilidad de esta línea base**. Esta sección fija ese margen.

### b. Fuente y método

- **Datos.** Registro por petición de api-helios, del **01/08/2026 al 30/09/2026**: 61 días completos, dos réplicas.
- **Latencia.** Tiempo total de cada petición, calculado como fin − inicio. Los registros tienen precisión de microsegundos y usan el mismo reloj que la base, así que no hay desfase entre aplicación y base de datos.
- **Percentiles.** Se calcularon sobre un histograma de cubetas logarítmicas, con un error máximo de 0,1 ms por debajo de 10 ms y de 1 ms hasta 1 s. Recorrer 285 millones de filas para ordenarlas no era viable; el histograma da la misma respuesta con un error acotado y conocido.
- **Throughput y concurrencia** suman ambas réplicas.
- **Perfiles.** Cada servicio se clasificó en uno de tres perfiles según lo que hace, porque mezclarlos esconde comportamientos distintos:
  - **Registro único**: consulta que devuelve un dato puntual (un estado, un parámetro, un permiso).
  - **Conjunto de resultados**: consulta que devuelve una lista.
  - **Escritura**: operación que modifica datos.

El análisis completo, con gráficos interactivos y el detalle de cada servicio, está en el tablero «Línea base de api-helios», que acompaña esta entrega.

### c. Volumen y forma de la carga


| Dato                                        | Valor                                                        |
| ------------------------------------------- | ------------------------------------------------------------ |
| Solicitudes en el período                  | **285.295.597**                                              |
| Promedio por día                           | 4,68 millones                                                |
| Día de mayor volumen                       | 6,59 millones (30/09, cierre de mes)                         |
| Día de menor volumen                       | 2,64 millones (23/08, domingo)                               |
| Servicios con tráfico                      | 68 de 122 catalogados                                        |
| Carga sostenida en horario hábil           | 88,6 solicitudes por segundo                                 |
| Pico en un segundo                          | **518 solicitudes por segundo** (29/09, 14:29:28)            |
| Pico de escritura en un segundo             | 389 solicitudes por segundo (12/08, 00:06, ráfaga nocturna) |
| Máximo de solicitudes simultáneas (01/09) | 112, a las 12:46                                             |

**El tráfico sigue la jornada bancaria.** En días hábiles sube a partir de las 7, se mantiene entre 85 y 96 solicitudes por segundo de 9 a 18 y cae de noche hasta unas 14–19 por segundo. Los fines de semana la curva tiene la misma forma pero más baja: el máximo ronda las 73 por segundo a media mañana. Los días de mayor volumen coinciden con los cierres de mes (28/08, 31/08, 01/09 y 30/09 superan los 6 millones).

**La carga está muy concentrada.** Dos servicios suman el 40 % del tráfico y cinco, el 57 %:


| # | Servicio                                 | Perfil          | Solicitudes | % del total | p50     | p95      | p99      |
| - | ---------------------------------------- | --------------- | ----------- | ----------- | ------- | -------- | -------- |
| 1 | `SERVICIO_OETDI`     | Registro único | 57,9 M      | 20,3 %      | 23,2 ms | 52,6 ms  | 91,7 ms  |
| 2 | `SERVICIO_OVAPE`      | Registro único | 57,8 M      | 20,3 %      | 22,1 ms | 47,5 ms  | 83,2 ms  |
| 3 | `SERVICIO_CWP`             | Registro único | 17,2 M      | 6,0 %       | 52,7 ms | 102,0 ms | 168,2 ms |
| 4 | `SERVICIO_OVPPA` | Registro único | 15,5 M      | 5,4 %       | 23,5 ms | 52,8 ms  | 89,7 ms  |
| 5 | `SERVICIO_OPES`          | Escritura       | 14,4 M      | 5,0 %       | 23,8 ms | 53,2 ms  | 90,7 ms  |

Los diez servicios más usados concentran el 79 % de las solicitudes. Para el experimento esto importa: una carga sintética que reparta las peticiones de forma uniforme entre servicios no representaría la producción.

### d. Latencia

**Por perfil de servicio:**


| Perfil                 | Servicios | Solicitudes     | % del total | p50         | p95         | p99          |
| ---------------------- | --------- | --------------- | ----------- | ----------- | ----------- | ------------ |
| Registro único        | 26        | 244.453.293     | 85,7 %      | 30,7 ms     | 74,9 ms     | 123,3 ms     |
| Conjunto de resultados | 9         | 13.012.942      | 4,6 %       | 98,7 ms     | 149,0 ms    | 214,8 ms     |
| Escritura              | 18        | 27.323.669      | 9,6 %       | 44,9 ms     | 82,0 ms     | 149,5 ms     |
| **Global**             | **68**    | **285.295.597** | **100 %**   | **33,3 ms** | **94,4 ms** | **141,8 ms** |

**Cómo se distribuye.** Más del 95 % de las solicitudes termina en menos de 100 ms, más del 99 % en menos de 200 ms y prácticamente todas (99,96 %) en menos de 500 ms. La cola larga existe —el máximo registrado ronda los 48 minutos— pero corresponde a casos aislados.

**Por qué los perfiles difieren.** Las consultas de conjunto de resultados son las más lentas porque devuelven respuestas mucho más grandes: la mediana de su respuesta es de miles de caracteres (por ejemplo, `SERVICIO_OLP` devuelve unos 13.700), frente a decenas en las de registro único. Esto anticipa un punto a medir en el gateway: el costo de transportar respuestas grandes sin interpretarlas (A5, A16).

**Un caso fuera de patrón.** `SERVICIO_CCDO` tiene un p95 de casi 16 segundos, muy por encima del resto. Es un servicio de bajo volumen (18.633 solicitudes) que no altera los percentiles globales, pero conviene excluirlo o tratarlo aparte al elegir servicios para el experimento.

### e. Respuestas y errores


| Código         | Solicitudes | Proporción |
| --------------- | ----------- | ----------- |
| 2xx (todos 200) | 266.919.394 | 93,56 %     |
| 4xx             | 18.054.256  | 6,33 %      |
| 5xx (todos 500) | 321.883     | 0,11 %      |

**Los 4xx no son fallas.** Son respuestas de negocio que el servicio emite a propósito:

- El 95 % de los 4xx es un `404` de `SERVICIO_CWP`, que así responde cuando la persona no está en la lista: el 99,5 % de sus llamadas termina en `404`.
- Los `401` (349.030) vienen casi todos de `SERVICIO_VCA`, que así informa una clave incorrecta.
- El resto (`400`, `409`, `422`) suma unas 22.700 solicitudes.

Esta distinción es la misma que hace el gateway: la aplicación puede devolver un código de negocio que viaja intacto al consumidor, separado de las fallas de la capa de integración (A26).

**Los 5xx están concentrados.** Solo los 5xx se imputan a la capa de integración, y casi todos vienen de pocos servicios:


| Servicio                          | 5xx     | % de los 5xx                              |
| --------------------------------- | ------- | ----------------------------------------- |
| `SERVICIO_MDP`            | 236.221 | 73,4 % (falla en el 72 % de sus llamadas) |
| `SERVICIO_MCA`                | 32.286  | 10,0 %                                    |
| `SERVICIO_MDT`           | 16.759  | 5,2 %                                     |
| `SERVICIO_VCA`            | 14.114  | 4,4 %                                     |
| `SERVICIO_CCDO` | 9.830   | 3,1 %                                     |

Sin los servicios de migración, la tasa de 5xx de la plataforma es muy baja.

**Rutas inexistentes.** Además del total anterior hubo 502.379 pedidos a rutas que no corresponden a ningún servicio. api-helios los rechaza en unos 3 ms (p50 2,8 ms, p95 5,6 ms), sin llegar a la base de datos. Ese tiempo es una referencia útil del costo mínimo de la capa: recibir, rechazar y registrar.

### f. Cómo registra api-helios cada petición

api-helios escribe dos veces en su tabla de registro por cada petición: una al comenzar y otra al terminar. Sobre 6,13 millones de solicitudes del 01/09 se midió que la primera escritura ocurre 0,8 ms después del inicio (p99 1,4 ms), es decir, **queda dentro de la latencia medida**; la segunda queda fuera. Los tiempos son compatibles con una escritura sincrónica.

Esto importa para comparar en igualdad de condiciones: la latencia de api-helios incluye el costo de su propio registro, mientras que el gateway emite su registro (`peticion_completada`) después de escribir la respuesta (A32).

Un detalle de los datos: el campo de duración que guarda api-helios está desplazado exactamente 3 horas respecto de fin − inicio, probablemente por zona horaria. Por eso todas las latencias de esta sección se calcularon como fin − inicio.

### g. Alcance de la comparación

El registro de api-helios guarda solo el inicio y el fin de cada petición. El gateway, en cambio, divide el tiempo en tres partes: espera de conexión, tiempo de la fuente y tiempo propio (A28). Por eso esta línea base sirve para comparar **tiempos totales** y como referencia de volumen, forma de la carga y tasa de errores. La comparación del tiempo propio de cada capa se hará en el entorno del experimento de Release 3, instrumentando api-helios de la misma manera.

### h. Qué significa para Release 3

- **Margen de referencia.** Con un p95 global de 94,4 ms —74,9 ms en el perfil más frecuente—, ese es el orden de magnitud contra el que se medirá la sobrecarga del gateway.
- **Carga del experimento.** La carga sintética debe reproducir la concentración real (pocos servicios con la mayor parte del tráfico) y los tres perfiles en proporciones similares: 86 % registro único, 10 % escritura, 5 % conjunto de resultados.
- **Niveles de carga.** 88,6 solicitudes por segundo representan la operación normal; 518, el pico observado. Las pruebas de estrés deben superar ese pico.

---

## 2. Core completo

El core es la parte del gateway que es igual para todas las fuentes: recibe la petición, decide si se atiende, la entrega al conector que corresponde y registra lo que ocurrió. En Release 1 se construyó su base (enrutamiento y registro de conectores). En esta etapa se completaron sus tres capacidades transversales.

### a. Autenticación y autorización

Antes de ejecutar un servicio, el gateway necesita saber **quién** lo invoca (autenticación) y **si tiene permiso** para invocarlo (autorización). Las dos verificaciones ocurren en el core, antes de que la petición llegue a cualquier conector.

El consumidor se identifica con un token firmado (JWT). El gateway verifica la firma **localmente**, con las claves públicas que ya tiene cargadas, sin consultar a un servicio externo en cada petición. Así la verificación no suma latencia de red a la medición.

El algoritmo de firma lo fija la configuración de la clave, nunca el propio token. Esto impide ataques conocidos, como enviar un token "sin firma" o firmado con otro algoritmo. Además se verifica que el token esté vigente, con 30 segundos de tolerancia de reloj, y que esté dirigido al gateway.

Una vez identificado el consumidor, la autorización se resuelve con un **permiso explícito por servicio**: si el consumidor no tiene permiso para el servicio que pide, la petición se rechaza.

| Situación | Respuesta |
|---|---|
| Token ausente, sin firma, con firma inválida, vencido o dirigido a otro destinatario | `401` |
| Token válido, pero el consumidor no tiene permiso sobre el servicio | `403` |

**Ubicación:** `internal/nucleo/auth/`. **Decisiones:** A10, A11, A12, A25, A37.

### b. Observabilidad

La observabilidad permite saber qué pasó en cada petición y, sobre todo, **separar cuánto tardó el gateway y cuánto tardó la fuente**. Esa separación es la que permite comparar con la línea base de la sección 1.

La base son **cuatro marcas de tiempo por petición**, que toma el conector: cuándo pide la conexión, cuándo la obtiene, cuándo invoca a la fuente y cuándo recibe la respuesta. Con ellas el tiempo total se divide en tres partes: espera de conexión, tiempo de la fuente y tiempo propio del gateway.

Cada petición produce exactamente **una línea de log** (`peticion_completada`) con su resultado y esa descomposición, incluso cuando se rechaza antes de llegar a la fuente.

A eso se suman **métricas** publicadas para Prometheus —histogramas de latencia, estado de cada fuente, ocupación de conexiones y rechazos— y **trazas**, que registran en detalle una muestra del 10 % de las peticiones para limitar el costo de observar.

**Ubicación:** `internal/observabilidad/`, `internal/contrato/grabador.go`. **Decisiones:** A28 a A33.

### c. Control de tráfico

El control de tráfico evita que un consumidor sature un servicio con demasiadas peticiones. Cada par consumidor–servicio tiene una cuota de peticiones por minuto, que se controla con una **ventana deslizante**.

El control se aplica después de autorizar y antes de tocar la fuente, de modo que una petición rechazada no le genera carga.

Se descartó el *token bucket* mencionado en la Entrega 1: agrega un parámetro de ráfaga que el caso no necesita (A34).

| Situación | Respuesta |
|---|---|
| El consumidor superó su cuota para el servicio | `429`, con la cabecera `Retry-After` indicando cuántos segundos esperar |

**Ubicación:** `internal/nucleo/cuotas/`. **Decisión:** A34.

### d. Propagación de identidad

Además de las tres capacidades anteriores, el core puede **pasar a la fuente datos de quién invoca**: el consumidor, el usuario del token o la IP de origen. Lo hace desde una lista cerrada de datos permitidos y **nunca reenvía el token original**.

| Situación | Respuesta |
|---|---|
| El servicio exige un dato del token que no viene en él | `403` |

**Ubicación:** `internal/nucleo/extraccion/`. **Decisión:** A35.

---

## 3. Conector PostgreSQL

**Qué resuelve.** Permite exponer como servicios del gateway funciones escritas en una base de datos PostgreSQL, del mismo modo que el conector Oracle de Release 1 lo hace con procedimientos PL/SQL.

**Cómo funciona.**

- **Arranque.** Abre un pool de conexiones y verifica que la base responda. Si la fuente declara una función de prueba, la ejecuta; con eso confirma que el camino completo funciona y no solo la conexión.
- **Ejecución.** Invoca la función por nombre de argumento: `SELECT … FROM funcion(arg => $1, …)`. Los valores se envían siempre como parámetros, **nunca concatenados al texto SQL**, lo que evita la inyección.
- **Respuesta.** La función devuelve código, cabeceras y cuerpo, con las mismas dos formas que en Oracle. El gateway entrega el cuerpo **sin modificarlo**.
- **Errores.** Si la función lanza `RAISE EXCEPTION` sin código (SQLSTATE `P0001`), se trata como un rechazo de negocio y el consumidor recibe `400` con ese mensaje. Cualquier otro error del motor da `502` sin detalle interno; el mensaje original queda solo en el log.
- **Saturación.** Si todas las conexiones están ocupadas y la cola se llena, responde `503` en lugar de acumular espera.

**Ubicación:** `internal/conector/postgres/postgres.go` (422 líneas). **Decisiones y resoluciones:** A20, A26, A27, A28, R7, R8.

**Diferencia con los otros conectores:** el límite de 32 MB para la respuesta se controla después de leerla, porque el driver de PostgreSQL lee la fila completa antes de devolverla. Oracle y HTTP, en cambio, cortan durante la lectura.

---

## 4. Conector HTTP

**Qué resuelve.** Permite exponer como servicios del gateway APIs HTTP existentes. Tiene dos modos de uso.

**Modo estructurado.** El servicio declara qué parámetros envía y dónde los coloca: en la ruta, en la consulta, en una cabecera o en el cuerpo. El gateway arma la petición hacia la API y **solo envía lo declarado**.

**Modo passthrough (`/**`).** El gateway reenvía la petición tal como llegó: método, resto de la ruta, consulta y cuerpo. Sirve para publicar una API completa sin declarar cada endpoint. Dos reglas de seguridad:

- El **token del consumidor no se reenvía** al upstream.
- Si el upstream responde un error `5xx`, el gateway **reemplaza su cuerpo** por un error propio, para no exponer detalles internos. El original queda en el log.

**Comportamiento ante fallas.**


| Situación                                          | Respuesta                                                                |
| --------------------------------------------------- | ------------------------------------------------------------------------ |
| No se pudo conectar (conexión rechazada, DNS, TLS) | **Un único reintento**; si vuelve a fallar, `503`                       |
| Falla después de haber enviado la petición        | `502`, **sin reintento**, para no ejecutar dos veces la misma operación |
| Se agotó el tiempo                                 | `504`                                                                    |
| El upstream responde una redirección `3xx`          | No se sigue: se devuelve al consumidor                                   |

**Ubicación:** `internal/conector/http/http.go` (456 líneas). **Decisiones y resoluciones:** A14, A15, A20, A38, R9, R10.

### Incorporación sin tocar el core

El objetivo de agregar estos dos conectores era comprobar que el modelo se extiende sin modificar el core. Lo que se verificó:

- El core (`internal/nucleo`) y el contrato (`internal/contrato`) no importan ningún conector ni driver.
- El test `TestSoloBibliotecaEstandar` confirma que el contrato depende solo de la biblioteca estándar de Go.
- Fuera de los conectores, el cambio se reduce a **dos líneas de import** en `cmd/gateway/main.go`, una migración de base de datos y datos de ejemplo.

Corresponde aclarar el alcance de esta afirmación: no modificar el core no significa no recompilar. Agregar un conector requiere recompilar el binario (A8).

---

## 5. Pruebas

### a. Cómo se ejecutaron

- **Pruebas unitarias**: corren sin dependencias externas.
- **Pruebas de integración**: levantan bases **reales** en contenedores (PostgreSQL 17 y Oracle Free 23) en lugar de simularlas.
- Todas se ejecutaron con el detector de condiciones de carrera de Go (`-race`), el 10/10/2026.


| Ejecución                                                 | Resultado               |
| ---------------------------------------------------------- | ----------------------- |
| Compilación (`go build`) y análisis estático (`go vet`) | Sin errores             |
| Pruebas unitarias                                          | **106 tests, 0 fallas** |
| Pruebas unitarias + integración                           | **133 tests, 0 fallas** |
| Cobertura del código (unitarias + integración)           | **85,2 %**              |

### b. Pruebas funcionales del conector PostgreSQL

Contra una base PostgreSQL 17 real:


| Test                                           | Qué demuestra                                                                                                                                                      |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `TestVerificacionYTerna`                       | La fuente se verifica al arrancar y una función devuelve código, cabeceras y cuerpo correctos                                                                     |
| `TestTraduccion`                               | `RAISE EXCEPTION` → `400` con el mensaje; otro error del motor → `502` sin detalle interno; un rechazo de negocio `422` llega intacto; el tiempo agotado → `504` |
| `TestJSONClobYCuerpo`                          | Un cuerpo de unos 60 000 caracteres con acentos y otros caracteres especiales vuelve idéntico, byte por byte                                                       |
| `TestFechas`                                   | Fechas y horas llegan correctas a la función                                                                                                                       |
| `TestArgumentoOpcionalAgregado`                | Agregar un argumento opcional en la función no rompe el servicio                                                                                                   |
| `TestSaturacion`                               | Con 2 conexiones y 6 peticiones simultáneas, 4 se atienden y 2 reciben `503`                                                                                        |
| `TestSentenciaSinConcatenarValores` (unitario) | Los valores nunca se escriben en el texto SQL                                                                                                                       |

### c. Pruebas funcionales del conector HTTP

Contra servidores HTTP reales levantados dentro del test:


| Test                         | Qué demuestra                                                                                                                                      |
| ---------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `TestInvocacionEstructurada` | Cada parámetro llega a su lugar (ruta, consulta, cabecera, cuerpo); los números decimales llegan sin pérdida; una cabecera no declarada no llega |
| `TestPassthrough`            | La petición se reenvía tal como llegó y **el token del consumidor no llega al upstream**                                                          |
| `TestRedireccionNoSeSigue`   | Un `302` del upstream se devuelve al consumidor sin seguirlo                                                                                         |
| `TestConexionRechazada`      | Ante una conexión rechazada hay exactamente 2 intentos y luego `503`                                                                                |
| `TestFallaDespuesDeEscribir` | Si la falla ocurre después de enviar la petición, no se reenvía: `502`                                                                            |
| `TestTiempoAgotadoYLimite`   | Tiempo agotado → `504`; respuesta mayor al límite → `502`                                                                                         |
| `TestVerificacion`           | La verificación al arrancar funciona con y sin ruta de prueba                                                                                      |

### d. Pruebas del core

El core se prueba con un conector de prueba (`conectorfalso`), que aísla su comportamiento del de cualquier fuente real.


| Capacidad                 | Tests                                                                         | Qué demuestran                                                                                                                                            |
| ------------------------- | ----------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Autenticación            | `TestAutenticarAdversos`, `TestAdversosHTTP`, `TestToleranciaReloj`           | Token sin firma, firmado con la clave pública como secreto, con clave desconocida, vencido o dirigido a otro destinatario → `401`                         |
| Autorización             | `TestSinGrantHTTP`, `TestAutorizar`                                           | Token válido sin permiso → `403`                                                                                                                          |
| Control de tráfico       | `TestCuotaHTTP`, `TestVentanaDeslizanteAproximada`, `TestRetryAfterRespetado` | Al superar la cuota → `429` con `Retry-After`; quien respeta la espera no vuelve a ser rechazado                                                           |
| Observabilidad            | `TestCorteA28`, `TestPeticionCompletadaSiempre`, `TestMetricas`               | Las tres partes del tiempo suman el total; siempre hay una línea de log por petición; las métricas no usan etiquetas que disparen la cantidad de series |
| Identidad                 | `TestParametrosAlConector`, `TestTokenSubObligatorio`                         | Los datos del consumidor llegan a la fuente; si falta un dato obligatorio del token → `403`                                                                |
| Recarga de configuración | `TestRecargaRechazadaConservaAnterior`, `TestRecargaConPeticionEnCurso`       | Una configuración inválida se rechaza y el gateway sigue sirviendo con la anterior; una petición en curso termina sin cortarse                          |

### e. Regresión sobre Oracle

Los 9 tests de integración del conector Oracle de Release 1 siguen pasando contra Oracle Free 23 real: verificación, enlace por nombre, traducción de errores, textos largos con caracteres especiales, fechas, argumentos opcionales, tiempo agotado, saturación y respuestas de 1, 5 y 10 MB.

### f. Cobertura por componente


| Componente                            | Cobertura  |
| ------------------------------------- | ---------- |
| Autenticación (`nucleo/auth`)        | 93,3 %     |
| Control de tráfico (`nucleo/cuotas`) | 90,7 %     |
| Observabilidad (`observabilidad`)     | 83,9 %     |
| Conector PostgreSQL                   | 76,1 %     |
| Conector HTTP                         | 85,5 %     |
| Conector Oracle                       | 88,3 %     |
| **Total**                             | **85,2 %** |

Las latencias de esta corrida no se informan: el detector de carreras las distorsiona. Se medirán en una corrida dedicada, como parte de la comparación con la línea base.
