# Fase 11 · Release 3: estrés, seguridad, comparativa e informe

**Estado:** ⏳ en curso · entrega 2026-11-01
**Decisiones:** A13, A22, A26, A27, A28, A32, A34, A40, A41, A42 · **Resoluciones nuevas:** R15–R18 (en `CLAUDE.md`)

## Alcance (ajustado con el autor)

Release 3 entrega cuatro cosas:

1. Pruebas de estrés.
2. Pruebas de seguridad de 2.3.5.
3. Comparativa de rendimiento frente a la línea base de api-helios.
4. Informe final de resultados.

Cambios respecto del plan original (`Plan_Implementacion.md`, Fase 11):

- **El conector LLM pasa a una fase posterior de «mejoras».** La extensibilidad no es objetivo de este release.
- **Experimento 2 (brazos `legacy_dispatch` / `direct` / cacheado)** queda fuera: depende de la firma del paquete core de api-helios, que no se obtuvo.
- **Comparativa (30/10).** api-helios **no se puede levantar en esta máquina**: haría falta replicar dos bases (la de helios y la de su fuente de servicio) además del propio api-helios. Para esta entrega se comparan los **datos del laboratorio** contra la **línea base de producción** (Entrega 2, §1), declarando que la infraestructura difiere. Para el libro final se puede repetir la comparación en cada ambiente. Reemplaza el plan del 29/10 de levantar api-helios localmente.

## Resoluciones tomadas con el autor (30/10)

Ninguno de los cuatro hallazgos de las corridas estaba cubierto por A1–A44.

| # | Hallazgo | Resolución | Código |
|---|---|---|---|
| R15 (D1) | OOM con cuerpos grandes concurrentes: 5 MB × 50 VU y 9,5 MB × 25 VU tiraban el proceso de 512 MB. La cola por fuente (A27) no protege porque el cuerpo se lee antes; A42 limita cada cuerpo, no la suma | Presupuesto de bytes de cuerpo **en vuelo** en el borde. La petición reserva su `Content-Length` (o el límite de cuerpo si es chunked) **antes de leer** y lo devuelve al terminar. Sin lugar: 503 `SATURACION`, sin leer el cuerpo y con `Connection: close` | `internal/borde/presupuesto.go`, `servidor.go`; `SING_CUERPOS_EN_VUELO_MAX_BYTES` |
| R16 (D2) | Corte de una conexión ya adquirida (Oracle; PostgreSQL desde el 31/10): 3 respuestas 502 en el instante de la caída (ORA-01089, ORA-03135, `sql: connection is already closed`) | Sigue **502** `FALLO_SERVICIO` (la operación pudo ejecutarse: resultado incierto, no se reintenta), pero **cuenta para la regla de tres fallas** de A41 | `contrato.ErrorGateway.ConexionPerdida` + `ErrFalloServicioConexion`; `conector/oracle/errores.go`; `fuentes.RegistrarResultado` |
| R17 (D3) | `{"$secreto":"X"}` leía cualquier variable del entorno, incluida `SING_CATALOGO_DSN` o `SING_CREDENCIAL_ADMIN` | Solo se resuelven nombres con prefijo **`SING_SECRETO_`**; otro nombre es fallo de construcción de la fuente (`NO_DISPONIBLE`, clase `construccion`) y **no se consulta el entorno** | `snapshot/secretos.go`; ABM rechaza el nombre en el formulario; semillas `0003` (dev) y `0002` (estrés, seguridad) renombran las referencias |
| R18 (D4) | IN13: `?monto=1;DROP` — Go descartaba el par y el parámetro llegaba como ausente (o con su defecto) | 400 `PARAMETRO_INVALIDO` con `detalles: "consulta"` cuando la consulta no se descompone limpia, antes de delegar. Rige también para el passthrough, que descartaba el par igual | `nucleo/extraccion/extraccion.go` |

### Toque a `internal/contrato` y `internal/nucleo`

A diferencia de Release 2 (huella sha256 idéntica), R16–R18 sí tocan el núcleo y el contrato. Para el informe:

