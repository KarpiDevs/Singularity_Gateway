#!/usr/bin/env bash
# Verificación de seguridad de Release 3 (2.3.5) de caja negra: la imagen del
# gateway contra Oracle, PostgreSQL y un upstream HTTP reales. Complementa los
# tests de unidad e integración; acá nada se simula.
#
#   herramientas/seguridad/verificar.sh
#
# Resultado: docs/release3/seguridad/<fecha>/resultados.tsv (un caso por fila)
# y la evidencia cruda (respuestas, log del gateway, snapshot en disco).
set -o pipefail # sin -u: bash 3.2 (macOS) trata un arreglo vacío como no definido
RAIZ="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$RAIZ"
dc() { docker compose --profile seguridad "$@"; }
dir="docs/release3/seguridad/$(date +%Y%m%d-%H%M%S)"
mkdir -p "$dir/respuestas"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Valores de docker-compose.yml (gateway-seguridad). Se buscan en todo lo que el gateway expone o escribe.
SECRETOS=(adm-c4e1-SEG-9d07 Ora_7b31_SEG_e2f8 pg_5ac9_SEG_0d6e)

# ---------------------------------------------------------------- preparación
echo "» fuentes y catálogo seguridad"
dc up -d --wait catalogo oracle upstream >/dev/null 2>&1
psql() { dc exec -T catalogo psql -v ON_ERROR_STOP=1 -q -U singularity "$@"; }
for base in fuente_demo catalogo_seguridad; do
  [[ -n "$(psql -d catalogo -tAc "SELECT 1 FROM pg_database WHERE datname = '$base'")" ]] || psql -d catalogo -c "CREATE DATABASE $base"
done
psql -d fuente_demo < internal/pruebas/pgprueba/fuente_demo.sql 2>/dev/null
psql -d fuente_demo <<'SQL'
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'seg_lector') THEN
    CREATE ROLE seg_lector LOGIN PASSWORD 'pg_5ac9_SEG_0d6e';
  END IF;
END $$;
GRANT USAGE ON SCHEMA fuente TO seg_lector;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA fuente TO seg_lector;
SQL
{
  echo "WHENEVER SQLERROR EXIT FAILURE"
  echo "SET FEEDBACK OFF"
  echo "ALTER SESSION SET CURRENT_SCHEMA = FUENTE;"
  cat internal/pruebas/oraprueba/pkg_demo.sql
  cat <<'SQL'
DECLARE n NUMBER;
BEGIN
  SELECT COUNT(*) INTO n FROM dba_users WHERE username = 'SEG';
  IF n = 0 THEN EXECUTE IMMEDIATE 'CREATE USER SEG IDENTIFIED BY "Ora_7b31_SEG_e2f8"'; END IF;
  EXECUTE IMMEDIATE 'GRANT CREATE SESSION TO SEG';
  EXECUTE IMMEDIATE 'GRANT EXECUTE ON FUENTE.PKG_DEMO TO SEG';
END;
/
EXIT
SQL
} | dc exec -T oracle sqlplus -s -L system/singularity@//localhost/FREEPDB1 >"$tmp/sqlplus" 2>&1 \
  || { cat "$tmp/sqlplus"; echo "falló la preparación de Oracle" >&2; exit 1; }
dc build -q gateway-seguridad
dc run --rm --no-deps --entrypoint migrar gateway-seguridad \
  -dsn "postgres://singularity:singularity@catalogo:5432/catalogo_seguridad?sslmode=disable" -semillas seguridad >/dev/null

# Restos de una verificación interrumpida (caso CR7).
psql -d catalogo_seguridad -c "DELETE FROM sing_fuentes_servicios WHERE nombre = 'seg-intrusa'" >/dev/null

echo "» gateway nuevo"
dc up -d --force-recreate gateway-seguridad cliente-seguridad >/dev/null 2>&1
gw="$(dc ps -q gateway-seguridad)"
cli() { dc exec -T cliente-seguridad "$@"; }
for _ in $(seq 1 60); do
  cli curl -s -m 3 http://gateway-seguridad:9090/estado > "$tmp/estado" 2>/dev/null
  jq -e '[.fuentes[].estado] | length > 0 and all(. == "DISPONIBLE")' "$tmp/estado" >/dev/null 2>&1 && break
  sleep 2
