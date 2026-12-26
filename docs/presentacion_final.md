# Presentación final — índice de trabajo

**Singularity Gateway: Modelo Unificado para Gestión de Fuentes de Servicios Heterogéneos mediante Ejecución Derivada al Runtime Nativo**
Defensa final · Facultad Politécnica — UNA · Brian Nicolás Duré Aquino

> Documento inicial: fija el orden y el mensaje de cada bloque. La redacción de las diapositivas viene después.
> Base: `docs/parcial2.pptx` (recorrido por releases), `docs/release3/Entrega_3.md` (resultados) y `docs/decisiones_arquitectura.md` (justificaciones).

## Versión vigente: 10 minutos (17/11/2026)

Archivos: `docs/final/Presentacion_Final.pptx` (12 diapositivas, tiempos en las notas del orador) y `docs/final/Informe_Final.docx` (carátula, resumen, índice y estructura de capítulos).

| # | Diapositiva | Tiempo |
|---|---|---|
| 1 | Portada | 0:00–0:20 |
| 2 | Problema: api-helios funciona, pero su core vive dentro de Oracle | 0:20–1:20 |
| 3 | Objetivo general y objetivos específicos | 1:20–2:10 |
| 4 | Modelo: lo transversal una vez, la ejecución se delega | 2:10–3:10 |
| 5 | Implementación: el recorrido de una petición (borde → ruta → políticas → conector → fuente) | 3:10–4:10 |
| 6 | Ejemplo: configuración de `clientes-consultar` y su ejecución | 4:10–5:20 |
| 7 | Evaluación · capacidad: ~1000 rps con p95 de 2,5 ms | 5:20–6:10 |
| 8 | Evaluación · resiliencia y seguridad: 6000 rps, Oracle caído, 62/62, 971 líneas | 6:10–7:00 |
| 9 | Línea base de api-helios en producción | 7:00–7:40 |
| 10 | Comparativa: ~2 % del p95; costo fijo 0,12 frente a 5,6 ms; capacidad frente al pico | 7:40–8:50 |
| 11 | Limitaciones y trabajo futuro | 8:50–9:50 |
| 12 | Gracias / preguntas | 9:50–10:00 |

El índice largo de abajo queda como referencia para las diapositivas de respaldo.

## Criterio de armado

- **Por la tesis, no por releases.** El parcial contó el recorrido release a release; la defensa sigue el hilo problema → hipótesis → modelo → evidencia → conclusión. Los releases quedan como una sola diapositiva de método.
- **Una afirmación por diapositiva**, en el título (como en parcial2: «Una instancia de 2 CPU sostiene ~1000 rps con p95 de 2,5 ms»).
- **Cada afirmación con su evidencia**: cifra, test o corrida. Cada decisión de diseño que se muestre, con su número (A*n*/R*n*) en la nota del orador.
- **Las limitaciones se dicen antes de que las pregunten.**

## Índice

| # | Bloque | Diapositivas | Min. |
|---|---|---|---|
| 1 | Apertura | 1 | 0,5 |
| 2 | Problema y punto de partida | 2–3 | 3 |
| 3 | Objetivos e hipótesis | 1 | 1,5 |
| 4 | Método de trabajo | 1 | 1 |
| 5 | El modelo | 3 | 4 |
| 6 | Diseño del núcleo | 3 | 4 |
| 7 | Implementación | 2 | 2 |
| 8 | Evaluación | 5–6 | 7 |
| 9 | Limitaciones y amenazas a la validez | 1 | 1,5 |
| 10 | Conclusiones y trabajo futuro | 2 | 2 |
| 11 | Cierre y preguntas | 1 | — |
| | **Total** | **~23** | **~27** |

---

### 1. Apertura

1. **Portada.** Título, autor, tutor, fecha.

### 2. Problema y punto de partida

2. **El problema.** Servicios repartidos entre runtimes heterogéneos (Oracle, PostgreSQL, HTTP); cada uno se expone con su propio wrapper, y lo transversal (auth, cuotas, errores, observabilidad) se repite por servicio.
3. **api-helios como antecedente y evidencia.** 100+ servicios en producción, 285 M de solicitudes medidas. Funciona: el modelo de despacho por configuración está validado.
4. **El hallazgo que reencuadra la tesis** (§1.2). El core de api-helios vive dentro de Oracle: es lógica de gateway alojada en uno de los runtimes que debería unificar. Por eso no se generaliza a otros tipos de fuente. → *Singularity no envuelve a api-helios: le extrae el despachador a una capa neutral.*

### 3. Objetivos e hipótesis

5. **Objetivo general y los cuatro específicos** (del anteproyecto), con la **hipótesis** y el **criterio de aceptación**: la sobrecarga del gateway en el p95 queda dentro del margen de variabilidad de la línea base.

### 4. Método de trabajo

6. **Tres releases, una referencia normativa.** R1 diseño y core mínimo · R2 gateway funcional + línea base · R3 evaluación. Decisiones numeradas A1–A44 y resoluciones R1–R20: el código cita la decisión que implementa.