- **Contrato:** un campo (`ConexionPerdida`) y un constructor. Es la única forma de que el núcleo cuente para la racha un error que **no** cambia de código sin conocer el driver (invariante 2): el conector decide qué es una pérdida de conexión y el núcleo solo lee la marca. El vocabulario de errores **no** cambia (invariante 3).
- **Núcleo:** la regla de la racha (`gestor.go`, una condición), el espacio de nombres de secretos (`secretos.go`) y la descomposición de la consulta (`extraccion.go`). Ninguno agrega conocimiento de un tipo de fuente.
- **Borde y configuración:** el presupuesto (69 líneas) y una variable de entorno.
- **Total:** 21 archivos, +348 / −33 líneas, de las cuales ~230 son tests.

## Verificación

| Prueba | Resultado |
|---|---|
| `make build` (build + vet) | ✅ |
| `make test` (`-race`, todo el árbol) | ✅ 30/10/2026 |
| `make integracion` (Oracle Free y PostgreSQL 17 reales, `-race`) | ✅ 30/10/2026. Dos tests de `catalogo` contaban dos semillas dev; se ajustaron a tres y se agregó la comprobación de que todas las referencias quedan en `SING_SECRETO_*` |
| Tests nuevos | `TestPresupuestoCuerposEnVuelo`, `TestConexionPerdidaCuentaParaLaRacha`, `TestResolverSecretosFueraDeEspacio`, `TestConsultaMalFormada`; casos nuevos en `TestTraducirCodigo`, `TestTraducirError`, `TestInicializacionYEstados`, `TestValidacionesDelFormulario`, `TestCargarDefectos`, `TestCargarValoresInvalidos` |
| Seguridad de caja negra (`herramientas/seguridad/verificar.sh`) | ✅ **62/62** (`docs/release3/seguridad/20261030-234129/`). IN13 pasa (R18); caso nuevo **CR7**: una fuente que referencia `SING_CATALOGO_DSN` queda `NO_DISPONIBLE · construccion` y el DSN no aparece en `/estado` |
| Matriz 2.3.5 | `docs/release3/seguridad/matriz_2.3.5.md`: cada punto con sus tests y casos |
| `govulncheck` v1.1.4 | ⚠️ 12 vulnerabilidades alcanzables, todas en la biblioteca estándar de Go 1.26.8 y en `golang.org/x/net` v0.58.0; ninguna en código propio. Ver matriz |
| Estrés tras R15 (`memoria` 1 / 5 / 9,5 MB, 31/10) | ✅ **Sin OOM** en ningún caso (antes: OOM con 5 MB × 50 y 9,5 MB × 25). Memoria máxima 166 / 207 / 196 MB. Sin rechazos mientras la suma entra en 64 MB; por encima, 503 en el borde con p95 de 97 µs. Corridas `20261031-002320`, `-002804`, `-000225` |
| Costo de observar (sostenida 600 rps × 8 min, trazado 0 / 10 / 100 %, 31/10) | ✅ Propio p95 1,40 / 1,30 / 1,38 ms; CPU por petición 1,25 / 1,17 / 1,29 ms. Al 10 % el efecto queda por debajo del ruido entre corridas (~0,1 ms). Sin colector OTLP: no incluye la exportación. Corridas `20261031-003612`, `-004443`, `-005313` |
| Costo mínimo de la capa (`rechazo`: 404 a 90 rps, 31/10) | ✅ Lado servidor p50 0,06 / p95 0,12 / p99 0,23 ms (api-helios: 2,8 / 5,6 / 18,0 ms). Corrida `20261031-003250-rechazo` |
| Estrés tras R16 (`aislamiento`, 31/10) | ✅ Corte de Oracle 3 min: 5 × 502 en el instante del corte; la fuente pasa a `NO_DISPONIBLE` a los 46 ms del primer corte por `fallas_de_conexion` (antes: 117 ms, por adquisiciones). 24.149 × 503 durante la caída; PostgreSQL y HTTP sin errores; recuperación automática |

## Supuestos

