# Guía para leer las corridas de estrés y la variabilidad de la línea base

Para analizar la tanda del libro (`tanda_libro.sh`, 04/12) y la consulta `p95_diario.sql`. Cada métrica dice qué es, de dónde sale y cómo se lee. Al final, qué mirar en cada perfil, con los valores de las corridas anteriores para comparar.

---

## 1. Conceptos base

### Percentiles: p50, p95, p99

Se ordenan las latencias de todas las peticiones y se toma la que deja por debajo al 50 %, 95 % o 99 %.

- **p50 (mediana):** la petición típica.
- **p95:** el peor caso habitual. Una de cada 20 peticiones tarda más. **Es la métrica del criterio de aceptación** (A28).
- **p99:** la cola. Una de cada 100. Es la más sensible a interferencias (CPU robada, GC, la máquina haciendo otra cosa), así que es la que más varía entre corridas iguales.

Los percentiles **no se suman ni se promedian**: el p95 del total no es el p95 del propio más el p95 del runtime. Cada uno se calcula sobre su propia distribución.

### El corte de latencia (A28): total, propio, runtime, adquisición

El conector toma cuatro marcas con reloj monótono. Con ellas, cada petición se descompone en:

| Segmento | Qué incluye | De quién es el costo |
|---|---|---|
| **Adquisición** | Esperar una conexión libre del pool, incluida la cola de A27 | Contención: depende del pool y de la concurrencia, no de la arquitectura |
| **Runtime** | Desde que el driver recibe la invocación hasta que devuelve el control | De la fuente: Oracle, PostgreSQL o el servidor HTTP |
| **Propio** | Total − runtime − adquisición: borde, ruta, token, cuotas, parámetros, enlace, envelope, escritura de la respuesta | **Del gateway**. Es lo que la tesis atribuye a la capa |
| **Total** | Desde que llega la petición hasta que se escribe la respuesta, del lado del servidor | Lo que vería un consumidor, sin la red |

**Cómo leerlo:**

- **Propio p95** es la cifra que se compara con la línea base (1,3–1,7 ms en las corridas anteriores).
- **Runtime** en el laboratorio es casi nada (~1 ms), porque los procedimientos son triviales. Por eso el total del laboratorio **no** se compara con el total de producción, donde el runtime es de decenas de ms.
- **Adquisición** que crece indica que el pool se está llenando: es la primera señal de que se acerca la saturación de una fuente.

### Tasa ofrecida y tasa atendida

- **Ofrecida:** lo que k6 intenta enviar (los escalones: 100, 200, … rps).
- **Atendida:** lo que el gateway responde con éxito (`2xx` por segundo).
- Mientras las dos coinciden, el gateway tiene capacidad. Cuando la atendida deja de subir aunque la ofrecida suba, se llegó al techo.

### Capacidad operativa y codo

- **Capacidad operativa:** la mayor tasa donde se cumplen las tres cosas: p95 total bajo (~2,5 ms), 503 por debajo del ~0,1 % y nada de 500, 502 ni 504. En las corridas anteriores fue de ~1000 rps con 2 CPU.
- **Codo:** el escalón donde el p95 deja de crecer de a poco y salta, y aparecen los 503 en cantidad. Antes estaba en ~1300 rps.

---

## 2. Códigos de respuesta: cuáles son buenos y cuáles malos

| Código | Símbolo | Qué significa en una prueba de estrés | ¿Es un problema? |
|---|---|---|---|
| 200 / 201 | — | Atendida | — |
| 503 | `SATURACION` | El pool y la cola de la fuente están llenos (A27), o no hay presupuesto de cuerpos en vuelo (R15). Se rechaza **rápido**, sin esperar | **No**: es la degradación controlada que se busca. Lo malo sería que la latencia creciera sin límite |
| 503 | `FUENTE_NO_DISPONIBLE` | La fuente está marcada caída (regla de tres fallas, A41). Solo debería verse en la corrida de aislamiento | No, si coincide con la caída provocada |
| 504 | `TIEMPO_AGOTADO` | La fuente no respondió en el plazo | Sí, salvo con la fuente lenta de saturación |
| 502 | `FALLO_SERVICIO` | La fuente falló o se cortó una conexión ya tomada (R16) | Sí, salvo en el instante de un corte provocado |
| 500 | — | Error interno del gateway | **Sí, siempre** |
| `status:0` (k6) | — | k6 no obtuvo respuesta: conexión rechazada o cortada | Sí. Revisar si el gateway se reinició o tuvo OOM |

