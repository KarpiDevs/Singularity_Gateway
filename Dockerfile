# syntax=docker/dockerfile:1
# Imagen multi-stage (A39): build con Go + gcc (cgo, godror); runtime con
# base glibc (Debian slim) + Oracle Instant Client Basic Light.
# No sirven scratch, distroless/static ni Alpine (musl).

ARG GO_VERSION=1.26
ARG DEBIAN_VERSION=bookworm

# --- build ------------------------------------------------------------------
FROM golang:${GO_VERSION}-${DEBIAN_VERSION} AS build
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
FROM debian:${DEBIAN_VERSION}-slim AS instantclient
ARG TARGETARCH
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl unzip && \
    rm -rf /var/lib/apt/lists/*
RUN set -eux; \
    case "${TARGETARCH}" in \
      amd64) zip=instantclient-basiclite-linuxx64.zip ;; \
      arm64) zip=instantclient-basiclite-linux-arm64.zip ;; \
      *) echo "arquitectura no soportada: ${TARGETARCH}"; exit 1 ;; \
    esac; \
    curl -fsSL -o /tmp/ic.zip "https://download.oracle.com/otn_software/linux/instantclient/${zip}"; \
    mkdir -p /opt/oracle; unzip -q /tmp/ic.zip -d /opt/oracle; rm /tmp/ic.zip; \
    mv /opt/oracle/instantclient_* /opt/oracle/instantclient; \
    rm -rf /opt/oracle/instantclient/*jdbc* /opt/oracle/instantclient/*occi* /opt/oracle/instantclient/*.jar

# --- imagen de pruebas de integración: Go + Instant Client (no se publica) ---
FROM golang:${GO_VERSION}-${DEBIAN_VERSION} AS pruebas
RUN apt-get update && apt-get install -y --no-install-recommends libaio1 && rm -rf /var/lib/apt/lists/*
COPY --from=instantclient /opt/oracle/instantclient /opt/oracle/instantclient
ENV LD_LIBRARY_PATH=/opt/oracle/instantclient

# --- runtime base -------------------------------------------------------------
FROM debian:${DEBIAN_VERSION}-slim AS runtime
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
FROM debian:${DEBIAN_VERSION}-slim AS abm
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
