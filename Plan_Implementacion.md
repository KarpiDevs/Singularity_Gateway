# Singularity Gateway — Plan de implementación

Plan de desarrollo completo, derivado de las decisiones A1–A44. Cubre desde la preparación del repositorio hasta la evaluación de Release 3.

**Cómo leerlo.** Cada fase declara qué decisiones la gobiernan, qué entrega y cómo se verifica que está terminada. El criterio de terminación es deliberadamente verificable: «el conector traduce errores» no sirve como criterio, «existe un test que provoca una excepción fuera del rango reservado y comprueba que el consumidor recibe 502 sin el texto nativo» sí.

**Sobre el calendario.** No se fijan fechas. La Entrega 1 ubicaba Release 1 al 05/09/2026 y esa fecha ya pasó, de modo que cualquier fecha nueva sería una segunda promesa incumplida antes de empezar. En su lugar, cada fase lleva un tamaño relativo (S, M, L) y un orden estricto de dependencias; las fechas se derivan de la dedicación semanal real una vez que las dos primeras fases den una medida de velocidad.

**Regla transversal.** Ninguna fase inventa diseño. Si al implementar aparece un hueco que ninguna decisión cubre, se detiene, se registra y se decide antes de continuar. Un supuesto razonable que contradice una decisión es más caro que una pausa.

---

## Mapa general

| Fase | Contenido | Tamaño | Bloquea a |
|---|---|---|---|
| 0 | Preparación del repositorio y del entorno | S | Todas |
| 1 | Esquema de configuración y migraciones | M | 3 |
| 2 | Contrato de ejecución en Go | S | 3, 7 |
| 3 | Snapshot: carga, validación, versión y persistencia | L | 4, 5, 6, 7 |
| 4 | Borde HTTP: listeners, límites y contexto de petición | M | 5, 6 |
| 5 | Autenticación, autorización y cuotas | M | 9 |
| 6 | Parámetros, envelope y camino único de error | M | 7 |
| 7 | Conector Oracle | L | 9 |
| 8 | Observabilidad | M | 9 |
| 9 | Cierre de Release 1 | M | R2 |
| 10 | Release 2: conectores PostgreSQL y HTTP | L | R3 |
| 11 | Release 3: conector LLM y evaluación | L | Informe |

**Carriles paralelos**, que no dependen del código y conviene arrancar ya: relevamiento de api-helios, plan de pruebas y deuda documental. Están al final.

---

## Fase 0 · Preparación

**Objetivo.** Que exista un repositorio donde cualquier fase siguiente pueda empezar sin decisiones de infraestructura pendientes.

**Alcance**

- Módulo Go, estructura de paquetes, `CLAUDE.md` y `docs/decisiones.md` en el repositorio.
- **Dockerfile multi-stage**: etapa de build con Go y gcc, etapa de runtime con base glibc e Instant Client Basic Light (A39). No sirven `scratch`, `distroless/static` ni Alpine.
- **CI**: `go build`, `go vet`, `go test`. Los tests de integración quedan en un job aparte, que sí requiere Instant Client.
- Compose de desarrollo: PostgreSQL de configuración y, si hay acceso, una Oracle de pruebas.
- Configuración por variables de entorno, con validación al arranque.

**Criterio de terminación**

- La imagen se construye y el binario arranca dentro del contenedor.
- **Se registra el tamaño de la imagen**: es el dato que reemplaza al estimado de §2.2 y que se presenta como contrapartida de A39.

**Riesgo.** Si Instant Client no puede descargarse en el entorno de CI, todo el pipeline se traba. Verificarlo acá y no en la fase 7.

---

## Fase 1 · Esquema de configuración y migraciones

**Decisiones:** A14, A21, A34, A35, A40, A41, A42, A43, A44.

**Alcance**

