# Fase 5 · Autenticación, autorización y cuotas

**Estado:** ✅ terminada · 2026-09-23
**Decisiones:** A10, A11, A12, A25, A34, A35, A37, A44 §1

## Qué se hizo

| Tema | Archivo | Detalle |
|---|---|---|
| JWK Set (A44 §1) | `internal/nucleo/auth/jwks.go` | Se parsea y valida **antes de admitir tráfico** (`main`): rechaza el arranque si no parsea, si no hay claves utilizables, si alguna es simétrica, si declara un algoritmo no admitido, si un `kid` se repite, o si falta `kid`/`alg`. `use=enc` se ignora. Se lee una sola vez: rotar exige reiniciar |
| Mapa `kid → (clave, algoritmo)` (A25) | `auth.ConjuntoClaves` | El algoritmo sale de la clave. `kid` solo se usa como clave del mapa; ausente o desconocido rechaza sin búsqueda |
| Validación (A25, A37) | `auth/validar.go` sobre `golang-jwt/v5` | `WithValidMethods` (defensa adicional), `WithAudience` fija, `WithExpirationRequired`, `WithLeeway(30 s)` para `exp` y `nbf`; `iat` no se valida. El algoritmo del token debe coincidir con el de la clave: la confusión de algoritmos queda cerrada por construcción |
| Resolución del consumidor (A11, A25, A37) | `auth.Autorizar`, `snapshot.EmisorConocido` | Por `(iss, claim_identificador, valor)` contra el snapshot; `client_id` primero; `sub` **no** identifica al consumidor |
| 401 vs 403 (A25) | | 401: ausente, malformado, firma, algoritmo, `kid`, vencido, `aud`, `iss` que ningún consumidor declara, sin `exp`. 403: consumidor inexistente, deshabilitado o sin grant; `token.sub` obligatorio ausente (A35). El cuerpo no distingue la condición |
| Cuotas (A34) | `internal/nucleo/cuotas` | Ventana deslizante con contador aproximado (`anterior × peso + actual`), ventana de 1 min alineada al minuto, estado por `(consumidor_id, service_id)`, **64 fragmentos** con cerrojo propio, rechazos que no incrementan, desalojo a los 2 min de inactividad (`Barrer`), `Retry-After` despejado del instante en que la estimación baja de la cuota y **redondeado hacia arriba** |
| Posición en el camino | `despacho.Pipeline` | Autenticación → autorización → cuota → parámetros → conector. 401/403/404 no tocan contadores |
| Generador de tokens (A44 §1) | `herramientas/tokens` + `internal/pruebas/tokens` | `-generar` crea la clave y el JWK Set de prueba (versionados en `herramientas/tokens/prueba/`); firma tokens válidos y los casos adversos. **No entra en la imagen** |

## Criterio de terminación

Los casos adversos de 2.3.5 pasan como tests, en dos niveles: `auth.TestAutenticarAdversos` (unidad) y `despacho_test.TestAdversosHTTP` (pipeline completo por HTTP).

| Caso | Resultado |
|---|---|
| Algoritmo `none` | 401 ✅ |
| Firma `HS256` usando la clave pública como secreto | 401 ✅ |
| `kid` desconocido | 401 ✅ |
| `exp` vencido | 401 ✅ |
| `aud` ajeno | 401 ✅ |
| Token válido sin grant | 403 ✅ (`TestSinGrantHTTP`, `TestAutorizar`) |
| Además: sin `exp`, sin `kid`, `nbf` futuro, firma de otra clave, malformado, ausente | 401 ✅ |
| Tolerancia: vencido hace 20 s aceptado, hace 40 s rechazado; `nbf` a 20 s aceptado; `iat` futuro ignorado | ✅ `TestToleranciaReloj` |
| Rechazo del arranque por JWK Set inválido (7 casos + RSA de 1024 bits) | ✅ `TestCargarJWKSRechazos` |
| Cuotas: 15 s dentro de la ventana siguiente admite exactamente 2 (7,5 + 2 < 10); quien respeta `Retry-After` no recibe otro 429; pares independientes; desalojo; concurrencia sin exceder 2× | ✅ `cuotas/*_test.go` con `testing/synctest` |
| 429 con `Retry-After` y `CUOTA_EXCEDIDA`; 401/403/404 no consumen cuota; la cuota del par reemplaza a la del servicio | ✅ `TestCuotaHTTP` |

## Supuestos (a revisar)

| Tema | Supuesto |
|---|---|
| Algoritmos admitidos | Solo **`RS256`** (conjunto fijo en código). A25 dice «asimétricos, RS256 de referencia» sin enumerar otros; agregar uno es un cambio de código deliberado |
| Tamaño mínimo de clave | RSA ≥ 2048 bits; una clave menor rechaza el arranque |
| `iss` desconocido | 401 (A25: «iss incorrecto»). Un `iss` conocido sin consumidor que coincida es 403 («el consumidor no existe») |
| Ventana alineada | Los minutos se alinean al reloj (época Unix), no al primer uso de cada par |
| Consumidor ambiguo | Si un token coincide con dos filas por claims distintos, gana `client_id` y después el orden alfabético del claim |

## Pendientes

- Métrica de rechazos por cuota (`alcance` servicio/par) → fase 8, por `despacho.Observador`.
- Verificación externa (§8): que el emisor real publique `kid` y `alg` y que incluya `client_id` (o `azp`).
