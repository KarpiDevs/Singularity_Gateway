# syntax=docker/dockerfile:1
# Imagen multi-stage (A39): build con Go + gcc (cgo, godror); runtime con
# base glibc (Debian slim) + Oracle Instant Client Basic Light.
# No sirven scratch, distroless/static ni Alpine (musl).

# Versiones fijadas (reproducibilidad de la imagen medida en Release 3).
# Los digests son los del índice multiplataforma; al actualizarlos, repetir la
# regresión (`make test`, `make integracion`, govulncheck).
ARG GO_IMAGE=golang:1.26.12-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0
ARG DEBIAN_IMAGE=debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
ARG IC_VERSION=23.26.1.0.0
ARG IC_DIR=2326100

# --- build ------------------------------------------------------------------
FROM ${GO_IMAGE} AS build
WORKDIR /src
ENV CGO_ENABLED=1
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway && \
    go build -trimpath -ldflags="-s -w" -o /out/verificar-oracle ./cmd/verificar-oracle && \
    go build -trimpath -ldflags="-s -w" -o /out/migrar ./cmd/migrar && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/abm ./cmd/abm

# --- Instant Client -----------------------------------------------------------
FROM ${DEBIAN_IMAGE} AS instantclient
ARG TARGETARCH
ARG IC_VERSION
ARG IC_DIR
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl unzip && \
    rm -rf /var/lib/apt/lists/*
RUN set -eux; \
    case "${TARGETARCH}" in \
      amd64) arq=x64 ;; \
      arm64) arq=arm64 ;; \
      *) echo "arquitectura no soportada: ${TARGETARCH}"; exit 1 ;; \
    esac; \
    curl -fsSL -o /tmp/ic.zip "https://download.oracle.com/otn_software/linux/instantclient/${IC_DIR}/instantclient-basiclite-linux.${arq}-${IC_VERSION}.zip"; \
    mkdir -p /opt/oracle; unzip -q /tmp/ic.zip -d /opt/oracle; rm /tmp/ic.zip; \
    mv /opt/oracle/instantclient_* /opt/oracle/instantclient; \
    rm -rf /opt/oracle/instantclient/*jdbc* /opt/oracle/instantclient/*occi* /opt/oracle/instantclient/*.jar

# --- imagen de pruebas de integración: Go + Instant Client (no se publica) ---
FROM ${GO_IMAGE} AS pruebas
RUN apt-get update && apt-get install -y --no-install-recommends libaio1 && rm -rf /var/lib/apt/lists/*
COPY --from=instantclient /opt/oracle/instantclient /opt/oracle/instantclient
ENV LD_LIBRARY_PATH=/opt/oracle/instantclient

# --- runtime base -------------------------------------------------------------
FROM ${DEBIAN_IMAGE} AS runtime
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libaio1 && \
    rm -rf /var/lib/apt/lists/*
COPY --from=instantclient /opt/oracle/instantclient /opt/oracle/instantclient
ENV LD_LIBRARY_PATH=/opt/oracle/instantclient
# A43 §6: el snapshot persistido vive en un volumen que sobrevive al contenedor.
RUN useradd --system --uid 10001 --home-dir /nonexistent --shell /usr/sbin/nologin singularity && \
    mkdir -p /var/lib/singularity && chown singularity /var/lib/singularity
VOLUME ["/var/lib/singularity"]
USER singularity

# --- verificación de Instant Client (fase 0, CI) ------------------------------
FROM runtime AS verificacion
COPY --from=build /out/verificar-oracle /usr/local/bin/verificar-oracle
ENTRYPOINT ["/usr/local/bin/verificar-oracle"]

# --- ABM: administración del catálogo. No habla con Oracle: sin Instant Client ---
FROM ${DEBIAN_IMAGE} AS abm
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/* && \
    useradd --system --uid 10001 --home-dir /nonexistent --shell /usr/sbin/nologin singularity
COPY --from=build /out/abm /usr/local/bin/abm
COPY --from=build /out/migrar /usr/local/bin/migrar
USER singularity
EXPOSE 8090
ENTRYPOINT ["/usr/local/bin/abm"]

# --- imagen del gateway (objetivo por defecto) --------------------------------
FROM runtime AS gateway
COPY --from=build /out/gateway /usr/local/bin/gateway
# A44 §3: el mismo artefacto aplica el esquema y las semillas.
COPY --from=build /out/migrar /usr/local/bin/migrar
# A42: dos listeners; el despliegue publica solo el público.
EXPOSE 8080 9090
ENTRYPOINT ["/usr/local/bin/gateway"]