- **Presupuesto de 64 MB por defecto.** Con el factor medido de ~2,5–3× del cuerpo por petición en vuelo, 64 MB de cuerpos son ~190 MB de memoria, más ~60–80 MB de base: por debajo de 512 MB. Admite 6 cuerpos de 10 MB o 64 de 1 MB simultáneos. Es configurable y debe ser ≥ `SING_CUERPO_MAX_BYTES` (se valida al arranque).
- **El presupuesto cuenta bytes declarados, no memoria del proceso.** No cubre las respuestas (hasta 32 MB por A42): una ráfaga de respuestas grandes sigue sin tope global.
- **La reserva se sostiene toda la petición**, no solo durante la lectura, porque el cuerpo vive hasta que el driver termina.
- **Una petición con cuerpo a un servicio que no lo lee también reserva.** Es conservador; el borde no conoce la ruta todavía.
- **Rechazo inmediato, sin espera**, como la cola llena de A27. El 503 sale sin `fuente_id` en `peticion_completada` (no se resolvió la ruta) y con la causa `presupuesto de cuerpos en vuelo agotado (D1)` en el log.
- **Códigos ORA de pérdida de conexión (R16):** 28, 1012, 1033, 1034, 1089, 1092, 3113, 3114, 3135, 12537, 12547, 12570, además de `driver.ErrBadConn` y `sql.ErrConnDone`. ORA-01089 y ORA-03135 son los observados en la corrida de aislamiento.
- **R16 en PostgreSQL (31/10, a pedido del autor):** SQLSTATE `57P01`/`57P02`/`57P03` (sesión terminada por el servidor) y clase `08`, más `io.EOF`, `io.ErrUnexpectedEOF`, `net.ErrClosed` y errores de red que no son plazo. Verificado contra PostgreSQL 17 real con `pg_terminate_backend` durante la ejecución (`TestSesionTerminadaDuranteLaEjecucion`, estable en 3 repeticiones).
- **Nombre público `consulta` (R18)**, análogo a `cuerpo`: el par defectuoso no tiene un nombre confiable.
- **Semillas nuevas en lugar de editar las aplicadas:** el runner las protege por sha256. La semilla renombra con una expresión regular idempotente sobre el texto de `detalles_conexion` e incrementa `sing_catalogo_version` (A44 §3).
- **Toolchain sin actualizar** pese a `govulncheck`, para no cambiar la versión de Go entre corridas de estrés del mismo release.

### Condiciones del laboratorio de estrés (de `release3_faltante.md` §5)

- Cuerpo de escritura de ~500 bytes: la línea base no registra el tamaño de entrada.
- Un servicio por tipo de petición, sin la concentración en pocos servicios que tiene producción.
- Sin `GOMEMLIMIT`: se mide la configuración tal como se despliega.
- Máquina compartida: k6, Oracle Free (limitado a 2 hilos) y el gateway en la misma Mac (8 CPU, Docker Desktop). Gateway con 2 CPU y 512 MB sin swap; pool 10 y factor de cola 2 en todas las fuentes.
- Interferencia en la sostenida: ~1 min de CPU robada en el minuto 3 (una ventana con p95 de 18,7 ms).
- A baja carga el p95 (~3,8 ms a 100 rps) es mayor que a 400–600 rps (~1,7–1,9 ms). Hipótesis no medida: frecuencia de CPU con poca carga.
- Las corridas de memoria con OOM las descarta la validación A32 (faltan líneas), pero el OOM es el resultado.
- **El equipo corre a batería** y entró en reposo tres veces la noche del 30/10 (23:26–23:40, 23:42–23:50, 23:55–23:58). Docker queda congelado durante el reposo: las corridas de memoria de 1 y 5 MB de las 23:42 y 23:54 lo atravesaron y se descartaron (huecos de 8 min y 3 min en `recursos.csv`). Desde entonces las tandas corren con `caffeinate` y `correr.sh` registra el estado de energía en `corrida.txt`.
- **Validación A31/A32 con rechazos en el borde.** Las peticiones rechazadas antes de consultar el snapshot (413, presupuesto de R15) registran `version_snapshot` 0. El validador las contaba como una segunda versión y descartaba la corrida; ahora las cuenta aparte (`rechazadas en el borde`) y solo exige una versión entre las demás.

## Pendientes

