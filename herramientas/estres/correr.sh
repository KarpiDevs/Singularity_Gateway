#!/usr/bin/env bash
# Ejecuta un perfil de estrés (2.3.6) y guarda todo lo necesario para el
# informe en docs/release3/estres/corridas/<fecha>-<perfil>/.
#
#   herramientas/estres/preparar.sh                 # una vez
#   herramientas/estres/correr.sh incremental
#   herramientas/estres/correr.sh sostenida TASA=400 DURACION=30m
#   herramientas/estres/correr.sh aislamiento CAIDA_EN=180 VUELTA_EN=360
#   herramientas/estres/correr.sh memoria TAMANO_MB=5
#
# Cada corrida arranca un proceso nuevo del gateway: la carga sostenida mide
# degradación acumulada, y no debe heredar la de una corrida anterior.
set -euo pipefail
RAIZ="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$RAIZ"
perfil="${1:?uso: correr.sh <perfil> [VAR=valor ...]}"
shift
[[ -f "herramientas/estres/k6/$perfil.js" ]] || { echo "perfil desconocido: $perfil" >&2; exit 2; }

nombre="$(date +%Y%m%d-%H%M%S)-$perfil"
dir="docs/release3/estres/corridas/$nombre"
mkdir -p "$dir"
dc() { docker compose --profile estres --profile estres-carga "$@"; }
admin() { dc exec -T muestreo curl -s -m 3 "http://gateway-estres:9090$1"; }

CAIDA_EN=180
VUELTA_EN=360
args_k6=()
for kv in "$@"; do
  case "$kv" in
    CAIDA_EN=*) CAIDA_EN="${kv#*=}" ;;
    VUELTA_EN=*) VUELTA_EN="${kv#*=}" ;;
    *=*) args_k6+=(-e "$kv") ;;
    *) echo "argumento inválido: $kv" >&2; exit 2 ;;
  esac
done

echo "» gateway nuevo"
dc up -d --wait catalogo oracle upstream
dc up -d --force-recreate gateway-estres
dc up -d --force-recreate muestreo
for _ in $(seq 1 60); do
  # Todas las fuentes DISPONIBLE antes de empezar (A20): si no, la corrida mide el arranque.
  if admin /estado | jq -e '[.. | objects | select(has("estado") and has("fuente_id")) | .estado] | length > 0 and all(. == "DISPONIBLE")' >/dev/null 2>&1; then
    break
  fi
  sleep 2
done
admin /estado > "$dir/estado_inicial.json"
jq -e '[.. | objects | select(has("estado") and has("fuente_id")) | .estado] | all(. == "DISPONIBLE")' "$dir/estado_inicial.json" >/dev/null \
  || { echo "las fuentes no quedaron DISPONIBLE; ver $dir/estado_inicial.json" >&2; exit 1; }

gw="$(dc ps -q gateway-estres)"
token="$(./scripts/go.sh run ./herramientas/tokens -client_id app-estres -sub estres -vida 4h)"
inicio="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

{
  echo "perfil: $perfil"
  echo "inicio: $inicio"
  echo "argumentos: $*"
  echo "commit: $(git rev-parse --short HEAD)$(git diff --quiet || echo ' (con cambios sin commitear)')"
  echo "imagen: $(docker inspect -f '{{.Image}}' "$gw")"
  echo "recursos gateway: $(docker inspect -f 'NanoCpus={{.HostConfig.NanoCpus}} Memory={{.HostConfig.Memory}}' "$gw")"
  echo "entorno gateway: $(docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$gw" | grep -E '^SING_(TRAZAS_PROPORCION|CUERPO_MAX_BYTES|CUERPOS_EN_VUELO_MAX_BYTES)=' | tr '\n' ' ')"
  echo "energía: $( (pmset -g batt 2>/dev/null || echo 'sin pmset') | tr '\n\t' '  ')"
  echo "docker: $(docker info --format '{{.NCPU}} CPU, {{.MemTotal}} bytes, {{.OperatingSystem}}')"
} > "$dir/corrida.txt"

# Recursos de todos los contenedores del laboratorio, k6 incluido (2.3.6: utilización
# de recursos). Por etiqueta: `compose ps` no lista los contenedores de `compose run`.
(
  echo "t,contenedor,cpu,memoria,red,bloques,pids"
  while true; do
    t="$(date +%s)"
    docker stats --no-stream --format '{{.Name}},{{.CPUPerc}},{{.MemUsage}},{{.NetIO}},{{.BlockIO}},{{.PIDs}}' \
      $(docker ps -q --filter label=com.docker.compose.project=singularity_gateway) | sed "s|^|$t,|"
  done
) > "$dir/recursos.csv" 2>/dev/null &
pid_stats=$!

pid_caida=""
if [[ "$perfil" == "aislamiento" ]]; then
  (
    sleep "$CAIDA_EN"; echo "$(date +%s) oracle detenido" >> "$dir/eventos.txt"; dc stop oracle >/dev/null 2>&1
    sleep "$((VUELTA_EN - CAIDA_EN))"; echo "$(date +%s) oracle iniciado" >> "$dir/eventos.txt"; dc start oracle >/dev/null 2>&1
  ) &
  pid_caida=$!
fi

echo "» k6 $perfil ${args_k6[*]:-}"
set +e
dc run --rm -T -e TOKEN="$token" ${args_k6[@]+"${args_k6[@]}"} k6 run --quiet \
  --summary-export "/resultados/$nombre/resumen.json" \
  --out "csv=/resultados/$nombre/k6.csv.gz" \
  "/scripts/$perfil.js" 2>&1 | tee "$dir/k6.txt"
rc_k6=${PIPESTATUS[0]}
set -e
echo "fin: $(date -u +%Y-%m-%dT%H:%M:%SZ) · k6 salió con $rc_k6" >> "$dir/corrida.txt"

[[ -n "$pid_caida" ]] && wait "$pid_caida" || true
sleep 6 # último muestreo de /metricas
kill "$pid_stats" 2>/dev/null || true
wait "$pid_stats" 2>/dev/null || true

docker inspect -f 'estado={{.State.Status}} oom={{.State.OOMKilled}} salida={{.State.ExitCode}} reinicios={{.RestartCount}}' "$gw" \
  | tee -a "$dir/corrida.txt"
admin /estado > "$dir/estado_final.json" 2>/dev/null || echo '{"error":"gateway sin respuesta"}' > "$dir/estado_final.json"
dc logs --no-log-prefix muestreo > "$dir/metricas.txt"
docker logs --since "$inicio" "$gw" > "$dir/gateway.log" 2>&1

# Percentiles exactos desde peticion_completada (A29); valida la corrida (A31, A32).
esperadas="$(jq '.metrics.http_reqs.count // 0' "$dir/resumen.json" 2>/dev/null || echo 0)"
./scripts/go.sh run ./herramientas/percentiles -esperadas "$esperadas" < "$dir/gateway.log" > "$dir/percentiles.txt" 2>&1 || true
# Evolución por ventana de 10 s, total y por fuente.
./scripts/go.sh run ./herramientas/estres/ventanas < "$dir/gateway.log" > "$dir/ventanas.csv" || true
./scripts/go.sh run ./herramientas/estres/ventanas -por-fuente < "$dir/gateway.log" > "$dir/ventanas_fuente.csv" || true
gzip -f "$dir/gateway.log" "$dir/metricas.txt"
cat "$dir/percentiles.txt"
echo "resultados en $dir"
