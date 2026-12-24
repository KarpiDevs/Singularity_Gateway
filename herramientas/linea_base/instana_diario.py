"""Baja de Instana la latencia diaria de api-helios (p50, p95, p99 y llamadas).

Reemplazo de p95_diario.sql si se perdió el registro por petición. Solo lee. Usa la API
REST de Instana (POST /api/application-monitoring/metrics/...), sin dependencias.

    export INSTANA_URL=https://<unidad>-<tenant>.instana.io    # la del navegador
    python3 -I herramientas/linea_base/instana_diario.py buscar helios
    python3 -I herramientas/linea_base/instana_diario.py bajar --servicio ID
    python3 -I herramientas/linea_base/instana_diario.py bajar --aplicacion ID

El token se pide por teclado (o se toma de INSTANA_TOKEN) y no se guarda ni se imprime.
Si la instalación usa una CA interna: export SSL_CERT_FILE=/ruta/ca.pem

«bajar» pide una ventana por día (hora de Paraguay, UTC-3), porque un percentil
diario no se obtiene promediando percentiles horarios. Escribe en --salida
(docs/release3/instana por defecto):
  periodo.csv              01/08 al 30/09/2026, el período de la línea base
  recientes.csv            últimos 30 días completos (retención exacta más corta)
  *_endpoints.csv          lo mismo por endpoint
  *.jsonl                  respuestas tal como llegaron
periodo.csv y recientes.csv tienen el formato que lee p95_diario.py.
"""
import argparse
import csv
import datetime as dt
import getpass
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

PARAGUAY = dt.timezone(dt.timedelta(hours=-3))
DIA_MS = 86_400_000
BASE = "/api/application-monitoring/metrics/"
METRICAS = [{"metric": "calls", "aggregation": "SUM"}] + [
    {"metric": "latency", "aggregation": a} for a in ("P50", "P95", "P99")]
COLUMNAS = ("calls.sum", "latency.p50", "latency.p95", "latency.p99")


class Cliente:
    def __init__(self):
        self.url = os.environ.get("INSTANA_URL", "").rstrip("/")
        u = urllib.parse.urlsplit(self.url)
        if not u.hostname or (u.scheme != "https" and u.hostname not in ("localhost", "127.0.0.1")):
            sys.exit("Definí INSTANA_URL con https://, por ejemplo https://unidad-tenant.instana.io")
        self.url = f"{u.scheme}://{u.netloc}"
        self.token = os.environ.get("INSTANA_TOKEN") or getpass.getpass("Token de Instana (no se muestra): ")

    def pedir(self, recurso, cuerpo):
        for intento in range(4):
            req = urllib.request.Request(
                self.url + BASE + recurso, json.dumps(cuerpo).encode(),
                {"Authorization": "apiToken " + self.token.strip(), "Content-Type": "application/json"})
            try:
                with urllib.request.urlopen(req, timeout=120) as r:
                    return json.load(r)
            except urllib.error.HTTPError as e:
                if e.code in (429, 502, 503, 504) and intento < 3:
                    time.sleep(5 * 2 ** intento)
                    continue
                ayuda = {401: " (token inválido)", 403: " (el token no tiene permiso)"}.get(e.code, "")
                sys.exit(f"Instana respondió {e.code}{ayuda}: {e.read()[:300].decode(errors='replace')}")
            except urllib.error.URLError as e:
                sys.exit(f"No se pudo conectar a {self.url}: {e.reason}")

    def paginas(self, recurso, cuerpo):
        pagina, vistos = 1, 0
        while True:
            r = self.pedir(recurso, {**cuerpo, "pagination": {"page": pagina, "pageSize": 200}})
            yield r
            vistos += len(r["items"])
            if not r["items"] or vistos >= r.get("totalHits", vistos):
                return
            pagina += 1


def valores(item):
    m = {k.lower(): v for k, v in item["metrics"].items()}
    out = []
    for c in COLUMNAS:
        serie = m.get(c) or []
        if len(serie) > 1:
            sys.exit(f"{c}: se esperaba un valor por día y llegaron {len(serie)}")
        out.append(serie[0][1] if serie else None)
    return out


