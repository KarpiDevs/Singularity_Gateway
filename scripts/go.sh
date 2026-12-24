#!/usr/bin/env bash
# Ejecuta el toolchain de Go dentro del contenedor golang (Go no está instalado en el host).
# Los cachés de módulos y de compilación persisten en volúmenes de Docker.
set -euo pipefail
IMAGEN="${SING_GO_IMAGE:-golang:1.26.12-bookworm}"
RAIZ="$(cd "$(dirname "$0")/.." && pwd)"
args=(--rm -i
  -v "$RAIZ":/src -w /src
  -v sing-gomod:/go/pkg/mod
  -v sing-gocache:/root/.cache/go-build
  -e CGO_ENABLED=1)
# Los tests de integración levantan contenedores: exponen el socket de Docker.
if [[ "${SING_DOCKER_SOCKET:-0}" == "1" ]]; then
  args+=(-v /var/run/docker.sock:/var/run/docker.sock -e TESTCONTAINERS_HOST_OVERRIDE=host.docker.internal --add-host=host.docker.internal:host-gateway)
fi
[[ -n "${GOFLAGS:-}" ]] && args+=(-e GOFLAGS)
exec docker run "${args[@]}" "$IMAGEN" go "$@"