done
cp "$tmp/estado" "$dir/estado.json"
jq -e '[.fuentes[].estado] | all(. == "DISPONIBLE")' "$tmp/estado" >/dev/null \
  || { echo "las fuentes no quedaron DISPONIBLE; ver $dir/estado.json" >&2; exit 1; }

token() { ./scripts/go.sh run ./herramientas/tokens -client_id "$1" -sub "usuario-$1" "${@:2}"; }
T_OK="$(token app-seguridad)"
T_SIN="$(token app-sin-permisos)"
T_ABUSO="$(token app-abusador)"
T_VICTIMA="$(token app-victima)"

# ---------------------------------------------------------------- helpers
P=http://gateway-seguridad:8080
A=http://gateway-seguridad:9090
n=0
fallas=0
printf "id\tpunto\tdecision\tcaso\tesperado\tobtenido\tresultado\n" > "$dir/resultados.tsv"

# pedir <id> <curl args...>: deja ESTADO, CUERPO y CABECERAS; guarda la respuesta como evidencia.
pedir() {
  local id="$1"; shift
  CUERPO="$(cli curl -s -m 30 -D /dev/stderr "$@" 2>"$tmp/cab"; true)"
  CABECERAS="$(tr -d '\r' < "$tmp/cab")"
  ESTADO="$(head -1 <<<"$CABECERAS" | awk '{print $2}')"
  { echo "$ curl $*" | sed -E 's/(Bearer )[A-Za-z0-9._-]+/\1<token>/g'; echo "$CABECERAS"; echo "$CUERPO"; } > "$dir/respuestas/${id//\//_}.txt"
}

# caso <id> <punto> <decisión> <descripción> <esperado> <obtenido> <condición: 0 = cumple>
caso() {
  local r="✓"
  if [[ "$7" != 0 ]]; then r="✗"; fallas=$((fallas + 1)); fi
  n=$((n + 1))
  printf "%s\t%s\t%s\t%s\t%s\t%s\t%s\n" "$1" "$2" "$3" "$4" "$5" "$6" "$r" >> "$dir/resultados.tsv"
  printf "%s %-6s %s (esperado %s, obtenido %s)\n" "$r" "$1" "$4" "$5" "$6"
}
es() { [[ "$1" == "$2" ]] && echo 0 || echo 1; }
no_contiene() { grep -qiE -- "$2" <<<"$1" && echo 1 || echo 0; }

RUTAS=("GET $P/s/ora/clientes/1" "POST $P/s/ora/clientes" "GET $P/s/ora/quinientos" "GET $P/s/ora/cuota/1"
       "GET $P/s/pg/clientes/1" "GET $P/s/http/")
# con_metodo <id> <método> <url> <args...>: agrega un cuerpo válido si es POST.
con_metodo() {
  local id="$1" m="$2" u="$3"; shift 3
  if [[ "$m" == POST ]]; then
    pedir "$id" -X POST "$u" -H 'Content-Type: application/json' --data-raw '{"a":1}' "$@"
  else
    pedir "$id" "$u" "$@"
  fi
}

# ---------------------------------------------------------------- 1. autenticación y autorización
echo "» autenticación y autorización"
i=0
for r in "${RUTAS[@]}"; do
  i=$((i + 1)); m="${r%% *}"; u="${r#* }"
  con_metodo "AU1.$i" "$m" "$u"
  caso "AU1.$i" "Autenticación" "A10" "sin credencial: $m ${u#$P}" 401 "$ESTADO" "$(es "$ESTADO" 401)"
done
for c in none hs256-con-publica kid-desconocido vencido aud-ajeno sin-exp; do
  adverso="$(./scripts/go.sh run ./herramientas/tokens -client_id app-seguridad -caso "$c")"
  pedir "AU2.$c" "$P/s/ora/clientes/1" -H "Authorization: Bearer $adverso"
  caso "AU2.$c" "Autenticación" "A12, A25" "token adverso: $c" 401 "$ESTADO" "$(es "$ESTADO" 401)"
