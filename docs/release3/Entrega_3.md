# PROYECTO II

**Singularity Gateway: Modelo Unificado para Gestión de Fuentes de Servicios Heterogéneos mediante Ejecución Derivada al Runtime Nativo**

Entrega 3 — Release 3: Evaluación

San Lorenzo — 11 · 2026
Facultad Politécnica — Universidad Nacional de Asunción
Brian Nicolás Duré Aquino

---

## Alcance de esta entrega

Esta entrega evalúa el gateway construido en los Releases 1 y 2. Comprende:

1. **Pruebas de estrés**: comportamiento bajo carga incremental, sostenida, en picos, más allá del límite, con una fuente saturada, con una fuente caída y con cuerpos grandes concurrentes.
2. **Pruebas de seguridad** de la sección 2.3.5 del anteproyecto.
3. **Comparativa de rendimiento** frente a la línea base de api-helios medida en la Entrega 2.
4. Los **hallazgos** de las pruebas y cómo se resolvieron.

**Cambios de alcance respecto del plan.**

- El **conector LLM** pasa a una fase posterior de mejoras. Release 3 se concentra en la evaluación.
- El **experimento 2** (brazos `legacy_dispatch`, `direct` y configuración cacheada en PL/SQL) queda fuera: requiere la firma del paquete core de api-helios, que no se obtuvo.
- **La comparativa no se hace sobre la misma infraestructura.** Reproducir api-helios exige dos bases de datos (la de helios y la de su fuente de servicio) además del propio api-helios, algo que no es viable en el equipo del laboratorio. Para esta entrega se comparan las mediciones del laboratorio con la línea base de producción, y se explica qué partes de esa comparación son válidas y cuáles no (sección 5). Para el informe final se prevé repetirla en cada ambiente.

Las referencias del tipo A28 o R15 remiten al documento de decisiones de arquitectura y a las resoluciones tomadas con el autor.

---

## 1. Laboratorio y método

### a. Entorno

| Elemento | Configuración |
|---|---|
| Equipo | Mac de 8 CPU, Docker Desktop. Todo corre en la misma máquina |
| Gateway | Imagen de producción (Debian slim + Instant Client), limitada a **2 CPU y 512 MB sin swap** |
| Fuentes | Oracle Database Free (limitada por licencia a 2 hilos), PostgreSQL 17 y un upstream HTTP (nginx) |
| Pools | 10 conexiones y factor de cola 2 en todas las fuentes: hasta 20 peticiones esperando (A27) |
| Catálogo | Propio de las pruebas (`catalogo_estres`), sin cuotas, cargado por semilla versionada (A44 §3) |
| Generador | k6 1.0.0 con modelo **abierto** (tasa de llegada fija): si el gateway se demora, k6 no baja la tasa, como pasa con clientes reales |

### b. Carga

La carga reproduce la mezcla de la línea base: **85,7 % registro único, 9,6 % escritura y 4,6 % conjunto de resultados**, cada perfil sobre un procedimiento del paquete `PKG_ESTRES` en Oracle. Los cuerpos de escritura son de unos 500 bytes, porque la línea base no registra el tamaño de entrada.

### c. Qué se mide

Cada petición deja una línea `peticion_completada` en el log (A32) con cuatro marcas tomadas por el conector con reloj monótono (A28). De ahí salen tres tiempos:

- **Total**: desde que llega la petición hasta que se escribe la respuesta.
- **Runtime**: lo que tarda la fuente (Oracle, PostgreSQL o el upstream).
- **Propio del gateway**: total menos runtime y espera de conexión. Es lo que cuesta la capa de integración: autenticación, enrutamiento, parámetros, envelope y escritura de la respuesta.

Los percentiles se calculan sobre todas las líneas, no sobre una muestra. Cada corrida se valida: la cantidad de líneas debe coincidir con las peticiones que k6 envió, y todas deben llevar la misma versión de catálogo. Los resultados se agregan además en ventanas de 10 segundos.

---

## 2. Pruebas de estrés

