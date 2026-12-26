#!/usr/bin/env bash
# Evidencias de la evaluación (docs/release3): partido de los archivos grandes y verificación.
#
# GitHub no acepta archivos de más de 100 MB. Los originales que superan LIMITE se
# versionan partidos en trozos de PARTE (<original>.parte-aa, -ab, …) y el original
# queda fuera de git (.gitignore). docs/evidencias/SHA256SUMS lleva la huella de cada
# archivo de evidencia tal como se usó, partido o no.
#
#   scripts/evidencias.sh reconstruir   # une las partes y verifica las huellas (tras clonar)
#   scripts/evidencias.sh verificar     # solo verifica las huellas
#   scripts/evidencias.sh partir        # (autor) parte los grandes y regenera el manifiesto
set -euo pipefail
cd "$(dirname "$0")/.."

RAIZ=docs/release3
MANIFIESTO=docs/evidencias/SHA256SUMS
LISTA=docs/evidencias/partidos.txt
LIMITE=$((95 * 1024 * 1024))
PARTE=90m

sha() { shasum -a 256 "$@"; }

partir() {
  mkdir -p docs/evidencias
  : > "$LISTA"
  find "$RAIZ" -type f ! -name '*.parte-*' ! -name '.DS_Store' -size +"$((LIMITE / 1024))"k | sort |
    while read -r f; do
      rm -f "$f".parte-*
      split -b "$PARTE" "$f" "$f.parte-"
      echo "$f" >> "$LISTA"
      echo "partido: $f ($(ls "$f".parte-* | wc -l | tr -d ' ') partes)"
    done
  # Huellas de los originales (no de las partes), en orden estable.
  # Se excluye lo que git ignora y no es evidencia (borradores en Word), salvo los
  # originales partidos y los datos de producción, que sí son evidencia.
  find "$RAIZ" -type f ! -name '*.parte-*' ! -name '.DS_Store' | LC_ALL=C sort |
    while read -r f; do
      if git check-ignore -q "$f" && ! grep -qxF "$f" "$LISTA"; then
        case "$f" in "$RAIZ"/instana/*) ;; *) continue ;; esac
      fi
      sha "$f"
    done > "$MANIFIESTO"
  echo "manifiesto: $MANIFIESTO ($(wc -l < "$MANIFIESTO" | tr -d ' ') archivos)"
}

reconstruir() {
  while read -r f; do
    [ -n "$f" ] || continue
    if [ ! -f "$f" ]; then
      cat "$f".parte-* > "$f"
      echo "reconstruido: $f"
    fi
  done < "$LISTA"
  verificar
}

verificar() {
  # Solo lo que está en este clon: los datos de producción (docs/release3/instana)
  # no se publican (anexo H) y se informan como ausentes, no como alterados.
  local faltan=0 mal=0
  while read -r h f; do
    if [ ! -f "$f" ]; then
      case "$f" in docs/release3/instana/*) faltan=$((faltan + 1)); continue ;; esac
      echo "FALTA: $f"; mal=$((mal + 1)); continue
    fi
    [ "$(sha "$f" | cut -d' ' -f1)" = "$h" ] || { echo "ALTERADO: $f"; mal=$((mal + 1)); }
  done < "$MANIFIESTO"
  echo "verificados: $(wc -l < "$MANIFIESTO" | tr -d ' ') en el manifiesto; datos de producción no publicados: $faltan; errores: $mal"
  [ "$mal" -eq 0 ]
}

case "${1:-}" in
  partir) partir ;;
  reconstruir) reconstruir ;;
  verificar) verificar ;;
  *) echo "uso: $0 reconstruir|verificar|partir" >&2; exit 2 ;;
esac
