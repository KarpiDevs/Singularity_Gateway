# Fase 7 · Conector Oracle

**Estado:** 7.1 ✅ terminada · 7.2 ⏳ bloqueada por el relevamiento de api-helios · 2026-09-24
**Decisiones:** A6, A20, A21, A24, A26, A27, A28, A38, A39, A41 (+ R4, R5, R6)

## Qué se hizo (7.1)

| Tema | Archivo | Detalle |
|---|---|---|
| `detalles_conexion` (A41) | `internal/conector/oracle/config.go` | `conexion`, `pool`, `retorno`, `verificacion`, `recuperacion`, `modo_invocacion`, con defectos; política efectiva informada al núcleo (R6) |
| Pool (A39) | `oracle.go` | `database/sql` + `godror.NewConnector` con **`StandaloneConnection=true`**: el pool de `database/sql` gobierna la ocupación, sin pool de sesiones ODPI-C por debajo; `db.Stats()` la refleja. `Timezone=UTC` en la conexión |
| Cola y `SATURACION` (A27) | `oracle.invocar` | Contador atómico de solicitudes con conexión o en espera; límite `max_abiertas × (1 + factor_cola)`; el rechazo cierra la adquisición **sin runtime** (A28) |
| Invocación (A41) | `invocacion.go` | Bloque anónimo `BEGIN op(ARG => :eN, …); END;` con **enlace por nombre**; operación y nombres de argumento validados contra patrón estricto; ningún valor se concatena |
| Enlaces (A40) | `enlace` | `CADENA` → string · `ENTERO` → int64 · `DECIMAL` → `godror.Number` (NUMBER sin punto flotante) · `BOOLEANO` → BOOLEAN de PL/SQL · `FECHA` → `TO_DATE(:e,'YYYY-MM-DD')` · `FECHA_HORA` → `TO_TIMESTAMP_TZ(:e, …TZH:TZM)` · `JSON` → CLOB |
| Formas de retorno | `invocacion.go` | `TERNA` (NUMBER + dos CLOB OUT) y `JSON_CLOB` (documento; el cuerpo se traslada como `json.RawMessage`, **sin reserializar**). `OBJETO` → 7.2 |
| Límite de respuesta (A42) | `leerLob` | Los CLOB se leen con `io.LimitReader(max+1)`: al exceder se corta sin materializar el resto → `ENVELOPE_NO_CONFORME` |
| Cuatro marcas (A28) | `oracle.invocar` | `pre_conexion` antes de la cola, `post_conexion` con la conexión, `pre_runtime` tras preparar y enlazar, `post_runtime` al volver `Exec`; la lectura de CLOB y el parseo de cabeceras quedan en gateway propio |
| Traducción de errores (A41) | `errores.go` | Tabla completa: `ORA-20000..20999` → 400 con texto recortado (sin prefijo ni líneas `ORA-06512`) · otro ORA → 502 sin texto · `ORA-01013`/plazo → 504 · cola → 503 `SATURACION` · adquisición → 503 `FUENTE_NO_DISPONIBLE` · tipo no contemplado/configuración → 500 |
| Verificación en dos niveles (A20) | `Inicializar` | Con `verificacion.operacion` la ejecuta y comprueba el envelope (DECLARADO); si no, `Ping` (BASE). Tiempo máximo propio (R6) |
| Estados, reintento, tres fallas, drenaje | núcleo (fase 3) | El conector solo informa: `FUENTE_NO_DISPONIBLE` en la adquisición alimenta la regla de tres fallas; `Liberar` cierra el pool, idempotente |
| Reglas del tipo (R5) | `ValidarServicio` | Sin wildcard, operación válida, `TERNA`/`JSON_CLOB`, destino `PARAM_DB`, nombre de argumento válido |
| Registro (A8) | `init()` + import en blanco en `cmd/gateway` | |
| Pruebas | `internal/pruebas/oraprueba`, `pkg_demo.sql`, `Dockerfile` objetivo `pruebas` | Oracle Free 23 con testcontainers; `FUENTE.PKG_DEMO` con los casos de prueba; imagen de pruebas con Go + Instant Client (`make integracion`) |

## Criterio de terminación

Todos contra **Oracle Free 23 real** (`oracle_integracion_test.go`, `make integracion`):

| Criterio del plan | Resultado |
|---|---|
| CLOB de salida de 1, 5 y 10 MB, p50 y p95 | ✅ ver tabla de mediciones |
| CLOB de entrada > 32 KB con UTF-8 multibyte | ✅ ~60 000 caracteres con `ñ`, `ú`, `€`, `漢字`: longitud en el motor igual a la enviada y eco byte a byte |
| Rango reservado → 400 con texto recortado; fuera del rango → 502 sin texto | ✅ `ORA-20001` → `detalles: "Cliente bloqueado"`; `ORA-00942` → 502, `detalles: null`, `ORA-00942` solo en `CodigoNativo` |
| `db.Stats()` refleja la ocupación real bajo concurrencia | ✅ 6 solicitudes lentas con `max_abiertas=2`, `factor_cola=1`: `InUse=2`, 4 completan, **2 `SATURACION`**. ODPI-C no interviene: conexiones independientes |
| Un argumento opcional agregado en la fuente no rompe el enlace nominal | ✅ se agregó `P_NUEVO … DEFAULT 0` como **primer** argumento; la llamada sigue funcionando |