### a. Carga incremental: dónde está la capacidad

Escalones de 100 a 4000 peticiones por segundo, cada uno sostenido durante 100 segundos. Mediana de las ventanas de cada meseta:

| Carga (rps) | Total p95 | Propio p95 | Runtime p95 | Espera de conexión p95 | 503 |
|---|---|---|---|---|---|
| 100 | 3,76 ms | 1,84 ms | 2,63 ms | 0,04 ms | 0 |
| 200 | 2,46 ms | 1,42 ms | 1,69 ms | 0,03 ms | 0 |
| 400 | 1,71 ms | 0,96 ms | 1,20 ms | 0,01 ms | 0 |
| 600 | 1,85 ms | 1,29 ms | 1,25 ms | 0,01 ms | 5 de 59.743 |
| 800 | 2,21 ms | 1,61 ms | 1,33 ms | 0,01 ms | 86 de 79.789 |
| **1000** | **2,50 ms** | **1,72 ms** | **1,43 ms** | **0,01 ms** | **228 de 99.811 (0,2 %)** |
| 1300 | 13,4 ms | 5,51 ms | 3,23 ms | 5,62 ms | 1,6 % |
| 1600 | 34,4 ms | 9,64 ms | 5,96 ms | 27,5 ms | 9,2 % |
| 2000 | 37,8 ms | 8,95 ms | 6,15 ms | 31,2 ms | 22,8 % |
| 4000 | 36,7 ms | 10,3 ms | 7,86 ms | 28,9 ms | 69,8 % |

**La capacidad operativa es de unas 1000 peticiones por segundo**, con un p95 total de 2,5 ms y un tiempo propio de 1,7 ms. El codo está en 1300: a partir de ahí la espera de conexión pasa a dominar y el gateway rechaza el exceso.

**Todo el exceso sale como 503 `SATURACION`.** En toda la corrida no hubo ningún 500, 502 ni 504. Es el comportamiento que define A27: cuando la cola de una fuente se llena, el gateway rechaza de inmediato en lugar de acumular peticiones que terminarían por plazo vencido.

**A baja carga la latencia es mayor.** El p95 a 100 rps (3,8 ms) duplica el de 400 rps (1,7 ms). La hipótesis es la gestión de frecuencia de la CPU con poca carga; no se midió.

### b. Carga sostenida: si algo se degrada con el tiempo

600 peticiones por segundo durante 30 minutos (1.080.000 peticiones).

- **p95 total de 1,8 ms** (mediana de las ventanas) y **0,02 % de 503**.
- Por perfil, el tiempo propio en p95 fue de 0,75 ms (conjunto), 1,37 ms (registro único) y 1,60 ms (escritura).
- **Memoria de 57 a 82 MB**, estable al final; sin crecimiento de goroutines ni de conexiones.
- En el minuto 3 hubo un minuto de interferencia de otro proceso de la máquina (una ventana con p95 de 18,7 ms). Se deja como condición de la corrida.

### c. Picos

Base de 90 rps (la carga normal de producción) con tres picos de 30 segundos:

| Pico | Rechazos | Total p95 en el pico | Recuperación |
|---|---|---|---|
| 600 rps | 0 | 1,9 ms | inmediata |
| 1200 rps | 0 | 2,4 ms | inmediata |
| 2400 rps | 35 % (503) | 35,6 ms | en la ventana siguiente |

El pico de producción (518 rps) queda por debajo del primer escalón, que se absorbe sin rechazos.

### d. Ruptura

Rampa continua hasta 6000 rps.

- **El proceso no cae.** Todo lo que supera la capacidad sale como 503.
- Las peticiones atendidas bajan de unas 1650 a unas 1000 por segundo en el extremo: rechazar también consume CPU.
- Al terminar la rampa, el gateway vuelve a 3,7 ms de p95 a 90 rps sin intervención.
- k6 no llegó a enviar 3521 peticiones (0,16 %) por falta de usuarios virtuales: es un límite del generador, no del gateway.

