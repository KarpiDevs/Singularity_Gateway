#!/usr/bin/env bash
# Corre un brazo del caso de prueba ORDS y guarda los resultados en
# docs/release3/ords/<fecha>-<brazo>/.
#
#   herramientas/ords/correr.sh gateway | ords | ords_libre  [VAR=valor ...]
#
# Antes: herramientas/ords/preparar.sh (una vez). Solo corre la capa medida:
# la otra se detiene para no competir por CPU.
set -euo pipefail
RAIZ="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$RAIZ"
brazo="${1:?uso: correr.sh gateway|ords|ords_libre [VAR=valor ...]}"; shift
dc() { docker compose --profile ords --profile estres-carga "$@"; }
dir="docs/release3/ords/$(date +%Y%m%d-%H%M%S)-$brazo"
mkdir -p "$dir"

if [[ "$brazo" == gateway ]]; then
  objetivo=gateway-ords; dc stop ords >/dev/null 2>&1 || true
else
  objetivo=ords; dc stop gateway-ords >/dev/null 2>&1 || true
fi
echo "» $objetivo nuevo"
dc up -d --wait oracle-ords catalogo
dc up -d --force-recreate "$objetivo"
for _ in $(seq 1 90); do  # listo cuando responde 200 por la ruta libre o con token
  if docker run --rm --network singularity_gateway_default curlimages/curl:8.10.1 -s -o /dev/null -w '%{http_code}' \
       "$( [[ $objetivo == ords ]] && echo http://ords:8080/ords/fuente/l/clientes/1 || echo http://gateway-ords:9090/disponibilidad )" 2>/dev/null | grep -q 200; then
    break
  fi
  sleep 2
done

cid="$(docker compose --profile ords exec -T oracle-ords sqlplus -s -L fuente/fuente@//localhost/FREEPDB1 <<<$'SET PAGESIZE 0 FEEDBACK OFF\nSELECT client_id FROM user_ords_clients WHERE name = \'app-estres\';\nEXIT' | tr -d '[:space:]')"
token="$(./scripts/go.sh run ./herramientas/tokens -client_id app-estres -sub estres -vida 4h)"
cont="$(dc ps -q "$objetivo")"
{
  echo "brazo: $brazo"
  echo "inicio: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "argumentos: $*"
  echo "commit: $(git rev-parse --short HEAD)$(git diff --quiet || echo ' (con cambios sin commitear)')"
  echo "imagen: $(docker inspect -f '{{.Config.Image}} {{.Image}}' "$cont")"
  echo "recursos: $(docker inspect -f 'NanoCpus={{.HostConfig.NanoCpus}} Memory={{.HostConfig.Memory}}' "$cont")"
  echo "energía: $( (pmset -g batt 2>/dev/null || echo 'sin pmset') | head -1)"
} > "$dir/corrida.txt"

(
  echo "t,contenedor,cpu,memoria"
  while true; do
    t="$(date +%s)"
    docker stats --no-stream --format '{{.Name}},{{.CPUPerc}},{{.MemUsage}}' \
      $(docker ps -q --filter label=com.docker.compose.project=singularity_gateway) | sed "s|^|$t,|"
  done
) > "$dir/recursos.csv" 2>/dev/null &
pid_stats=$!

args=()
for kv in "$@"; do args+=(-e "$kv"); done
set +e
# CALENTAMIENTO=10,30,60,100: escalones previos en el mismo contenedor, fuera de
# la medición, para que la JVM de ORDS llegue con el JIT hecho (el gateway no lo
# necesita, pero se le aplica igual para que el protocolo sea el mismo).
if [[ -n "${CALENTAMIENTO:-}" ]]; then
  echo "calentamiento: $CALENTAMIENTO (30 s por escalón)" >> "$dir/corrida.txt"
  dc run --rm -T -e BRAZO="$brazo" -e TOKEN="$token" -e ORDS_CLIENT_ID="$cid" -e ORDS_SECRETO=estres-ords-laboratorio \
    -e ESCALONES="$CALENTAMIENTO" -e MESETA=30s \
    k6 run --quiet /scripts/comparativa_ords.js > "$dir/calentamiento.txt" 2>&1
fi
dc run --rm -T -v "$RAIZ/$dir:/salida" -e BRAZO="$brazo" -e TOKEN="$token" \
  -e ORDS_CLIENT_ID="$cid" -e ORDS_SECRETO=estres-ords-laboratorio ${args[@]+"${args[@]}"} \
  k6 run --quiet --summary-export /salida/resumen.json --out csv=/salida/k6.csv.gz \
  /scripts/comparativa_ords.js 2>&1 | tee "$dir/k6.txt"
rc=${PIPESTATUS[0]}
set -e
kill "$pid_stats" 2>/dev/null || true; wait "$pid_stats" 2>/dev/null || true
echo "fin: $(date -u +%Y-%m-%dT%H:%M:%SZ) · k6 salió con $rc" >> "$dir/corrida.txt"
docker inspect -f 'estado={{.State.Status}} oom={{.State.OOMKilled}} reinicios={{.RestartCount}}' "$cont" | tee -a "$dir/corrida.txt"
[[ "$brazo" == gateway ]] && docker logs "$cont" 2>&1 | gzip > "$dir/gateway.log.gz"
echo "resultados en $dir"
