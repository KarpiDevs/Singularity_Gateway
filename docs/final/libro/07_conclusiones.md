# 7. Conclusiones y trabajo futuro

## 7.1. Conclusiones

**Sobre el modelo.** El trabajo aporta evidencia favorable de que la integración de fuentes heterogéneas puede organizarse alrededor de un núcleo independiente del tipo de fuente y de un conector por tipo, con la ejecución delegada en el runtime nativo. Tres tipos de fuente con modelos de invocación distintos —procedimientos PL/SQL con parámetros de salida, funciones PostgreSQL y servicios HTTP— se sirvieron con el mismo contrato de cuatro operaciones, la misma terna de respuesta y el mismo tratamiento de autenticación, autorización, cuotas, errores y observabilidad. La evidencia alcanza a esos tres tipos; otras clases de fuente no se ensayaron (sección 6.9).

**Sobre el punto de partida.** El análisis de api-helios reencuadró el problema. Su modelo de despacho por configuración funciona, pero su despachador vive dentro de Oracle, y por eso no se puede generalizar. Singularity no envuelve a api-helios: lleva el despachador a una capa independiente de la base e invoca los procedimientos existentes tal como están, sin instalar nada en ella.

**Por objetivo específico:**

1. **Análisis de soluciones existentes.** Las soluciones relevadas ocupan tres lugares distintos, y ninguno coincide con la propuesta (sección 2.4). Kong y APISIX resuelven lo transversal sobre backends HTTP: un procedimiento necesita un servicio intermedio. ORDS, PostgREST y Data API builder delegan la ejecución en el motor, pero cada uno con un alcance limitado a un motor o, en el caso de los procedimientos, a SQL Server. MuleSoft y WSO2 cubren fuentes heterogéneas ejecutando la lógica en su propio runtime, y Hasura DDN organiza conectores fuera de proceso sobre un modelo de datos. El caso de prueba con ORDS mostró diferencias de función a favor del modelo: el gateway rechaza los parámetros inválidos antes de tocar la base y transporta las cabeceras que devuelve el procedimiento. El contraste de capacidad con ORDS no es concluyente, porque la causa de su colapso no se diagnosticó (sección 6.5).
2. **Línea base.** Se obtuvo la primera medición sistemática de api-helios: 285 millones de peticiones en 61 días, con un p95 de 74,9 ms en el perfil más frecuente y de 94,4 ms global, un pico de 518 rps y un p95 de 5,6 ms para rechazar una ruta inexistente. También se documentó lo que su registro no permite medir: su sobrecarga de procesamiento.
3. **Contrato de conectores.** El contrato quedó formalizado con cuatro operaciones y dos interfaces opcionales para las reglas propias de cada tipo, y se implementó para tres runtimes distintos.
4. **Implementación.** El núcleo, tres conectores y la administración visual del catálogo están implementados y verificados con 143 tests, que cubren el 85,5 % de las sentencias. La incorporación de los conectores PostgreSQL y HTTP sumó 971 líneas sin modificar el núcleo ni el contrato. Publicar un servicio sobre un tipo ya soportado es una fila en el catálogo.
5. **Evaluación.**
   - **Sobrecarga de la capa:** la sobrecarga p95 del gateway fue de 1,3 a 1,6 ms, entre el 1 % y el 2 % del p95 que hoy observa un consumidor de api-helios. El costo de rechazar una ruta inexistente fue más de un orden de magnitud menor que el de api-helios (0,12 frente a 5,6 ms en el p95), con la salvedad de que el hardware es distinto.
   - **Capacidad:** con los recursos de una réplica de api-helios, el gateway atendió 1300 rps durante un escalón de 90 segundos con menos del 0,05 % de rechazos, 2,5 veces el pico de producción; y 600 rps durante 30 minutos sin degradación de la latencia.
   - **Comportamiento bajo carga:** por encima de su capacidad rechazó de forma explícita, sin caerse, y se recuperó solo. Una fuente saturada o caída no afectó a las demás.
   - **Seguridad:** el prototipo superó los 62 casos de caja negra definidos. No es una garantía de ausencia de vulnerabilidades.

**Sobre la hipótesis.** La hipótesis **se acepta** según el criterio operacional fijado antes de conocer los datos: la sobrecarga p95 del gateway (1,60 ms global y 1,34 ms en registro único) es menor que el margen de variabilidad diaria del p95 de api-helios (8,52 ms en los dos casos), con una diferencia mayor que la resolución de la medición y que la variación observada entre corridas. Es decir, la capa unifica fuentes heterogéneas bajo un contrato único sin introducir una degradación que se distinga de la variación habitual de producción. El alcance de esta afirmación es el del criterio: una sobrecarga medida en laboratorio frente a una variabilidad medida en producción, sin una prueba estadística de equivalencia (sección 7.3).