### e. Aislamiento entre fuentes

**Una fuente saturada.** Un servicio de 50 ms recibió 800 rps, cuatro veces lo que su pool puede atender. Atendió unas 195 rps (el máximo teórico es 200) y rechazó el resto. Los servicios testigo de Oracle y PostgreSQL, que comparten la misma base pero no el pool, no cambiaron su latencia ni tuvieron errores.

**Una fuente caída.** Oracle se detuvo durante 3 minutos con carga en curso.

- Las peticiones a Oracle se rechazaron en menos de 0,5 ms con 503 `FUENTE_NO_DISPONIBLE`, sin esperar el plazo.
- PostgreSQL y HTTP no tuvieron errores.
- Al volver Oracle, la fuente se recuperó sola (A21).
- En el instante del corte hubo **3 respuestas 502**: peticiones que ya tenían conexión cuando Oracle se cayó. Ver hallazgo H2.

**Repetición con la corrección R16 (31/10).** Mismo guion: Oracle detenido 3 minutos con carga en curso.

| | Antes (29/10) | Después (31/10) |
|---|---|---|
| 502 en el instante del corte | 3 | 5 |
| La fuente pasa a no disponible | 117 ms después del primer corte, por las conexiones nuevas que fallan | **46 ms** después, por los mismos cortes |
| 503 `FUENTE_NO_DISPONIBLE` durante la caída | 24.077 | 24.149 |
| Errores en PostgreSQL y HTTP | 0 | 0 |
| Recuperación al volver Oracle | Automática | Automática |

La cantidad de 502 depende de cuántas peticiones estaban en curso en el instante del corte: no es una regresión. En este laboratorio la diferencia de tiempo es chica porque las conexiones nuevas fallan de inmediato. La corrección importa más cuando hay poco tráfico, o cuando una conexión nueva tarda en fallar, como ante una partición de red; ese caso no se midió.

### f. Memoria: tamaño de cuerpo × concurrencia

Cuerpos de 1, 5 y 9,5 MB con 5, 10, 25 y 50 clientes simultáneos.

**Antes de la corrección** (28/10):

| Cuerpo | Resultado |
|---|---|
| 1 MB | Sin problemas; máximo de ~175 MB de memoria |
| 5 MB | **El proceso murió por falta de memoria** (OOM) con 50 clientes |
| 9,5 MB | **OOM** con 25 clientes |

Ver hallazgo H1.

**Después de la corrección R15** (31/10, presupuesto de 64 MB de cuerpos en curso):

| Cuerpo | Memoria máxima | ¿Cayó? | 5 clientes | 10 clientes | 25 clientes | 50 clientes |
|---|---|---|---|---|---|---|
| 1 MB | 166 MB | No | sin rechazos | sin rechazos | sin rechazos | sin rechazos por presupuesto¹ |
| 5 MB | 207 MB | **No** | 57/s, sin rechazos | 57/s, sin rechazos | 56/s atendidas, resto 503 | 47/s atendidas, resto 503 |
| 9,5 MB | 196 MB | **No** | 36/s, sin rechazos | 31/s atendidas, resto 503 | 21/s atendidas, resto 503 | 13/s atendidas, resto 503 |

¹ Con 1 MB los 4.286 rechazos son de la cola de la fuente (A27), no del presupuesto: 50 clientes superan las 30 plazas (10 conexiones y 20 en cola).

**El proceso ya no muere por falta de memoria**, ni con los casos que antes lo tiraban: la memoria máxima no pasó de 207 MB sobre 512. Mientras la suma de cuerpos entra en el presupuesto no hay rechazos; por encima, el exceso se rechaza en el borde en menos de 0,1 ms (p95 de 97 µs), sin leer el cuerpo.

**Dos efectos a tener en cuenta:**