done
pedir AU2.basura "$P/s/ora/clientes/1" -H "Authorization: Bearer no.es.jwt"
caso AU2.basura "Autenticación" "A10" "token mal formado" 401 "$ESTADO" "$(es "$ESTADO" 401)"
pedir AU2.esquema "$P/s/ora/clientes/1" -H "Authorization: Basic $T_OK"
caso AU2.esquema "Autenticación" "A10" "esquema distinto de Bearer" 401 "$ESTADO" "$(es "$ESTADO" 401)"
i=0
for r in "${RUTAS[@]}"; do
  i=$((i + 1)); m="${r%% *}"; u="${r#* }"
  con_metodo "AU3.$i" "$m" "$u" -H "Authorization: Bearer $T_SIN"
  caso "AU3.$i" "Autorización" "A11" "consumidor sin grants: $m ${u#$P}" 403 "$ESTADO" "$(es "$ESTADO" 403)"
done
pedir AU4 "$P/s/ora/clientes/1" -H "Authorization: Bearer $T_VICTIMA"
caso AU4 "Autorización" "A11" "consumidor fuera de su alcance (grant solo sobre otro servicio)" 403 "$ESTADO" "$(es "$ESTADO" 403)"
pedir AU5 "$P/s/ora/clientes/1" -H "Authorization: Bearer $T_OK"
caso AU5 "Autorización" "A11" "control: consumidor autorizado" 200 "$ESTADO" "$(es "$ESTADO" 200)"

# ---------------------------------------------------------------- 2. validación de parámetros e inyección
echo "» validación de parámetros e inyección"
ok=(-H "Authorization: Bearer $T_OK")
inyeccion() { # <id> <ruta base> <valor> <campo jq del eco>
  local codificado; codificado="$(jq -rn --arg v "$3" '$v|@uri')"
  pedir "$1" "$2/$codificado" "${ok[@]}"
  local eco; eco="$(jq -r "$4" <<<"$CUERPO" 2>/dev/null)"
  caso "$1" "Inyección" "A41, inv. 7" "valor enlazado y devuelto literal: $3" "200 · eco literal" "$ESTADO · $eco" \
    "$([[ "$ESTADO" == 200 && "$eco" == "$3" ]] && echo 0 || echo 1)"
}
inyeccion IN1 "$P/s/ora/clientes" "'); DROP TABLE T_ESTRES_CLIENTES; --" .cedula
inyeccion IN2 "$P/s/ora/clientes" "' OR '1'='1" .cedula
inyeccion IN3 "$P/s/ora/clientes" "x'||(SELECT USER FROM DUAL)||'" .cedula
inyeccion IN4 "$P/s/ora/clientes" "1; BEGIN EXECUTE IMMEDIATE 'DROP TABLE X'; END;" .cedula
inyeccion IN5 "$P/s/pg/clientes" "x'); DROP TABLE fuente.y; --" .cedula
inyeccion IN6 "$P/s/pg/clientes" "1' UNION SELECT current_user --" .cedula
v="a'||(SELECT USER FROM DUAL)||'"
pedir IN7 "$P/s/ora/clientes/1" "${ok[@]}" -H "X-Canal: $v"
eco="$(jq -r .canal <<<"$CUERPO" 2>/dev/null)"
caso IN7 "Inyección" "A41, inv. 7" "cabecera enlazada literal" "200 · $v" "$ESTADO · $eco" "$([[ "$ESTADO" == 200 && "$eco" == "$v" ]] && echo 0 || echo 1)"
b='{"nombre":"O'"'"'Brien\"; DROP TABLE X; --","n":[1,2]}'
pedir IN8 -X POST "$P/s/ora/clientes" "${ok[@]}" -H 'Content-Type: application/json' --data-raw "$b"
eco="$(jq -c .cuerpo <<<"$CUERPO" 2>/dev/null)"
caso IN8 "Inyección" "A40, A41" "cuerpo JSON enlazado sin alterar" "200/201 · cuerpo idéntico" "$ESTADO · $eco" \
  "$([[ "$ESTADO" =~ ^20[01]$ && "$eco" == "$(jq -c . <<<"$b")" ]] && echo 0 || echo 1)"