- Revisión del autor del borrador del informe (`docs/release3/Entrega_3.md`), en particular la comparativa (§5) y las conclusiones (§7). Falta exportarlo a `.docx` como la Entrega 2.
- **Variabilidad diaria del p95 de la línea base**: consulta sobre el registro por petición de producción (p95 por día y perfil). Es lo que permite evaluar formalmente el criterio de aceptación, sin replicar api-helios.
- Regenerar el resumen visual (`herramientas/estres/informe/generar.py`) con las corridas del 31/10 y excluir las dos descartadas.
- Opcional: incremental con pool o CPU distintos, para saber si el codo de ~1300 rps lo fija la CPU o el pool.
- Actualizar `Plan_Implementacion.md` (alcance de la Fase 11).

## Respuestas del autor (31/10)

| Pregunta | Respuesta |
|---|---|
| Toolchain (govulncheck) | Se deja así en Release 3 (R20); queda como limitación en el informe |
| R16 en PostgreSQL | Se aplica igual que en Oracle; implementado y verificado |
| Rechazo de cuerpos grandes sin leerlos | Se documenta (R19): `docs/operacion.md` recomienda `Expect: 100-continue` |
| Contradicción del LLM en `decisiones_arquitectura.md` | Se ignora por ahora |
| Clave de prueba `clave_privada.pem` | No se versiona |

## Preguntas abiertas

Ninguna pendiente del autor para Release 3.

## Libro final: corridas y consulta adicionales (04/12)

**Dato nuevo (autor):** api-helios corre en OpenShift con **2 réplicas fijas** (sin autoescalado), cada una con `cpu: 1500m` y `memory: 4 Gi` como requests **y** limits. Capacidad de producción fija: 3 CPU / 8 GiB.

- `herramientas/estres/tanda_libro.sh` (~1 h 50, con `caffeinate -dims`): reconstruye la imagen; incremental con **1,5 CPU** (cuota de una réplica, escalones hasta 2500 rps); y repite con 2 CPU los perfiles corridos antes de R15–R18: incremental, sostenida 600 rps × 30 min, picos, ruptura y saturación.
- `herramientas/linea_base/p95_diario.sql` + `p95_diario.py`: histograma por día y perfil sobre el registro por petición de producción, con las mismas cubetas de la línea base; el script calcula el p95 diario y su dispersión.

### Supuestos

- `GATEWAY_CPUS` (defecto 2) fija los CPU de `gateway-estres` en `docker-compose.yml`; la memoria queda en 512 MB en todas las corridas, para no variar dos cosas a la vez.
- En la consulta, el código de servicio es el `id` de servicio del tablero de la línea base (las cantidades por perfil coinciden: 26 / 9 / 18 servicios, 244,5 M / 13,0 M / 27,3 M peticiones). Verificarlo al correrla.
- Se excluyen las peticiones sin hora de fin.

### Resuelto: R21 (05/12, antes de tener los datos)

- **Margen de variabilidad:** desvío robusto (RIQ ÷ 1,349) del p95 diario, solo días hábiles.
- **Sobrecarga:** propio p95 global a 1000 rps con 1,5 CPU (1,60 ms), y también registro único (1,34 ms).
- **Veredicto:** cumple si la sobrecarga es menor que el margen en los dos; no concluyente si difieren en menos de 1 ms. `p95_diario.py` lo calcula.
- **Supuestos:** «hábil» = lunes a viernes, sin descontar feriados. Hay que verificar los feriados del período (agosto–septiembre de 2026) y si alguno cayó en día hábil; el de Boquerón (29/09) suele trasladarse, y ese día hubo el pico de 518 rps, así que se trabajó. El umbral de «no concluyente» (1 ms) es la resolución de las cubetas de la línea base por encima de 10 ms.

### Resultados de la tanda (04/12)

Detalle en `docs/release3/resultados_tanda_libro.md`; figuras en `docs/release3/resumen_pruebas.html` (regenerado el 05/12; ahora muestra todas las incrementales y una tabla de 1,5 frente a 2 CPU).

