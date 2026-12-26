# Singularity Gateway: abiertos al 28/10

Lo que falta para completar el proyecto, ordenado por lo que bloquea. Lo hecho está en `docs/release2810.md`.

> **Nota 30/10/2026.** Decisión 1 (proveedor LLM): el conector LLM salió de Release 3 (fase de mejoras). Decisión 2 (brazo c): el experimento 2 completo queda fuera de Release 3. §4: estrés y seguridad hechos; la comparativa se hace con datos del laboratorio frente a la línea base de producción. Hallazgos nuevos resueltos como R15–R18. Ver `docs/fase11.md`.

## 1. Dependencias externas (bloquean y no dependen del código)

| Pendiente | Qué bloquea |
|---|---|
| **Acceso a api-helios** (base y servicios reales) | Criterio de cierre de Release 1: servir un servicio real extremo a extremo · compatibilidad con la conexión de producción (TLS, wallet, cifrado nativo) · experimentos 1 y 2 de Release 3 |
| **Definición del object type** de api-helios (esquema, nombre, atributos) | Forma de retorno `OBJETO` (fase 7.2). Hoy el validador rechaza esos servicios con un mensaje explícito |
| **Firma del paquete core** de api-helios | Modo `legacy_dispatch` (fase 7.2) y brazo (a) del experimento 2. Hoy la fuente queda `NO_DISPONIBLE` con motivo explícito |
| **Métricas crudas de api-helios** (RPS, p50/p95/p99, tasa de error, volumen) | Línea base y criterio de aceptación de Release 3 |
| **Instrumentación de api-helios con el corte de A28** | Validez de toda la comparación del experimento 1 |
| Log final por petición de api-helios: ¿sincrónico o asincrónico, antes o después de responder? | Atribución del costo de registro (A32) |
| Condición de TLS bajo la que se mide la línea base | Comparabilidad del experimento 1 (A42) |
| Tamaño de la mayor respuesta real | Confirmar el límite de 32 MB (A42) |
| Si el emisor de tokens publica `kid` y `alg`, y si incluye `client_id` o usa `azp` | Resolución del consumidor en producción (A37, A44) |
| Versión de Oracle de api-helios | Enlace de `BOOLEAN` (verificado en Oracle 23; en versiones anteriores depende de si el argumento es de PL/SQL) |
| Cuántos servicios mapean campos anidados del cuerpo a argumentos escalares | Esfuerzo de migración que introduce A40 |
| Direcciones reales del balanceador | Valor de `SING_PROXIES_CONFIABLES` (A42) |

## 2. Decisiones pendientes del autor

| # | Pregunta | Estado actual en el código | Origen |
|---|---|---|---|
| 1 | **Proveedor del conector LLM** | Sin implementar | Release 3, A19 |
| 2 | **Brazo (c) del experimento 2** (paquete core con toda la configuración cacheada en PL/SQL): ¿quién lo construye o se reduce a dos brazos? | Sin responsable | A7 |
| 3 | Cuerpo del **413**: ¿sin cuerpo o un símbolo nuevo en el vocabulario? | Sin cuerpo | fase 4, A26 / A42 |
| 4 | Código del **sustituto de un 5xx de passthrough** | 503 → `FUENTE_NO_DISPONIBLE`, 504 → `TIEMPO_AGOTADO`, resto → `FALLO_SERVICIO` con el código original | fase 6, A16 |
| 5 | **Allowlist en el passthrough**: ¿se amplía (`Date`, `ETag`, `Last-Modified`…) o su descarte deja de contar como violación de contrato? | A13 literal: se descartan y cuentan | fase 10 |
| 6 | Dónde se declara el **«documento con secciones»** de A41 (¿por servicio o por fuente?) | No implementado | fase 7 |
| 7 | Clave de parámetros con **índice único parcial** (tensión §6 ↔ A44) | Implementado así | fase 1 |
| 8 | **Normalización de rutas**: literales sin distinguir mayúsculas | Implementado así | fase 1, Bloque A |
| 9 | `Solicitud.FormaRetorno` (hueco entre A15 y A41) | Campo agregado | fase 2 |
| 10 | Convención del **wildcard en HTTP**: operación terminada en `/**` | Implementado así | fase 10, A15 |
| 11 | Regla §6 de `destino_parametro` para fuentes `llm` (hoy no admiten parámetros) | Sin resolver | fase 1 |
| 12 | Marca de despublicación en cascada (A36 🟡) | No creada | fase 1 |
| 13 | `accion_ausente` (aparece en el plan pero no en las decisiones) | No creada | fase 1 |
| 14 | CORS, si aparece un consumidor de navegador | Diferido | A42 §5 |