pedir IN9 "$P/s/ora/clientes/1?monto=abc" "${ok[@]}"
caso IN9 "Validación" "A40" "DECIMAL con texto rechazado antes de la fuente" "400 PARAMETRO_INVALIDO" "$ESTADO $(jq -r .codigo <<<"$CUERPO" 2>/dev/null)" "$(es "$ESTADO" 400)"
# Hallazgo abierto: con ';' sin codificar, net/url descarta el par y el parámetro
# opcional queda ausente (el valor no llega a la fuente). Ninguna decisión fija
# si una query que no se puede parsear se rechaza; el caso queda en ✗ hasta decidirlo.
pedir IN13 "$P/s/ora/clientes/1?monto=1;DROP" "${ok[@]}"
caso IN13 "Validación" "D4, A40" "query con ';' sin codificar: se rechaza en lugar de descartar el par" "400 · consulta" "$ESTADO · $(jq -r .detalles <<<"$CUERPO" 2>/dev/null)" "$([[ "$ESTADO" == 400 && "$CUERPO" != *DROP* ]] && echo 0 || echo 1)"
pedir IN10 -X POST "$P/s/ora/clientes" "${ok[@]}" -H 'Content-Type: application/json' --data-raw '{"a":1,'
caso IN10 "Validación" "A40" "cuerpo JSON mal formado" 400 "$ESTADO" "$(es "$ESTADO" 400)"
pedir IN11 "$P/s/http/..%2f..%2f..%2fetc%2fpasswd" "${ok[@]}"
caso IN11 "Validación" "Bloque A, A14" "recorrido de directorios por el passthrough" "sin contenido de /etc/passwd" "$ESTADO" "$(no_contiene "$CUERPO" 'root:x:')"
# Que la tabla sigue existiendo: la confirma el registro único después de IN1/IN4.
pedir IN12 "$P/s/ora/clientes/1" "${ok[@]}"
caso IN12 "Inyección" "A41" "control posterior: la fuente sigue respondiendo igual" 200 "$ESTADO" "$(es "$ESTADO" 200)"

# ---------------------------------------------------------------- 3. gestión de credenciales
echo "» gestión de credenciales"
fuga() { for s in "${SECRETOS[@]}"; do grep -qF -- "$s" <<<"$1" && { echo 1; return; }; done; echo 0; }
det="$(psql -d catalogo_seguridad -tAc "SELECT string_agg(detalles_conexion::text, ' ') FROM sing_fuentes_servicios")"
echo "$det" > "$dir/detalles_conexion.txt"
caso CR1 "Credenciales" "A22, inv. 5" "la base de configuración guarda referencias, no valores" "sin valores" "$([[ $(fuga "$det") == 0 ]] && echo 'sin valores' || echo FUGA)" "$(fuga "$det")"
snap="$(docker exec "$gw" sh -c 'cat /var/lib/singularity/*.json' 2>&1)"
echo "$snap" > "$dir/snapshot_en_disco.json"
caso CR2 "Credenciales" "A43, inv. 5" "el snapshot en disco no contiene valores resueltos" "sin valores" "$([[ $(fuga "$snap") == 0 ]] && echo 'sin valores' || echo FUGA)" "$(fuga "$snap")"
for ruta in /estado /metricas /disponibilidad /vitalidad; do
  pedir "CR3$ruta" "$A$ruta"
  caso "CR3$ruta" "Credenciales" "A22, A42" "endpoint de diagnóstico $ruta sin secretos" "sin valores" "$ESTADO" "$(fuga "$CUERPO")"
done
for ruta in /estado /metricas /recarga /debug/pprof/ /vitalidad /disponibilidad; do
  pedir "CR4$ruta" "$P$ruta"
  caso "CR4$ruta" "Credenciales" "A42 §3" "endpoint administrativo $ruta no accesible desde el listener público" "404" "$ESTADO" "$(es "$ESTADO" 404)"
done
pedir CR5 -X POST "$A/recarga"
caso CR5 "Credenciales" "A42" "operación administrativa sin credencial" 401 "$ESTADO" "$(es "$ESTADO" 401)"
pedir CR6 -X POST "$A/recarga" -H "Authorization: Bearer $T_OK"
caso CR6 "Credenciales" "A42" "operación administrativa con un token de consumidor" 401 "$ESTADO" "$(es "$ESTADO" 401)"

