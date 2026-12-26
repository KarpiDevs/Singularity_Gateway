# Resultados de la tanda del libro (04/12/2026)

Corridas en `docs/release3/estres/corridas/20261204-*`. Mismo commit e imagen en todas, reconstruida con el código posterior a R15–R18. Equipo enchufado durante toda la tanda. Cómo leer cada métrica: `guia_metricas.md`.

## Validez

| Corrida | Recursos | Peticiones (k6 = líneas `peticion_completada`) | Snapshot | OOM / reinicios | Sin enviar (k6) |
|---|---|---|---|---|---|
| incremental, 1,5 CPU | 1,5 CPU · 512 MB | 1.130.862 | 1 versión | no / 0 | 134 (0,01 %) |
| incremental, 2 CPU | 2 CPU · 512 MB | 1.885.997 | 1 | no / 0 | 0 |
| sostenida 600 rps × 30 min | 2 CPU | 1.080.001 | 1 | no / 0 | 0 |
| picos | 2 CPU | 207.749 | 1 | no / 0 | 0 |
| ruptura | 2 CPU | 2.229.621 | 1 | no / 0 | 6.579 (0,3 %) |
| saturación | 2 CPU | 261.400 | 1 | no / 0 | 0 |

**Las seis son válidas** según A32. En ninguna hubo un 500, 502, 504 ni `status:0`: todos los rechazos fueron 503 `SATURACION`.

## 1. Incremental: 1,5 CPU frente a 2 CPU

Mediana de las ventanas de meseta de cada escalón. «Atendidas» son las respuestas 2xx por segundo.

| Ofrecidas (rps) | 1,5 CPU: atendidas | total p95 | propio p95 | adquisición p95 | 503 | CPU gw | 2 CPU: atendidas | total p95 | propio p95 | adquisición p95 | 503 | CPU gw |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 100 | 100 | 3,68 | 1,93 | 0,03 | 0 % | 24 % | 100 | 3,82 | 1,93 | 0,03 | 0 % | 24 % |
| 400 | 400 | 1,60 | 0,93 | 0,01 | 0 % | 44 % | 400 | 1,65 | 0,98 | 0,01 | 0 % | 46 % |
| 600 | 600 | 1,79 | 1,20 | 0,01 | 0 % | 73 % | 600 | 1,80 | 1,25 | 0,01 | 0 % | 70 % |
| 800 | 798 | 1,99 | 1,49 | 0,01 | 0,20 %* | 100 % | 799 | 1,97 | 1,50 | 0,01 | 0 % | 99 % |
| 1000 | 1000 | 2,11 | 1,54 | 0,01 | 0 % | 121 % | 1000 | 2,15 | 1,56 | 0,01 | 0 % | 120 % |
| **1300** | **1300** | **3,19** | **2,06** | 0,01 | **0 %** | 146 % | **1300** | **3,29** | **2,14** | 0,01 | 0,02 % | 148 % |
| 1600 | 1594 | 15,3 | 7,38 | 8,33 | 0,36 % | 156 % | 1595 | 13,5 | 6,62 | 6,67 | 0,30 % | 158 % |
| 2000 | 1554 | 38,2 | 9,43 | 31,5 | 22 % | 155 % | 1617 | 36,1 | 8,13 | 30,4 | 19 % | 160 % |
| 2500 | 1448 | 40,8 | 11,9 | 32,2 | 42 % | 148 % | 1554 | 36,3 | 8,17 | 30,1 | 38 % | 163 % |
| 3000 / 4000 | — | | | | | | 1467 / 1314 | ~36 | 8,6 / 9,9 | ~29 | 51 / 67 % | ~165 % |

Latencias en ms. La CPU es la de `docker stats` (100 % = un núcleo).

\* Una sola ventana de 10 s (03:57:50) con 107 rechazos y p99 de 40 ms; las ventanas vecinas están limpias. Es interferencia de la máquina, no una tendencia.

**Lectura:**

- **Con los recursos de una réplica de api-helios (1,5 CPU), el gateway sostiene 1300 rps sin rechazos, con p95 total de 3,2 ms y propio de 2,1 ms.** A 1000 rps: 2,1 y 1,5 ms. Es **2,5 veces el pico de producción de las dos réplicas juntas** (518 rps) y unas 5 veces el pico que le toca a cada réplica (~260).
- **La capacidad es la misma con 1,5 y con 2 CPU**: el codo está entre 1300 y 1600 rps en las dos corridas. Por eso la expectativa de «si limita la CPU, baja a ~750» no se cumplió.
- **Lo que limita no es la CPU del gateway.** Con 2 CPU, el gateway no pasa de ~160 % (no llega al 200 %). En el codo, lo que salta es la **adquisición de conexión** (de 0,01 a 7–8 ms, y después a ~30 ms): el pool de 10 conexiones de la fuente Oracle se llena. Oracle tampoco está al tope de CPU (~70 % de sus 2 hilos). Con 1,5 CPU, el gateway sí llega a su tope (~150 %) justo en el codo: ahí los dos límites coinciden.
- **Mejoró la capacidad operativa respecto de la corrida del 27/10** (~1000 rps, codo en 1300): ahora 1300 rps entran limpios. No es seguro que sea por el código; puede ser la variación entre corridas o el estado de la máquina.

## 2. Sostenida, 600 rps × 30 min (2 CPU)