---

## 3. Archivos de cada corrida

Cada corrida queda en `docs/release3/estres/corridas/<fecha>-<perfil>/`.

### `corrida.txt`: con qué se corrió

Fecha, perfil, argumentos, commit, imagen, **recursos del gateway** y estado de energía.

- `NanoCpus=1500000000` son 1,5 CPU y `NanoCpus=2000000000` son 2 CPU. **Verificá esto primero** en la incremental de 1,5.
- `Memory=536870912` son 512 MB.
- La última línea dice cómo terminó: `estado=running oom=false reinicios=0` es lo esperado. `oom=true` o reinicios > 0 significa que el proceso se cayó.

### `percentiles.txt`: validación y latencia por servicio

Lo genera `herramientas/percentiles` a partir del log del gateway.

- **Primera línea, la validación de A32:**
  - `líneas` debe ser igual a las peticiones enviadas: cada petición dejó su `peticion_completada`.
  - `versiones` debe tener una sola versión de snapshot: el catálogo no cambió a mitad de la corrida.
  - `rechazadas en el borde` son las peticiones rechazadas antes de resolver la ruta (413 o presupuesto de R15).
  - **Si la validación falla, la corrida no es válida** (salvo un OOM, que es en sí el resultado).
- **Tabla por servicio:** `n`, propio p50/p95/p99, runtime p95 y total p95. Los servicios corresponden a los perfiles de la mezcla: en la sostenida, 11 es registro único, 10 escritura y 9 conjunto. Confirmalo con la semilla `migraciones/semillas/estres/`.

### `ventanas.csv` y `ventanas_fuente.csv`: la corrida en el tiempo

Una fila cada **10 segundos**. `ventanas.csv` tiene el total. `ventanas_fuente.csv` lo separa por `fuente_id`, y es la que importa en saturación y aislamiento.

| Columna | Qué es |
|---|---|
| `inicio` | Comienzo de la ventana (UTC) |
| `n`, `rps` | Peticiones de la ventana y tasa atendida |
| `total_p50/p95/p99_ms` | Latencia total |
| `propio_p50/p95/p99_ms` | Costo propio del gateway |
| `runtime_p95_ms` | Tiempo en la fuente |
| `adquisicion_p95_ms` | Espera por conexión. Si sube, el pool se llena |
| `2xx`, `4xx`, `5xx` | Respuestas por clase |
| `SATURACION`, `FUENTE_NO_DISPONIBLE`, `TIEMPO_AGOTADO` | Rechazos por símbolo |

**Cómo leerla:**

- **Descartá la primera ventana:** es el arranque y siempre tiene la latencia alta (en la sostenida anterior, p95 de 7 ms frente a 1,9 ms en régimen).
- En una carga constante, buscá **tendencia**: si el p95 o la memoria suben de forma sostenida hacia el final, hay degradación acumulada.
- Una ventana aislada muy alta sin efecto en las vecinas suele ser interferencia de la máquina (el 31/10 hubo una de 18,7 ms en el minuto 3).

### `recursos.csv`: CPU y memoria de cada contenedor

Muestreo de `docker stats`, uno por línea y por contenedor.

- **`cpu`** del gateway: 100 % es un núcleo entero. Con 2 CPU el máximo es ~200 %; con 1,5 CPU, ~150 %. **Si la CPU llega al tope antes que el pool, la capacidad la fija la CPU.** Esto responde la pregunta pendiente sobre el codo.
- **`memoria`**: usado / límite. En la sostenida anterior quedó estable entre 57 y 82 MB. Si crece sin estabilizarse, hay una fuga.
- Mirá también **k6 y Oracle**. Si k6 está al 100 % de lo que le queda a la máquina, el que no llega es el generador y no el gateway. Oracle está limitado a 2 hilos.