- **Con 9,5 MB lo atendido cae de 36 a 13 por segundo.** Los clientes de la prueba reintentan sin pausa: con 50 clientes hubo unos 800 rechazos por segundo, y cada intento empieza a subir 9,5 MB antes de ser cortado. Ese tráfico consume red y CPU del gateway. Con clientes que esperan antes de reintentar, como indica `Retry-After`, el efecto sería menor; no se midió.
- **La mayoría de los rechazos le llegan al cliente como conexión cortada, no como 503** (111.272 de 139.972 con 9,5 MB). El gateway responde y cierra sin leer el cuerpo, igual que con el 413, y el cliente todavía está enviando. Se decidió mantener ese comportamiento y documentarlo (R19): drenar el cuerpo no ocupa memoria, pero sí red y una conexión por cada cliente rechazado. La guía de operación recomienda a los consumidores de cuerpos grandes enviar `Expect: 100-continue`: con esa cabecera el cliente no manda el cuerpo hasta que el gateway lo pide, y recibe el 503 limpio.

---

## 3. Pruebas de seguridad

### a. Cómo se ejecutaron

En tres niveles complementarios:

- **Tests de unidad** (`make test`, con detector de condiciones de carrera) sobre cada componente.
- **Tests de integración** (`make integracion`) contra Oracle Free y PostgreSQL 17 reales.
- **Verificación de caja negra** (`herramientas/seguridad/verificar.sh`): la imagen del gateway contra fuentes reales, sin nada simulado. Cada caso se guarda con su petición, su respuesta y el log.

La matriz completa, que relaciona cada punto de 2.3.5 con sus tests y casos, está en `docs/release3/seguridad/matriz_2.3.5.md`.

### b. Resultados

**62 de 62 casos de caja negra cumplen** (corrida del 30/10/2026, después de aplicar las correcciones de la sección 4).

| Punto de 2.3.5 | Casos | Qué se verificó |
|---|---|---|
| Autenticación | 14 | Sin credencial en cada tipo de fuente; tokens adversos: `alg: none`, HS256 firmado con la clave pública, `kid` desconocido, vencido, audiencia ajena, sin vencimiento, mal formado y con otro esquema. Todos 401 |
| Autorización | 8 | Consumidor sin permisos en cada tipo de fuente; consumidor con permiso solo sobre otro servicio. Todos 403; el consumidor autorizado, 200 |
| Inyección y validación | 13 | Seis cargas de inyección SQL y PL/SQL en Oracle y PostgreSQL vuelven como texto literal; cabecera y cuerpo enlazados sin alterar; tipo inválido, JSON mal formado y consulta mal formada rechazados con 400 antes de llegar a la fuente; recorrido de directorios por el passthrough rechazado; la fuente sigue intacta después |
| Credenciales | 14 | La base de configuración, el snapshot en disco, los endpoints de diagnóstico y el log en nivel DEBUG no contienen ningún secreto; la superficie administrativa no responde en el puerto público y exige su propia credencial; una fuente no puede leer la configuración del proceso |
| Errores | 7 | Ningún error nativo de Oracle o PostgreSQL llega al consumidor; el mensaje de la aplicación (rango reservado) sí llega, sin el código del motor; un 500 de la fuente no pasa; las cabeceras no admitidas se descartan |
| Tráfico | 4 | Un consumidor que excede su cuota recibe 429 con `Retry-After` y no afecta a otro consumidor del mismo servicio; un `X-Forwarded-For` de origen no confiable se ignora |
| Registro | 1 | El log completo de la corrida no contiene secretos |

### c. Vulnerabilidades de dependencias

`govulncheck` encontró **12 vulnerabilidades alcanzables, todas en la biblioteca estándar de Go 1.26.8** y en `golang.org/x/net` v0.58.0 (HTTP/2, certificados X.509, plantillas HTML del ABM). Ninguna está en el código del proyecto. Se corrigen con Go 1.26.10 y `x/net` v0.60.0. **En este release el toolchain se deja como está** (R20): actualizarlo habría cambiado la versión de Go entre corridas del mismo release. Se registra como limitación. En el despliegue actual el listener público sirve HTTP/1.1 sin TLS (el TLS termina en el balanceador, A42), así que las vulnerabilidades del servidor HTTP/2 no son alcanzables por la red, aunque el código esté en el grafo de llamadas.

