#!/bin/sh
# Prueba de humo del caso ORDS, desde la red del compose:
#   docker run --rm --network singularity_gateway_default -v "$PWD/herramientas/ords:/o:ro" \
#     curlimages/curl:8.10.1 sh /o/probar.sh <client_id>
CID="$1"
B=http://ords:8080/ords/fuente
echo '--- libre';            curl -s -w ' [%{http_code}]\n' "$B/l/clientes/42"
echo '--- libre, inexistente'; curl -s -w ' [%{http_code}]\n' "$B/l/clientes/999999"
echo '--- protegido sin token'; curl -s -o /dev/null -w '[%{http_code}]\n' "$B/e/clientes/42"
T=$(curl -s -u "${CID}:estres-ords-laboratorio" -d grant_type=client_credentials "$B/oauth/token")
echo "token: $T" | cut -c1-120
A=$(echo "$T" | sed 's/.*"access_token":"\([^"]*\)".*/\1/')
echo '--- protegido con token'; curl -s -w ' [%{http_code}]\n' -H "Authorization: Bearer $A" "$B/e/clientes/42"
echo '--- id no numérico';     curl -s -o /dev/null -w '[%{http_code}]\n' -H "Authorization: Bearer $A" "$B/e/clientes/abc"
