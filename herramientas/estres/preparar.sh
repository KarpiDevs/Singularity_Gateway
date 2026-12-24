#!/usr/bin/env bash
# Prepara el laboratorio de estrés (2.3.6): fuentes de prueba y catálogo
# `estres` en su propia base (catalogo_estres). Idempotente.
#
#   herramientas/estres/preparar.sh
set -euo pipefail
RAIZ="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$RAIZ"
dc() { docker compose --profile estres "$@"; }

echo "» levantando catalogo, oracle y upstream"
dc up -d --wait catalogo oracle upstream

psql() { dc exec -T catalogo psql -v ON_ERROR_STOP=1 -q -U singularity "$@"; }
crear_base() {
  if [[ -z "$(psql -d catalogo -tAc "SELECT 1 FROM pg_database WHERE datname = '$1'")" ]]; then
    psql -d catalogo -c "CREATE DATABASE $1"
  fi
}

echo "» fuente PostgreSQL (fuente_demo)"
crear_base fuente_demo
psql -d fuente_demo < internal/pruebas/pgprueba/fuente_demo.sql

echo "» fuente Oracle (PKG_ESTRES)"
{
  echo "WHENEVER SQLERROR EXIT FAILURE"
  echo "SET FEEDBACK OFF"
  cat herramientas/estres/fuentes/pkg_estres.sql
  echo "SELECT 'INVALIDO: ' || object_name || ' ' || object_type FROM user_objects WHERE object_name = 'PKG_ESTRES' AND status <> 'VALID';"
  echo "EXIT"
} | dc exec -T oracle sqlplus -s -L fuente/fuente@//localhost/FREEPDB1 | tee /dev/stderr | { ! grep -q INVALIDO; }

echo "» catálogo estres (catalogo_estres)"
crear_base catalogo_estres
dc build -q gateway-estres
dc run --rm --no-deps --entrypoint migrar gateway-estres \
  -dsn "postgres://singularity:singularity@catalogo:5432/catalogo_estres?sslmode=disable" -semillas estres

echo "listo"
