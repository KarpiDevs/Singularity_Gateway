#!/usr/bin/env bash
# Tanda completa de Release 3: seguridad (2.3.5) y los perfiles de estrés
# (2.3.6) en secuencia. Una corrida fallida no detiene la tanda: cada una deja
# su resultado y su estado en su carpeta.
#
#   herramientas/estres/tanda.sh            # TASA_SOSTENIDA=600 por defecto
RAIZ="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$RAIZ"
paso() { echo; echo "════ $(date '+%H:%M:%S') · $*"; }

paso seguridad
herramientas/seguridad/verificar.sh
docker compose --profile seguridad stop gateway-seguridad cliente-seguridad >/dev/null 2>&1

paso "sostenida ${TASA_SOSTENIDA:-600} rps"
herramientas/estres/correr.sh sostenida TASA="${TASA_SOSTENIDA:-600}" DURACION=30m
paso picos;       herramientas/estres/correr.sh picos
paso ruptura;     herramientas/estres/correr.sh ruptura
paso saturacion;  herramientas/estres/correr.sh saturacion
paso aislamiento; herramientas/estres/correr.sh aislamiento CAIDA_EN=180 VUELTA_EN=360
for mb in 1 5 9.5; do
  paso "memoria $mb MB"; herramientas/estres/correr.sh memoria TAMANO_MB="$mb"
done
paso "fin de la tanda"
