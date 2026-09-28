#!/usr/bin/env bash
# Ejemplo: carga una fuente HTTP sobre la API pública PokeAPI (https://pokeapi.co)
# por el ABM, con los mismos POST que hacen las pantallas, y le da acceso a app-demo.
# Requiere: docker compose --profile abm up -d (ABM en :8090, credencial dev-abm).
#
# Servicios que crea:
#   GET /pokemon/{nombre}   -> https://pokeapi.co/api/v2/pokemon/{nombre}   (PATH)
#   GET /pokemon            -> /pokemon?limit=&offset=  (QUERY limite, desde; defectos 20 y 0)
#   GET /pokeapi/**         -> passthrough de toda la API (A14)
set -euo pipefail
ABM=http://localhost:8090; J=$(mktemp)
post() { curl -s -b $J -c $J -o /dev/null -w '%{redirect_url}' -H "Origin: $ABM" "$ABM$1" "${@:2}"; }
aviso() { curl -s -b $J "$1" | grep -oE 'class="(aviso|error)"[^>]*>[^<]*' | sed 's/.*>//' ; }

curl -s -c $J -o /dev/null -H "Origin: $ABM" -d credencial=dev-abm $ABM/ingresar

# Fuente http (alta con los defectos precargados del formulario)
url=$(post /fuentes --data-urlencode tipo=http --data-urlencode nombre=pokeapi \
  --data-urlencode "descripcion=API pública de Pokémon (ejemplo)" \
  --data-urlencode d.base=https://pokeapi.co/api/v2 --data-urlencode d.verificacion.ruta=/pokemon/ditto \
  --data-urlencode d.pool.max_abiertas=20 --data-urlencode d.pool.factor_cola=2 \
  --data-urlencode d.verificacion.tiempo_maximo_s=10 --data-urlencode d.recuperacion.intervalo_s=60 \
  --data-urlencode d.recuperacion.intentos_maximos=5)
echo "fuente: $(aviso $url)"; F=${url%%\?*}; F=${F##*/}
echo "publicar fuente: $(aviso $(post /fuentes/$F/publicar -X POST))"

servicio() { # nombre método ruta operación
  local u; u=$(post /fuentes/$F/servicios --data-urlencode nombre=$1 --data-urlencode metodo=$2 \
    --data-urlencode endpoint=$3 --data-urlencode operacion=$4 --data-urlencode plazo_ms=10000 \
    --data-urlencode cuota_por_minuto=120 --data-urlencode cuerpo_max_bytes=10485760)
  echo "servicio $1: $(aviso $u)" >&2; u=${u%%\?*}; echo ${u##*/}
}
parametro() { # servicio orden origen nombre_origen destino nombre_destino tipo obligatorio defecto
  local args=(--data-urlencode orden=$2 --data-urlencode origen=$3 --data-urlencode nombre_origen=$4
    --data-urlencode destino=$5 --data-urlencode nombre_destino=$6 --data-urlencode tipo_dato=$7)
  [[ $8 == si ]] && args+=(--data-urlencode obligatorio=on)
  [[ -n ${9:-} ]] && args+=(--data-urlencode valor_defecto=$9)
  echo "  parámetro $4: $(aviso $(post /servicios/$1/parametros "${args[@]}"))"
}
publicar() { echo "  publicar: $(aviso $(post /servicios/$1/estado --data-urlencode estado=PUBLICADO))"; }

S1=$(servicio pokemon-consultar GET '/pokemon/{nombre}' '/pokemon/{nombre}')
parametro $S1 1 PATH nombre PATH nombre CADENA si; publicar $S1

S2=$(servicio pokemon-listar GET /pokemon /pokemon)
parametro $S2 1 QUERY limite QUERY limit ENTERO no 20
parametro $S2 2 QUERY desde QUERY offset ENTERO no 0
publicar $S2

S3=$(servicio pokeapi-passthrough GET '/pokeapi/**' '/**'); publicar $S3

# Permisos: el ABM v1 no gestiona consumidores ni grants (docs/abm.md); van por SQL.
docker compose exec -T catalogo psql -q -U singularity -d catalogo -c "
  INSERT INTO sing_clientes_servicios (id_cliente, id_servicio)
  SELECT c.id_cliente, s.id_servicio FROM sing_clientes c, sing_servicios s
  WHERE c.nombre = 'app-demo' AND s.nombre IN ('pokemon-consultar', 'pokemon-listar', 'pokeapi-passthrough')
  ON CONFLICT DO NOTHING;
  UPDATE sing_catalogo_version SET version = version + 1;"
echo "grants para app-demo: listo. El gateway lo toma en ≤ 60 s (o POST /recarga)."