Además: verificación DECLARADO / BASE / método que devuelve 500 / operación inexistente / clave errónea; DECIMAL de 38 dígitos idéntico al volver del motor; BOOLEAN de PL/SQL; FECHA sin desplazamiento; FECHA_HORA con desplazamiento conservado; `TIEMPO_AGOTADO` con plazo de 1 s; respuesta de 5 MB con límite de 2 MB → `ENVELOPE_NO_CONFORME`.

**Extremo a extremo** con la imagen del gateway + compose (PostgreSQL con la semilla dev + Oracle Free con `PKG_DEMO`), token del generador: fuente `DISPONIBLE` (nivel DECLARADO); 200 con eco de PATH, QUERY, HEADER, CONTEXTO y CONSTANTE y `X-SyN-Version` multivalor, con `Set-Cookie` descartada; 400 `ORA-20001`; 502 `ORA-00942`; 201 con cuerpo UTF-8; 200 con fechas y decimal; 401 sin token; 400 `PARAMETRO_INVALIDO` con `detalles: "desde"`.

### Mediciones (Apple Silicon, Docker Desktop, Oracle Free local; n = 15 por tamaño)

| CLOB de salida | Gateway propio p50 | p95 | Runtime p50 | p95 |
|---|---|---|---|---|
| 1 MB | 10,8 ms | 14,0 ms | 3,6 ms | 12,5 ms |
| 5 MB | 43,4 ms | 59,0 ms | 12,9 ms | 27,5 ms |
| 10 MB | 83,5 ms | 89,5 ms | 24,7 ms | 34,7 ms |

En una corrida anterior el p95 de 10 MB llegó a **253 ms**, por encima del último bucket del gateway propio (250 ms, A30). Son valores de laboratorio: no reemplazan la evaluación de Release 3.

## Hallazgos para el informe

1. **La materialización de CLOB domina el gateway propio en el perfil de conjunto.** Con 10 MB, el gateway propio es ~3× el runtime: es el costo que A28 le imputa a la capa de integración. En Release 3 conviene reportar el gateway propio **por tamaño de respuesta** (`bytes_respuesta`); si no, este perfil corre el percentil.
2. **`FECHA_HORA` enlazada como `time.Time` pierde el desplazamiento**: godror la normaliza a la zona de la conexión. El instante se conserva, pero un argumento `DATE` recibiría la hora UTC. Se cambió el enlace a texto + `TO_TIMESTAMP_TZ` con máscara constante; el valor sigue enlazado.
3. **El enlace por nombre concatena también los nombres de argumento** (`ARG => :bind`), no solo la operación. A41 dice que la operación es «la única porción del texto que no proviene de un enlace»: la afirmación debe ampliarse a los nombres de argumento, que salen de `nombre_destino` y también se validan contra un patrón estricto (en el conector y en el snapshot, R5). **Contradicción señalada con A41 / invariante 7**: el código la resuelve validando, pero el texto de la tesis tiene que corregirse.
4. **CLOB de salida enlazados como `godror.Lob`, no como cadena.** A28 recomienda cadena para que viajen en el mismo viaje de `execute`; con `Lob` la lectura ocurre después de `post_runtime` y queda en gateway propio (A28 lo admite: «ese costo corresponde al driver»). Se eligió `Lob` porque permite cortar en el límite de 32 MB sin materializar el excedente (A42). No se midió la alternativa como cadena.
5. **BOOLEAN**: funciona contra Oracle 23 como BOOLEAN de PL/SQL. En versiones anteriores a 23ai un argumento BOOLEAN de PL/SQL también se enlaza, pero una columna/argumento SQL no; depende de la versión de la base de api-helios (verificación de A40 pendiente del relevamiento).

## Supuestos (a revisar)

| Tema | Supuesto |
|---|---|
| Nombres OUT de `TERNA` | `P_CODIGO`, `P_CABECERAS`, `P_RESPUESTA` (los del wrapper de A3), configurables en `retorno.salida_*` |
| `JSON_CLOB` | Argumento OUT `P_RESPUESTA`; claves `codigo_http`, `cabeceras`, `respuesta` (la terna de A2), configurables en `retorno.salida_documento` / `clave_*` |
| Cabeceras de Oracle | Objeto JSON con valores cadena o lista de cadenas; nulo o vacío = sin cabeceras; malformado = 502 `FALLO_SERVICIO` (A16: por `traducirError`) |
| Defectos del pool | `max_abiertas` 10, `max_ociosas` 2, vida 15 min cuando la fuente no los declara |
| Profundidad de cola | Aproximada como `en curso − max_abiertas` al ingresar |
| Nuevo ítem opcional de contrato | `Conector.Estadisticas()` expone `db.Stats()`; se formaliza como interfaz opcional en la fase 8 |

## Pendientes (7.2 y preguntas)

- **`OBJETO`**: falta la definición del object type de api-helios (esquema, nombre, atributos). Hoy el validador rechaza servicios `OBJETO` con un mensaje explícito.
- **`legacy_dispatch`**: falta la firma del paquete core. Hoy la fuente queda `NO_DISPONIBLE` con motivo explícito.
- **Documento con secciones** (A41: procedimiento que recibe todo en un único CLOB): **no está decidido dónde se declara** ese modo (¿por servicio? ¿por fuente?). No se implementó.
- Compatibilidad con TLS/wallet/cifrado nativo de la base de producción (A39): requiere acceso.