### d. Lo que no se pudo verificar

- **Transporte y TLS.** El laboratorio no tiene TLS de extremo a extremo. Se verifica en el entorno de despliegue.
- **El rango reservado de la aplicación** (los mensajes que el procedimiento escribe para el consumidor) se verifica por revisión de los procedimientos, no por comportamiento del gateway: su contenido lo decide quien escribe el procedimiento (A26).

---

## 4. Hallazgos y correcciones

Las pruebas encontraron cuatro problemas que ninguna decisión de arquitectura cubría. Se resolvieron con el autor (R15 a R18) y se corrigieron antes de cerrar la entrega.

### H1. Cuerpos grandes concurrentes agotan la memoria (R15)

**Qué pasó.** Con 25 cuerpos de 9,5 MB en curso, el proceso de 512 MB murió por falta de memoria. Cada petición en curso ocupa entre 2,5 y 3 veces su cuerpo: el cuerpo leído, su validación y la copia hacia el driver.

**Por qué no lo frenó nada.** A42 limita el tamaño de **cada** cuerpo (10 MB), no la suma de los que están en curso. La cola por fuente (A27) llega tarde: el cuerpo ya se leyó cuando la petición entra a la cola.

**Corrección.** Un presupuesto de bytes en curso en el borde, de 64 MB por defecto (`SING_CUERPOS_EN_VUELO_MAX_BYTES`). Cada petición reserva el tamaño que declara **antes de leer el cuerpo** y lo devuelve al terminar. Si no hay lugar, se rechaza de inmediato con 503 `SATURACION`, sin leer el cuerpo. No se agrega ningún código de error nuevo.

### H2. El corte de una conexión ya tomada no cuenta como falla de conexión (R16)

**Qué pasó.** Al caerse Oracle, tres peticiones que ya tenían conexión recibieron 502. Esas fallas no contaban para la regla que pasa una fuente a no disponible después de tres fallas de conexión seguidas (A41), así que la detección dependía solo de los intentos de conexión posteriores.

**Corrección.** El código de respuesta sigue siendo 502: la operación pudo haberse ejecutado en la base antes del corte, así que el resultado es incierto y no corresponde reintentar ni responder 503. Pero ahora **cuenta para la regla de tres fallas**. El conector marca el error (es quien sabe qué código del motor significa «se perdió la conexión»), y el núcleo solo lee la marca, sin conocer el driver.

El mismo criterio se aplicó al conector PostgreSQL: sesión terminada por el servidor (SQLSTATE `57P01` a `57P03`), excepciones de conexión (clase `08`) y cortes de red a mitad de la ejecución. Se verificó contra PostgreSQL real terminando la sesión con `pg_terminate_backend` mientras ejecutaba.

### H3. Una fuente podía leer cualquier variable del proceso (R17)

**Qué pasó.** Las credenciales de las fuentes se escriben en la configuración como referencias (`{"$secreto":"NOMBRE"}`), que el gateway resuelve contra las variables de entorno (A22). La resolución no tenía restricciones: una fuente podía referenciar la cadena de conexión de la base de configuración o la credencial administrativa. En una fuente HTTP hacia un destino externo, ese valor saldría del gateway. Requiere permiso de escritura sobre el catálogo, pero contradice el punto de 2.3.5 según el cual un conector no accede a recursos de otro.

**Corrección.** Solo se resuelven nombres con el prefijo `SING_SECRETO_`. Cualquier otro deja la fuente no disponible sin consultar el entorno, y la pantalla de administración rechaza el nombre al guardarlo.

**Limitación que queda.** El prefijo separa los secretos de las fuentes de la configuración del proceso, pero no separa los secretos de una fuente de los de otra.

### H4. Un `;` sin codificar hacía desaparecer un parámetro (R18)