**Lo que las pruebas cambiaron.** Las cuatro correcciones de Release 3 salieron de las pruebas, no del diseño. La más importante, el límite de memoria por cuerpos concurrentes, muestra que una protección de capacidad bien diseñada (la cola por fuente) puede actuar demasiado tarde para un caso que nadie había previsto. Es el tipo de resultado que justifica probar contra el sistema real y no solo contra el diseño.

**Sobre el método.** Registrar el diseño como decisiones numeradas y citarlas en el código permitió mantener la coherencia durante el desarrollo: cada caso nuevo se resolvió una vez, con su justificación, en lugar de quedar como un supuesto implícito. El anexo A relaciona cada decisión con los componentes que la implementan y las pruebas que la verifican.

## 7.2. Aportes

El trabajo deja cuatro aportes, de distinta naturaleza:

1. **Un modelo de integración**: núcleo independiente del tipo de fuente, conector por tipo con un contrato de cuatro operaciones, ejecución delegada en el runtime nativo y una respuesta que el núcleo no interpreta. Se describe en el capítulo 4 con su esquema, su contrato, sus estados y un ejemplo completo.
2. **Un prototipo funcional y su repositorio**: el gateway, tres conectores, el ABM, las herramientas de carga y de seguridad y las pruebas, disponibles para su revisión (sección 5.8).
3. **Un método de evaluación reutilizable**: la descomposición de la latencia en cuatro marcas tomadas por el conector, el cálculo de la sobrecarga por petición sin restar percentiles, y un criterio de aceptación operacional fijado antes de ver los datos, con su análisis de sensibilidad.
4. **Una línea base de producción**: la primera caracterización sistemática de api-helios, con su volumen, sus perfiles de latencia y su demanda, útil para decisiones posteriores sobre esa plataforma más allá de este trabajo.

## 7.3. Limitaciones

**De la comparación**

- **La comparación con api-helios cruza equipos distintos.** La sobrecarga del gateway se midió en el laboratorio, y la latencia de api-helios en producción. Comparten la cuota de CPU, pero no el modelo de procesador, su frecuencia ni la carga del resto del nodo. La comparación es válida como orden de magnitud, no como diferencia exacta, y no permite afirmar cuánto más rápido es un sistema que el otro, porque la sobrecarga de api-helios no se conoce.
- **El criterio es operacional, no una prueba de equivalencia.** Compara una sobrecarga con un margen de variabilidad; no estima un intervalo de confianza de la diferencia ni aplica una prueba como TOST (sección 3.3.5).
- **La variabilidad de producción proviene de otra fuente que la línea base.** El p95 diario se tomó de Instana, porque el registro por petición de api-helios ya no estaba disponible. Las dos fuentes coinciden en volumen, pero Instana perdió llamadas en siete días y separa los perfiles por aproximación. El resultado se mantiene al excluir esos días (sección 6.6).
- **Fuentes del laboratorio más rápidas que las de producción.** Los procedimientos del laboratorio responden en alrededor de 1 ms. Con procedimientos de decenas de milisegundos, el pool se ocupa más tiempo por petición, y la capacidad la fijaría el pool de cada fuente antes que el gateway.

**De la evaluación**

- **Repeticiones limitadas.** Cada escenario se corrió una vez, salvo la carga incremental con 1,5 CPU, que se repitió con la versión final; la variabilidad entre corridas se estimó con esa repetición y con corridas parecidas pero no idénticas (sección 6.2.7). No alcanza para un intervalo de confianza (sección 7.4).
- **Duración de la carga sostenida.** Treinta minutos no alcanzan para descartar un crecimiento lento de la memoria a lo largo de días.
- **Caso ORDS sin diagnóstico.** La causa del colapso de ORDS no se diagnosticó y su configuración no se ajustó; el contraste de capacidad no se generaliza.
- **Una sola réplica.** Las cuotas por consumidor son locales a cada réplica (A34): con N réplicas detrás de un balanceador, un consumidor puede llegar a N veces su cuota. Este comportamiento se deriva del diseño y no se midió con varias réplicas.
- **Exportación de trazas.** El laboratorio no tuvo un colector: el costo de exportar trazas y el de la recolección de métricas por Prometheus no se evaluaron.
- **ABM sin evaluación de usabilidad.** El ABM se verificó funcionalmente, pero no con usuarios.
- **Tamaño como aproximación al esfuerzo.** El costo de incorporar un conector se informa en líneas de código, no en horas, que no se registraron.

**Del prototipo**

