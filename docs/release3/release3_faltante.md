# Release 3 — estado y lo que falta

Actualizado: 2026-10-29. Sirve para retomar en una sesión nueva. Leer junto con `CLAUDE.md` y `docs/avance.md`.

> **Actualización 30/10/2026.** Las decisiones 1–4 de §3 se tomaron (R15–R18 en `CLAUDE.md`) y están implementadas y verificadas; govulncheck, `make test` y `make integracion` corridos; matriz 2.3.5 en `seguridad/matriz_2.3.5.md`. **El plan de §4 «Comparativa» queda reemplazado:** api-helios no se puede levantar en esta máquina (dos bases + la aplicación); se compara laboratorio contra la línea base de producción. Estado vigente en `docs/fase11.md`; borrador del informe en `Entrega_3.md`.

## Alcance acordado

Release 3 entrega **solo cuatro cosas**:

1. Evaluación comparativa de rendimiento (prototipo vs. línea base de api-helios).
2. Pruebas de seguridad.
3. Pruebas de estrés.
4. Informe final de resultados.

- El **conector LLM pasó a una fase posterior de «mejoras»**; ya no es parte de Release 3.
- La extensibilidad no es un objetivo específico de este release.
- Primero se avanza con las pruebas. Los documentos (Plan, `avance.md`, abiertos, `CLAUDE.md`, decisiones) **se actualizan después** (ver §6).

## 1. Estado por entregable

| Entregable | Estado |
|---|---|
| Pruebas de estrés | Corridas hechas y válidas. Faltan decisiones sobre hallazgos (§3) y documentar supuestos |
| Pruebas de seguridad | Caja negra 60/61. Faltan decisiones (§3), `govulncheck`, `make test`, `make integracion` y relacionar los tests con la matriz |
| Comparativa api-helios | **No empezó.** Se hace en el entorno de pruebas de api-helios (decidido) |
| Informe final | No empezó; depende de los tres anteriores |

Resumen visual publicado (privado): https://claude.ai/artifact/CsCyzdyc5raZuo5kSuZWUz. Fuente: `docs/release3/resumen_pruebas.html`.

## 2. Qué hay y cómo se usa

### Laboratorio de estrés (local, decidido con el autor)

- **Recursos:** el gateway corre con 2 CPU y 512 MB, sin swap.
- **Fuentes:** pool de 10 conexiones y factor de cola 2, en todas.
- **Catálogo:** propio, `catalogo_estres`, cargado con la semilla `migraciones/semillas/estres/` (A44 §3). No tiene cuotas.
- **Fuentes de prueba:** el paquete Oracle `PKG_ESTRES` (`herramientas/estres/fuentes/pkg_estres.sql`), PostgreSQL `fuente_demo` y el upstream nginx.
- **Generador:** k6 1.0.0 con modelo abierto (arrival-rate). Usa el tag `name` para no multiplicar las series.
- **Servicios de compose** (`docker-compose.yml`, modificado):
  - perfil `estres`: `gateway-estres` y `muestreo`;
  - perfil `estres-carga`: `k6`;
  - perfil `seguridad`: `gateway-seguridad` y `cliente-seguridad`.

```bash
herramientas/estres/preparar.sh              # base, fuentes y semilla (una vez)
herramientas/estres/correr.sh <perfil> [VAR=val ...]
#   perfiles: humo incremental sostenida picos ruptura saturacion aislamiento memoria
herramientas/estres/tanda.sh                 # seguridad + todos los perfiles (~1 h 40)
herramientas/seguridad/verificar.sh          # caja negra de seguridad
python3 -I herramientas/estres/informe/generar.py "$PWD" docs/release3/resumen_pruebas.html
```

- **Resultados por corrida** en `docs/release3/estres/corridas/<fecha>-<perfil>/`:
  - `corrida.txt`;
  - `resumen.json` y `k6.csv.gz`;
  - `gateway.log.gz` y `metricas.txt.gz`;
  - `recursos.csv`;
  - `ventanas.csv` y `ventanas_fuente.csv` (herramienta `herramientas/estres/ventanas/`);
  - `percentiles.txt`, con la validación de A32 (líneas `peticion_completada` = peticiones enviadas, versión de snapshot única).
- **Seguridad:** `docs/release3/seguridad/<fecha>/resultados.tsv` más la evidencia.
- **Ejecutar el generador:** tarda unos 70 s y conviene correrlo con `nice` mientras haya una corrida activa.
- **Republicar** el resumen en el mismo enlace: publicar de nuevo el mismo archivo con la herramienta Artifact, pasando `url`.

### Resultados de referencia

La línea base es de producción: 88,6 rps en operación normal y 518 rps de pico.

