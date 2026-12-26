# Fase 3 · Snapshot: carga, validación, versión y persistencia

**Estado:** ✅ terminada · 2026-09-23
**Decisiones:** Bloque A, A20–A24, A31, A36, A40, A43, A44 · **Resoluciones nuevas:** R5, R6 (en `CLAUDE.md`)

## Qué se hizo

| Parte | Paquete | Contenido |
|---|---|---|
| Enrutamiento | `internal/nucleo/ruta` | `Normalizar` (mismas reglas que el trigger); árbol de segmentos genérico con precedencia literal > parámetro > wildcard **por segmento y con backtracking**; mapa exacto como atajo O(1); decode **después** de partir en segmentos; `%2F` nunca es valor de variable; método incorrecto = sin coincidencia (404) |
| Conversión (A40) | `internal/nucleo/parametros` | `Convertir(tipo, texto)` para los 7 tipos; `DECIMAL` sin punto flotante; `FECHA_HORA` exige desplazamiento; `JSON` con `json.Valid` (sin construir estructuras). El error nunca incluye el valor |
| 3.1 Carga y construcción | `internal/catalogo/leer.go`, `internal/nucleo/snapshot` | Lectura en **una transacción `REPEATABLE READ` de solo lectura**; `Catalogo` con joins materializados; `Construir` arma el objeto resuelto por servicio (fuente, parámetros en orden declarado con defecto convertido, conjunto de consumidores habilitados, plazo, cuota, passthrough), el árbol de rutas, el índice de identidad `(emisor, claim, valor)` y `PlazoMaximo` (A24) |
| 3.2 Validación del candidato | `snapshot.Construir` | Revalida todo lo de A44 §2 que no depende del tipo, **más** convertibilidad de defectos, ambigüedad, patrón derivado vs almacenado, publicación de la fuente (A36.3), plazo ≤ 60 s. Lo propio de cada tipo lo valida el conector por la interfaz opcional `ValidadorServicios` (**R5**). Cualquier violación rechaza el candidato íntegro con `ErrCatalogoInvalido{Violaciones: [{regla, filas, causa}]}` |
| 3.3 Ciclo de vida | `internal/nucleo/fuentes`, `internal/nucleo/ciclo` | Ver abajo |
| 3.4 Persistencia (A43) | `snapshot/disco.go`, `snapshot/secretos.go` | Escritura atómica (temporal en el mismo directorio + `fsync` + `rename` + `fsync` del directorio), permisos `0600`, encabezado `version_formato` / `version_catalogo` / `version_snapshot` / `generado_en` / `hash` (sha256 del cuerpo). Lectura con descarte por formato, resumen y antigüedad; anulación operativa explícita |
| Eventos (A32) | `internal/observabilidad/eventos.go` | Campos comunes (`evento`, `request_id`, `trace_id`, `span_id`, `service_id`, `fuente_id`, `version_snapshot`), nombres de evento del catálogo, truncado a 2 KB |
| Pruebas | `internal/pruebas/conectorfalso` | Conector `falso` con escenarios (fallas de inicialización, bloqueo de `Ejecutar`, política informada) |

### 3.3 en detalle

- **Estados A21** por fuente: `DISPONIBLE` (método declarado ok), `NO_VALIDADO` (solo nivel base), `NO_DISPONIBLE`, `INACTIVO`. Una fuente que no sirve responde por **cortocircuito** con `FUENTE_NO_DISPONIBLE` (503) sin intentar reconectar.
- **Inicialización completa** (A20–A22) en cada arranque, recarga, reintento y operación por fuente: resolución sintáctica de `{"$secreto":…}` → `contrato.Nuevo(tipo)` → `Inicializar`. En paralelo. Un tipo sin conector o un secreto ausente es fallo de **construcción** (`NO_DISPONIBLE`, clase `construccion`, con el **nombre** de la referencia en el log).
- **Reintento programado** solo sobre `NO_DISPONIBLE`; intervalo fijo; agotado → `INACTIVO` (terminal). Política efectiva informada por el conector (**R6**); defectos del core: 5 intentos, 1 min, 10 s, factor 2.
- **A23**: el estado y el contador pertenecen a la fuente y sobreviven a la recarga; la recarga **no** reactiva fuentes `INACTIVO`; `Reactivar` (operación por fuente) restablece el contador y reinicializa desde el catálogo vigente, en cualquier estado; una fuente ausente del catálogo nuevo pierde su estado.
- **A41**: tres `FUENTE_NO_DISPONIBLE` consecutivos degradan la fuente; una falla de ejecución restablece la racha; `SATURACION` y `TIEMPO_AGOTADO` no la alteran.
- **A24**: `Instancia` con conteo de referencias (dos operaciones atómicas por petición). La retirada impide nuevas referencias sin carrera (incremento antes de leer la retirada; retirada antes de leer el conteo). Drenaje acotado al **mayor plazo del catálogo de esa generación**; vencido, se cierra igual y se emite `cierre_forzado_conector` (ERROR) con `referencias_pendientes`. Liberación en paralelo.
- **Ciclo** (`ciclo.Ciclo`): `Arrancar` (base → si no responde **o no valida**, disco → si nada, `ErrSinSnapshot`); `Recargar` en el orden de A23 (candidato → validación → inicialización de conectores → `atomic.Pointer.Swap` → liberación de la anterior en segundo plano → persistencia); `Sondear` cada 60 s (en modo degradado fuerza la reconstrucción); `Estado()` con origen, versiones, antigüedad anulada, última recarga, **último rechazo con sus violaciones** y estado por fuente.