- **Las seis corridas son válidas** (A32: líneas = peticiones, una versión de snapshot). Sin OOM, reinicios, 500, 502, 504 ni `status:0`.
- **Incremental con 1,5 CPU:** 1300 rps sin rechazos, p95 total 3,19 ms y propio 2,06 ms; a 1000 rps, 2,20 y 1,60 ms. Es 2,5 veces el pico de producción de las dos réplicas.
- **Incremental con 2 CPU:** el mismo codo (1300–1600 rps). A 1000 rps, 2,14 y 1,56 ms.
- **El codo lo fija el pool de la fuente, no la CPU del gateway** (responde la pregunta abierta): con 2 CPU el gateway no pasa de ~160 %, Oracle queda en ~70 % y lo que salta es la espera por conexión (0,01 → 7–8 ms). La evidencia es indirecta; confirmarlo exige una incremental con un pool mayor (opcional).
- **Sostenida 30 min:** latencia plana (propio p95 1,33 ms al principio y al final), memoria 55 → 89 MiB, cero rechazos. CPU por petición: 1,26 ms.
- **Picos, ruptura y saturación:** iguales a las corridas anteriores a R15–R18 (0 / 0 / 35 % de rechazos en los picos; sin caída a 6000 rps; fuente lenta a 195 de 200 rps y testigos intactos).

**Corrección a la Entrega 3 (§2.b y §5.b):** el costo propio de escritura y el de conjunto estaban invertidos. Correcto: escritura 0,73 ms (0,9 % del p95 de producción) y conjunto 1,56 ms (1,0 %). El servicio 10 es la escritura: sus peticiones son exactamente las respuestas 201 (9,6 % de la mezcla). Vale también para la corrida del 31/10. La conclusión no cambia. No se edita la Entrega 3 ya presentada; el libro usa los valores correctos.

**Cambios en las herramientas:** `GATEWAY_CPUS` en `docker-compose.yml`; `tanda_libro.sh`; `informe/generar.py` lee los recursos de cada corrida, acepta `ESCALONES` propios y guarda todas las incrementales.

## Libro final: caso ORDS bajo carga y cobertura (19/12)

### Caso ORDS (§2.3 del libro)

Corridas en `docs/release3/ords/`; resumen por escalón con `herramientas/ords/escalones.py` (lado cliente, mesetas sin sus primeros 10 s).

| Corrida | Config | Resultado |
|---|---|---|
| `130428-gateway` | 1,5 CPU, en frío | 1300 rps p95 4,2 ms (9 fallas); 1600 rps 0,3 % de fallas |
| `131259-ords`, `132209-ords_libre` | 1,5 CPU, heap por defecto, en frío | Colapso en el escalón de 100 rps (pool agotado → `OutOfMemoryError`) |
| `133149-gateway` | 1,5 CPU, calentado | Igual que en frío |
| `134256-ords` | 1,5 CPU, calentado | Falla el 58 % ya en el calentamiento (cae a 20 rps). Tanda interrumpida |
| `134851-ords`, `140041-ords_libre` | **Diagnóstico**: 4 CPU, `-Xmx1536m`, calentado | Calentamiento sin fallas (p95 ~21 ms); a 100 rps atiende ~31/s, p95 3–4 s, y colapsa |

**Supuestos (para revisar):**

- **Calentamiento** (`CALENTAMIENTO=5,10,20,40`, 30 s por escalón, en el mismo contenedor y fuera de la medición): se agregó a `correr.sh` porque ORDS en frío colapsaba desde el primer segundo. Se aplicó también al gateway para que el protocolo fuera simétrico; el gateway no cambia.
- **Corrida de diagnóstico** con más recursos (`COMPARADO_CPUS=4`, `ORDS_JVM=-Xmx1536m`, variable nueva en `docker-compose.yml`). Decidida con el autor: no es la cuota de comparación, sirve para descartar falta de recursos.
- **Causa no diagnosticada.** Corregido el 21/12: no hay un «techo de ~30 rps» (atendió 40 rps sin fallas en el calentamiento con 4 CPU; 31/s es lo que rindió ya sobrecargado a 100). Con 4 CPU usó ~0,3 núcleos en promedio, y la base ~5 %: el límite no fue de CPU. Hipótesis sin verificar: configuración por defecto de ORDS (pool de 10, manejo de la cola de Jetty). No se ajustó ORDS: el libro lo dice y da la comparación de capacidad por **no concluyente**.

### Cobertura después de R15–R18

`go test -tags integracion -count=1 -coverpkg=./internal/... ./...` (sin `-race`: no cambia la cobertura) → **85,5 %** (antes 85,2 %), 0 fallas. Tests de nivel superior contados por `func Test`: 111 unitarios, 143 en total. Perfil en `bin/cover_r3.out`.