| Perfil | Resultado |
|---|---|
| Incremental (100→4000) | Capacidad operativa ≈ **1000 rps**: p95 total de 2,54 ms, propio de 1,75 ms, 0,1 % de 503. Codo en 1300 rps. Solo 503 SATURACION; ningún 500, 502 ni 504 |
| Sostenida, 600 rps × 30 min | p95 de 1,8 ms (mediana de ventanas) y 0,02 % de 503. Memoria de 57 a 82 MB, estable al final |
| Picos 600/1200/2400 | 0 rechazos en 600 y 1200. 35 % de 503 en 2400. Recupera en la ventana siguiente |
| Ruptura hasta 6000 | El proceso no cae; todo el exceso sale como 503. Las atendidas bajan de ~1650 a ~1000 rps. k6 no envió 3521 peticiones (0,16 %) |
| Saturación (servicio de 50 ms a 800 rps) | La fuente lenta atiende ~195 rps (teórico 200). Testigos Oracle y PostgreSQL sin cambios y sin errores |
| Caída de Oracle 3 min | Rechazo en < 0,5 ms con 503 FUENTE_NO_DISPONIBLE. PostgreSQL y HTTP sin errores. **3 respuestas 502** en el instante del corte |
| Memoria (1 / 5 / 9,5 MB) | 1 MB: OK, máximo ~175 MB. **5 MB con 50 VU y 9,5 MB con 25 VU: OOM** (exit 137) |
| Seguridad | 60/61. Falla IN13 (hallazgo abierto) |

## 3. Decisiones pendientes del autor

Ninguna está cubierta por las decisiones A1–A44. **No se corrigió nada.**

1. **OOM por cuerpos concurrentes.**
   - Cada petición en vuelo ocupa unas 2,5 a 3 veces su cuerpo.
   - La cola por fuente (A27) no protege, porque el cuerpo se lee antes de llegar a ella. A42 limita el tamaño de cada cuerpo, no el total en vuelo, y el proceso corre sin `GOMEMLIMIT`.
   - Opciones: documentarlo como límite de la asignación, bajar el límite de cuerpo, o agregar un presupuesto de bytes en vuelo con rechazo en el borde.
2. **Corte de una conexión Oracle ya adquirida.**
   - Hoy responde 502 FALLO_SERVICIO; R9 lleva a 503 solo la falla de conexión HTTP.
   - Hay que decidir si corresponde 502 o 503, y si cuenta para la regla de tres fallas.
3. **Namespace de secretos.**
   - `{"$secreto":"NOMBRE"}` se resuelve con `os.LookupEnv` sin restricción (`cmd/gateway/main.go:75`). Una fuente puede pedir `SING_CREDENCIAL_ADMIN`, `SING_CATALOGO_DSN` o el secreto de otra fuente.
   - Contradice el punto de 2.3.5 que dice que un conector no accede a recursos de otro.
   - Opciones: dejarlo como limitación documentada, o restringir los nombres (por ejemplo, a un prefijo).
4. **Query con `;` sin codificar (IN13).**
   - Go descarta el par y el parámetro queda como ausente.
   - Opciones: rechazarlo con 400 o aceptarlo.
5. **Transporte/TLS:** se verifica en el entorno de pruebas de api-helios, o se registra como limitación.
6. **Opcional:** correr el incremental con un pool más grande, para saber si el codo lo fija la CPU o el pool.

## 4. Lo que falta hacer

### Estrés
- [ ] Aplicar las decisiones 1 y 2. Si alguna cambia código, repetir `memoria` y `aislamiento`.
- [ ] Opcional: corrida del codo con pool o CPU distintos.
- [ ] Documentar los supuestos (ver §5).

### Seguridad
- [ ] Aplicar las decisiones 3 y 4, y volver a correr `verificar.sh`.
- [ ] Correr `govulncheck` con `./scripts/go.sh`. Si hay que instalarlo, es una herramienta y no una dependencia del módulo; confirmarlo con el autor.
- [ ] Correr `make test` y `make integracion`, y relacionar los tests existentes de las fases 4–10 con la matriz de 2.3.5.
- [ ] Verificar TLS en el entorno de pruebas (decisión 5).

### Comparativa api-helios (en el entorno de pruebas)

**Cambio de plan (29/10):** no se puede probar en producción y test no es representativo. Se acordó **levantar api-helios en esta misma máquina, contra la misma Oracle del laboratorio**. Así se cumple 2.3.4 (misma infraestructura, misma base, la única variable es la capa de integración); los valores absolutos no son de producción.

Pasos:
1. Leer el código de api-helios: stack, cómo arma el catálogo, cómo llama a los procedimientos y cómo registra cada petición en la base.
2. Crear en Oracle Free los objetos que necesita (tablas de catálogo y de log) y registrar las mismas operaciones de `PKG_ESTRES` que usa Singularity.
3. Agregar a la copia local de api-helios el corte de A28: marcas antes y después de `CallableStatement.execute()`, más la adquisición de conexión.
4. Correr los dos sistemas con los mismos recursos y la misma forma de despliegue: 2 instancias × 1 CPU × 512 MB detrás de un balanceador local, como en OpenShift.
5. Correr el mismo perfil k6 contra los dos, con un calentamiento previo para el JIT de la JVM.

