# 3. Metodología

## 3.1. Enfoque general

El trabajo combina dos metodologías con propósitos distintos, que este capítulo presenta por separado:

- La **metodología de desarrollo** (sección 3.2) gobierna cómo se construyó el prototipo: desarrollo incremental en tres releases, decisiones de arquitectura registradas y verificación en varios niveles.
- El **diseño experimental** (sección 3.3) gobierna cómo se evaluó: qué hipótesis se pone a prueba, qué variables se miden y controlan, en qué condiciones, con qué criterio de aceptación y con qué validación de cada corrida.

La figura @fig:metodologia muestra cómo se encadenan: el prototipo que resulta del desarrollo es el objeto que mide el diseño experimental. La sección 3.4 reúne las amenazas a la validez de esa evaluación.

![Metodología de desarrollo y diseño experimental de la evaluación](figuras/figura_metodologia.png){#fig:metodologia}

## 3.2. Metodología de desarrollo

### 3.2.1. Desarrollo incremental en tres releases

El trabajo se organizó en tres releases, cada uno con una entrega evaluable (tabla @tab:releases).

Tabla: Releases del trabajo {#tab:releases}

| Release | Contenido | Resultado |
|---|---|---|
| **1 · Diseño y núcleo mínimo** | Decisiones de arquitectura; esquema de configuración; contrato de ejecución; snapshot; borde HTTP; núcleo; conector Oracle; observabilidad | Un servicio PL/SQL servido de punta a punta desde la imagen de producción, con métricas y registros completos |
| **2 · Gateway funcional y línea base** | Autenticación, autorización, cuotas y propagación de identidad; conectores PostgreSQL y HTTP; línea base de api-helios | Tres tipos de fuente bajo el mismo contrato, sin modificar el núcleo; 133 tests y 85,2 % de cobertura |
| **3 · Evaluación** | Pruebas de estrés y de seguridad; correcciones derivadas; comparación con la línea base | 62 de 62 casos de seguridad; capacidad y comportamiento bajo carga caracterizados |

Dentro de cada release, el trabajo siguió un plan de fases ordenadas por dependencia (fases 0 a 11). Cada fase declaraba qué decisiones la gobernaban, qué entregaba y un **criterio de terminación verificable**: no «el conector traduce errores», sino «existe un test que provoca una excepción fuera del rango reservado y comprueba que el consumidor recibe 502 sin el texto nativo». Cada fase cerraba con un documento propio: qué se hizo, cómo se verificó el criterio, supuestos y preguntas abiertas. Cuando un criterio no podía verificarse, se dejaba dicho; nunca se daba por cumplido.

En paralelo al desarrollo se agregó la **herramienta de administración del catálogo** (ABM), como un binario aparte para que el gateway siga sin escribir en la base de configuración.

### 3.2.2. Registro de decisiones de arquitectura

El diseño se registró como un conjunto de decisiones numeradas, **A1 a A44**, siguiendo la práctica de los registros de decisiones de arquitectura (sección 2.2.7). Es la referencia normativa del código. Cada decisión tiene un enunciado, su contexto, su justificación y sus consecuencias. Las decisiones se agruparon en seis bloques que siguen el recorrido de una petición: recepción y ruta, políticas transversales, ciclo de vida del conector, contrato de ejecución, modelo de errores y observabilidad.

Tres reglas gobernaron la implementación:

1. **No inventar lo que no está decidido.** Si un caso no estaba cubierto, se detenía el trabajo y se decidía antes de seguir.
2. **Citar la decisión en el código** cuando la implementación no es obvia (por ejemplo, `// A28: la marca la toma el conector, no el núcleo`). Así, quien lee el código puede llegar a la justificación. El anexo A indica, para cada decisión, en qué componentes se implementa y cómo se verifica.
3. **No resolver las contradicciones entre decisiones sin consultar.** Se señalaban y se resolvían explícitamente.

Los casos que las decisiones no cubrían se resolvieron con el autor y se registraron como **resoluciones R1 a R21** (anexo B). Algunas precisan un detalle técnico (R7, el código SQLSTATE que identifica un error de aplicación en PostgreSQL); otras nacieron de hallazgos de las pruebas (R15 a R18).

Los **supuestos de implementación** —nombres de variables de entorno, valores por defecto, formatos— se registraron en el documento de cada fase, en una sección propia, para que pudieran revisarse.

### 3.2.3. Estrategia de verificación

La verificación combina cinco niveles (tabla @tab:niveles).

Tabla: Niveles de verificación {#tab:niveles}

| Nivel | Qué verifica | Herramienta |
|---|---|---|
| **Pruebas unitarias** | Cada componente aislado, con el detector de condiciones de carrera de Go (`-race`); lo que depende del tiempo, con `testing/synctest` | `go test -race` (`make test`) |
| **Pruebas de integración** | Los conectores y el catálogo contra bases reales en contenedores: Oracle Free 23 y PostgreSQL 17 | Testcontainers para Go (Testcontainers, s. f.) (`make integracion`) |
| **Invariantes como tests** | Propiedades de la arquitectura: el paquete del contrato depende solo de la biblioteca estándar; el núcleo no importa ningún conector; los valores nunca se concatenan a una sentencia | Tests específicos (por ejemplo, `TestSoloBibliotecaEstandar`) |
| **Caja negra de seguridad** | Los puntos de seguridad del anteproyecto contra la imagen y fuentes reales, sin nada simulado | `herramientas/seguridad/verificar.sh` |
| **Estrés** | Capacidad, estabilidad, picos, ruptura, aislamiento entre fuentes y memoria | k6 sobre la imagen, con el laboratorio de la sección 3.3.2 |

Las pruebas de estrés y de seguridad se ejecutaron con el código cerrado. Cuando encontraron problemas (sección 6.4), se corrigieron y se repitieron las corridas afectadas.

La relación entre cada requerimiento, la decisión que lo gobierna, el componente que lo implementa y la evidencia que lo verifica está en el anexo F. Esa matriz es la medida de **cobertura de requerimientos**; la cobertura de sentencias de la sección 6.1 es una medida distinta, de cuánto código ejecutan las pruebas.

## 3.3. Diseño experimental de la evaluación

### 3.3.1. Preguntas y variables

La evaluación responde cuatro preguntas: cuánto agrega la capa a cada petición (sobrecarga), cuánta carga atiende con los recursos de una réplica de producción (capacidad), cómo se comporta por encima de esa capacidad y ante fuentes saturadas o caídas (degradación y aislamiento), y si cumple los puntos de seguridad del anteproyecto. La tabla @tab:variables resume las variables.

Tabla: Variables del diseño experimental {#tab:variables}

| Tipo | Variable | Valores o forma de medición |
|---|---|---|
| Independiente | Tasa de llegada ofrecida | Escalones de 100 a 4000 rps; picos de 600, 1200 y 2400 rps; rampa hasta 6000 rps |
| Independiente | Cuota de CPU del gateway | 1,5 CPU (una réplica de api-helios) y 2 CPU |
| Independiente | Perfil de la petición | Registro único, escritura, conjunto de resultados |
| Independiente | Proporción de trazas muestreadas | 0 %, 10 % y 100 % |
| Independiente | Tamaño de cuerpo × concurrencia | 1, 5 y 9,5 MB × 5, 10, 25 y 50 clientes |
| Dependiente (principal) | Sobrecarga p95 | Por petición, desde las marcas del conector (sección 4.9) |
| Dependiente | Latencia total, runtime y espera de conexión (p50, p95, p99) | Por petición |
| Dependiente | Peticiones atendidas y rechazadas | Por código de respuesta |
| Dependiente | CPU y memoria de cada contenedor | Muestreo periódico |
| Controlada | Fuentes, pools, catálogo, versión del código e imagen | Iguales en todas las corridas de una misma tanda (sección 3.3.2) |
| Controlada | Estado de energía del equipo | Conectado a la corriente, sin suspensión |

### 3.3.2. Laboratorio de pruebas

**Entorno.** Todas las pruebas corrieron en un mismo equipo de 8 CPU con Docker Desktop: el generador de carga, las fuentes y el gateway (tabla @tab:laboratorio).

Tabla: Configuración del laboratorio de pruebas {#tab:laboratorio}

| Elemento | Configuración |
|---|---|
| Gateway | Imagen de producción (Debian slim con Oracle Instant Client), limitada a **2 CPU o 1,5 CPU y 512 MiB sin swap**. 1,5 CPU es la cuota de una réplica de api-helios |
| Fuentes | Oracle Database Free 23 (limitada por su licencia a 2 hilos), PostgreSQL 17 y un servidor HTTP (nginx) |
| Pools | 10 conexiones por fuente, con hasta 20 peticiones en espera (factor de cola 2, A27) |
| Catálogo | Propio de las pruebas, sin cuotas, cargado por semilla versionada |
| Generador | k6 1.0.0 con modelo de carga abierto (tasa de llegada fija) |

**Carga.** La carga reproduce la mezcla de la línea base: **85,7 % registro único, 9,6 % escritura y 4,7 % conjunto de resultados**. Son las proporciones de la tabla @tab:latencia-perfiles, con el redondeo asignado al perfil de conjunto para que sumen 100 %. Cada perfil se sirve con un procedimiento de un paquete PL/SQL de pruebas (`PKG_ESTRES`). El registro único lee un cliente por clave primaria; la escritura inserta un cuerpo de unos 500 bytes; el conjunto de resultados devuelve 60 filas, unos 13,7 KB, como la mediana del servicio de listas más usado en producción.

### 3.3.3. Escenarios de carga

Tabla: Escenarios de carga y lo que evalúa cada uno {#tab:escenarios}

| Escenario | Carga | Duración | Qué evalúa |
|---|---|---|---|
| Incremental | Escalones de 100 a 4000 rps | 20 s de rampa y 90 s de meseta por escalón | Capacidad y codo de saturación, con 1,5 y 2 CPU |
| Sostenida | 600 rps constantes | 30 minutos | Degradación acumulada, memoria y costo por perfil |
| Picos | Base de 90 rps con picos de 600, 1200 y 2400 rps | Picos de 30 s cada 3 minutos | Absorción de ráfagas y recuperación |
| Ruptura | Rampa hasta 6000 rps y vuelta a 90 rps | 10 + 3 minutos | Comportamiento por encima de la capacidad y recuperación |
| Aislamiento | Una fuente lenta saturada y dos testigos; una fuente detenida | Varios minutos | Compartimentos estancos entre fuentes |
| Memoria | Cuerpos grandes concurrentes | Por combinación | Presupuesto de cuerpos en curso (R15) |
| Trazado | 600 rps con 0, 10 y 100 % de trazas | 8 minutos por corrida | Costo de la observabilidad |

Conviene distinguir los dos primeros: la **carga incremental** mide cuánto se atiende en mesetas cortas, de 90 segundos, y sirve para encontrar el codo; la **carga sostenida** mide si el comportamiento se mantiene durante 30 minutos. Una cifra de la carga incremental no se extrapola a una operación sostenida.

### 3.3.4. Medición y cálculo de percentiles

De las cuatro marcas de tiempo de cada petición (sección 4.9) salen tres tiempos: el **total**, el **runtime** (lo que tarda la fuente) y la **sobrecarga** del gateway (el total menos el runtime y menos la espera de conexión). La sobrecarga se calcula **para cada petición**, y sus percentiles se toman sobre esos valores individuales; no se obtienen restando percentiles (sección 2.2.5). Los percentiles del laboratorio son exactos: se calculan sobre todas las peticiones de la corrida, no sobre una muestra. Además se agregan en ventanas de 10 segundos para ver la evolución en el tiempo, y se muestrea cada pocos segundos el uso de CPU y memoria de todos los contenedores.

Los percentiles de producción de la línea base se calcularon sobre un histograma de cubetas construido con cada observación individual (sección 1.6.2). El p95 diario de la serie de Instana lo calcula esa herramienta y se recibe en milisegundos enteros (sección 6.6).

### 3.3.5. Criterio de aceptación y fundamento del margen

El criterio de aceptación (sección 1.4) se fijó el 05/12/2026, antes de obtener la serie diaria de producción, y se registró como R21. Tiene tres elementos, y cada uno tiene su fundamento:

- **Margen = RIQ ÷ 1,349 del p95 diario.** Es un estimador robusto de la desviación estándar (sección 2.2.6): un día de cierre de mes o un incidente no lo ensanchan, como sí lo harían el rango o la desviación estándar clásica. Representa la variación **típica** del p95 de un día hábil a otro, que un consumidor de api-helios ya experimenta sin que nada cambie en la capa. Una sobrecarga menor que esa variación no se distinguiría de ella en el p95 diario.
- **Solo días hábiles.** La carga del laboratorio reproduce la mezcla de servicios del horario hábil, con una tasa superior a su pico (sección 1.4); los fines de semana tienen otro volumen y otro p95, y mezclarlos ensancharía el margen artificialmente.
- **Umbral de 1 ms para «no concluyente».** Es la resolución de la medición de producción: la serie diaria llega en milisegundos enteros y las cubetas de la línea base tienen un error de hasta 1 ms en ese rango. Una diferencia menor que la resolución no se puede afirmar.

El criterio es **operacional**. Responde a la pregunta práctica de si la capa agrega algo que un consumidor notaría frente a la variación habitual. No es una prueba de equivalencia (sección 2.2.6): no hay observaciones de los dos sistemas en las mismas condiciones, no se fijó un nivel de confianza y la sobrecarga de api-helios no se conoce. La sensibilidad del margen a la elección de los días se analiza en la sección 6.6.

### 3.3.6. Caso de prueba con ORDS

Para contrastar dos formas de delegación sobre una base común, se expuso el mismo procedimiento —`PKG_ESTRES.CONSULTAR`, el perfil de registro único del laboratorio, que devuelve la terna código, cabeceras y cuerpo— con ORDS 26.3.2 y con Singularity. Las dos capas apuntaron a la misma instancia de Oracle Free, con 1,5 CPU y un pool de 10 conexiones cada una. ORDS se configuró con sus valores por defecto, salvo el pool, y se midió con y sin su autenticación para aislar el costo del OAuth. La carga fue la misma para las dos capas: escalones de 100 a 1600 peticiones por segundo, con 60 segundos de meseta cada uno, precedidos de un calentamiento gradual de 5 a 40 peticiones por segundo. Para descartar falta de recursos, ORDS se repitió con 4 CPU y 1,5 GB de heap. Los resultados están en la sección 6.5.

### 3.3.7. Validación de cada corrida

Cada petición deja una única línea de registro (`peticion_completada`, A32). Una corrida se acepta solo si la cantidad de líneas coincide con la de peticiones enviadas y todas llevan la misma versión del catálogo. Así se descarta una corrida en la que se perdieron registros o cambió la configuración a mitad de camino.

Cada corrida guarda además sus condiciones: recursos asignados, versión del código, digest de la imagen y estado de energía del equipo. Las corridas se hicieron con el equipo conectado a la corriente y con la suspensión desactivada (`caffeinate`), después de que una tanda a batería atravesó tres suspensiones del equipo y tuvo que descartarse.

## 3.4. Amenazas a la validez

Las amenazas se organizan según las cuatro categorías habituales en la experimentación en ingeniería de software (Wohlin et al., 2012): de constructo, interna, externa y de conclusión (tabla @tab:amenazas).

Tabla: Amenazas a la validez y cómo se trataron {#tab:amenazas}

| Categoría | Amenaza | Tratamiento |
|---|---|---|
| Constructo | La sobrecarga podría no representar el costo de la capa si las marcas imputan mal un tramo | Las marcas las toma el conector, alrededor de lo que sería idéntico bajo cualquier capa (A28); un test verifica que las tres partes suman el total |
| Constructo | El margen es una medida operacional, no un umbral de equivalencia | Se declara como tal (secciones 1.4 y 3.3.5); no se afirma equivalencia estadística |
| Constructo | La serie diaria de producción proviene de Instana, no del registro de la línea base | Se verificó la coincidencia de volumen y se analizó la sensibilidad (sección 6.6) |
| Interna | El generador, las fuentes y el gateway comparten la máquina | Una interferencia se ve como una ventana aislada de 10 s y se informa como tal; las corridas se validan (sección 3.3.7) |
| Interna | Gestión de energía y frecuencia de la CPU | Equipo conectado a la corriente, sin suspensión, con el estado registrado en cada corrida |
| Interna | Cambios de código entre corridas | Las corridas de una tanda usan la misma imagen, identificada por su digest |
| Externa | Hardware distinto entre laboratorio y producción | Se igualó la cuota de CPU (1,5 CPU), pero no el modelo de procesador, su frecuencia ni la carga del nodo; la comparación vale como orden de magnitud |
| Externa | Fuentes del laboratorio mucho más rápidas (≈ 1 ms frente a decenas de ms) | No se comparan tiempos totales; se compara la sobrecarga, que no depende de la fuente |
| Externa | Tres tipos de conector | La extensibilidad se afirma para los tres implementados, no para cualquier fuente |
| Externa | El caso ORDS usó una configuración no ajustada | Su resultado no se generaliza a ORDS (sección 6.5) |
| Conclusión | Repeticiones limitadas por escenario | Se reporta la variabilidad entre las corridas disponibles (sección 6.2.7) |
| Conclusión | Resolución de 1 ms en producción | Diferencias menores que la resolución se declaran no concluyentes |
| Conclusión | Líneas de código como medida del esfuerzo de extensión | Se usan como aproximación del tamaño del cambio, no como medida del esfuerzo en horas |
| Conclusión | Acceso a los datos de producción | El registro por petición dejó de estar disponible; se trabajó con los agregados conservados y con la serie de Instana |