| Métrica | Primer tercio | Último tercio | Máximo | 29/10 (anterior) |
|---|---|---|---|---|
| Total p95 | 1,87 ms | 1,86 ms | 1,94 ms | 1,8 ms |
| Propio p95 | 1,33 ms | 1,33 ms | 1,45 ms | — |
| Memoria del gateway | 55 MiB al inicio | 89 MiB al final | 93 MiB | 57 → 82 MB |
| Rechazos | 0 de 1.074.373 | | | 0,02 % |

**Sin degradación**: la latencia es plana y la memoria se estabiliza. No hubo ni un rechazo.

**Por perfil (propio p95, para la comparativa):**

| Servicio | Perfil | n | Propio p95 | Runtime p95 | Total p95 |
|---|---|---|---|---|---|
| 11 | Registro único | 925.754 (85,7 %) | 1,34 ms | 0,39 ms | 1,64 ms |
| 10 | Escritura | 103.371 (9,6 %) | 0,73 ms | 1,88 ms | 2,56 ms |
| 9 | Conjunto | 50.876 (4,7 %) | 1,56 ms | 0,65 ms | 2,12 ms |

> **Corrección a la Entrega 3 (§2.b y §5.b):** allí escritura figura con 1,60 ms y conjunto con 0,75 ms; está **invertido**. El servicio 10 es la escritura: sus 103.371 peticiones son exactamente las respuestas 201 y el 9,6 % de la mezcla. Lo mismo pasa en la corrida del 31/10 (servicio 10: 0,73 ms; servicio 9: 1,54 ms). Es coherente con el diseño: el conjunto devuelve la respuesta más grande y su costo propio incluye materializarla. La conclusión no cambia.

## 3. Picos (base 90 rps; picos de 30 s; 2 CPU)

| Pico | Rechazos | Total p95 en el pico | Recuperación |
|---|---|---|---|
| 600 rps | **0** | 1,9–2,0 ms | Inmediata |
| 1200 rps | **0** | 2,5–2,7 ms | Inmediata |
| 2400 rps | ~35 % (503) | ~36 ms | La ventana siguiente vuelve a ~59 rechazos y en la otra a cero |

Igual que la corrida anterior (0 / 0 / 35 %).

## 4. Ruptura (subida hasta 6000 rps, 2 CPU)

- El proceso **no cae**: sin OOM, sin reinicios, sin 500 ni `status:0`. Todo el exceso sale como 503 (1.426.982).
- Las atendidas llegan a un máximo de **~1660 rps** y bajan gradualmente, hasta ~970 rps con 6000 ofrecidas (antes: ~1650 → ~1000).
- La memoria llega a 310 MiB (de 512) con 6000 rps ofrecidas.
- **Recuperación:** a 90 rps, total p95 de 3,6–4,0 ms y cero rechazos, igual que antes de la carga.
- k6 no llegó a enviar 6.579 peticiones (0,3 %): en el tramo final, la tasa ofrecida real fue apenas menor.

## 5. Saturación (fuente lenta de 50 ms hasta 800 rps, con testigos)

| Fuente | Atendidas | Rechazos | Total p95 | Propio p95 |
|---|---|---|---|---|
| `oracle-lento` (saturada) | **195 rps** (teórico 10 / 50 ms = 200) | 131.120 (503) | ~210 ms | 0,75 ms |
| `oracle-estres` (testigo, 100 rps) | 100 rps | **0** | 2,6 ms | 1,85 ms |
| `postgres-estres` (testigo, 50 rps) | 50 rps | **0** | 0,69 ms | 0,15 ms |

**Aislamiento confirmado:** la fuente lenta atiende a su techo y rechaza el resto; los testigos no tienen ni errores ni cambio de latencia. Coincide con la corrida anterior (~195 rps).

## 6. Cifras para la comparativa (7.5), con la corrección de perfiles

| Perfil | p95 de api-helios (producción) | Propio p95 del gateway | Proporción |
|---|---|---|---|
| Registro único | 74,9 ms | 1,34 ms | 1,8 % |
| Escritura | 82,0 ms | 0,73 ms | 0,9 % |
| Conjunto | 149,0 ms | 1,56 ms | 1,0 % |
| Global (1000 rps, 2 CPU) | 94,4 ms | 1,56 ms | 1,7 % |
| Global (1000 rps, **1,5 CPU**) | 94,4 ms | 1,60 ms | 1,7 % |

Las cifras globales son percentiles exactos sobre el registro por petición del escalón (`resumen_pruebas.html`). La tabla de §1 usa la mediana de las ventanas de 10 s, que puede diferir en centésimas (por ejemplo, 1,54 frente a 1,60 ms con 1,5 CPU a 1000 rps). **En el libro van los exactos.**

**CPU por petición** (sostenida, 2 CPU, trazado al 10 %): 1,26 ms. Con eso, el pico de producción (518 rps) ocupa ~0,65 núcleos: el 43 % de una réplica de 1,5 CPU.

## Preguntas que quedan abiertas

- **El codo lo fija el pool, no la CPU.** Esto responde la pregunta pendiente, pero con evidencia indirecta (adquisición). Para confirmarlo, haría falta una incremental con un pool mayor (por ejemplo, 20). Es opcional.
- **La sobrecarga para el criterio de aceptación.** Antes era 1,72 ms; con estas corridas es 1,56–1,60 ms (global, a 1000 rps) o 1,34 ms (registro único, a 600 rps). Falta decidir qué cifra entra en el criterio, junto con la medida de variabilidad.