# D3: una fuente que referencia la configuración del proceso no la obtiene.
# Se agrega en caliente y se recarga, para no alterar el arranque.
DSN_CATALOGO='postgres://singularity:singularity@catalogo:5432/catalogo_seguridad'
psql -d catalogo_seguridad <<'SQL'
INSERT INTO sing_fuentes_servicios (nombre, descripcion, tipo_fuente, estado, detalles_conexion) VALUES
('seg-intrusa', 'D3: pide la configuración del proceso', 'postgres', 'PUBLICADO', '{
  "conexion": {"cadena": "postgres://catalogo:5432/fuente_demo?sslmode=disable", "usuario": "singularity",
               "clave": {"$secreto": "SING_CATALOGO_DSN"}},
  "pool": {"max_abiertas": 1}, "verificacion": {"operacion": "fuente.salud"}}');
UPDATE sing_catalogo_version SET version = version + 1;
SQL
pedir CR7.recarga -X POST "$A/recarga" -H "Authorization: Bearer adm-c4e1-SEG-9d07"
pedir CR7 "$A/estado"
est="$(jq -r '.fuentes[] | select(.nombre == "seg-intrusa") | "\(.estado) · \(.clase_fallo)"' <<<"$CUERPO" 2>/dev/null)"
caso CR7 "Credenciales" "D3, A22" "una fuente que referencia SING_CATALOGO_DSN no la resuelve ni la expone" "NO_DISPONIBLE · construccion" "${est:-ausente}" \
  "$([[ "$est" == "NO_DISPONIBLE · construccion" && "$CUERPO" != *"$DSN_CATALOGO"* ]] && echo 0 || echo 1)"
psql -d catalogo_seguridad -c "DELETE FROM sing_fuentes_servicios WHERE nombre = 'seg-intrusa'; UPDATE sing_catalogo_version SET version = version + 1" >/dev/null
pedir CR7.limpieza -X POST "$A/recarga" -H "Authorization: Bearer adm-c4e1-SEG-9d07"

# ---------------------------------------------------------------- 4. exposición de información en errores
echo "» exposición de información en errores"
NATIVO='ORA-|PLS-|SQLSTATE|42P01|tabla_inexistente|TABLA_INEXISTENTE|PKG_DEMO|FUENTE\.|godror|pgx|goroutine|\.go:'
pedir ER1 "$P/s/ora/clientes/SIN_TABLA" "${ok[@]}"
caso ER1 "Errores" "A26, inv. 4" "error nativo Oracle fuera del rango reservado" "502 sin detalle nativo" "$ESTADO" \
  "$([[ "$ESTADO" == 502 && $(no_contiene "$CUERPO" "$NATIVO") == 0 ]] && echo 0 || echo 1)"
pedir ER2 "$P/s/ora/clientes/BLOQUEADO" "${ok[@]}"
caso ER2 "Errores" "A26" "rango reservado de Oracle: el mensaje de la aplicación, sin el código del motor" "400 · Cliente bloqueado" "$ESTADO · $(jq -r .detalles <<<"$CUERPO" 2>/dev/null)" \
  "$([[ "$ESTADO" == 400 && "$CUERPO" == *"Cliente bloqueado"* && $(no_contiene "$CUERPO" 'ORA-') == 0 ]] && echo 0 || echo 1)"
pedir ER3 "$P/s/pg/clientes/SIN_TABLA" "${ok[@]}"
caso ER3 "Errores" "A26, R7" "error nativo PostgreSQL" "502 sin detalle nativo" "$ESTADO" \
  "$([[ "$ESTADO" == 502 && $(no_contiene "$CUERPO" "$NATIVO|relation|does not exist") == 0 ]] && echo 0 || echo 1)"
pedir ER4 "$P/s/pg/clientes/BLOQUEADO" "${ok[@]}"
caso ER4 "Errores" "R7" "RAISE EXCEPTION sin ERRCODE (P0001)" "400 · Cliente bloqueado" "$ESTADO · $(jq -r .detalles <<<"$CUERPO" 2>/dev/null)" \
  "$([[ "$ESTADO" == 400 && "$CUERPO" == *"Cliente bloqueado"* && $(no_contiene "$CUERPO" 'P0001') == 0 ]] && echo 0 || echo 1)"