### `resumen.json` y `k6.txt`: la vista del cliente (k6)

Es el lado del cliente, así que incluye la red de Docker. Por eso da más que `total` del lado del servidor.

| Métrica | Qué es |
|---|---|
| `http_reqs` | Peticiones enviadas, total y por `status` |
| `http_req_duration` | Latencia vista por el cliente; también por `tipo` (registro_unico, escritura, conjunto, postgres, http, lento, largo) |
| `http_req_failed` | Proporción de respuestas inesperadas |
| `dropped_iterations` | **Peticiones que k6 no llegó a enviar** por falta de usuarios virtuales. En la ruptura anterior fueron 3521 (0,16 %). Si es alto, la tasa ofrecida real fue menor que la pedida |
| `http_req_blocked` / `connecting` | Tiempo para obtener o abrir una conexión TCP. Si crece, el cliente es el cuello de botella |
| `vus`, `vus_max` | Usuarios virtuales en uso. Si llega a `maxVUs`, k6 se quedó corto |

### `estado_inicial.json` / `estado_final.json`

Estado de cada fuente según `/estado` del puerto de administración. Al empezar deben estar todas `DISPONIBLE` (lo verifica `correr.sh`). Al terminar también, salvo en aislamiento durante la caída.

### Otros archivos

- **`metricas.txt.gz`:** los volcados de `/metricas` (Prometheus) cada 5 s: histogramas, ocupación del pool, goroutines, memoria del runtime de Go. Sirve para ver la **ocupación del pool** en el tiempo.
- **`gateway.log.gz`:** el log JSON completo; de ahí sale `percentiles.txt`.

### Métricas derivadas del informe

- **CPU por petición** = segundos de CPU del gateway ÷ peticiones atendidas. Se calcula con `process_cpu_seconds_total` (al inicio y al final, en `metricas.txt.gz`) dividido por `n`. En la sostenida anterior: 1,23 ms. Sirve para proyectar la carga de producción: rps × CPU por petición = núcleos necesarios.
- **Ley de Little:** peticiones simultáneas = tasa × latencia. Sirve para dimensionar el pool: 518 rps × 33 ms ≈ 17 conexiones simultáneas.

---

## 4. Qué mirar en cada perfil de la tanda

### Incremental con 1,5 CPU (escalones hasta 2500 rps): la cifra nueva

**Responde a:** con los recursos de una réplica de api-helios, ¿cuántas rps sostiene el gateway?

1. En `corrida.txt`, confirmá `NanoCpus=1500000000`.
2. En `ventanas.csv`, agrupá por escalón (cada escalón son 20 s de rampa y 90 s de meseta; usá solo las ventanas de la meseta).
3. Por escalón, anotá: rps atendidas, total p95, propio p95, 503 / n y CPU del gateway.
4. **Capacidad operativa** = último escalón con p95 total bajo, 503 < 0,1 % y sin 5xx que no sean 503.
5. **Esperable:** si la CPU es el límite, la capacidad baja en proporción, a ~750 rps (1000 × 1,5 / 2). Si baja mucho menos, el límite era el pool y no la CPU.
6. **Para el libro:** comparala con la demanda de producción. Pico de 518 rps entre las dos réplicas, es decir ~260 por réplica.

### Incremental con 2 CPU

**Responde a:** ¿la capacidad de ~1000 rps se mantiene con el código posterior a R15–R18?

- Anterior: ~1000 rps, p95 total 2,54 ms, propio 1,75 ms, 0,1 % de 503, codo en 1300.
- **Comparala con la de 1,5 CPU:** si la CPU del gateway llega a ~200 % en el codo, el límite es la CPU.

### Sostenida, 600 rps × 30 min

**Responde a:** ¿algo se degrada con el tiempo?

