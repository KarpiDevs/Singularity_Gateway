#!/usr/bin/env python3
"""Resume una corrida del caso ORDS por escalón, del lado del cliente (k6).

Mide solo las mesetas sin sus primeros 10 s, igual que la carga incremental
del laboratorio (sección 6.2.1). Percentiles exactos sobre http_req_duration.

    python3 herramientas/ords/escalones.py docs/release3/ords/<corrida> [...]
"""
import csv
import gzip
import os
import sys

ESCALONES = [100, 100, 300, 600, 1000, 1300, 1600]  # el primero es calentamiento
RAMPA, MESETA, DESCARTE = 10, 60, 10


def percentil(v, p):
    if not v:
        return float('nan')
    return v[min(len(v) - 1, int(round(p / 100 * (len(v) - 1))))]


def resumir(dir_corrida):
    filas = []
    with gzip.open(os.path.join(dir_corrida, 'k6.csv.gz'), 'rt') as f:
        for r in csv.DictReader(f):
            if r['metric_name'] == 'http_req_duration' and r['scenario'] == 'carga':
                filas.append((int(r['timestamp']), float(r['metric_value']), r['status']))
    t0 = min(t for t, _, _ in filas)
    print(f'\n{os.path.basename(dir_corrida)}')
    print('escalón | rps logrados | 2xx % | p50 ms | p95 ms | p99 ms | fallas')
    for i, objetivo in enumerate(ESCALONES):
        if i == 0:
            continue
        ini = t0 + i * (RAMPA + MESETA) + RAMPA + DESCARTE
        fin = t0 + (i + 1) * (RAMPA + MESETA)
        ventana = [(d, s) for t, d, s in filas if ini <= t < fin]
        ok = sorted(d for d, s in ventana if s.startswith('2'))
        fallas = len(ventana) - len(ok)
        n = len(ventana)
        print(f'{objetivo:>7} | {n / (fin - ini):>12.0f} | {100 * len(ok) / n if n else 0:>5.1f} | '
              f'{percentil(ok, 50):>6.2f} | {percentil(ok, 95):>6.2f} | {percentil(ok, 99):>6.2f} | {fallas}')


for d in sys.argv[1:]:
    resumir(d)