- **Separación de secretos entre fuentes.** El prefijo `SING_SECRETO_` separa los secretos de las fuentes de la configuración del proceso, pero no los de una fuente de los de otra (R17). Además, los secretos se leen del entorno del proceso: rotar uno exige reiniciar las réplicas.
- **Versión de las corridas.** La mayoría de las corridas de carga se hicieron con Go 1.26.8, antes de actualizar las dependencias (R20). Con la versión final se repitieron los tests, la verificación de seguridad y la carga incremental con la cuota de una réplica, que sostiene el criterio de aceptación; los demás escenarios de carga no se repitieron. Además, la ausencia de vulnerabilidades conocidas vale a la fecha de la verificación: mantenerla exige repetir `govulncheck` y actualizar las dependencias periódicamente.
- **Cifrado en tránsito.** Por diseño, TLS termina en el balanceador (A42), y el laboratorio no lo tiene; se verifica en el entorno de despliegue.
- **Reproducibilidad.** La versión final fija las imágenes base por digest y la versión de Instant Client, pero las imágenes medidas entre el 30/10 y el 04/12 se construyeron antes de fijarlas y con trabajo aún sin confirmar en el repositorio; se identifican por el identificador de imagen que registra cada corrida (anexo D).

## 7.4. Trabajo futuro

Las líneas de trabajo se ordenan por horizonte: primero lo que completa la evaluación de este trabajo, después lo que el prototipo necesita para un despliegue real y, por último, las extensiones del modelo.

**Para completar la evaluación**

Cuatro experimentos que la evaluación no incluyó quedan como trabajo futuro. En los cuatro casos el motivo es el mismo: su resultado no cambia la respuesta a la pregunta de este trabajo, y su costo en tiempo de laboratorio competía con los escenarios que sí la responden.

- **Repeticiones independientes de cada escenario**, para reportar intervalos de confianza de la sobrecarga (Kalibera y Jones, 2013). Una tanda completa ocupa unas tres horas de uso exclusivo del equipo, y el plan de pruebas priorizó cubrir más escenarios (dos perfiles de CPU, carga sostenida, picos, ruptura y saturación) antes que repetir los mismos. La variación observada entre corridas, incluida una repetición con el toolchain actualizado, es de centésimas a décimas de milisegundo, frente a una distancia de unos 7 ms entre la sobrecarga y el margen del criterio (secciones 6.2.7 y 6.6): las repeticiones darían precisión a la cifra, pero no podrían invertir el veredicto.
- **Diagnóstico del caso ORDS** con una configuración ajustada. ORDS entró al trabajo como caso de referencia del esfuerzo de publicar un servicio, no como objeto de evaluación. Diagnosticar su colapso exige ajustar un producto ajeno (sus hilos, su pool de conexiones y sus parámetros de despliegue) y su resultado no interviene en la hipótesis. Por eso la comparación de capacidad se informa como no concluyente y no se generaliza (sección 6.5).
- **Varias réplicas del gateway**, para medir el comportamiento de las cuotas detrás de un balanceador. Que las cuotas sean locales a cada réplica es una decisión de diseño (A34): la prueba confirmaría un comportamiento ya conocido y documentado, no descubriría uno nuevo. La comparación con api-helios, además, se planteó réplica contra réplica. Medirlo tiene sentido junto con las cuotas distribuidas, que son una extensión del modelo.
- **Exportación de trazas a un colector real.** El gateway incluye el exportador OTLP/HTTP de OpenTelemetry, que envía las trazas por lotes fuera del camino de la petición, pero el laboratorio no tuvo un colector. Lo evaluado es el costo de generar las trazas en el camino de la petición (sección 6.7); el costo de exportarlas y el de la recolección de métricas por Prometheus dependen del colector y de la red del despliegue, y conviene medirlos en ese entorno.

A estos se suman dos experimentos que amplían la evaluación: la **comparación en el mismo ambiente**, con api-helios instrumentado con las mismas cuatro marcas, que permitiría comparar la sobrecarga de las dos capas y plantear una prueba de equivalencia formal; y **medir lo que el gateway quita de Oracle**, el tiempo y las sesiones que el despachador de api-helios ocupa por petición, que cuantificaría una mejora sobre la base más allá del costo de la capa. También una **carga sostenida de varias horas**, para descartar un crecimiento lento de la memoria.

**Para un despliegue en producción**

- **Dimensionamiento del pool** de cada fuente a partir de la concurrencia máxima observada en producción.
- **Separación de secretos por fuente** y su rotación sin reinicio.
- **Modo `legacy_dispatch` y forma de retorno `OBJETO`** del conector Oracle, para migrar los servicios de api-helios de forma incremental.
- **Administración** de consumidores y permisos desde el ABM, y versionado del catálogo con reversión.

**Extensiones del modelo**

- **Conector específico para modelos de lenguaje.** Mientras los proveedores se consuman por una API REST, un modelo se publica como un servicio del conector HTTP. Un conector propio se justifica para lo que ese conector no cubre: las respuestas incrementales (*streaming*, A19), que el contrato hoy no admite, y lo específico de cada proveedor, como la contabilidad de tokens o sus códigos de error.
- **Conectores fuera de proceso** (por ejemplo, con gRPC), para incorporar tipos de fuente sin recompilar, midiendo el costo del salto entre procesos.
- **Cuotas distribuidas** entre réplicas.
- CORS y obtención de claves de verificación desde un JWKS remoto.