### Consulta reducida del p95 diario (20/12)

`herramientas/linea_base/p95_diario_reducido.sql` calcula el percentil en la base y devuelve 122 filas (61 días × GLOBAL y REGISTRO_UNICO) en lugar del histograma completo. Mismo período, cubetas y criterio de percentil: **R21 no cambia**. `p95_diario.py` lee las dos salidas, rechaza días repetidos y avisa si no están los 61 días. Verificado con datos sintéticos (183 mil filas) en un Oracle Free descartable: la completa, la reducida y la reducida en dos tramos dan los mismos percentiles y el mismo margen. No se corrió contra producción.

### Veredicto de R21 (21/12)

**Cumple.** Margen 8,52 ms en GLOBAL (sobrecarga 1,60) y en REGISTRO_UNICO (1,34), 42 días hábiles. Datos en `docs/release3/instana/`; cálculo con `instana_json.py` + `p95_diario.py`. El aviso de «veredicto provisorio» del script es por los dos días que faltan (01/08, sábado, y 01/09); poner el 01/09 en 60 o en 200 ms deja el margen global en 8,90.

**Supuestos (para revisar):**

- **Cambio de fuente:** Instana en lugar del registro por petición de producción, que según el autor se borró sin respaldo. La regla R21 no cambió. El cambio se decidió antes de ver la serie.
- **Control de validez incumplido y aceptado igual:** antes de bajar la serie se fijó que cuatro días de prueba (02 al 05/08) quedaran entre 90 y 100 % de la línea base, con hasta 2 puntos entre ellos. Dieron 101,0 / 93,8 / 99,8 / 99,9 %. Se aceptó porque excluir los siete días que difieren más del 2 % no cambia el resultado. Se declara en §6.5.
- **Registro único** = `GET /helios/**` menos las cuatro consultas de conjunto más usadas (nombres internos omitidos por la autorización del anexo H). El filtro se definió antes de ver su margen; la proporción resultante (95,03 %) coincide con la esperada (95,02 %).
- **Días UTC** (21:00 a 21:00 de Paraguay): es como agrupa Instana.

### Figuras, epígrafes e índices del libro (21/12)

- **7 figuras** en `docs/final/libro/figuras/` (PNG + SVG fuente), generadas por `herramientas/libro/figuras.js`: arquitectura en capas, flujo de una petición, arranque y recarga (cap. 4, rehechas desde `docs/diagramas.md` sin el conector LLM) y latencia p95 por escalón, rechazos por escalón, costo propio frente al p95 de producción y p95 diario de api-helios con el margen (cap. 6). Los datos de los gráficos son los de las tablas del cap. 6 y `docs/release3/instana/p95_diario.csv`; el script recalcula el margen de R21 como control (8,52 ms en los dos perfiles, igual que `p95_diario.py`).
- **40 tablas numeradas** con epígrafe. En el Markdown: `Tabla: título` antes de la tabla y `![título](figuras/…)` para las figuras; `generar.js` numera y agrega **Índice de figuras** e **Índice de tablas** (campos TOC por estilo) después del índice de contenido.
- Rasterizado con `@resvg/resvg-js` (npm, fuera del módulo Go, igual que `docx`); fuente de las figuras: Arial.

**Supuestos.** Formato del epígrafe como la plantilla (11 pt, «**Figura N.**» en negrita y el título en redonda; la figura con el epígrafe debajo). La plantilla no trae epígrafes de tabla: se pusieron **arriba** de la tabla. Los títulos de los índices siguen a «ÍNDICE DE CONTENIDO» (la plantilla dice «TABLA DE FIGURAS»). Las tablas de los anexos también se numeran.

### Revisión previa a la impresión (26/12)

Pedido de la profesora: confirmar la disponibilidad de las evidencias digitales y cerrar las precisiones sobre las condiciones de carga y la interpretación de la hipótesis.