**Qué pasó.** En `?monto=1;DROP`, la biblioteca estándar de Go descarta el par completo. El parámetro llegaba a la fuente como ausente, o con su valor por defecto, sin que nadie lo notara. No había inyección (el valor nunca llegaba), pero sí una alteración silenciosa de la petición.

**Corrección.** Si la consulta no se puede descomponer limpia, se responde 400 `PARAMETRO_INVALIDO` antes de llegar a la fuente.

### Qué tocaron las correcciones

A diferencia de los conectores de Release 2, que no modificaron el núcleo, estas correcciones sí lo hacen: el núcleo es el lugar donde corresponde aplicar reglas que valen para todas las fuentes. Se mantuvieron las invariantes: el vocabulario de errores no cambió y el núcleo sigue sin conocer ningún driver. El cambio total es de 21 archivos, con unas 115 líneas de código y 230 de tests.

---

## 5. Comparativa con la línea base de api-helios

### a. Qué se puede comparar y qué no

El diseño del experimento 1 pedía medir los dos sistemas sobre la misma infraestructura, con la misma base y la misma condición de TLS, de modo que la única diferencia fuera la capa de integración. No fue posible: reproducir api-helios exige replicar dos bases de datos además de la aplicación. Esta sección compara, entonces, **mediciones del laboratorio con mediciones de producción**, y eso limita lo que se puede afirmar:

| Comparación | ¿Válida? | Por qué |
|---|---|---|
| Latencia total del gateway contra la de api-helios | **No** | En el laboratorio la fuente responde en ~1 ms; en producción los procedimientos tardan decenas de milisegundos. La diferencia de totales mediría las bases, no las capas |
| Costo propio del gateway contra la latencia de producción | **Sí, como orden de magnitud** | Responde a la pregunta del criterio de aceptación: cuánto agrega la capa respecto de lo que hoy tarda una petición. El hardware difiere |
| Capacidad del gateway contra la demanda real | **Sí, con salvedades** | La demanda es un dato de producción; la capacidad se midió con procedimientos triviales y en otro hardware |
| Costo de rechazar una ruta inexistente en los dos sistemas | **Sí, la más directa** | Ninguno de los dos llega a la base: se compara solo la capa (recibir, rechazar, registrar). El hardware sigue siendo distinto |

### b. Costo propio frente a la latencia de producción

| Perfil | p95 de api-helios (producción) | Costo propio del gateway, p95 (laboratorio) | Proporción |
|---|---|---|---|
| Registro único (85,7 % del tráfico) | 74,9 ms | 1,37 ms | 1,8 % |
| Escritura (9,6 %) | 82,0 ms | 1,60 ms | 2,0 % |
| Conjunto de resultados (4,6 %) | 149,0 ms | 0,75 ms | 0,5 % |
| Global | 94,4 ms | 1,72 ms (a 1000 rps, toda la mezcla) | 1,8 % |

El costo propio del gateway se tomó de la corrida sostenida a 600 rps, por perfil, y del escalón de 1000 rps de la incremental para el global. **Es del orden del 2 % del p95 que hoy observa un consumidor de api-helios.**

Dos salvedades:

- El costo propio de api-helios **no se conoce**: su registro solo guarda inicio y fin. Lo que muestra la tabla es cuánto pesa la capa del gateway dentro de la latencia actual, no cuánto más rápida o lenta es que api-helios.
- El costo propio se midió en el hardware del laboratorio. En otro hardware cambia la magnitud, no el orden.

### c. Capacidad frente a la demanda real

| Demanda de producción (ambas réplicas) | Valor | Capacidad del laboratorio (una instancia, 2 CPU) |
|---|---|---|
| Carga sostenida en horario hábil | 88,6 rps | ~1000 rps operativas: **11 veces** |
| Pico en un segundo | 518 rps | Picos de 600 y 1200 rps sin rechazos |
| Pico de escritura | 389 rps | — |

**CPU por petición.** En la corrida sostenida el gateway consumió 1,23 ms de CPU por petición, con logs, métricas y trazado al 10 % incluidos. Con esa cifra, la carga sostenida de producción ocupa unos 0,11 núcleos y el pico, unos 0,64.