- Migraciones versionadas de PostgreSQL, separadas en **esquema** y **semillas** (A44).
- Tablas del DER, con `CHECK` para cada dominio acotado y los campos de auditoría.
- `uq_param_origen` como índice único **parcial**.
- Triggers de la tabla del punto 2 de A44: patrón normalizado, vocabulario de `CONTEXTO`, reglas del parámetro de cuerpo, wildcard solo con constantes, identificador de operación en Oracle, forma de retorno según tipo de fuente, publicación contra fuente publicada.
- Semilla de desarrollo con servicios que ejerciten cada origen de parámetro, incluido el de cuerpo. Toda semilla incrementa `sing_catalogo_version`.

**Criterio de terminación**

- Las migraciones se aplican sobre base vacía y son idempotentes al reaplicarse.
- Cada trigger tiene un test que intenta la inserción inválida y comprueba el rechazo.
- Queda documentado qué regla de A44 **no** resultó expresable en la base: esas pasan a la fase 3.

---

## Fase 2 · Contrato de ejecución

**Decisiones:** A8, A15, A16, A17, A20, A22, A24, A26, A28.

**Alcance.** El paquete `internal/contrato` ya está escrito. Resta:

- `go build` y `go vet`, que no se corrieron.
- Incorporar `PARAMETRO_INVALIDO` al vocabulario, con su constructor (A40).
- Acotar el tipo de `Parametro.Valor` al catálogo cerrado de A40.
- Tests del registro: registro duplicado entra en pánico, tipo no registrado devuelve error, `TiposRegistrados` ordena.
- Test del grabador: descomposición correcta, no negatividad, grabador inerte sin contexto.

**Criterio de terminación**

- El paquete compila, pasa `vet` y **no importa nada fuera de la biblioteca estándar**. Esto último conviene verificarlo con un test que inspeccione los imports: es la afirmación que sostiene la prueba de extensibilidad, y una dependencia agregada por descuido la invalida en silencio.

---

## Fase 3 · Snapshot

**Decisiones:** Bloque A, A21, A22, A23, A31, A40, A43, A44.

Es la fase más grande y la que más decisiones concentra. Conviene partirla en cuatro sesiones.

**3.1 Carga y construcción.** Consulta del catálogo publicado, joins materializados, construcción del objeto resuelto por servicio con sus parámetros, su fuente y sus grants. Indexado por método y patrón. Conversión de `valor_defecto` al tipo declarado.

**3.2 Validación del candidato.** Revalidación de las reglas de A44 —incluidas las no expresables en la base—, detección de ambigüedad de patrones como defensa secundaria, rechazo íntegro del candidato con conservación del anterior, evento con la regla violada y las filas implicadas.

**3.3 Ciclo de vida.** Polling de `sing_catalogo_version` cada 60 s, reconstrucción total de conectores en la recarga (A23), drenaje por conteo de referencias al liberar los anteriores (A24), coexistencia de dos generaciones durante la ventana de drenaje.

**3.4 Persistencia en disco (A43).** Escritura atómica del snapshot resuelto tras aceptarlo, con encabezado —versión de formato, versión de catálogo, versión de snapshot, generado en, resumen— y **sin secretos resueltos**. Arranque desde disco con control de antigüedad, anulación operativa explícita, modo degradado visible.

**Criterio de terminación**

- Test: catálogo con regla violada, el candidato se rechaza y el snapshot anterior sigue sirviendo.
- Test: base apagada más archivo válido, el gateway levanta y el estado indica origen disco.
- Test: archivo truncado, se descarta por resumen.
- Test: **el archivo persistido no contiene ningún valor de secreto resuelto**. Es verificación de 2.3.5.
- Test: recarga con petición en curso, la petición vieja termina contra la instancia vieja.

---

## Fase 4 · Borde HTTP

**Decisiones:** Bloque A, A26, A32, A42.

**Alcance**