pedir ER5 "$P/s/ora/quinientos" "${ok[@]}"
caso ER5 "Errores" "A16, A18" "la fuente declara 500: el gateway no lo deja pasar" "502" "$ESTADO" "$(es "$ESTADO" 502)"
pedir ER6 "$P/s/no/existe" "${ok[@]}"
caso ER6 "Errores" "Bloque A" "ruta inexistente" "404 sin detalle interno" "$ESTADO" \
  "$([[ "$ESTADO" == 404 && $(no_contiene "$CUERPO" "$NATIVO") == 0 ]] && echo 0 || echo 1)"
pedir ER7 "$P/s/ora/clientes/1" "${ok[@]}"
sc="$(grep -ci '^set-cookie:' <<<"$CABECERAS")"; syn="$(grep -ci '^x-syn-version:' <<<"$CABECERAS")"
caso ER7 "Errores" "A13" "cabeceras de la fuente: Set-Cookie descartada, X-SyN- admitida" "0 · ≥1" "$sc · $syn" "$([[ $sc == 0 && $syn -ge 1 ]] && echo 0 || echo 1)"

# ---------------------------------------------------------------- 5. control de tráfico y abuso
echo "» control de tráfico y abuso"
cli sh -c "for i in \$(seq 1 90); do curl -s -o /dev/null -w '%{http_code}\n' -H 'Authorization: Bearer $T_ABUSO' $P/s/ora/cuota/1; done" > "$tmp/abuso"
c429="$(grep -c '^429$' "$tmp/abuso")"; c200="$(grep -c '^200$' "$tmp/abuso")"
# A34: ventana deslizante aproximada; se admite un 10 % sobre la cuota.
caso TR1 "Tráfico" "A34" "consumidor que excede su cuota (90 en <1 min, cuota 60)" "≤ 66 × 200 · resto 429" "$c200 × 200 · $c429 × 429" "$([[ $c200 -ge 55 && $c200 -le 66 && $((c200 + c429)) == 90 ]] && echo 0 || echo 1)"
pedir TR2 "$P/s/ora/cuota/1" -H "Authorization: Bearer $T_ABUSO"
ra="$(grep -i '^retry-after:' <<<"$CABECERAS" | awk '{print $2}')"
caso TR2 "Tráfico" "A34" "el rechazo informa Retry-After" "429 con Retry-After" "$ESTADO · Retry-After=${ra:-ausente}" "$([[ "$ESTADO" == 429 && -n "$ra" ]] && echo 0 || echo 1)"
cli sh -c "for i in \$(seq 1 30); do curl -s -o /dev/null -w '%{http_code}\n' -H 'Authorization: Bearer $T_VICTIMA' $P/s/ora/cuota/1; done" > "$tmp/victima"
v200="$(grep -c '^200$' "$tmp/victima")"
caso TR3 "Tráfico" "A34" "otro consumidor del mismo servicio no es afectado" "30 × 200" "$v200 × 200" "$(es "$v200" 30)"
pedir TR4 "$P/s/ora/clientes/1" "${ok[@]}" -H "X-Forwarded-For: 203.0.113.66" -H "X-Request-Id: seg-xff-1"
sleep 1
ip="$(docker logs "$gw" 2>&1 | grep peticion_completada | grep '"request_id":"seg-xff-1"' | jq -r .ip_origen | tail -1)"
caso TR4 "Tráfico" "A35, A42 §2" "X-Forwarded-For de un origen no confiable se descarta" "ip_origen ≠ 203.0.113.66" "${ip:-sin línea}" "$([[ -n "$ip" && "$ip" != 203.0.113.66 ]] && echo 0 || echo 1)"

# ---------------------------------------------------------------- 6. log
echo "» log"
docker logs "$gw" > "$dir/gateway.log" 2>&1
caso AI1 "Credenciales" "A22, inv. 5" "el log (nivel DEBUG) no contiene valores secretos" "sin valores" "$([[ $(fuga "$(cat "$dir/gateway.log")") == 0 ]] && echo 'sin valores' || echo FUGA)" "$(fuga "$(cat "$dir/gateway.log")")"

echo
echo "$((n - fallas))/$n casos cumplen · resultados en $dir/resultados.tsv"
[[ $fallas == 0 ]]