**Lo que limitaría en producción es el pool, no el gateway.** Con procedimientos que tardan decenas de milisegundos, cada petición retiene una conexión más tiempo. Por la ley de Little, 518 rps con una mediana de 33 ms son unas 17 peticiones simultáneas, y en producción se observaron hasta 112. Con el pool del laboratorio (10 conexiones y 20 en cola por fuente), esa carga se rechazaría como `SATURACION`. El tamaño del pool de cada fuente debe fijarse con la concurrencia real de sus servicios, no con la del laboratorio.

### d. Costo mínimo de la capa: rechazar una ruta inexistente

| | p50 | p95 | p99 |
|---|---|---|---|
| api-helios (producción, 502.366 peticiones) | 2,8 ms | 5,6 ms | 18,0 ms |
| Gateway (laboratorio, 16.201 peticiones a 90 rps) | 0,06 ms | 0,12 ms | 0,23 ms |

Las dos filas se miden del lado del servidor: desde que llega la petición hasta que se escribe la respuesta. Visto desde el cliente, sumando la red interna de Docker, el gateway da 0,79 ms de mediana y 1,68 ms de p95.

La diferencia es de un orden de magnitud y medio, pero no se debe todo a la capa:

- **Registro.** api-helios registra cada petición en la base de forma sincrónica, dentro de la latencia medida: la primera escritura ocurre 0,8 ms después del inicio (Entrega 2, §1.f). El gateway escribe su registro después de responder (A32). Esta parte de la diferencia es de diseño, no de implementación.
- **Autenticación.** El gateway resuelve la ruta antes de verificar el token, así que su 404 no incluye la verificación de la firma. No se sabe si api-helios verifica el token antes de responder 404.
- **Hardware.** Producción y laboratorio son equipos distintos.

Aun descontando el registro sincrónico, el costo fijo de api-helios para no hacer nada está en el orden de los milisegundos, y el del gateway en el de las décimas de milisegundo.

### e. El criterio de aceptación

El criterio de la Entrega 1 es que **la sobrecarga del gateway en el p95 quede dentro del margen de variabilidad de la línea base**. Con los datos disponibles:

- La sobrecarga en el p95 es de 1,4 a 1,7 ms, un 2 % del p95 de producción.
- **El margen de variabilidad no se puede calcular con la línea base actual**: tiene la distribución de todo el período, pero no cómo varía el p95 de un día a otro o de una hora a otra. Si el p95 diario oscila más de 2 ms, el criterio se cumple.

Para cerrarlo formalmente no hace falta replicar api-helios: alcanza con calcular el p95 por día y por perfil sobre el mismo registro por petición de producción que ya se usó para la línea base.

### f. Qué queda para el informe final

- Repetir la comparación en un ambiente donde corran los dos sistemas sobre la misma base, con api-helios instrumentado con las mismas cuatro marcas de A28. Es lo único que permite comparar el costo propio de ambas capas.
- Medir en ese ambiente la condición de TLS.
- Calcular la variabilidad diaria del p95 de la línea base (punto e).

---

## 6. Costo de observar

El informe separa lo que cuesta la arquitectura de lo que cuesta observarla. En el gateway, el log por petición y las métricas están siempre activos (A29, A32); lo que se configura es la proporción de peticiones que generan traza (A33, 10 % por defecto).

**Método.** Tres corridas iguales de la carga sostenida, 600 rps durante 8 minutos (288.000 peticiones cada una), cambiando solo la proporción de trazado:

| Trazado | Propio p50 | Propio p95 | Propio p99 | Total p95 | CPU por petición |
|---|---|---|---|---|---|
| 0 % | 0,58 ms | 1,40 ms | 1,77 ms | 1,92 ms | 1,25 ms |
| 10 % (defecto) | 0,55 ms | 1,30 ms | 1,66 ms | 1,86 ms | 1,17 ms |
| 100 % | 0,62 ms | 1,38 ms | 1,73 ms | 1,93 ms | 1,29 ms |