- Listener público y listener administrativo en puerto separado (A42).
- Límites: cuerpo entrante 10 MB con anulación por servicio, lectura de cabeceras 5 s, conexión ociosa 60 s. **Sin `ReadTimeout` ni `WriteTimeout`**: el vencimiento es el plazo por solicitud.
- Contexto de la petición con todos los campos del Bloque A: `request_id` tomado de la cabecera o generado, `trace_id`, `t0` monótono, identidad, IP de origen, servicio y versión de snapshot, deadline absoluto.
- `X-Forwarded-For` interpretado solo desde rangos confiables, recorriendo de derecha a izquierda; lista vacía descarta la cabecera.
- `X-Request-Id` en **toda** respuesta.
- Enrutamiento: normalización, decodificación después de partir en segmentos, `404` plano —también ante método incorrecto— por el camino único de error.
- Endpoints administrativos: métricas, vitalidad, disponibilidad y estado por fuente sin credencial; recarga forzada, operación por fuente y `pprof` con credencial. `pprof` deshabilitado por defecto.

**Criterio de terminación**

- Test: `%2F` en un segmento no fabrica segmentos falsos.
- Test: `X-Forwarded-For` desde origen no confiable se descarta.
- Test: ninguna ruta administrativa responde en el listener público.
- Test: cuerpo por encima del límite responde `413` sin leerlo completo.

---

## Fase 5 · Autenticación, autorización y cuotas

**Decisiones:** A10, A11, A12, A25, A34, A35, A37, A44.

**Alcance**

- Carga y validación del JWK Set desde la variable de entorno, con rechazo de arranque ante material inválido (A44).
- Mapa `kid → (clave, algoritmo)`; el algoritmo sale de la configuración de la clave, **nunca del token**.
- Validación de `iss` contra el consumidor, `aud` contra el valor fijo del core, claims temporales con tolerancia de 30 s, `exp` obligatorio.
- Resolución del consumidor por `client_id` (A37) y autorización por grant, ya materializada en el objeto resuelto.
- `401` y `403` según A25, por el camino único de error.
- Cuotas: ventana deslizante con contador aproximado, ventana de un minuto, estado por par consumidor–servicio, local a la réplica, `429` con `Retry-After` (A34).
- Utilidad generadora de tokens de prueba, fuera de la imagen (A44).

**Criterio de terminación.** Los casos adversos de 2.3.5 pasan como tests: algoritmo `none`, firma simétrica usando la clave pública como secreto, `kid` desconocido, `exp` vencido, `aud` ajeno, token válido sin grant.

---

## Fase 6 · Parámetros, envelope y errores

**Decisiones:** A5, A13, A16, A18, A26, A40.

**Alcance**

- Extracción de parámetros por origen, conversión según el catálogo cerrado de A40, obligatoriedad, `valor_defecto` y `accion_ausente`.
- Parámetro de cuerpo: lectura completa, **verificación de buena formación sin deserializar a estructura**, `Content-Type` exigido.
- Parámetros no declarados descartados en silencio, con conteo en el log.
- `PARAMETRO_INVALIDO` con el nombre del parámetro en `detalles`, nunca su valor, un único error por petición.
- Validación del envelope en el núcleo: allowlist de cabeceras (A13), código de estado, `500` prohibido para fuentes, sustitución de cuerpo en `5xx` de passthrough (A18).
- Camino único de error con `application/json` y la forma `codigo`/`mensaje`/`detalles` (A26, A44).

**Criterio de terminación**

- Test: cuerpo mal formado responde `400` antes de tomar conexión alguna.
- Test: un `DECIMAL` de 38 dígitos llega al conector sin pérdida.
- Test: una fuente que devuelve `500` produce `502 ENVELOPE_NO_CONFORME`.
- Test: una cabecera fuera de la allowlist no llega al consumidor.

---

## Fase 7 · Conector Oracle

**Decisiones:** A6, A20, A21, A24, A26, A27, A28, A38, A39, A41.

Se parte en dos por la dependencia externa.

**7.1 Sin dependencias pendientes**

