"""Arma el CSV de p95_diario.py con los JSON diarios bajados de Instana Analytics.

    python3 -I herramientas/linea_base/instana_json.py docs/release3/instana > docs/release3/instana/p95_diario.csv
    python3 -I herramientas/linea_base/p95_diario.py docs/release3/instana/p95_diario.csv

Reemplaza a p95_diario.sql: el registro por petición ya no estaba disponible.
Cada punto es un día UTC (21:00 a 21:00 de Paraguay) y su marca es el inicio del día.
GLOBAL = servicio api-helios; REGISTRO_UNICO = «GET /helios/**» sin las cuatro
consultas de conjunto más usadas. P50 y P99 no se bajaron: van vacíos.
"""
import csv
import datetime as dt
import json
import os
import sys

ARCHIVOS = {"GLOBAL": "global-diario-{}.json", "REGISTRO_UNICO": "registro-unico-diario-{}.json"}

salida = csv.writer(sys.stdout, lineterminator="\n")
salida.writerow(["DIA", "PERFIL", "N", "P50", "P95", "P99"])
for perfil, patron in ARCHIVOS.items():
    for mes in ("agosto", "septiembre"):
        with open(os.path.join(sys.argv[1], patron.format(mes))) as f:
            items = json.load(f)["items"]
        if len(items) != 1:
            sys.exit(f"{patron.format(mes)}: se esperaba una sola serie y hay {len(items)}")
        m = items[0]["metrics"]
        llamadas = dict(m["calls.sum.86400"])
        for marca, p95 in m["latency.p95.86400"]:
            dia = dt.datetime.fromtimestamp(marca / 1000, dt.timezone.utc).date()
            salida.writerow([dia, perfil, int(llamadas[marca]), "", p95, ""])