## Criterio de terminación

| Criterio del plan | Test | Resultado |
|---|---|---|
| Catálogo con regla violada: el candidato se rechaza y el anterior sigue sirviendo | `ciclo.TestRecargaRechazadaConservaAnterior` (+ 14 casos en `snapshot.TestConstruirRechazaCandidatoInvalido`) | ✅ |
| Base apagada + archivo válido: levanta y el estado indica origen disco | `ciclo.TestArranqueDesdeDisco` (también verifica que el modo degradado termina al volver la base) | ✅ |
| Archivo truncado: se descarta por resumen | `snapshot.TestLeerDescarta/truncado`, `ciclo.TestArranqueFallaSinSnapshotUtilizable/archivo_truncado` | ✅ |
| El archivo persistido no contiene ningún secreto resuelto | `snapshot.TestArchivoSinSecretosResueltos`, `ciclo.TestArranqueDesdeBaseYPersistencia` | ✅ |
| Recarga con petición en curso: la vieja termina contra la instancia vieja | `ciclo.TestRecargaConPeticionEnCurso` (instancia 1 vs 2; la vieja se libera recién al drenar) | ✅ |

Además: estados, reintentos, agotamiento, reactivación, contador que sobrevive a la recarga, fallas consecutivas, drenaje y cierre forzado (`fuentes`, con `testing/synctest`); integración **base → snapshot** con la semilla dev y rechazo de A36.3 contra PostgreSQL real (`catalogo.TestLeerSemillaYConstruir`, `TestFuenteDespublicadaRechazaSnapshot`).

`go test -race ./...` ✅ (los de `fuentes` repetidos 20 veces sin fallas) · `make integracion` ✅.

## Supuestos (a revisar)

| Tema | Supuesto |
|---|---|
| `version_snapshot` | **Igual a `version_catalogo`**. A31 exige un entero creciente comparable entre réplicas para detectar desincronización; un contador interno por proceso no lo sería |
| Forma persistida | Se persiste el **catálogo con joins materializados** (servicios con sus parámetros y grants, fuentes con referencias sin resolver, consumidores) y el árbol se reconstruye al leer. Construir es determinista y así la lectura desde disco **revalida** lo mismo que la base |
| `**` con remanente vacío | `/proxy/erp/**` resuelve también `/proxy/erp` (remanente vacío). No está decidido |
| Recarga que falla al inicializar | No cuenta como intento de recuperación (solo los reintentos programados cuentan); un éxito sí restablece el contador (A23) |
| Tiempo máximo de verificación | Lo aplica el conector (R6). El núcleo no impone un plazo externo a `Inicializar`: un conector que no lo respete puede demorar el arranque. Es una obligación del contrato, documentada en `contrato.PoliticaFuente` |
| Fallas de conexión (A41) | La regla de tres fallas se aplica en el núcleo sobre `FUENTE_NO_DISPONIBLE`, para todo tipo de conector (A41 la enuncia en Oracle) |
| `detalle_fallo` en el estado | El endpoint administrativo expone la clase y el detalle truncado del último fallo (A21: «con fines de diagnóstico»). El detalle puede traer texto nativo; el listener administrativo no se publica (A42) |
| Eventos de proceso | `arranque` y `apagado` no están en el catálogo de A32; se agregan con los mismos campos comunes (A43 pide «evento de arranque») |
| `service_id` / `fuente_id` en logs | El identificador numérico como texto; vacío si no aplica; `sin_ruta` para ruta inexistente |

## Pendientes

- Métricas del ciclo (versión, recargas, estado por fuente) se conectan en la fase 8 mediante `Ciclo.AlActivar` / `AlRecargar`.
- El cableado en `main` (arranque, polling, apagado) entra en la fase 4 junto con los listeners.