- En `ventanas.csv`, propio y total p95 deben quedar **planos**, sin tendencia.
- En `recursos.csv`, la memoria debe estabilizarse. Antes fue de 57 a 82 MB.
- Anterior: p95 de 1,8 ms (mediana de ventanas) y 0,02 % de 503.
- De acá salen también la **CPU por petición** y el **propio p95 por perfil** de la tabla de la comparativa (registro único 1,37 ms, escritura 1,60 ms, conjunto 0,75 ms).

### Picos (90 rps de base; picos de 600, 1200 y 2400 de 30 s, con 3 min entre picos)

**Responde a:** ¿absorbe un salto brusco y se recupera?

- Picos de 600 y 1200: **cero rechazos**. El de 600 ya supera el pico de producción (518).
- Pico de 2400: rechazos esperados (antes, 35 % de 503).
- **Recuperación:** la ventana siguiente al pico debe volver a la latencia de base.

### Ruptura (subida hasta 6000 rps en 10 min, después 90 rps durante 3 min)

**Responde a:** por encima de la capacidad, ¿se degrada en forma controlada?

- El proceso **no se cae**: `oom=false`, sin reinicios, sin `status:0`.
- Todo el exceso sale como 503 `SATURACION`, sin 500.
- Las atendidas bajan de un máximo (antes ~1650) a una meseta (antes ~1000) mientras se rechaza.
- Después de retirar la carga, el escenario de recuperación a 90 rps vuelve a valores normales.
- Revisá `dropped_iterations` (antes, 0,16 %).

### Saturación (un servicio lento de 50 ms hasta 800 rps, con testigos en Oracle y PostgreSQL)

**Responde a:** ¿una fuente saturada afecta a las demás?

- Usá `ventanas_fuente.csv`.
- **Fuente lenta:** atiende cerca de su techo teórico (pool 10 ÷ 50 ms = 200 rps; antes, ~195) y rechaza el resto con 503.
- **Testigos (Oracle a 100 rps y PostgreSQL a 50 rps):** latencia y errores **iguales que sin la saturación**. Esa es la evidencia de aislamiento.

---

## 5. Variabilidad diaria del p95 de la línea base (`p95_diario.py`)

Para cada día y perfil se calcula el p95 de ese día. Después se mide cuánto varían esos p95 entre días:

| Medida | Qué es | Cómo se comporta |
|---|---|---|
| **min / max** | El p95 del mejor y del peor día | Datos de contexto |
| **rango** | max − min | El más permisivo: lo fijan los dos días extremos (cierres de mes, incidentes) |
| **desvío** | Desvío estándar de los p95 diarios | Escala de «variación típica», pero lo inflan los días atípicos |
| **RIQ** | Rango intercuartílico: la mitad central de los días (del cuartil 1 al 3) | Robusto frente a los días atípicos, pero más ancho que un desvío (≈ 1,35 desvíos) |
| **desvío robusto** (propuesto) | RIQ ÷ 1,349 | Lo que valdría el desvío sin los días atípicos. Es la medida propuesta para el criterio (a decidir mañana) |

- **`habil` / `finde` / `todos`:** separación por tipo de día. La propuesta usa solo los hábiles, porque el laboratorio reproduce la carga del horario hábil.
- **Resolución:** por encima de 10 ms las cubetas son de 1 ms, así que el p95 diario se mueve de a 1 ms. Si la medida de variabilidad sale cerca de 1–2 ms, la comparación con la sobrecarga del gateway (~1,7 ms) queda dentro del error de la medición y no es concluyente.

---

## 6. Señales de que una corrida no vale

- La validación de `percentiles.txt` falla: faltan líneas o hay más de una versión de snapshot.
- `corrida.txt` tiene recursos distintos de los esperados, o un estado de energía que no es `AC Power`.
- Hay huecos en el tiempo de `recursos.csv` (más de ~10 s entre muestras): la máquina se suspendió.
- k6 al tope de CPU o con `dropped_iterations` alto: el que no llegó fue el generador.
- Fuentes que no estaban `DISPONIBLE` en `estado_inicial.json`.