- Esquema de `detalles_conexion` y su decodificación (A41).
- Pool, límite de profundidad de cola con factor 2× y `SATURACION` (A27).
- Invocación con enlace **por nombre**; identificador de operación validado contra patrón antes de construir el bloque anónimo.
- Formas de retorno `TERNA` y `JSON_CLOB`, con el cuerpo trasladado sin reserializar.
- Las cuatro marcas de A28, incluidas las peticiones rechazadas por saturación, que no registran runtime.
- Traducción de errores completa, con recorte del prefijo del rango reservado.
- Verificación en dos niveles (A20), estados y reintento de recuperación (A21), tres fallas consecutivas antes de `NO_DISPONIBLE` (A41), `liberar` con drenaje (A24).

**7.2 Cuando llegue el relevamiento**

- Forma de retorno `OBJETO` con lectura de atributos por nombre.
- Modo `legacy_dispatch` contra el paquete core.

**Criterio de terminación**

- Test de integración con CLOB de salida de 1, 5 y 10 MB, midiendo p50 y p95, y con CLOB de entrada de más de 32 KB con UTF-8 multibyte.
- Test: excepción en el rango reservado produce `400` con el texto recortado; fuera del rango, `502` sin texto.
- Test: `db.Stats()` refleja la ocupación real bajo concurrencia. **Verificar si interviene además el pool de sesiones de ODPI-C**, porque de eso depende la lectura de saturación y el experimento 2.
- Test: un argumento opcional agregado en la fuente no rompe el enlace nominal.

---

## Fase 8 · Observabilidad

**Decisiones:** A28, A29, A30, A31, A32, A33.

**Alcance**

- Cuatro histogramas en segundos con los buckets explícitos de A30, constantes en código.
- Etiquetas solo con valores cerrados; clase de estado en histogramas, código exacto solo en el contador.
- `gateway.snapshot.version` sin etiquetas (A31).
- `slog` en JSON con el catálogo de eventos; `peticion_completada` **siempre**, con la descomposición completa e `intentos`.
- Trazas con muestreo propio del 10 %, ignorando la marca del consumidor, exportación por lotes con descarte (A33).
- Límite de cardinalidad del SDK fijado explícitamente.

**Criterio de terminación**

- Los percentiles de evaluación salen del registro por petición, no del histograma.
- Test: `peticion_completada` se escribe también cuando la petición falla antes de la delegación.
- **Medición del costo del trazado**: una corrida con muestreo al 0 % y otra a la proporción configurada, sobre la misma operación. La diferencia en gateway propio es el costo de instrumentar, y es un dato del informe (A33).

---

## Fase 9 · Cierre de Release 1

**Alcance**

- Suite completa: unitarias del contrato y del núcleo, integración base → snapshot, smoke del conector Oracle.
- **Verificación del corte de A28**: que gateway propio, runtime y adquisición sumen el total dentro de un margen razonable.
- Guía para quienes desarrollan servicios: elevar rechazos en el rango `ORA-20000..20999`, validar la estructura del cuerpo, ofrecer una operación idempotente para el método de prueba, ajustarse a una de las tres formas de retorno.
- Procedimientos operativos: rotación de claves —que exige reinicio—, deshabilitación de consumidor —que exige recarga forzada si debe ser inmediata—, arranque degradado desde disco.
- Diagramas de 2.3.3 rehechos: arquitectura en capas y secuencia con snapshot en memoria y resolución al arranque.

**Criterio de terminación.** El gateway sirve un servicio real de api-helios extremo a extremo, con métricas y logs completos, desde la imagen de producción.

---

## Fase 10 · Release 2

**Decisiones pendientes que hay que cerrar antes:** traducción de errores de PostgreSQL —qué `SQLSTATE` o convención equivale al rango reservado de Oracle, y la firma de la función que devuelve la terna— y del conector HTTP —qué código produce un fallo de DNS o TLS tras agotar el reintento de A38, y si se siguen las redirecciones `3xx`—. También CORS, si aparece un consumidor de navegador.

**Alcance**