def ventana(dia):
    fin = dt.datetime.combine(dia + dt.timedelta(days=1), dt.time(), PARAGUAY)
    return {"to": int(fin.timestamp() * 1000), "windowSize": DIA_MS}


def buscar(cliente, texto):
    ayer = dt.datetime.now(PARAGUAY).date() - dt.timedelta(days=1)
    for recurso, clave, opcion in (("applications", "application", "--aplicacion"), ("services", "service", "--servicio")):
        for r in cliente.paginas(recurso, {"nameFilter": texto, "metrics": METRICAS, "timeFrame": ventana(ayer)}):
            for i in r["items"]:
                n, _, p95, _ = valores(i)
                print(f"{opcion} {i[clave]['id']}\t{i[clave].get('label')}\tllamadas ayer: {n}\tp95: {p95} ms")


def bajar_tramo(cliente, args, nombre, dias):
    recurso, clave, campo, ident = (
        ("services", "service", "serviceId", args.servicio) if args.servicio
        else ("applications", "application", "applicationId", args.aplicacion))
    filtro = {campo: ident}
    if args.aplicacion:
        filtro["applicationBoundaryScope"] = "INBOUND"  # lo que recibe api-helios, no lo que llama
    base = os.path.join(args.salida, nombre)
    sin_datos = []
    with open(base + ".csv", "w", newline="") as f, open(base + "_endpoints.csv", "w", newline="") as g, \
            open(base + ".jsonl", "w") as crudo:
        total, endpoints = csv.writer(f), csv.writer(g)
        total.writerow(["DIA", "PERFIL", "N", "P50", "P95", "P99"])
        endpoints.writerow(["DIA", "ENDPOINT_ID", "ENDPOINT", "N", "P50", "P95", "P99"])
        for dia in dias:
            cuerpo = {**filtro, "metrics": METRICAS, "timeFrame": ventana(dia)}

            def respuestas(rec):
                for r in cliente.paginas(rec, cuerpo):
                    crudo.write(json.dumps({"dia": str(dia), "recurso": rec, "pedido": cuerpo, "respuesta": r}) + "\n")
                    aj = r.get("adjustedTimeframe") or {}
                    if any(aj.get(k) not in (None, v) for k, v in cuerpo["timeFrame"].items()):
                        print(f"  AVISO {dia}: Instana ajustó la ventana a {aj}; puede no ser el día exacto")
                    yield from r["items"]

            v = next((valores(i) for i in respuestas(recurso) if i[clave]["id"] == ident), [None] * 4)
            if None in v or not v[0]:
                sin_datos.append(str(dia))
                print(f"  {dia}  sin datos")
                continue
            total.writerow([dia, "GLOBAL", int(v[0]), *v[1:]])
            print(f"  {dia}  llamadas {int(v[0]):>10}  p95 {v[2]} ms")
            for i in respuestas("endpoints"):
                e = valores(i)
                if e[0]:
                    endpoints.writerow([dia, i["endpoint"]["id"], i["endpoint"].get("label"), int(e[0]), *e[1:]])
    print(f"{nombre}: {len(dias) - len(sin_datos)} de {len(dias)} días con datos → {base}.csv\n")


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest="accion", required=True)
    sub.add_parser("buscar").add_argument("texto")
    b = sub.add_parser("bajar")
    cual = b.add_mutually_exclusive_group(required=True)
    cual.add_argument("--servicio")
    cual.add_argument("--aplicacion")
    b.add_argument("--salida", default="docs/release3/instana")
    args = p.parse_args()
    cliente = Cliente()
    if args.accion == "buscar":
        return buscar(cliente, args.texto)
    os.makedirs(args.salida, exist_ok=True)
    hoy = dt.datetime.now(PARAGUAY).date()
    # Primero lo reciente: es lo que antes vence.
    bajar_tramo(cliente, args, "recientes", [hoy - dt.timedelta(days=n) for n in range(30, 0, -1)])
    inicio = dt.date(2026, 8, 1)
    bajar_tramo(cliente, args, "periodo", [inicio + dt.timedelta(days=n) for n in range(61)])


if __name__ == "__main__":
    main()
