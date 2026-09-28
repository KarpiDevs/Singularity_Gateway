GO := ./scripts/go.sh

.PHONY: build test integracion imagen verificar-imagen dev-up dev-down

build:
	$(GO) build ./... && $(GO) vet ./...

test:
	$(GO) test -race ./...

integracion:
	docker build -q --target pruebas -t singularity-pruebas . >/dev/null
	SING_GO_IMAGE=singularity-pruebas SING_DOCKER_SOCKET=1 $(GO) test -tags integracion -race -timeout 30m ./...

imagen:
	docker build -t singularity-gateway:dev .
	@docker image inspect singularity-gateway:dev --format 'tamaño comprimido: {{.Size}} bytes ({{.Architecture}})'
	@docker images singularity-gateway:dev --format 'tamaño en disco: {{.Size}}'

verificar-imagen:
	docker build --target verificacion -t singularity-verificacion .
	docker run --rm singularity-verificacion

dev-up:
	docker compose up -d --wait

dev-down:
	docker compose down
