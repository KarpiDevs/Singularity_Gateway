#!/usr/bin/env bash
# Tanda para el libro final: capacidad con la cuota de una réplica de api-helios
# (1,5 CPU) y repetición, con el código posterior a R15–R18, de los perfiles que
# se habían corrido antes de las correcciones (2 CPU). Una corrida fallida no
# detiene la tanda: cada una deja su resultado y su estado en su carpeta.
#
#   caffeinate -dims herramientas/estres/tanda_libro.sh
RAIZ="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$RAIZ"
paso() { echo; echo "════ $(date '+%H:%M:%S') · $*"; }

# Misma imagen, construida con el código actual, para todas las corridas.
paso "imagen"
docker compose --profile estres build gateway-estres || exit 1

paso "incremental · 1,5 CPU (una réplica de api-helios)"
GATEWAY_CPUS=1.5 herramientas/estres/correr.sh incremental ESCALONES=100,200,400,600,800,1000,1300,1600,2000,2500

export GATEWAY_CPUS=2
paso "incremental · 2 CPU";      herramientas/estres/correr.sh incremental
paso "sostenida 600 rps · 30 min"; herramientas/estres/correr.sh sostenida TASA=600 DURACION=30m
paso picos;                      herramientas/estres/correr.sh picos
paso ruptura;                    herramientas/estres/correr.sh ruptura
paso saturacion;                 herramientas/estres/correr.sh saturacion
paso "fin de la tanda"