Los datos de producción se usan para la parte de capacidad frente a la demanda real.

**Forma del despliegue de api-helios** (según recuerda el autor; confirmar): 2 pods en OpenShift con balanceo, cada uno con 512 MB y ~1 core.

- **Despliegue de Singularity:** con la misma forma (2 pods × 1 core × 512 MB, mismo balanceador, misma base, mismo TLS), así solo cambia el software.
- **Estimación**, extrapolada del laboratorio y sin medir:
  - capacidad: ~500–650 rps por pod, ~1000–1300 rps en total;
  - costo propio del gateway: p95 de ~2–3 ms;
  - latencia total: probablemente parecida en los dos sistemas, porque la domina Oracle.
- **El OOM sigue igual:** cada pod cae con ~25 cuerpos de 9,5 MB en vuelo.
- **Qué confirmar del entorno:**
  - si «1 core» es un límite de CPU (OpenShift frena el pod al llegar al tope) o solo una reserva;
  - si el balanceador reparte por conexión o por petición.
- **Opcional, antes del entorno:** repetir el incremental en el laboratorio con 2 gateways de 1 CPU y 512 MB detrás de un balanceador local.

Hay que pedirle al autor:
- la URL de api-helios;
- las credenciales;
- qué servicios equivalentes existen;
- desde qué máquina se genera la carga;
- cómo se despliega el gateway ahí: misma base Oracle y misma condición de TLS.

Después:
- [ ] Elegir 2 o 3 operaciones representativas de la mezcla de la línea base (registro único 85,7 %, escritura 9,6 %, conjunto 4,6 %).
- [ ] Correr el mismo perfil, desde el mismo cliente, contra los dos sistemas.
- [ ] Separar el costo propio del gateway (`duracion_gateway_propio_ns`) del costo del runtime.

### Informe final
- [ ] Estructurarlo según la Fase 11 de `Plan_Implementacion.md`, con tres partes separadas: costo de la arquitectura, costo de observarla y línea base.
- [ ] Revisar contra la Fase 11 si el costo de observarla exige una corrida con observabilidad reducida.
- [ ] Incluir el resumen HTML o sus cifras, los hallazgos y las condiciones del laboratorio.

## 5. Supuestos y condiciones del laboratorio

Van al `docs/faseN.md` que corresponda.

- **Cuerpo de escritura:** ~500 bytes, porque la línea base no registra el tamaño de entrada.
- **Servicios:** uno por tipo de petición, sin la concentración en pocos servicios que tiene producción.
- **Sin `GOMEMLIMIT`:** se mide la configuración tal como se despliega.
- **Máquina compartida:** k6, Oracle Free (limitado a 2 hilos) y el gateway corren en la misma Mac (8 CPU, Docker Desktop).
- **Interferencia en la sostenida:** ~1 min de CPU robada en el minuto 3 (una ventana con p95 de 18,7 ms). Queda como condición de la corrida.
- **Latencia a baja carga:** el p95 a 90 rps (~4 ms) es mayor que a 600 rps (~1,9 ms), y PostgreSQL y HTTP suben de ~0,65 a ~2,4 ms mientras Oracle está caído. Hipótesis: frecuencia de CPU con poca carga. No está medido.
- **Corridas de memoria con OOM:** la validación A32 las marca como descartadas, pero el OOM es el resultado y no se repiten.

## 6. Documentos que hay que actualizar después

- `Plan_Implementacion.md`: Release 3 con los cuatro entregables; el LLM pasa a «mejoras».
- `docs/avance.md`, `docs/abiertos2810.md` y `CLAUDE.md` (sacar el LLM de Release 3 y sumar los hallazgos).
- `docs/decisiones_arquitectura.md`: la línea ~853 y A26 mencionan la extensibilidad del LLM, en contradicción con el nuevo alcance. Señalarlo al autor; no resolverlo por cuenta propia.
- Registrar las decisiones nuevas que salgan de §3.

## 7. Estado del repositorio

- **Sin commitear:**
  - `docker-compose.yml` (modificado);
  - `herramientas/estres/` y `herramientas/seguridad/`;
  - `migraciones/semillas/estres/` y `migraciones/semillas/seguridad/`;
  - `docs/release3/`;
  - `dev.env`;
  - `herramientas/tokens/prueba/clave_privada.pem`, una clave de prueba: confirmar con el autor antes de versionarla.
- **Commit:** solo cuando el autor lo pida.
- **Generador del resumen:** se copió a `herramientas/estres/informe/` (antes estaba en un directorio temporal de la sesión).
