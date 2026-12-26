# Situación actual, metodología aplicada y metodología de evaluación

Resumen para la defensa. Fuentes: libro §1.4, §1.6, cap. 3 y §6.5.

## 1. Situación actual (punto de partida)

- **Qué hay hoy.** api-helios publica procedimientos PL/SQL por HTTP: 122 servicios catalogados (68 con tráfico), 285 M de solicitudes en 61 días, 2 réplicas fijas de 1,5 CPU en OpenShift. Un servicio nuevo es configuración más un procedimiento, sin escribir una API nueva.
- **Cuál es el problema.** El despachador (rutas, registro) es un paquete PL/SQL **dentro de Oracle**. Por eso solo sirve fuentes Oracle, ocupa una sesión de la base por petición y escribe dos registros por petición en la base. Para PostgreSQL o HTTP habría que escribir otro wrapper por servicio.
- **Qué rendimiento tiene.** La línea base de producción: p95 de 94,4 ms, 88,6 rps sostenidos y un pico de 518 rps. Es la vara contra la que se mide el gateway.

> En una frase: el modelo de despacho por configuración ya funciona en producción, pero quedó atado al motor que debería unificar.

## 2. Metodología aplicada (cómo se construyó)

| Elemento | Qué es | Qué lo prueba |
|---|---|---|
| **Desarrollo incremental en 3 releases** | R1: diseño y núcleo con Oracle · R2: gateway funcional, PostgreSQL y HTTP, y línea base · R3: evaluación | Una entrega evaluable por release |
| **Fases con criterio verificable** | Fases 0–11, cada una con un criterio de terminación que se comprueba con un test, no con una descripción | `docs/faseN.md` por fase. Lo que no se pudo verificar se dejó dicho |
| **Decisiones registradas** | A1–A44 (diseño) y R1–R21 (resueltas durante la implementación). El código cita la decisión que implementa | Anexos A y B |
| **Verificación en 5 niveles** | Unitarias (`-race`), integración con Oracle y PostgreSQL reales, invariantes de arquitectura como tests, seguridad de caja negra y estrés con k6 | 143 tests, cobertura de 85,5 %, 62/62 casos de seguridad |

## 3. Metodología de evaluación (cómo se demuestra la hipótesis)

La demostración es una cadena de cinco pasos. Cada eslabón está fijado **antes** de mirar el resultado:

1. **Hipótesis.** Delegar la ejecución al runtime nativo unifica las fuentes sin una degradación significativa frente a producción.
2. **Qué se mide: el costo propio del gateway.** Es el tiempo total menos el runtime de la fuente y menos la espera de conexión. Lo separan las cuatro marcas que toma el conector (A28). El tiempo total no se compara, porque mediría las bases (≈1 ms en el laboratorio contra decenas de ms en producción) y no las capas.
3. **Contra qué se mide.** Contra la variabilidad diaria del p95 de api-helios en producción, solo días hábiles, con desvío robusto (RIQ ÷ 1,349). La regla (R21) quedó fijada el 05/12, antes de tener los datos.
4. **En qué condiciones.** Gateway con **1,5 CPU** (la cuota de una réplica de api-helios), con la mezcla de tráfico de producción (85,7 % registro único, 9,6 % escritura, 4,7 % conjunto). Una corrida vale solo si hay una línea de log por petición y una sola versión del catálogo (A32).
5. **Veredicto.** Sobrecarga de **1,60 ms** (global) y **1,34 ms** (registro único) contra un margen de **8,52 ms** → **cumple**, con más de 1 ms de diferencia, así que no cae en «no concluyente». El resultado se sostiene en el análisis de sensibilidad: en el peor caso, solo agosto, el margen es de 2,97 ms.

**Qué no afirma:** no dice que el gateway sea más rápido que api-helios, porque el costo propio de api-helios no se puede medir. Dice que la capa agrega menos de lo que producción ya varía de un día hábil a otro.

## 4. Cómo mostrarlo en la presentación

Hoy el deck salta de **Objetivos (4)** a **Frente a lo existente (5)** sin ninguna diapositiva de método. La propuesta tiene tres diapositivas:

| Posición | Diapositiva | Título-afirmación | Contenido visual |
|---|---|---|---|
| Fusionar 2 + 3 | **Situación actual** | «El despacho por configuración funciona, pero vive dentro de Oracle» | Diagrama actual de la diapositiva 2 con el core resaltado en rojo «dentro de Oracle», y tres cifras: 285 M solicitudes · 1 solo tipo de fuente · 1 sesión de Oracle por petición |
| Después de 4 | **Metodología aplicada** | «Tres releases, cada paso con un criterio verificable» | Línea de tiempo R1 → R2 → R3 y, debajo, una banda con las decisiones A1–A44 / R1–R21 y los 5 niveles de verificación |
| Antes de 10 (Capacidad) | **Metodología de evaluación** | «Qué se mide, contra qué y con qué regla» | La cadena del §3 en 5 cajas: hipótesis → costo propio (4 marcas) → margen de producción (R21) → laboratorio con 1,5 CPU → veredicto. La última caja queda vacía y se completa en la diapositiva 13 |

**Cómo se ve la demostración en la exposición:**

- La diapositiva de evaluación **anuncia la regla** («si la sobrecarga es menor que la variación diaria de producción, cumple»).
- Las diapositivas 10–12 **aportan los datos**.
- La 13 **aplica la regla**: figura 7 del libro (p95 diario con la banda de ±8,52 ms y la barra de 1,60 ms a la misma escala). El tribunal ve que la barra cabe dentro de la banda.
- **Frase de cierre:** «La regla se fijó antes de ver los datos; los datos la cumplen con un margen cinco veces mayor».

**Demo opcional (respaldo, ~1 min):** el alta de un servicio en el ABM y una petición a cada una de las tres fuentes. Después se apaga Oracle: sus rutas dan 503 y las de PostgreSQL y HTTP siguen respondiendo. Así se demuestra en vivo «un contrato, tres runtimes» y el aislamiento entre fuentes. Hace falta la demo grabada como respaldo.

**Tiempo:** las tres diapositivas suman ~1:30. Se recuperan acortando la 5 (Frente a lo existente, que pasa a respaldo con la 16) y fusionando la 2 con la 3.