- **Evidencias en el repositorio.** `docs/` deja de estar en `.gitignore`: decisiones, fases, corridas de estrés, seguridad, ORDS y el libro se versionan. La versión del libro es la etiqueta `v1.0-libro`. Los 6 archivos de más de 95 MiB se versionan partidos en trozos de 90 MiB (`scripts/evidencias.sh partir|reconstruir|verificar`); `docs/evidencias/SHA256SUMS` tiene la huella de los 575 archivos de evidencia de `docs/release3/` tal como se usaron, incluidos los de producción (sin los borradores en Word, que no son evidencia).
- **Datos de producción fuera del repositorio público** (decidido con el autor): `docs/release3/instana/` y `docs/Línea base de api-helios.html` quedan ignorados, porque el anexo H limita su uso al tribunal y a los docentes, y el tablero tiene nombres internos de servicios. En los documentos versionados se reemplazaron por descripciones genéricas el nombre de la tabla del registro de producción, sus columnas y cuatro nombres de servicio. Quedan fuera también los borradores en Word del libro y `Entrega_3.docx`, que duplican fuentes Markdown y tenían el nombre de la tabla.
- **Condiciones de carga (1.4, 3.3.5, 6.6).** Las dos cifras del criterio salen de corridas distintas: global 1,60 ms (incremental, escalón de 1000 rps, 1,5 CPU, 80.003 peticiones) y registro único 1,34 ms (sostenida, 600 rps, 2 CPU, 925.754 peticiones). Se agregó la tabla de condiciones y, como control, el registro único en el escalón de la cifra global: **1,61 ms** (04/12) y **1,62 ms** (24/12), con `herramientas/estres/informe/por_perfil.py` (mismo recorte que `generar.py`; reproduce el global: 1,597 y 1,606 ms). R21 no se modificó: las cifras del criterio siguen siendo 1,60 y 1,34 ms.
- **Hipótesis (1.4, 6.9).** Significado de «significativa» (operacional, no estadístico), justificación de comparar la sobrecarga con la variación del total, las dos partes de la hipótesis (la del contrato único se sostiene con viabilidad y extensibilidad) y la tabla «qué significa y qué no».
- **Libro.** Los cambios se hicieron en `docs/final/libro/*.md` y se trasplantaron al `.docx` editado a mano por el autor: se conservan su portada, los agradecimientos, la dedicatoria y el formato de los bloques sin cambios, y se renumeraron en su lugar las referencias a tablas (52 en total). El `.docx` pide actualizar los campos al abrirse, para regenerar los índices. Antes, se pasaron al Markdown cuatro correcciones que el autor había hecho solo en Word (1.5, 1.6.1, 1.6.2 y la introducción del capítulo 2).

**Supuestos (para revisar):**

- **Nombre de la etiqueta:** `v1.0-libro`.
- **Tamaño de partido:** 90 MiB, umbral 95 MiB (GitHub rechaza más de 100 MiB).
- **«Lo que juega a favor»:** reparto del pico de producción en partes iguales entre las dos réplicas (≈ 260 rps cada una); no se midió el balanceo real.
- **Datos de producción para el tribunal:** carpeta de Google Drive del autor, restringida a las cuentas institucionales de la facultad (decisión del autor, 26/12), con la serie de Instana y una copia saneada del tablero (servicios numerados por volumen, sin nombres ni códigos internos). El enlace está en 5.8 y en la tabla de disponibilidad del anexo D. El acceso por dominio es más amplio que «tribunal y docentes» del anexo H.

### Presentación final actualizada (28/12)

- Alineada con el libro final: 1300 rps con 0,003 % de rechazos (no «sin rechazos»), condiciones de las dos cifras del criterio y cifra de control (1,61 ms) en la diapositiva 13 y sus notas.
- Sin numeración de decisiones ni resoluciones (pedido del autor): la diapositiva 7 y las notas hablan del «registro de decisiones»; los releases se nombran sin «R1–R3»; las referencias a secciones del libro van como «sección N».
- Tres diapositivas de respaldo nuevas (19 a 21): qué significa aceptar la hipótesis, condiciones de carga del criterio y disponibilidad de las evidencias.
- Se editó el `.pptx` vigente, no `herramientas/libro/presentacion.js`, que quedó desactualizado respecto del archivo (tutora, diapositiva del problema y otros cambios hechos después). La versión anterior quedó en `docs/final/Presentacion_Final_28-12_previa.pptx`.
