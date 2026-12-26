# Fase 0 · Preparación

**Estado:** ✅ terminada · 2026-09-22

## Qué se hizo

| Entregable | Archivo | Nota |
|---|---|---|
| Módulo Go | `go.mod` (`module singularity`, `go 1.26`) | R1 |
| Toolchain sin instalar Go en el host | `scripts/go.sh`, `Makefile` | Corre `golang:1.26-bookworm`; cachés en volúmenes `sing-gomod` / `sing-gocache` |
| `CLAUDE.md` | `CLAUDE.md` | Reescrito: fuente de verdad, resoluciones R1–R4, invariantes, estructura, comandos, flujo por fases |
| Configuración por entorno validada al arranque | `internal/configuracion` | Informa todos los errores juntos; el arranque falla con exit 1 |
| Dockerfile multi-stage | `Dockerfile` | build (Go+gcc, cgo) → Instant Client Basic Light → runtime Debian slim (glibc) + `libaio1`, usuario no root, volumen `/var/lib/singularity` (A39, A43) |
| Verificación de Instant Client | `cmd/verificar-oracle`, objetivo `verificacion` | Distingue `DPI-1047` (no carga) de error de red (carga) |
| Compose de desarrollo | `docker-compose.yml`, `dev.env` | PostgreSQL 17 de configuración; Oracle Free 23 en el perfil `oracle`; gateway en el perfil `gateway` con solo el puerto público publicado (A42) |
| CI | `.github/workflows/ci.yml` | Job `unitarios` (build/vet/test sin Instant Client), job `imagen` (verifica Instant Client) y job `integracion` aparte |

## Criterio de terminación

- **La imagen se construye y el binario arranca dentro del contenedor.** ✅ Verificado: con variables mínimas emite `{"level":"INFO","msg":"gateway iniciado","evento":"arranque",...}`; sin ellas sale con código 1 y lista las cuatro obligatorias ausentes.
- **Instant Client carga en la imagen de runtime.** ✅ `docker run singularity-verificacion` → `OK: Instant Client cargado; error de red esperado: ... ORA-12541`. El riesgo del plan (que Instant Client no se descargue) queda descartado en este entorno: las URLs `download.oracle.com/otn_software/linux/instantclient/instantclient-basiclite-linux{x64,-arm64}.zip` responden sin login.
- **Tamaño de imagen registrado** (reemplaza el estimado «~150 MB+» de §2.2, contrapartida de A39):

| Arquitectura | En disco | Comprimida (registro) |
|---|---|---|
| linux/arm64 | **308 MB** | **74,7 MB** |
| linux/amd64 | pendiente: se mide en el job `imagen` de CI | — |

  Casi todo el peso es Instant Client (se retiraron JDBC y OCCI del zip). El binario del gateway todavía es mínimo; el dato se vuelve a medir en la fase 9 con el binario completo.

## Supuestos (a revisar)

- **Nombres de variables de entorno** con prefijo `SING_` (ver `internal/configuracion`). Obligatorias: `SING_CATALOGO_DSN`, `SING_CREDENCIAL_ADMIN`, `SING_JWKS`, `SING_AUDIENCIA`.
- `SING_METRICAS_LIMITE_CARDINALIDAD` = 2000 por defecto. A29 exige fijarlo explícitamente pero no da un valor; 2000 es el defecto del SDK de OpenTelemetry. El valor peor caso por métrica según A30 es 120 servicios × 3 clases = 360 combinaciones, así que 2000 deja margen.
- Base Debian **bookworm** (`libaio1`). En trixie el paquete se llama `libaio1t64` y requiere un symlink; se fija bookworm para no depender de eso.
- Se inicializó un repositorio git local (no había). No se hizo ningún commit.

## Pendientes

- Medir la imagen amd64 (CI).
- `docs/decisiones.md`: el plan lo nombra así, pero el archivo existente es `docs/decisiones_arquitectura.md`. Se dejó el nombre existente y `CLAUDE.md` apunta a él.