### 5. El modelo

7. **Un conector por tipo de fuente, no un wrapper por servicio.** Eje de extensión: tipos de fuente. Alternativas descartadas: plugins políglotas y WASM (reinventaban un FaaS).
8. **Dos contratos.** Declarativo (fuentes y servicios en la base de configuración) y de ejecución (`inicializar / ejecutar / traducirError / liberar`).
9. **El núcleo no interpreta la respuesta.** Envelope código + cabeceras + respuesta opaca (A16, A18). Única intervención: sustitución en 5xx de passthrough.

### 6. Diseño del núcleo

10. **Flujo de una petición.** Bloques A–F: recepción y ruta → políticas transversales → conector → contrato → errores → observabilidad. Diagrama de `docs/diagramas.md`.
11. **Lo transversal se resuelve una vez.** Token validado localmente, grant explícito, cuotas, parámetros enlazados y nunca concatenados, vocabulario de errores cerrado (A10, A11, A26, A34, A40).
12. **Ciclo de vida y degradación por fuente.** Inicialización ansiosa, snapshot inmutable con recarga total, degradación aislada por fuente y regla de tres fallas (A20, A21, A23, A41, R16).

### 7. Implementación

13. **Stack y estructura.** Go 1.26, `net/http` sin framework, slog + OpenTelemetry + Prometheus, imagen Debian slim con Instant Client. El paquete `contrato` depende solo de la stdlib, y un test lo verifica.
14. **Extensibilidad medida.** Conectores PostgreSQL y HTTP en 971 líneas, con el núcleo y el contrato intactos (huella sha256). Evidencia del objetivo 3. Mención del ABM (binario aparte, R11).

### 8. Evaluación

15. **Laboratorio y método.** Entorno, cargas k6, corte de latencia en cuatro marcas tomadas por el conector (A28): qué es «costo propio» del gateway.
16. **Capacidad.** ~1000 rps con p95 de 2,5 ms en 2 CPU: 11× la carga normal de producción y casi 2× su pico.
17. **Resiliencia.** Por encima de la capacidad rechaza con 503 y no cae (6000 rps); una fuente saturada o caída no afecta a las demás.
18. **Seguridad.** 62/62 casos de caja negra de 2.3.5, con tests detrás de cada punto.
19. **Lo que las pruebas cambiaron.** Hallazgos R15–R18, el principal el OOM con cuerpos concurrentes. *Probar contra el sistema real y no solo contra el diseño.*
20. **Comparativa con la línea base.** Costo propio p95 1,3–1,7 ms ≈ 2 % del p95 de producción (74,9 / 94,4 ms); costo fijo 0,12 ms frente a 5,6 ms. Costo de observar: indistinguible del ruido al 10 % de trazado.

### 9. Limitaciones y amenazas a la validez

21. Hardware distinto entre laboratorio y producción; variabilidad del p95 de la línea base sin calcular; experimento 2 (`legacy_dispatch`) fuera; TLS no verificado; vulnerabilidades de la stdlib Go 1.26.8 (R20); secretos sin separación por fuente (R17).

### 10. Conclusiones y trabajo futuro

22. **Conclusiones por objetivo.** Una línea de evidencia por cada objetivo específico, y el veredicto sobre la hipótesis.
23. **Trabajo futuro.** Conector LLM, streaming (A19), `legacy_dispatch` y forma `OBJETO` (7.2), comparativa en el mismo ambiente, CORS, ABM de consumidores y grants.

### 11. Cierre

24. **Gracias / preguntas.**

---

## Diapositivas de respaldo (después del cierre)

Para responder preguntas sin improvisar:

- Por qué Go y no Java/Node (§2.1–2.3).
- Detalle de A28: dónde se toman las cuatro marcas y por qué las toma el conector.
- Tabla completa de estrés (incremental, sostenida, picos, ruptura, memoria).
- Matriz 2.3.5 resumida.
- Detalle de cada hallazgo R15–R18 y qué tocó del núcleo (+348 / −33 líneas, ~230 de tests).
- Costo de observar: tabla 0 / 10 / 100 %.
- Demo grabada (fallback si la demo en vivo falla).

## Pendientes antes de redactar

- [ ] **Variabilidad diaria del p95** de la línea base sobre el registro por petición de producción: es lo que cierra formalmente el criterio de aceptación (Entrega 3, §5.e). Sin eso, la diapositiva 20 dice «favorable», no «cumple».
- [ ] Definir si la comparativa se repite en el mismo ambiente para el informe final (Entrega 3, §5.f) o si queda como limitación.
- [ ] Confirmar duración asignada a la defensa (este índice supone ~25 min + preguntas).
- [ ] Decidir si hay **demo en vivo** (ABM + petición a tres fuentes + caída de una fuente) y dónde va: propuesta, al final del bloque 7.
- [ ] Estado de la fase 7.2 al momento de la defensa (si llega el relevamiento de api-helios, cambia la diapositiva 23).
- [ ] Nombre del tutor y fecha para la portada.
