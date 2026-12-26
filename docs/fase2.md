# Fase 2 · Contrato de ejecución

**Estado:** ✅ terminada · 2026-09-22
**Decisiones:** A8, A15, A16, A17, A20, A22, A24, A26, A28 (+ A40, A41, R4)

## Qué se hizo

El plan decía que `internal/contrato` «ya está escrito», pero el paquete no existía en el repositorio: se escribió completo desde las decisiones (§13.2.3).

| Archivo | Contenido |
|---|---|
| `contrato.go` | `Conector` (cuatro operaciones, A17), `NivelVerificacion` (A20), `DescriptorFuente` (A22), `Solicitud`/`Parametro`/`Destino`/`PeticionOriginal` (A15), `Envelope` (A16) |
| `valor.go` | `Valor` **sellado** al catálogo de A40: `Cadena`, `Entero`, `Decimal` (cadena), `Booleano`, `Fecha`, `FechaHora`, `DocumentoJSON`; `Texto()` canónico |
| `errores.go` | Vocabulario cerrado de 11 códigos, **incluido `PARAMETRO_INVALIDO`** (A40); `ErrorGateway` con `Causa` y `CodigoNativo` solo para `slog`; un constructor por condición con el código HTTP fijo |
| `registro.go` | `Registrar` (entra en pánico ante duplicado, tipo vacío o fábrica nula), `Nuevo` (`ErrTipoNoRegistrado`), `TiposRegistrados` ordenado (A8) |
| `grabador.go` | `Grabador` de las cuatro marcas de A28, inerte si es nulo; `Descomponer` sin segmentos negativos; lleva también `modo_invocacion` (R4), `intentos` (A38) y profundidad de cola (A29) |

### Decisiones de diseño del paquete

- **`Valor` sellado.** Un método no exportado impide que otro paquete agregue tipos: el conector puede enumerar todos los casos. Un `Valor` nulo es la única forma de salirse del catálogo, y el conector lo trata como `FALLO_INTERNO` (A40).
- **`Envelope.Respuesta` es `[]byte`**, no `json.RawMessage`. A5 habla de `json.RawMessage`, pero el passthrough (A14) puede devolver cuerpos que no son JSON. El tipo subyacente es el mismo y la propiedad que importa (opacidad) se mantiene.
- **El drenaje por conteo de referencias (A24) no está en el conector**: lo hará el núcleo alrededor de cada instancia (fase 3.3). `Liberar` del conector solo cierra, y es idempotente. Así ningún conector puede equivocarse con el drenaje.
- **Descomposición por petición** (A28): `GatewayPropio = Total − Runtime − Adquisición`. Un segmento sin marcas se omite (`HuboRuntime`/`HuboAdquisicion`), no se registra como cero (A32). `MarcarRechazoConexion` cierra la adquisición sin runtime (saturación, A28).

## Criterio de terminación

- **Compila y pasa `vet`:** ✅ `go build ./... && go vet ./...`.
- **No importa nada fuera de la biblioteca estándar:** ✅ `TestSoloBibliotecaEstandar` inspecciona los imports de cada archivo con `go/parser` + `go/build` (`Goroot`). Además: `go list -deps -f '{{if not .Standard}}…'` solo devuelve el propio paquete.
- **Tests del registro:** ✅ duplicado → pánico; no registrado → `ErrTipoNoRegistrado`; `TiposRegistrados` ordenado.
- **Tests del grabador** (con `testing/synctest`, tiempo determinista): ✅ descomposición exacta (1+3+1+20+2 ms → adquisición 3, runtime 20, gateway propio 4); saturación sin runtime; no negatividad (total menor que el runtime, marcas fuera de orden, total negativo); grabador inerte sin contexto.
- Además: los 11 códigos tienen constructor, mensaje genérico y estado; solo `FALLO_INTERNO` produce 500; `ErrorGateway` expone la causa por `Unwrap` y no lleva detalles en un 502.

Resultado: `ok singularity/internal/contrato` con `-race`.

## Supuestos y huecos detectados

| Tema | Qué hice | Por qué |
|---|---|---|
| **`Solicitud.FormaRetorno`** | Campo agregado, transportado sin interpretar | A41 declara `forma_retorno` **por servicio**, pero A15 no la incluye entre los campos de la `Solicitud`. Sin el campo, el conector Oracle no tiene cómo saberla. Mismo tratamiento que A15 daba al modo de invocación: el núcleo transporta, el conector interpreta. **Hueco a confirmar** |
| `Solicitud` sin modo de invocación | Se quitó | R4 |
| `PeticionOriginal.PathRemanente` | Lo que capturó el `**`, sin decodificar; vacío si no hay wildcard | A15 dice «path remanente» sin más. El conector HTTP decide el passthrough a partir de esto (A15: la lógica de wildcard vive en el conector) |
| `ErrorGateway.CodigoNativo` | Campo para el evento `error_runtime` (A32) | Así el núcleo registra el evento de forma uniforme y el conector no necesita logger |
| `Retry-After` de `CUOTA_EXCEDIDA` | No va en `ErrorGateway`; lo agrega el núcleo (fase 5) | Es un dato del núcleo, no del contrato con los conectores |
| Mensajes genéricos | Textos fijos por código en `errores.go` | A26 exige mensaje genérico sin fijar el texto |

## Pendientes

- Confirmar `Solicitud.FormaRetorno` (hueco entre A15 y A41).
