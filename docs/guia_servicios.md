# Guía para quienes desarrollan servicios

Cómo escribir un procedimiento Oracle para publicarlo detrás de Singularity Gateway, y qué garantías da el gateway. Deriva de A20, A26, A35, A40 y A41. El gateway **no instala nada en tu base**: invoca tu procedimiento tal como está (A41).

## 1. Forma de retorno

Tu procedimiento devuelve la terna `codigo_http` + `cabeceras` + `respuesta` (A2) en una de estas formas, declarada en `forma_retorno` del servicio:

| Forma | Firma | Notas |
|---|---|---|
| `TERNA` | `P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB` | Nombres configurables por fuente (`retorno.salida_*`) |
| `JSON_CLOB` | `P_RESPUESTA OUT CLOB` con `{"codigo_http": 200, "cabeceras": {...}, "respuesta": <cualquier JSON>}` | `respuesta` viaja tal cual, sin reserializar |
| `OBJETO` | Pendiente (fase 7.2) | Espera la definición del object type de api-helios |

- **`codigo_http` nunca puede ser 500.** Está reservado a fallos del gateway (A16); si lo devolvés, el consumidor recibe `502 ENVELOPE_NO_CONFORME` y el hecho queda registrado como violación de contrato.
- **Cabeceras:** objeto JSON cuyos valores son texto o lista de textos, por ejemplo `{"Content-Type":"application/json","X-SyN-Folio":["A1","A2"]}`. Nulo o vacío significa «sin cabeceras». Solo llegan al consumidor `Content-Type`, `Location`, `Content-Disposition` y las que empiezan con **`X-SyN-`** (A13); el resto se descarta y se registra. Ninguna puede empezar con `X-SingularityC-`.
- **Tamaño:** la respuesta no puede superar 32 MB (A42); si la supera, el gateway corta la lectura y responde 502.

## 2. Parámetros de entrada

- Se enlazan **por nombre**: el nombre de tu argumento es el `nombre_destino` del catálogo. Podés agregar argumentos opcionales (`DEFAULT`) sin romper el enlace; está verificado contra Oracle.
- Tipos que llegan (A40): `CADENA` → `VARCHAR2`; `ENTERO` → `NUMBER`; `DECIMAL` → `NUMBER` sin pasar por punto flotante (hasta 38 dígitos, verificado); `BOOLEANO` → `BOOLEAN` de PL/SQL; `FECHA` → `DATE` a medianoche; `FECHA_HORA` → `TIMESTAMP WITH TIME ZONE` con el desplazamiento que mandó el consumidor; `JSON` (cuerpo) → `CLOB` con el cuerpo **tal como llegó**.
- Un parámetro ausente y no obligatorio **no se envía** (no llega como `NULL`): usá `DEFAULT` en la firma.
- **El cuerpo no se reparte en campos** (A40). El gateway solo verifica que sea JSON bien formado; **validar su estructura es responsabilidad del procedimiento**.
- La identidad del llamador llega solo si la declarás como parámetro `CONTEXTO` (`consumidor.id`, `consumidor.nombre`, `peticion.id`, `peticion.ip`, `peticion.instante`, `token.sub`). No la tomes de cabeceras ni del cuerpo: los controla quien invoca (A35).

## 3. Errores

| Situación | Qué hacer | Qué recibe el consumidor |
|---|---|---|
| Rechazo de negocio con datos estructurados | Devolver la terna con `codigo_http` 4xx y tu propio cuerpo | Tu código y tu cuerpo, intactos (A26) |
| Condición prevista sin datos estructurados | `RAISE_APPLICATION_ERROR(-20000 … -20999, 'texto')` | `400 FALLO_SERVICIO` con `detalles` = tu texto, sin el número |
| Cualquier otra excepción | — | `502 FALLO_SERVICIO` sin detalle; el texto del motor queda solo en el log |

**El texto de `RAISE_APPLICATION_ERROR` le llega al consumidor.** Escribilo para él: no incluyas nombres de esquema, de tablas, trazas ni valores internos. El gateway no puede distinguir un texto bien redactado de uno que filtra detalle interno (A26).

## 4. Método de prueba

Para que la fuente quede `DISPONIBLE` (y no solo `NO_VALIDADO`), declará en `detalles_conexion.verificacion.operacion` una operación que exista en la base (A20, A41). Se ejecuta en **cada arranque de cada réplica, en cada reintento y en cada recarga**, así que tiene que ser:

- **idempotente y sin efectos**: no escribe, no bloquea, no llama a sistemas externos;
- rápida (tiempo máximo de verificación por defecto: 10 s);
- conforme al contrato (código distinto de 500).

Ejemplo: `FUENTE.PKG_DEMO.SALUD` devuelve `200` y `{"estado":"ok"}` sin tocar tablas.

## 5. Identificador de la operación

`operacion` es el nombre calificado `ESQUEMA.PAQUETE.PROCEDIMIENTO` (hasta tres componentes), **sin comillas**, cada uno `[A-Za-z][A-Za-z0-9_$#]*`. Lo validan un trigger del catálogo y el conector (A41).
