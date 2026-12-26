# Fase 1 · Esquema de configuración y migraciones

**Estado:** ✅ terminada · 2026-09-22
**Decisiones:** A14, A21, A34, A35, A40, A41, A42, A43, A44 (+ §6, Bloque A, A11, A31, A37)

## Qué se hizo

| Entregable | Archivo |
|---|---|
| Tablas, `CHECK` por dominio acotado, auditoría | `migraciones/esquema/0001_tablas.sql` |
| Triggers de A44 §2 y derivación del patrón | `migraciones/esquema/0002_validaciones.sql` |
| Semilla de desarrollo | `migraciones/semillas/dev/0001_catalogo_dev.sql` |
| Embebido de los scripts | `migraciones/migraciones.go` |
| Runner de migraciones propio (R2) | `internal/catalogo/migrar.go`, `cmd/migrar` (también en la imagen) |
| PostgreSQL efímero para tests | `internal/pruebas/pgprueba` (testcontainers, tag `integracion`) |
| Tests | `internal/catalogo/migrar_integracion_test.go` |

### Runner

- Conjuntos: `esquema` y, opcional, `semillas/<entorno>`; orden por nombre de archivo; una transacción por script; registro en `sing_migraciones` con sha256.
- Reaplicar es idempotente. Si un script ya aplicado cambió de contenido, falla: los scripts aplicados no se editan, se agrega uno nuevo.
- `pg_advisory_lock` serializa corridas concurrentes.

### Tabla de A44 §2 → dónde quedó

| Regla | Implementación |
|---|---|
| Ambigüedad de patrones | `uq_servicio_ruta` único sobre `(metodo, patron_normalizado)` |
| Derivación del patrón normalizado | Trigger `tr_servicios_patron` → `sing_normalizar_patron()` |
| Vocabulario cerrado de `CONTEXTO` | `CHECK ck_param_contexto` |
| A lo sumo un `BODY`, tipo JSON, origen nominal nulo | `CHECK ck_param_nombre_origen`, `ck_param_cuerpo_json` y trigger de validación |
| Convertibilidad del valor por defecto | **No expresable en la base** → fase 3 |
| Wildcard solo con constantes (y solo http, último segmento, único) | Trigger de validación + `sing_normalizar_patron()` |
| Identificador de operación Oracle | Trigger: `^[A-Za-z][A-Za-z0-9_$#]{0,127}(\.[A-Za-z][A-Za-z0-9_$#]{0,127}){0,2}$` |
| Forma de retorno según tipo de fuente | Trigger: obligatoria en `oracle`, nula en el resto |
| Publicación con fuente no publicada | Trigger (al publicar el servicio) |
| `destino_parametro` según tipo (§6) | Trigger: `PARAM_DB` ↔ `oracle`/`postgres`; el resto ↔ `http` |
| `version` entera y creciente (A31) | `CHECK` + trigger `tr_version_monotona`; una sola fila (`CHECK id = 1`) |

Los triggers de validación son `CONSTRAINT TRIGGER ... DEFERRABLE INITIALLY DEFERRED`: un servicio y sus parámetros pueden darse de alta en una transacción y se validan juntos al confirmar. Fuera de una transacción explícita, cada sentencia se valida al terminar.

### Reglas que pasan a la fase 3 (no expresables o no bloqueadas en la base)

1. **Convertibilidad de `valor_defecto`** al `tipo_dato` (A40, A44): depende de la lógica de conversión del núcleo.
2. **Detección de ambigüedad** como defensa secundaria (Bloque A): la base ya la impide, pero el snapshot la revalida ante un catálogo restaurado sin triggers.
3. **Servicio publicado sobre fuente despublicada** (A36 condición 3): la base impide *publicar* el servicio, pero no bloquea *despublicar* la fuente, porque A36 decide la cascada y está diferida con el ABM. El snapshot rechaza ese estado.
4. **`tipo_fuente` sin conector registrado**: no se enumera en la base (ver supuestos). La fuente queda `NO_DISPONIBLE` al inicializar (A21).

## Criterio de terminación