Además hay supuestos menores de implementación (nombres de variables y métricas, defectos del pool, etc.) en la sección «Supuestos» de cada `docs/faseN.md`, para revisar.

## 3. Trabajo técnico pendiente (sin bloqueo externo)

| Tarea | Por qué |
|---|---|
| **Desagregar ~1,5 ms de gateway propio con Oracle** (pprof: lectura de CLOB como `Lob` frente a cadena, verificación RS256) | Es la magnitud del criterio de aceptación de Release 3 |
| Medir el enlace de los CLOB de salida como cadena frente a `Lob` | A28 recomienda cadena; se eligió `Lob` para poder cortar en 32 MB |
| Cortar la lectura en PostgreSQL al superar 32 MB | Hoy se verifica después de leer (pgx materializa la fila) |
| `InformanteOcupacion` para el conector HTTP | El `Transport` no expone ocupación; faltan esas métricas |
| Medir la imagen amd64 | Solo se midió arm64 (el job de CI la construye) |
| Revisión única de los buckets de A30 | Va después de la primera corrida de carga |
| Verificaciones de §8 que dependen del despliegue | Tiempo real de propagación de una deshabilitación con varias réplicas y persistencia del volumen ante reprogramación (A43) |

## 4. Fase 11 · Release 3 (no iniciada)

| Alcance | Depende de |
|---|---|
| Conector LLM en modo no incremental (A19) + medición del esfuerzo (segunda evidencia del objetivo 3) | Decisión 1 |
| **Experimento 1**: gateway frente a línea base, misma operación, misma condición de TLS | api-helios + instrumentación con el corte de A28 |
| **Experimento 2**: brazos `legacy_dispatch`, `direct` y cacheado en PL/SQL | Firma del paquete core + decisión 2 |
| Pruebas de estrés con k6 (carga incremental, sostenida, pico, recuperación; relación entre límite de cuerpo, concurrencia y memoria) | Se pueden hacer ya contra el gateway con las fuentes de prueba; la comparación exige la línea base |
| Pruebas de seguridad completas de 2.3.5 | Casi todas ya tienen test; falta el informe consolidado |
| Medición del costo del trazado con k6 sobre la imagen (0 % frente a 10 %) | Ya hay un micro-benchmark; falta la corrida real |
| Informe: costo de la arquitectura, costo de observarla y comportamiento de la línea base, por separado | Todo lo anterior |

## 5. ABM (administración visual) — pendientes de la v1

- Consumidores y grants desde las pantallas (hoy por SQL).
- Aplicar la recarga en las réplicas desde el ABM (hoy: sondeo ≤ 60 s o `POST /recarga` a mano).
- Usuarios individuales en lugar de una credencial compartida; límite de intentos de ingreso.
- Versionado con reversión y marca de cascada para republicar (A36 🟡, §9.3).

## 6. Deuda documental

- Aplicar al anteproyecto y a la Entrega 1 las diez correcciones de §11 del documento de decisiones.
- Incorporar al informe los hallazgos de `release2810.md`, en particular la ampliación de A41 / invariante 7 sobre los nombres de argumento.
- Actualizar el documento de decisiones con R1–R10 si se aceptan como decisiones formales.