- Conector PostgreSQL, que reutiliza todo el andamiaje de la fase 7.
- Conector HTTP: invocación upstream, reintento único antes de escribir la petición (A38), y **passthrough wildcard** (A14, A15), que es la única parte del gateway que consume la petición original.
- Segundo conector como **primera medición de extensibilidad**: registrar el esfuerzo real, porque es la evidencia del objetivo específico 3.

**Criterio de terminación.** Incorporar los dos conectores no modificó una sola línea de `internal/nucleo` ni de `internal/contrato`. Si la tocó, hay que explicar por qué, y esa explicación es material del informe.

---

## Fase 11 · Release 3

> **Ajuste de alcance (30/10/2026, con el autor).** Release 3 entrega estrés, seguridad, comparativa con la línea base e informe. El conector LLM pasa a una fase posterior de mejoras; el experimento 2 queda fuera (sin la firma del paquete core). La comparativa usa los datos del laboratorio frente a la línea base de producción: api-helios no se puede levantar en el equipo del laboratorio. Detalle en `docs/fase11.md`.

**Alcance**

- Conector LLM en modo no incremental (A19), con proveedor a definir. *(Movido a mejoras.)*
- **Experimento 1**: gateway frente a línea base, misma operación, misma condición de TLS, misma configuración de catálogo.
- **Experimento 2**: brazos `legacy_dispatch`, `direct` y la variante con configuración cacheada en PL/SQL, que sigue sin responsable asignado.
- Pruebas de estrés: carga incremental, sostenida, pico y recuperación, incluida la relación entre límite de cuerpo, concurrencia y memoria (A42).
- Pruebas de seguridad de 2.3.5 completas.
- Informe: costo de la arquitectura, costo de observarla y comportamiento de la línea base, separados.

**Criterio de terminación.** Los tres objetivos específicos tienen evidencia: overhead de p95 del gateway propio contra el margen de la línea base, comportamiento bajo concurrencia creciente, y esfuerzo medido de incorporar conectores.

---

## Carriles paralelos

### Relevamiento de api-helios — empezar ya

Es lo único con plazo externo y bloquea la fase 7.2.

| Dato | Bloquea |
|---|---|
| Definición del object type: esquema, nombre, atributos | Forma de retorno `OBJETO` |
| Firma del punto de entrada del paquete core | Modo `legacy_dispatch` |
| Métricas crudas de latencia en producción | Línea base y criterio de aceptación |
| Que la instrumentación admita el corte de A28 | Validez de toda la comparación |
| Tamaño de la mayor respuesta real | Confirma o corrige los 32 MB de A42 |
| Condición de TLS de la línea base | Comparabilidad del experimento 1 |
| Si el log final por petición es sincrónico | Atribución del costo de registro |
| Si el emisor incluye `client_id` o usa `azp` | Resolución del consumidor |
| Cuántos servicios mapean campos anidados del cuerpo a argumentos escalares | Esfuerzo de migración que introduce A40 |

### Deuda documental

Aplicar las diez correcciones de §11 al anteproyecto y a la Entrega 1. Mantener `docs/avance.md` con lo hecho y los supuestos tomados en cada sesión: con sesiones que se cortan, ese archivo es lo que evita que la siguiente reinterprete.

---

## Riesgos con impacto en el cronograma

| Riesgo | Señal temprana | Respuesta |
|---|---|---|
| La instrumentación de api-helios no admite el corte de A28 | Relevamiento | Sin corte equivalente, la comparación pierde validez: hay que acordar qué se compara antes de invertir en las corridas |
| `godror` se comporta mal con CLOB grandes | Fase 7.1 | El conector está aislado; la migración a `go-ora` no toca el núcleo |
| El JWK Set no entra en una variable de entorno | Fase 0 o 5 | Mismo conjunto en archivo montado, sin otros cambios |
| El brazo (c) del experimento 2 no tiene responsable | Ya | Decidir si se reduce el experimento a dos brazos y documentarlo, antes de prometerlo en el informe |
| El calendario acumula atraso | Ya | La fase 10 admite reducirse a un solo conector nuevo sin perder el objetivo 3, que necesita uno, no dos |
