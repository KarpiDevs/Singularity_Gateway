#!/usr/bin/env python3
"""Sobrecarga p95 por servicio en escalones de una corrida incremental.

Usa el mismo recorte que generar.py (incremental): cada escalón tiene 20 s de rampa y
90 s de meseta; se miden solo las peticiones atendidas (2xx) de la meseta, sin sus
primeros 10 s. Sirve para obtener la sobrecarga de un perfil en las mismas condiciones
que la cifra global del criterio de aceptación (R21).

    python3 -I por_perfil.py docs/release3/estres/corridas/20261204-004940-incremental 1000

En el catálogo de estrés, el servicio 11 es el registro único, el 10 la escritura y el
9 el conjunto de resultados.
"""
import gzip, json, os, sys
from datetime import datetime, timezone

MESETA, RAMPA, DESCARTE = 90, 20, 10
ESCALONES = [100, 200, 400, 600, 800, 1000, 1300, 1600, 2000, 2500, 3000, 4000]


def pct(v, p):
    v = sorted(v)
    return v[max((p * len(v) + 99) // 100 - 1, 0)]


def instante(s):
    base, _, frac = s.rstrip("Z").partition(".")
    t = datetime.strptime(base, "%Y-%m-%dT%H:%M:%S").replace(tzinfo=timezone.utc).timestamp()
    return t + (float("0." + frac) if frac else 0.0)


def main():
    d, objetivos = sys.argv[1], [int(x) for x in sys.argv[2].split(",")]
    esc = ESCALONES
    for l in open(os.path.join(d, "corrida.txt")):
        if l.startswith("argumentos:"):
            args = dict(x.split("=", 1) for x in l.split(":", 1)[1].split() if "=" in x)
            if "MESETA" in args or "RAMPA" in args:
                sys.exit("otra duración de escalón: este recorte no aplica")
            if "ESCALONES" in args:
                esc = [int(x) for x in args["ESCALONES"].split(",")]
    lineas = []
    with gzip.open(os.path.join(d, "gateway.log.gz"), "rt") as g:
        for l in g:
            if '"peticion_completada"' in l:
                j = json.loads(l)
                lineas.append((instante(j["time"]), j))
    t0 = min(t for t, _ in lineas)  # el primer escalón arranca con la primera petición
    for r in objetivos:
        i = esc.index(r)
        por, todas, n = {}, [], 0
        for t, j in lineas:
            rel = t - t0
            if int(rel // (MESETA + RAMPA)) != i or rel - i * (MESETA + RAMPA) < RAMPA + DESCARTE:
                continue
            n += 1
            if 200 <= j["codigo_estado"] < 300:
                v = j["duracion_gateway_propio_ns"]
                por.setdefault(j["service_id"], []).append(v)
                todas.append(v)
        print(f"{r} rps: {n} peticiones en la meseta medida, {len(todas)} atendidas; sobrecarga p95 global {pct(todas, 95) / 1e6:.3f} ms")
        for s, v in sorted(por.items(), key=lambda x: -len(x[1])):
            print(f"  servicio {s}: {len(v)} ({100 * len(v) / len(todas):.1f} %), sobrecarga p95 {pct(v, 95) / 1e6:.3f} ms")


if __name__ == "__main__":
    main()
