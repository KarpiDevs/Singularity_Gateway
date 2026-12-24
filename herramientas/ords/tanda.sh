#!/usr/bin/env bash
# Tanda del caso de prueba ORDS: los tres brazos, uno por vez, con la misma
# carga (escalones 100–1600 rps, 60 s cada uno; el primero es calentamiento).
#
#   caffeinate -dims herramientas/ords/tanda.sh
RAIZ="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$RAIZ"
for brazo in gateway ords ords_libre; do
  echo; echo "════ $(date '+%H:%M:%S') · $brazo"
  herramientas/ords/correr.sh "$brazo"
done
echo "════ $(date '+%H:%M:%S') · fin"
