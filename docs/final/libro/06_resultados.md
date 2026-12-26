# 6. Resultados y evaluación

## 6.1. Pruebas funcionales y cobertura

Las pruebas unitarias corren sin dependencias externas. Las de integración levantan bases reales en contenedores: Oracle Free 23 y PostgreSQL 17. Todas se ejecutan con el detector de condiciones de carrera. La tabla @tab:funcionales resume las ejecuciones.

Tabla: Ejecución de las pruebas funcionales por release {#tab:funcionales}

| Ejecución | Release 2 (10/10/2026) | Release 3 (19/12/2026) |
|---|---|---|
| Compilación y análisis estático (`go build`, `go vet`) | Sin errores | Sin errores |
| Pruebas unitarias | 106 tests, 0 fallas | 111 tests, 0 fallas |
| Pruebas unitarias e integración | 133 tests, 0 fallas | 143 tests, 0 fallas |
| Cobertura de sentencias (unitarias e integración) | 85,2 % | **85,5 %** |

La figura @fig:cobertura muestra la cobertura de sentencias por componente en Release 3.

![Cobertura de sentencias por componente (Release 3)](figuras/figura_cobertura.png){#fig:cobertura}

Las correcciones de Release 3 (sección 6.4) agregaron sus propios tests. `make test` y `make integracion` pasaron completos el 30/10/2026, después de aplicarlas. La cobertura de Release 3 se midió el 19/12/2026 sobre el código final, con las mismas suites y `-coverpkg=./internal/...`: un paquete cuenta como cubierto aunque lo ejercite el test de otro.

**Cobertura de código no es cobertura de requerimientos.** El 85,5 % indica qué proporción de las sentencias ejecutan las pruebas, no qué proporción de los requerimientos está verificada. Para eso, el anexo F relaciona cada requerimiento funcional y no funcional con su evidencia: de 20 requerimientos funcionales, 18 tienen evidencia completa y 2 parcial; de 15 no funcionales, 8 tienen evidencia completa y 7 parcial, con la brecha de cada uno explicitada.

**Qué cubren las pruebas funcionales:**

- **Conectores contra bases reales:** verificación al arrancar, enlace por nombre, traducción de errores, cuerpos de unos 60.000 caracteres con acentos que vuelven idénticos byte a byte, fechas con zona horaria, argumentos opcionales agregados, tiempo agotado, saturación del pool y respuestas de 1, 5 y 10 MiB.
- **Conector HTTP contra servidores reales dentro del test:** cada parámetro llega a su lugar; el passthrough no reenvía el token; las redirecciones no se siguen; ante una conexión rechazada hay exactamente dos intentos y luego 503; una falla posterior al envío no se reintenta.
- **Núcleo, con un conector de prueba:** tokens adversos, permisos, cuotas con ventana deslizante, el corte de latencia (las tres partes suman el total), una línea de registro por petición siempre, recarga rechazada que conserva la configuración anterior (`TestRecargaRechazadaConservaAnterior`) y recarga con una petición en curso que termina sin cortarse contra la instancia anterior mientras las nuevas usan la nueva (`TestRecargaConPeticionEnCurso`), además del drenaje de la generación anterior (`TestDrenaje`) y la conservación del contador de reintentos a través de una recarga (`TestContadorSobreviveRecarga`).
- **Extremo a extremo desde la imagen de producción:** un servicio PL/SQL servido contra Oracle Free, con respuestas 200, 201, 400, 401, 422 y 502 y con registros y métricas completos.

## 6.2. Pruebas de estrés

Las corridas de esta sección son del 04/12/2026, con el código posterior a las correcciones de Release 3, salvo las de memoria y aislamiento, que se hicieron el 31/10/2026 para verificar esas correcciones. Todas cumplieron la validación de la sección 3.3.7: líneas de registro iguales a las peticiones enviadas y una sola versión del catálogo. **En ninguna hubo respuestas 500, 502 ni 504 inesperadas, ni el proceso se reinició**: todos los rechazos fueron 503 `SATURACION`, salvo donde se indica.

### 6.2.1. Carga incremental y capacidad

Escalones de tasa de llegada desde 100 peticiones por segundo (rps), cada uno con 20 segundos de rampa y 90 de meseta. Se miden solo las mesetas, sin sus primeros 10 segundos. Se corrió con 2 CPU y con 1,5 CPU, la cuota de una réplica de api-helios. Las tablas @tab:incremental15 y @tab:incremental2 dan los p95 exactos de las peticiones atendidas, en milisegundos. Cada columna es un percentil calculado por separado: las columnas no se suman ni se restan entre sí.

Tabla: Carga incremental con 1,5 CPU, la cuota de una réplica de api-helios (p95 en ms) {#tab:incremental15}

| Ofrecidas (rps) | Atendidas (rps) | Total | Sobrecarga | Espera de conexión | Rechazadas (503) |
|---|---|---|---|---|---|
| 100 | 100 | 3,73 | 1,98 | 0,03 | 0 % |
| 400 | 400 | 1,60 | 0,94 | 0,01 | 0 % |
| 600 | 600 | 1,79 | 1,21 | 0,01 | 0 % |
| 800 | 798 | 2,11 | 1,54 | 0,01 | 0,2 %¹ |
| 1000 | 1000 | 2,20 | 1,60 | 0,01 | 0 % |
| **1300** | **1300** | **3,19** | **2,06** | 0,01 | **0,003 %** |
| 1600 | 1594 | 15,7 | 7,32 | 8,63 | 0,35 % |
| 2000 | 1553 | 40,7 | 10,1 | 34,4 | 22 % |
| 2500 | 1444 | 46,0 | 12,0 | 38,8 | 42 % |

Tabla: Carga incremental con 2 CPU (p95 en ms) {#tab:incremental2}

| Ofrecidas (rps) | Atendidas (rps) | Total | Sobrecarga | Espera de conexión | Rechazadas (503) |
|---|---|---|---|---|---|
| 100 | 100 | 3,80 | 2,13 | 0,03 | 0 % |
| 400 | 400 | 1,66 | 1,05 | 0,01 | 0 % |
| 600 | 600 | 1,81 | 1,26 | 0,01 | 0 % |
| 800 | 799 | 1,97 | 1,49 | 0,01 | 0 % |
| 1000 | 1000 | 2,14 | 1,56 | 0,01 | 0 % |
| **1300** | **1300** | **3,37** | **2,15** | 0,01 | **0,02 %** |
| 1600 | 1595 | 13,7 | 6,60 | 6,70 | 0,3 % |
| 2000 | 1618 | 38,4 | 8,55 | 32,5 | 19 % |
| 2500 | 1554 | 41,6 | 9,01 | 35,6 | 38 % |
| 4000 | 1314 | 51,0 | 10,9 | 43,5 | 67 % |

¹ Una sola ventana de 10 segundos con rechazos y latencia alta, con las vecinas limpias: interferencia de la máquina, no una tendencia.

La figura @fig:latencia-escalones muestra las dos corridas en escala logarítmica: la latencia es plana hasta 1300 rps y se dispara en el codo, donde crece la espera por una conexión. La figura @fig:rechazos muestra los rechazos de los mismos escalones; con 1,5 CPU no se corrió el de 4000.

![Latencia p95 por escalón de carga incremental](figuras/figura4_latencia_escalones.png){#fig:latencia-escalones}

![Rechazos por escalón de carga incremental](figuras/figura5_rechazos_escalones.png){#fig:rechazos}

**Capacidad.** Con los recursos de una réplica de api-helios (1,5 CPU), **el gateway atendió 1300 rps durante la meseta de 90 segundos de ese escalón, con 3 rechazos en 104.002 peticiones (0,003 %)**, un p95 total de 3,2 ms y una sobrecarga p95 de 2,1 ms. Con 2 CPU, los rechazos a esa tasa fueron el 0,02 %, y en la repetición con la versión final, el 0,03 % (sección 6.2.7): 1300 rps está en el borde del codo, donde aparecen los primeros rechazos aislados. A 1000 rps, 2,2 y 1,6 ms. Es 2,5 veces el pico de producción de las dos réplicas juntas (518 rps). Es una capacidad medida en mesetas cortas; la operación prolongada se evaluó por separado a 600 rps (sección 6.2.2) y no se midió una carga sostenida de 1300 rps.

**Qué fija el límite.** La capacidad es la misma con 1,5 y con 2 CPU: el codo está entre 1300 y 1600 rps en las dos corridas.

- **No es la CPU del gateway:** con 2 CPU no pasó del 160 %, por debajo de su 200 %.
- **Tampoco es la CPU de Oracle:** se mantuvo en un 70 % de sus dos hilos.
- **Lo que cambia en el codo es la espera por una conexión:** sube de 0,01 a 7–8 ms y luego a más de 30 ms. Lo fija el pool de 10 conexiones de la fuente.

Con 1,5 CPU, el gateway sí llega a su tope (~150 %) justo en el codo: ahí coinciden los dos límites. La evidencia sobre el pool es indirecta y se confirmaría repitiendo la corrida con un pool mayor.

**Latencia a baja carga.** A 100 rps el p95 total (3,7 ms) duplica el de 400 (1,6 ms) en las dos corridas. La hipótesis es la gestión de frecuencia de la CPU con poca carga; no se midió.

### 6.2.2. Carga sostenida

600 rps durante 30 minutos (1.080.001 peticiones), con 2 CPU (tabla @tab:sostenida).

Tabla: Carga sostenida a 600 rps durante 30 minutos {#tab:sostenida}

| Métrica | Primer tercio | Último tercio | Corrida completa |
|---|---|---|---|
| Total p95 | 1,87 ms | 1,86 ms | 1,87 ms |
| Sobrecarga p95 | 1,33 ms | 1,33 ms | 1,34 ms |
| Memoria del gateway | 55 MiB al inicio | 89 MiB al final | máximo 93 MiB |
| Rechazos | | | **0** |

**La latencia no se degrada durante la corrida:** el p95 del primer y del último tercio coinciden. La memoria crece en escalones, de unos 55 a unos 90 MiB (figura @fig:memoria), y en los últimos siete minutos se mantiene entre 85 y 93 MiB, lejos del límite de 512 MiB. Treinta minutos no alcanzan para descartar un crecimiento lento a lo largo de días; una corrida más larga queda como trabajo futuro. El gateway consumió **1,26 ms de CPU por petición**, con registros, métricas y trazado al 10 % incluidos.

![Memoria del gateway durante la carga sostenida](figuras/figura_memoria.png){#fig:memoria}

**Sobrecarga por perfil** (p95): registro único 1,34 ms, escritura 0,73 ms y conjunto de resultados 1,56 ms. El conjunto es el más alto porque su sobrecarga incluye materializar una respuesta de 13,7 KB; en la escritura, la mayor parte del tiempo es de la fuente (runtime p95 de 1,88 ms).

### 6.2.3. Picos

Base de 90 rps (la operación normal de producción), con tres picos de 30 segundos separados por 3 minutos (tabla @tab:picos).

Tabla: Picos sobre una base de 90 rps {#tab:picos}

| Pico | Rechazos | Total p95 en el pico | Recuperación |
|---|---|---|---|
| 600 rps | **0** | 1,9–2,0 ms | Inmediata |
| 1200 rps | **0** | 2,5–2,7 ms | Inmediata |
| 2400 rps | ~35 % (503) | ~36 ms | En la ventana siguiente |

El primer pico ya supera el pico de producción (518 rps) y se absorbe sin rechazos.

### 6.2.4. Ruptura

Rampa continua hasta 6000 rps durante 10 minutos, seguida de 3 minutos a 90 rps.

- **El proceso no cae.** Sin quedarse sin memoria ni reiniciarse, y sin respuestas 500 ni conexiones rechazadas. Todo el exceso sale como 503 (1.426.982 respuestas).
- Las peticiones atendidas llegan a un máximo de unas 1660 por segundo y bajan gradualmente hasta unas 970 con 6000 ofrecidas: rechazar también consume CPU.
- La memoria llegó a 310 MiB de los 512 disponibles.
- **Al retirar la carga, el gateway vuelve solo** a un p95 de 3,6–4,0 ms a 90 rps, sin rechazos.

### 6.2.5. Aislamiento entre fuentes

**Una fuente saturada.** Un servicio que tarda 50 ms recibió hasta 800 rps, cuatro veces lo que su pool puede atender (10 conexiones / 50 ms = 200 por segundo). La tabla @tab:aislamiento muestra el efecto sobre dos fuentes testigo.

Tabla: Aislamiento: una fuente saturada y dos testigos {#tab:aislamiento}

| Fuente | Atendidas | Rechazos | Total p95 |
|---|---|---|---|
| Fuente lenta (saturada) | **195 por segundo** (de 200 posibles) | 131.120 (503) | ~210 ms |
| Oracle, testigo a 100 rps (misma base, otro pool) | 100 por segundo | **0** | 2,6 ms |
| PostgreSQL, testigo a 50 rps | 50 por segundo | **0** | 0,7 ms |

La fuente saturada atiende a su techo y rechaza el resto. Las demás no ven cambios ni errores.

**Una fuente caída** (31/10). Con carga en curso, Oracle se detuvo durante 3 minutos:

- Las peticiones a Oracle se rechazaron en menos de 0,5 ms con 503 `FUENTE_NO_DISPONIBLE` (24.149 durante la caída), sin esperar el plazo.
- PostgreSQL y HTTP no tuvieron errores.
- Al volver Oracle, la fuente se recuperó sola.
- En el instante del corte, las peticiones que ya tenían una conexión recibieron 502: su resultado es incierto, porque la operación pudo ejecutarse. Con la corrección R16, esos cortes cuentan para la regla de tres fallas, y la fuente pasó a no disponible **46 ms** después del primero (antes de la corrección, 117 ms).

### 6.2.6. Memoria: tamaño de cuerpo × concurrencia

Cuerpos de 1, 5 y 9,5 MB, con 5, 10, 25 y 50 clientes simultáneos, en un gateway de 512 MiB.

Antes de la corrección R15, **el proceso murió por falta de memoria** con 50 cuerpos de 5 MB y con 25 de 9,5 MB. Después de la corrección (31/10) se obtuvo lo de la tabla @tab:memoria.

Tabla: Memoria según el tamaño del cuerpo y la concurrencia, después de R15 {#tab:memoria}

| Cuerpo | Memoria máxima | ¿Cayó? | 5 clientes | 10 clientes | 25 clientes | 50 clientes |
|---|---|---|---|---|---|---|
| 1 MB | 166 MiB | No | sin rechazos | sin rechazos | sin rechazos | rechazos de la cola de la fuente, no del presupuesto |
| 5 MB | 207 MiB | **No** | sin rechazos | sin rechazos | parte con 503 | parte con 503 |
| 9,5 MB | 196 MiB | **No** | sin rechazos | parte con 503 | parte con 503 | parte con 503 |

**El proceso ya no muere por falta de memoria:** el máximo fue de 207 MiB sobre 512. Mientras la suma de cuerpos entra en el presupuesto no hay rechazos; por encima, el exceso se rechaza en el borde con un p95 de 97 µs, sin leer el cuerpo.

Un efecto a tener en cuenta: como el cuerpo no se lee, el cliente que todavía está enviando puede ver la conexión cortada en lugar del 503. Se decidió mantener ese comportamiento y recomendar a los consumidores de cuerpos grandes el uso de `Expect: 100-continue` (R19).

### 6.2.7. Variabilidad entre corridas

Las corridas no se repitieron un número fijo de veces por escenario, pero varias miden la sobrecarga en condiciones parecidas y permiten acotar la variación de una corrida a otra (tabla @tab:variabilidad). Una de ellas es una repetición independiente: la carga incremental con 1,5 CPU se volvió a correr el 24/12/2026 con la versión final (dependencias actualizadas, sección 6.3), con otra imagen, otro proceso y el entorno recreado.

Tabla: Sobrecarga p95 en corridas distintas con la misma tasa {#tab:variabilidad}

| Tasa | Corrida | Condiciones | Sobrecarga p95 |
|---|---|---|---|
| 600 rps | Incremental (04/12) | Meseta de 90 s, 1,5 CPU | 1,21 ms |
| 600 rps | Incremental (04/12) | Meseta de 90 s, 2 CPU | 1,26 ms |
| 600 rps | Sostenida (04/12) | 30 minutos, 2 CPU, trazado 10 % | 1,34 ms |
| 600 rps | Costo de observar (31/10) | 8 minutos, 2 CPU, trazado 0 % | 1,40 ms |
| 600 rps | Costo de observar (31/10) | 8 minutos, 2 CPU, trazado 10 % | 1,30 ms |
| 600 rps | Costo de observar (31/10) | 8 minutos, 2 CPU, trazado 100 % | 1,38 ms |
| 600 rps | Incremental, versión final (24/12) | Meseta de 90 s, 1,5 CPU | 1,25 ms |
| 1000 rps | Incremental (04/12) | Meseta de 90 s, 1,5 CPU | 1,60 ms |
| 1000 rps | Incremental (04/12) | Meseta de 90 s, 2 CPU | 1,56 ms |
| 1000 rps | Incremental, versión final (24/12) | Meseta de 90 s, 1,5 CPU | 1,61 ms |

A 600 rps, las siete corridas dan entre 1,21 y 1,40 ms: una media de 1,31 ms y una desviación estándar de 0,07 ms. A 1000 rps, las tres corridas difieren en 0,05 ms como máximo. Como las corridas no son repeticiones idénticas —cambian la duración, la cuota de CPU y la proporción de trazas—, esa dispersión incluye también el efecto de esas diferencias. Aun así, es dos órdenes de magnitud menor que la distancia entre la sobrecarga y el margen del criterio de aceptación (unos 7 ms, sección 6.6), así que la variación entre corridas no cambia el veredicto. Un diseño con repeticiones independientes por nivel, como el que proponen Kalibera y Jones (2013), permitiría reportar intervalos de confianza y queda como trabajo futuro.

**Repetición con la versión final.** La corrida del 24/12, con la misma cuota de 1,5 CPU y los mismos escalones, reproduce la del 04/12 en todo el tramo atendido: a 1000 rps, la sobrecarga p95 fue de 1,61 ms (1,60 ms el 04/12) y el p95 total, de 2,20 ms (2,20 ms); a 600 rps, 1,25 ms (1,21 ms). El codo quedó en el mismo lugar, entre 1300 y 1600 rps. La diferencia visible está en el borde: a 1300 rps hubo 35 rechazos en 104.002 peticiones (0,03 %, frente a 3 el 04/12) y la sobrecarga p95 subió a 2,59 ms (2,06 ms). Es el escalón donde la espera por una conexión empieza a aparecer, y allí la variación entre corridas es mayor. La memoria del proceso fue menor en toda la corrida (de 35 a 67 MiB hasta 1300 rps, frente a 49–78 MiB). La actualización de Go y sus módulos no cambió el resultado del criterio de aceptación: 1,61 ms sigue muy por debajo del margen de 8,52 ms (sección 6.6).

## 6.3. Pruebas de seguridad

Se verificaron los puntos de seguridad del anteproyecto en tres niveles: tests de unidad, tests de integración contra bases reales y una **verificación de caja negra** contra la imagen del gateway y fuentes reales, sin nada simulado. Cada caso guarda su petición, su respuesta y el registro. La matriz que relaciona cada punto con sus tests y casos está en el anexo C.

**Los 62 casos de caja negra definidos se superaron** (30/10/2026, después de las correcciones de la sección 6.4, y de nuevo el 24/12/2026 con las dependencias actualizadas). La tabla @tab:seguridad los agrupa por punto. Superar estos casos muestra que el prototipo resiste los ataques probados; no garantiza la ausencia de otras vulnerabilidades.

Tabla: Pruebas de seguridad de caja negra por punto {#tab:seguridad}

| Punto | Casos | Qué se verificó |
|---|---|---|
| Autenticación | 14 | Sin credencial, en cada tipo de fuente (6). Tokens adversos (8): `alg: none`, HS256 firmado con la clave pública, `kid` desconocido, vencido, audiencia ajena, sin vencimiento, mal formado y con otro esquema. Todos 401 |
| Autorización | 8 | Consumidor sin permisos en cada tipo de fuente (6); consumidor con permiso solo sobre otro servicio (1). Todos 403. Un caso de control: el consumidor autorizado recibe 200 |
| Inyección y validación | 13 | Seis cargas de inyección SQL y PL/SQL en Oracle y PostgreSQL vuelven como texto literal. Cabecera y cuerpo enlazados sin alterar. Tipo inválido, JSON mal formado y consulta mal formada, rechazados con 400 antes de llegar a la fuente. Recorrido de directorios por el passthrough rechazado. La fuente sigue intacta después |
| Credenciales | 15 | La base de configuración y el snapshot en disco no contienen valores (2). Los cuatro endpoints de diagnóstico no exponen secretos (4). Los seis endpoints administrativos no responden en el puerto público (6). Las operaciones administrativas exigen su credencial: sin ella y con un token de consumidor, 401 (2). Una fuente no puede leer la configuración del proceso (1) |
| Errores | 7 | Ningún error nativo de Oracle o PostgreSQL llega al consumidor; el mensaje de la aplicación sí, sin el código del motor. Un 500 de la fuente no pasa. Las cabeceras no admitidas se descartan |
| Tráfico | 4 | Un consumidor que excede su cuota recibe 429 con `Retry-After` y no afecta a otro consumidor del mismo servicio. Un `X-Forwarded-For` de origen no confiable se ignora |
| Registro | 1 | El registro completo de la corrida, en nivel DEBUG, no contiene secretos |
| **Total** | **62** | |

**Pruebas negativas de autorización.** Además de los ocho casos de caja negra, el test unitario `TestAutorizar` verifica que reciben 403 un consumidor sin permiso, un consumidor deshabilitado y un consumidor inexistente; que un token de un emisor que ningún consumidor declara recibe 401; y que el claim `sub` no puede usarse para hacerse pasar por un consumidor. El caso del consumidor deshabilitado no se repitió en la caja negra.

**Relación con OWASP API Security Top 10.** Los casos cubren las categorías de autenticación defectuosa (autenticación), autorización a nivel de función (autorización y superficie administrativa), consumo irrestricto de recursos (cuotas, límites de cuerpo y presupuesto de R15) y configuración de seguridad incorrecta (cabeceras, errores y secretos) (OWASP Foundation, 2023). La autorización a nivel de objeto —que un consumidor acceda a registros de otro— depende de la lógica de cada procedimiento, que el gateway no interpreta: el gateway aporta la identidad por `CONTEXTO` (A35) y el control queda en la fuente.

**Vulnerabilidades de dependencias.** `govulncheck` (The Go Authors, s. f.-c), versión 1.1.4, encontró el 30/10/2026 12 vulnerabilidades alcanzables, todas en la biblioteca estándar de Go 1.26.8 y en `golang.org/x/net` v0.58.0 (HTTP/2, certificados X.509 y plantillas HTML del ABM). Ninguna estaba en el código del proyecto. Durante las corridas de evaluación el toolchain no se actualizó, para no cambiar la versión de Go entre corridas (R20). Al cerrar la evaluación, el 24/12/2026, la base de vulnerabilidades ya listaba 19 para esas versiones, incluida una del SDK de OpenTelemetry v1.46.0. Se actualizaron Go a 1.26.12, `x/net` a v0.64.0 y OpenTelemetry a v1.47.0, todas dentro de las dependencias aprobadas, y **`govulncheck` dejó de reportar vulnerabilidades**. Con la versión actualizada se repitió la regresión: los tests de unidad con detector de carreras, los tests de integración contra Oracle y PostgreSQL reales, los 62 casos de caja negra (todos superados, 24/12/2026) y la carga incremental con 1,5 CPU que sostiene el criterio de aceptación (sección 6.2.7). La ausencia de vulnerabilidades conocidas vale a esa fecha: la base se actualiza continuamente, y mantenerla exige repetir el análisis.

**Transporte.** TLS termina en el balanceador (A42), y el laboratorio no tiene TLS de extremo a extremo, así que el cifrado en tránsito se verifica en el entorno de despliegue.

## 6.4. Hallazgos y correcciones

Las pruebas encontraron cuatro problemas que ninguna decisión de diseño cubría. Se resolvieron con el autor y se corrigieron antes de cerrar la evaluación.

**H1 · Cuerpos grandes concurrentes agotaban la memoria (R15).** Cada petición en curso ocupa entre 2,5 y 3 veces su cuerpo: el cuerpo leído, su validación y la copia hacia el driver. El límite de A42 controla el tamaño de cada cuerpo, no la suma de los que están en curso, y la cola por fuente (A27) llega tarde, porque el cuerpo ya se leyó. **Corrección:** un presupuesto de bytes en curso en el borde, de 64 MiB por defecto. Cada petición reserva su tamaño antes de leer y lo devuelve al terminar; sin lugar, 503 `SATURACION` sin leer el cuerpo.

**H2 · El corte de una conexión ya tomada no contaba como falla de conexión (R16).** Al caerse Oracle, las peticiones que ya tenían conexión recibían 502 sin contar para la regla de tres fallas, y la detección dependía de los intentos posteriores. **Corrección:** la respuesta sigue siendo 502, porque el resultado es incierto, pero cuenta para la regla. El conector marca el error, porque es quien sabe qué código del motor significa conexión perdida, y el núcleo solo lee la marca, sin conocer el driver. Se aplicó a Oracle y a PostgreSQL; en PostgreSQL se verificó terminando la sesión desde el servidor durante una ejecución.

**H3 · Una fuente podía leer cualquier variable del proceso (R17).** Las referencias a secretos se resolvían contra cualquier variable de entorno, incluida la conexión a la base de configuración. **Corrección:** solo se resuelven nombres con el prefijo `SING_SECRETO_`; otro nombre deja la fuente no disponible sin consultar el entorno, y el ABM lo rechaza al guardar.

**H4 · Un `;` sin codificar hacía desaparecer un parámetro (R18).** En `?monto=1;DROP`, la biblioteca estándar descarta el par completo, y el parámetro llegaba como ausente o con su valor por defecto. No había inyección, pero sí una alteración silenciosa de la petición. **Corrección:** si la consulta no se descompone limpia, 400 `PARAMETRO_INVALIDO` antes de llegar a la fuente.

**Qué tocaron las correcciones.** A diferencia de los conectores de Release 2, estas correcciones sí modificaron el núcleo, porque es donde corresponde aplicar reglas que valen para todas las fuentes. Se mantuvieron las invariantes: el vocabulario de errores no cambió y el núcleo sigue independiente del driver. El cambio fue de 21 archivos, con unas 115 líneas de código y 230 de tests.

## 6.5. Caso de prueba: el mismo procedimiento en ORDS y en Singularity

Con la configuración de la sección 3.3.6, las tablas @tab:ords-esfuerzo y @tab:ords-casos comparan lo que exige publicar el procedimiento en cada capa y cómo responde cada una ante los mismos casos.

Tabla: Esfuerzo de publicación: ORDS y Singularity {#tab:ords-esfuerzo}

| Aspecto | ORDS | Singularity |
|---|---|---|
| Qué se escribe | Un script PL/SQL: habilitar el esquema, definir módulo, plantilla y *handler*. El *handler* traduce a mano la terna a HTTP (código y cuerpo), porque ORDS no conoce esa forma de retorno | Una semilla del catálogo: fuente, servicio, un parámetro y el permiso del consumidor. Sin código |
| Seguridad | Otro script: rol, privilegio sobre el módulo, cliente OAuth 2.0 y su secreto | El permiso explícito del consumidor sobre el servicio |
| Token | Opaco, emitido y validado por el propio ORDS | JWT firmado por un emisor central y validado localmente |
| Qué se instala en la base | ORDS crea sus propios esquemas | Nada (A41) |

Tabla: Comportamiento ante los mismos casos: ORDS y Singularity {#tab:ords-casos}

| Caso | ORDS | Singularity |
|---|---|---|
| Cliente existente, con token | 200 con el cuerpo del procedimiento | 200 con el cuerpo del procedimiento |
| Cliente inexistente | 404 (lo decide el procedimiento) | 404 (igual) |
| Sin token | 401 | 401 |
| Identificador no numérico | **555**, un código propio de ORDS: el error de Oracle sube como error del *handler* | **400 `PARAMETRO_INVALIDO`**, antes de tocar la base (A40) |
| Cabeceras que devuelve el procedimiento | No se transportan: el *handler* fija `Content-Type` | Se transportan, filtradas por la lista permitida (A13) |

**Carga.** Se midieron las dos capas con la misma carga abierta: escalones de 100 a 1600 rps, con 60 segundos de meseta cada uno, en el mismo laboratorio (19/12/2026). ORDS se midió con y sin su autenticación, para aislar el costo del OAuth (tabla @tab:ords-carga).

Tabla: Carga incremental sobre el mismo procedimiento: ORDS y Singularity {#tab:ords-carga}

| Escalón | Singularity (1,5 CPU) | ORDS (1,5 CPU) | ORDS con recursos ampliados (4 CPU, heap de 1,5 GB) |
|---|---|---|---|
| Calentamiento, 5 a 40 rps: p50 / p95 | 4,0 / 6,3 ms | — (falla el 58 %) | 6,7 / 21 ms |
| 100 rps: atendidas / p95 | 100 / 3,1 ms | colapsa | 31 / 4 s |
| 300 a 1000 rps: p95 | 1,4 a 2,0 ms, sin fallas | sin respuestas | sin respuestas |
| 1300 rps | p95 4,1 ms, 9 fallas en la meseta | sin respuestas | sin respuestas |

Con la misma cuota de CPU, ORDS **no atendió 100 rps** en la configuración ensayada. Arrancado en frío, colapsó en el primer escalón; con un calentamiento gradual, cayó al llegar a 20 rps. En los dos casos se agotó su pool de 10 conexiones, la cola de peticiones llenó el heap de la JVM (`OutOfMemoryError`) y el servicio no se recuperó. Con recursos ampliados pasó el calentamiento sin fallas, pero a 100 rps solo atendió unas 31 por segundo, con p95 de 4 segundos, y luego colapsó igual. El resultado fue el mismo con y sin autenticación. En la repetición, ORDS usó en promedio un tercio de un núcleo de los cuatro disponibles, y la base, cerca del 5 % de uno: el límite no fue de CPU.

La comparación de capacidad **no es concluyente** sobre ORDS en general: la causa del colapso no se diagnosticó y la configuración de ORDS no se ajustó más allá de ampliar sus recursos, así que otra configuración podría dar un resultado distinto. Lo que sí muestra es que, en este laboratorio y con la misma cuota de CPU, el gateway atendió 1300 rps en el escalón y ORDS no atendió 100. En la única franja en que las dos capas respondieron sin fallas, el calentamiento, el gateway tuvo una latencia menor con menos de la mitad de CPU que ORDS con recursos ampliados. Los datos crudos están en `docs/release3/ords/`.

## 6.6. Comparativa con la línea base

**Qué se puede comparar.** La comparación cruza mediciones del laboratorio con mediciones de producción, en equipos distintos. Eso define qué es válido (tabla @tab:validez).

Tabla: Validez de cada comparación con la línea base {#tab:validez}

| Comparación | ¿Válida? | Por qué |
|---|---|---|
| Latencia total del gateway contra la de api-helios | No | En el laboratorio la fuente responde en ~1 ms y en producción en decenas de milisegundos: la diferencia mediría las bases, no las capas |
| Sobrecarga del gateway contra la latencia de producción | Sí, como orden de magnitud | Responde a la pregunta del criterio: cuánto agrega la capa respecto de lo que hoy tarda una petición |
| Capacidad del gateway contra la demanda de producción | Sí, con los mismos recursos | Se midió con la cuota de CPU de una réplica de api-helios |
| Costo de rechazar una ruta inexistente | Sí, la más directa | Ninguno de los dos sistemas ejecuta un servicio: se compara solo la capa |

Tabla: Sobrecarga del gateway frente a la latencia de producción {#tab:proporcion}

| Perfil | p95 de api-helios (producción) | Sobrecarga p95 del gateway | Proporción |
|---|---|---|---|
| Registro único | 74,9 ms | 1,34 ms | 1,8 % |
| Escritura | 82,0 ms | 0,73 ms | 0,9 % |
| Conjunto de resultados | 149,0 ms | 1,56 ms | 1,0 % |
| Global, 1000 rps con 1,5 CPU | 94,4 ms | 1,60 ms | 1,7 % |

Las sobrecargas por perfil son de la carga sostenida a 600 rps; la global, del escalón de 1000 rps con la cuota de una réplica. **La sobrecarga de la capa equivale a entre el 1 % y el 2 % del p95 que hoy observa un consumidor de api-helios.** La proporción compara dos percentiles para dar una escala; no significa que el p95 de una petición a través del gateway sea la suma de ambos. La figura @fig:costo lo muestra a escala.

![Sobrecarga del gateway frente al p95 de producción](figuras/figura6_sobrecarga.png){#fig:costo}

Esto no dice que el gateway sea más rápido o más lento que api-helios: la sobrecarga de api-helios no se conoce, porque su registro solo guarda inicio y fin. Dice cuánto pesa la capa del gateway dentro de la latencia actual.

**Criterio de aceptación**

*Fuente de los datos.* El margen se iba a calcular sobre el mismo registro por petición de la línea base, pero ese registro ya no estaba disponible y la línea base solo conservaba la latencia agregada de los dos meses. Se usó entonces la serie diaria de Instana, la herramienta de monitoreo que observa a api-helios en producción, para el mismo período. **La regla y los umbrales de R21 no se modificaron**; cambió únicamente la fuente del p95 diario. La tabla @tab:criterio da el resultado.

Tabla: Criterio de aceptación (R21): margen de variabilidad y sobrecarga del gateway {#tab:criterio}

| Perfil | Días hábiles | Mediana del p95 diario | Rango intercuartílico | Margen de variabilidad | Sobrecarga del gateway | Resultado |
|---|---|---|---|---|---|---|
| Global | 42 | 97,5 ms | 11,5 ms | **8,52 ms** | 1,60 ms | Cumple |
| Registro único | 42 | 77,0 ms | 11,5 ms | **8,52 ms** | 1,34 ms | Cumple |

**El criterio de aceptación se cumple.** En los dos casos la sobrecarga es menor que el margen, y la diferencia (6,92 y 7,18 ms) supera ampliamente el milisegundo por debajo del cual el resultado se declararía no concluyente. Los dos márgenes coinciden porque sus rangos intercuartílicos son iguales, no porque las series lo sean.

Las dos cifras de sobrecarga salen de corridas distintas: la global, del escalón de 1000 rps con 1,5 CPU, y la de registro único, de la carga sostenida a 600 rps con 2 CPU (tabla @tab:condiciones-criterio). Como control, en el mismo escalón de la cifra global el registro único tuvo una sobrecarga p95 de 1,61 ms: frente al mismo margen, la diferencia es de 6,91 ms. La repetición de la carga incremental con la versión final (sección 6.2.7) dio 1,61 ms global y 1,62 ms de registro único a 1000 rps con 1,5 CPU. El resultado del criterio no cambia en ningún caso.

La figura @fig:p95-diario muestra la serie diaria de los dos perfiles. La banda es la mediana de los días hábiles más y menos el margen, y la barra naranja, la sobrecarga del gateway a la misma escala. Los fines de semana tienen un p95 más bajo y, como fija R21, quedan fuera del cálculo.

![p95 diario de api-helios y margen de variabilidad (Instana, 02/08 al 30/09/2026)](figuras/figura7_p95_diario.png){#fig:p95-diario}

*Validez de la fuente.*

- **Volumen.** Instana registró el 98,8 % de las peticiones de la línea base en los mismos días, y en 52 de los 59 días la diferencia fue menor que el 2 %. En los otros siete hubo pérdida de llamadas; el peor fue el 21/08, con el 75 %. El control previo sobre cuatro días de prueba exigía que no difirieran entre sí más de 2 puntos, y no se cumplió (de 93,8 % a 101,0 %). La fuente se aceptó igual porque excluir los días dudosos no cambia el resultado, como muestra el análisis de sensibilidad.
- **Registro único.** Instana agrupa todas las rutas de api-helios en una de lectura y una de escritura. El perfil se obtuvo de las lecturas, excluyendo las cuatro consultas de conjunto más usadas. Quedó el 95,03 % de las lecturas; la línea base predice 95,02 %. Las consultas de conjunto que no se excluyeron son el 0,1 % del total resultante.
- **Cálculo del percentil.** El p95 diario lo calcula Instana con su propio método, que no se pudo inspeccionar, y llega en milisegundos enteros, la misma resolución que la línea base en ese rango.
- **Días.** Cada día va de 21:00 a 21:00, hora de Paraguay (medianoche UTC). Faltan dos días: el 01/08, sábado, y el 01/09, hábil.
- **Nivel de latencia.** Instana mide algo más que el registro de api-helios (media de 48 frente a 43 ms), porque observa la petición desde otro punto. Por eso se usa solo para la variabilidad: la línea base de latencia sigue siendo la de la sección 1.6.2.

*Sensibilidad.* El resultado no depende de unos pocos días (tabla @tab:sensibilidad y figura @fig:sensibilidad).

Tabla: Sensibilidad del margen de variabilidad {#tab:sensibilidad}

| Margen de variabilidad (ms) | Global | Registro único |
|---|---|---|
| Todos los días hábiles (regla R21) | 8,52 | 8,52 |
| Sin los días con pérdida de llamadas | 9,45 | 10,19 |
| Sin los días de pico (28 y 31/08, 29 y 30/09) | 7,60 | 7,41 |
| Solo agosto | 3,71 | 2,97 |
| Solo septiembre | 7,41 | 10,75 |

![Sensibilidad del margen de variabilidad frente a la sobrecarga del gateway](figuras/figura_sensibilidad.png){#fig:sensibilidad}

Aun en el caso más exigente, solo agosto, el margen supera a la sobrecarga en más de 1 ms.

**Qué significa y qué no.** La sobrecarga que agrega el gateway es menor que lo que el p95 de api-helios varía típicamente de un día hábil a otro: un consumidor no la distinguiría de la variación habitual. No significa que la sobrecarga sea nula, no compara al gateway con la sobrecarga de api-helios, que no se conoce, y no es una prueba estadística de equivalencia (sección 3.3.5).

Tabla: Costo de rechazar una ruta inexistente {#tab:rechazo}

| Sistema | p50 | p95 | p99 |
|---|---|---|---|
| api-helios (producción, 502.366 peticiones con inicio y fin) | 2,8 ms | 5,6 ms | 18,0 ms |
| Singularity (laboratorio, 16.201 peticiones a 90 rps) | 0,06 ms | 0,12 ms | 0,23 ms |

El costo fijo del gateway (tabla @tab:rechazo) es más de un orden de magnitud menor. Parte de la diferencia es de diseño y no de implementación: api-helios escribe su registro en la base de forma sincrónica, dentro de la latencia medida, y el gateway lo escribe después de responder. El hardware es distinto, por lo que la cifra vale como orden de magnitud.

Tabla: Capacidad frente a la demanda de producción {#tab:capacidad}

| Aspecto | Producción (api-helios) | Singularity, una instancia con 1,5 CPU |
|---|---|---|
| Recursos | 2 réplicas fijas de 1,5 CPU y 4 GiB | 1,5 CPU y 512 MiB |
| Carga | Promedio en horario hábil: 88,6 rps | 1300 rps en un escalón de 90 s, con el 0,003 % de rechazos; 600 rps sostenidos 30 minutos sin rechazos (con 2 CPU) |
| Pico | 518 rps | Picos de 600 y 1200 rps sin rechazos (con 2 CPU) |

Con 1,26 ms de CPU por petición, el pico de producción ocuparía unos 0,65 núcleos: el 43 % de una réplica (tabla @tab:capacidad). Esto muestra **suficiencia con margen**, no una mejora de capacidad: la capacidad máxima de api-helios nunca se midió, solo su demanda.

**Lo que limitaría en producción es el pool, no el gateway.** La ley de Little relaciona medias del mismo sistema y período (sección 2.2.5). En los 61 días de la línea base llegaron, en promedio, 54,1 solicitudes por segundo (285,3 millones en 5.270.400 segundos), con una latencia media de unos 43 ms: la concurrencia media fue, entonces, de unas 54,1 × 0,043 ≈ 2,3 peticiones simultáneas. Esa media no dimensiona un pool, porque los rechazos ocurren en los picos. Los picos se observaron directamente: el 01/09, un día de alto volumen, la concurrencia promedio por minuto fue de 5,7 y el máximo, de 112 peticiones simultáneas entre las dos réplicas. Con procedimientos de decenas de milisegundos, cada petición retiene una conexión mucho más tiempo que en el laboratorio, y con el pool del laboratorio (10 conexiones y 20 en cola por réplica) un pico así se rechazaría en parte como `SATURACION`. **El pool de cada fuente se dimensiona con la concurrencia máxima observada de sus servicios, no con la media.**

**Lo que el gateway quita de Oracle.** El despachador de api-helios ocupa una sesión de Oracle por petición para resolver metadatos de enrutamiento y escribe dos registros por petición en una tabla de la base: unos 285 millones de peticiones en 61 días. El gateway resuelve la ruta en memoria y registra fuera de la base. Es una diferencia de diseño verificable, pero su efecto sobre la carga de Oracle **no se midió**.

## 6.7. Costo de observar

El registro por petición y las métricas están siempre activos; lo que se configura es la proporción de peticiones que generan traza. Se hicieron tres corridas iguales a 600 rps durante 8 minutos (288.000 peticiones cada una), cambiando solo esa proporción (31/10). La tabla @tab:trazado y la figura @fig:trazado muestran el resultado.

Tabla: Costo del trazado según la proporción de peticiones muestreadas {#tab:trazado}

| Trazado | Sobrecarga p50 | Sobrecarga p95 | Sobrecarga p99 | Total p95 | CPU por petición |
|---|---|---|---|---|---|
| 0 % | 0,58 ms | 1,40 ms | 1,77 ms | 1,92 ms | 1,25 ms |
| 10 % (defecto) | 0,55 ms | 1,30 ms | 1,66 ms | 1,86 ms | 1,17 ms |
| 100 % | 0,62 ms | 1,38 ms | 1,73 ms | 1,93 ms | 1,29 ms |

![Sobrecarga del gateway según la proporción de trazas muestreadas](figuras/figura_trazado.png){#fig:trazado}

- **Al 10 %, el costo del trazado no se distingue del ruido entre corridas**, que es de unos 0,1 ms. Coincide con el micro-benchmark de la fase de observabilidad: 1,9 µs por petición al 10 %.
- **Al 100 %**, la mediana sube unos 0,05 ms y la CPU por petición entre un 3 % y un 10 %, sin diferencia en el p95.
- El costo de la observabilidad que no se apaga (registro y métricas) está incluido en todas las cifras de este capítulo.

**Lo que no se evaluó.** El laboratorio no tiene un colector de trazas: las trazas se generan pero no se exportan. La exportación se hace por lotes, fuera del camino de la petición, así que se espera que afecte a la CPU y no a la latencia, pero esa expectativa no se midió. La recolección de métricas por Prometheus tampoco se ejercitó durante las corridas de carga.

## 6.8. Tamaño de la incorporación de conectores

La tabla @tab:esfuerzo resume lo que implicó incorporar los conectores PostgreSQL y HTTP. Las líneas de código miden el tamaño del cambio, no el esfuerzo en horas, que no se registró.

Tabla: Tamaño de la incorporación de los conectores PostgreSQL y HTTP {#tab:esfuerzo}

| Medida | Valor |
|---|---|
| Líneas de los dos conectores nuevos | 971 (PostgreSQL 417, HTTP 452, compartido 102) |
| Tests de los dos conectores | 503 líneas |
| Cambios fuera de los conectores | 2 líneas de import, 1 migración de esquema, semilla de ejemplo |
| Cambios en el núcleo y el contrato | **Ninguno** (huella sha256 de 33 archivos, idéntica antes y después) |
| Publicar un servicio sobre un tipo ya soportado | Una fila de servicio y sus parámetros en el catálogo, o un formulario del ABM. Sin compilar ni desplegar |

Las reglas propias de cada tipo —qué formas de retorno admite, qué política de reintento aplica— entraron por las interfaces opcionales del contrato (R5, R6), sin agregar operaciones. Agregar un tipo de fuente exige recompilar el binario; publicar un servicio, no.

## 6.9. Discusión

Esta sección interpreta los resultados frente a las preguntas del trabajo, separando lo que la evidencia sostiene de lo que no.

**Viabilidad.** Tres tipos de fuente con modelos de invocación distintos —procedimientos con parámetros de salida, funciones que devuelven un resultado y servicios HTTP— se sirvieron con el mismo contrato de cuatro operaciones, la misma terna de respuesta y el mismo tratamiento transversal, y el prototipo pasó sus pruebas funcionales contra bases reales. Es evidencia favorable de que el modelo es viable para esas tres clases de fuente. No prueba que lo sea para cualquier fuente: una con estado de sesión, con transacciones que abarquen varias peticiones o con respuestas incrementales no se ensayó, y el contrato excluye explícitamente esto último (A19).

**Extensibilidad.** Los conectores PostgreSQL y HTTP se agregaron sin modificar el núcleo ni el contrato, verificado con una huella criptográfica de sus archivos. Es la evidencia más directa del trabajo para el eje de extensión elegido. Sus límites son dos: el registro es en tiempo de compilación, así que agregar un tipo exige recompilar; y las correcciones de Release 3 sí modificaron el núcleo, porque eran reglas transversales. El modelo separa bien lo específico de cada tipo; no evita que lo transversal evolucione.

**Rendimiento.** La sobrecarga p95 del gateway, de 1,3 a 1,6 ms según el perfil y la carga, es menor que la variación típica del p95 diario de producción (8,52 ms), con una diferencia mucho mayor que la variación entre corridas (sección 6.2.7) y que la resolución de la medición. Se sostiene en todos los cortes del análisis de sensibilidad. Lo que esta evidencia no permite es afirmar que el gateway sea más rápido que api-helios, porque la sobrecarga de api-helios no se conoce, ni trasladar las cifras absolutas a producción, porque el hardware es distinto. La comparación más directa entre las dos capas, el costo de rechazar una ruta inexistente, favorece al gateway por más de un orden de magnitud, en parte por una decisión de diseño (registrar después de responder).

**Capacidad y aislamiento.** Con la cuota de una réplica de producción, el gateway atendió 1300 rps en escalones de 90 segundos, con menos del 0,05 % de rechazos, y 600 rps durante 30 minutos sin rechazos. Por encima de su capacidad rechazó de forma explícita y temprana, sin caerse, y se recuperó solo. Una fuente saturada o caída no afectó a las demás. El límite observado lo fijó el pool de la fuente y no la CPU del gateway, lo que traslada el problema de capacidad en producción al dimensionamiento de cada pool.

**Seguridad.** El prototipo superó los 62 casos de caja negra definidos a partir del anteproyecto, y las pruebas encontraron y corrigieron un problema de aislamiento de secretos (R17) que el diseño no había previsto. Las vulnerabilidades conocidas de las dependencias se corrigieron al actualizar Go y sus módulos, con la regresión repetida. Quedan abiertas la separación de secretos entre fuentes y la verificación de TLS en un despliegue real. La evidencia es favorable para los ataques probados, no una garantía de seguridad.

**Hipótesis.** La hipótesis tiene dos partes (sección 1.4). La primera, exponer fuentes heterogéneas bajo un contrato único, se sostiene con la evidencia de viabilidad y de extensibilidad de esta misma sección. La segunda, no degradar el rendimiento, se evalúa con el criterio de aceptación. Con ese criterio, fijado antes de conocer los datos, la hipótesis se acepta: la capa unifica fuentes heterogéneas bajo un contrato único sin introducir una degradación distinguible de la variación habitual de producción. El alcance de esa aceptación es el del criterio: operacional, con una sobrecarga medida en laboratorio frente a una variabilidad medida en producción, y no una demostración estadística de equivalencia. Una comparación en el mismo entorno, con api-helios instrumentado con las mismas cuatro marcas, permitiría plantear una prueba de equivalencia formal (sección 7.4).