**Lectura.**

- **Al 10 %, el costo del trazado no se distingue del ruido.** La corrida sin trazado dio un p95 *mayor* que la del 10 %: la diferencia entre corridas iguales es de alrededor de 0,1 ms, y el efecto del trazado queda por debajo. Coincide con el micro-benchmark de la fase 8, que midió 1,9 µs por petición al 10 %.
- **Al 100 %** la mediana sube unos 0,05 ms y la CPU por petición entre 3 y 10 %. Tampoco se distingue en el p95.
- **El costo de la observabilidad que no se apaga** (log por petición y métricas) está incluido en todas las cifras de este informe. No se midió por separado porque no se puede desactivar sin cambiar el código: es parte de la arquitectura (A32).

**Salvedad.** El laboratorio no tiene un colector de trazas: las trazas muestreadas se generan pero no se exportan. La exportación se hace en lotes, fuera del camino de la petición, así que afectaría a la CPU y no a la latencia; en este laboratorio no se midió.

---

## 7. Conclusiones

El plan define el cierre de Release 3 como evidencia para los tres objetivos específicos.

**1. Sobrecarga del gateway frente a la línea base.** El costo propio del gateway en el p95 es de 1,3 a 1,7 ms, alrededor del 2 % del p95 que hoy observa un consumidor de api-helios (74,9 ms en registro único y 94,4 ms global). Su costo fijo, medido sobre una ruta inexistente, es de 0,12 ms en el p95, frente a 5,6 ms de api-helios. Dos salvedades: la comparación cruza hardware distinto, y el margen de variabilidad de la línea base todavía no está calculado (sección 5.e). Con esas salvedades, **la evidencia es favorable a la hipótesis**: la capa agrega un costo pequeño frente a lo que ya tarda una petición.

**2. Comportamiento bajo concurrencia creciente.**

- Una instancia con 2 CPU sostiene unas 1000 rps con un p95 de 2,5 ms: 11 veces la carga normal de producción y casi el doble de su pico.
- Por encima de la capacidad, el gateway rechaza el exceso con 503 en lugar de degradarse, y no cae ni a 6000 rps.
- Una fuente saturada o caída no afecta a las demás.
- Después de la corrección R15, cuerpos grandes concurrentes tampoco tiran el proceso.

**3. Esfuerzo de incorporar conectores.** La evidencia es la de Release 2: dos conectores en 971 líneas, sin modificar el núcleo ni el contrato. Las correcciones de este release sí tocaron el núcleo, pero para aplicar reglas que valen para todas las fuentes, no para acomodar un tipo de fuente.

**Seguridad.** Los 62 casos de caja negra de 2.3.5 se cumplen, con tests automatizados detrás de cada punto. Quedan como limitaciones registradas: las vulnerabilidades de la biblioteca estándar de Go 1.26.8 (el toolchain no se actualizó en este release), la verificación de TLS, que requiere un ambiente con TLS, y la separación de secretos entre fuentes.

**Lo que las pruebas cambiaron.** Las cuatro correcciones (R15–R18) salieron de las pruebas y no del diseño. La más importante es el límite de memoria por cuerpos concurrentes: la protección de capacidad del diseño (A27) actuaba demasiado tarde para ese caso. Es el tipo de resultado que justifica probar contra el sistema real y no solo contra el diseño.

---

## Anexo: cómo reproducir

```bash
herramientas/estres/preparar.sh                 # base, fuentes y catálogo de estrés (una vez)
herramientas/estres/correr.sh incremental       # cualquier perfil: humo incremental sostenida picos
                                                # ruptura saturacion aislamiento memoria
herramientas/seguridad/verificar.sh             # verificación de caja negra de 2.3.5
make test && make integracion                   # tests de unidad e integración
./scripts/go.sh run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...
```

Los resultados de cada corrida quedan en `docs/release3/estres/corridas/<fecha>-<perfil>/` y los de seguridad en `docs/release3/seguridad/<fecha>/`.