- **Migraciones aplicadas sobre base vacía e idempotentes al reaplicarse:** ✅ `TestMigrarBaseVaciaEIdempotente` (la segunda corrida no aplica nada; `version` = 1 después de la semilla).
- **Cada trigger tiene un test que intenta la inserción inválida y comprueba el rechazo:** ✅ `TestTriggersRechazanCatalogoInvalido`, 30 casos, cada uno con el SQLSTATE esperado (`23514` o `23505`) y la regla que cubre.
- **Documentado qué regla de A44 no resultó expresable:** ✅ sección anterior.
- Además: `TestPatronNormalizado`, `TestAltaTransaccionalDeServicio`, `TestMigrarRechazaScriptEditado`.

Resultado: `make integracion` → `ok singularity/internal/catalogo` (35 PASS).

## Supuestos (R3 — a revisar, no hay DER)

| Elemento | Supuesto | Por qué |
|---|---|---|
| Nombre `sing_servicios` | Tabla de servicios | El documento nombra las demás tablas pero no esta |
| Campos de auditoría | `creado_en`, `creado_por`, `modificado_en`, `modificado_por` en todas las tablas del catálogo; `modificado_*` por trigger | El plan los pide sin definirlos |
| Claves | Identidades `bigint` (`id_fuente`, `id_servicio`, `id_parametro`, `id_cliente`) | — |
| Clave de parámetros | PK sustituta `id_parametro` + `uq_param_origen` **único parcial** sobre `(id_servicio, origen_parametro, nombre_origen) WHERE nombre_origen IS NOT NULL` | §6 pone `nombre_origen` en la PK, pero A44 exige `nombre_origen` nulo en `BODY`, y una columna de PK no admite nulos. El plan resuelve el conflicto con el índice parcial. **Señalo la tensión entre §6 y A44**; la resolución es la del plan |
| `uq_param_destino` | `(id_servicio, destino_parametro, nombre_destino)` | En HTTP un mismo nombre puede ir a query y a cabecera |
| `orden` en parámetros | Columna `smallint` | A40 informa «el primer parámetro que falla, en el orden declarado»: hace falta un orden explícito |
| `tipo_fuente` | Sin lista cerrada; `CHECK` de formato `^[a-z][a-z0-9_]*$` | Una lista cerrada obligaría a migrar el esquema para sumar un conector, contra A8 y la prueba de extensibilidad |
| `metodo` | `GET`, `POST`, `PUT`, `PATCH`, `DELETE` | No hay decisión; `HEAD`/`OPTIONS` quedan fuera (CORS diferido) |
| Normalización de ruta | Literales en minúscula (sin distinguir mayúsculas); barra final eliminada; `{var}` → `{}`; `**` solo como segmento final; caracteres de literal: no reservados + sub-delims + `:@` | Bloque A dice «normalización previa: trailing slash y sensibilidad a mayúsculas» sin fijar el sentido. Los **valores** de variables se entregan tal como llegan |
| `plazo_ms` | Nulo = 60 s; techo 60 000 ms | El último bucket de A30 y la ventana de A24 se cierran en 60 s; un plazo mayor rompería ambos |
| `cuerpo_max_bytes` | Opcional por servicio, `> 0` | A42. El global de 10 MB se aplica antes de resolver la ruta, así que el límite por servicio solo puede ser **menor** en la práctica (se precisa en la fase 4) |
| `habilitado` | En `sing_clientes` y en `sing_clientes_servicios` | A25 (consumidor deshabilitado → 403) y A10 (grant deshabilitado) |
| Unicidad de consumidor | `(emisor, claim_identificador, claim_valor)` | A25 indexa por `(emisor, valor)`; como `claim_identificador` es por fila, se incluye |
| `accion_ausente` | **No se creó** | Solo aparece en el plan (fase 6). A40 y A35 ya definen la conducta ante un parámetro ausente. Si se quiere una columna, hace falta una decisión |
| Marca de cascada (A36 🟡) | No se creó | Recomendación sin confirmar |

## Pendientes y preguntas

- ¿Se confirma la clave de parámetros con índice parcial (tensión §6 ↔ A44)?
- ¿Se confirma la interpretación de la normalización de ruta (literales sin distinguir mayúsculas)?
- La regla §6 de `destino_parametro` no contempla fuentes `llm`: con la regla literal, un servicio LLM no puede declarar parámetros. Se revisa en Release 3.
