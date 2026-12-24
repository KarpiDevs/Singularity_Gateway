#!/usr/bin/env python3
"""Genera el resumen HTML de las pruebas de Release 3 a partir de las corridas.

    python3 -I generar.py <raiz del repo> <salida.html>
"""
import csv, glob, gzip, json, os, sys
from datetime import datetime, timezone

raiz, salida = sys.argv[1], sys.argv[2]
aqui = os.path.dirname(os.path.abspath(__file__))
corridas_dir = os.path.join(raiz, "docs/release3/estres/corridas")


def pct(v, p):
    if not v:
        return None
    v = sorted(v)
    i = (p * len(v) + 99) // 100 - 1
    return v[max(i, 0)]


def instante(s):
    """RFC 3339 con fracción de largo variable (Python < 3.11 no la acepta)."""
    base, _, frac = s.rstrip("Z").partition(".")
    t = datetime.strptime(base, "%Y-%m-%dT%H:%M:%S").replace(tzinfo=timezone.utc).timestamp()
    return t + (float("0." + frac) if frac else 0.0)


def leer_corrida(d):
    info = {"dir": os.path.basename(d)}
    for l in open(os.path.join(d, "corrida.txt")):
        k, _, v = l.partition(":")
        if k in ("perfil", "inicio", "argumentos", "commit") or k.startswith("fin"):
            info[k.strip()] = v.strip()
        if l.startswith("estado="):
            info["proceso"] = dict(x.split("=") for x in l.split())
        if l.startswith("fin:"):
            info["fin"] = l.split("·")[0][4:].strip()
            info["k6_salida"] = l.strip().split()[-1]
        if l.startswith("recursos gateway:"):
            nano = [x for x in l.split() if x.startswith("NanoCpus=")]
            if nano:
                info["cpus"] = int(nano[0].split("=")[1]) / 1e9
        if l.startswith("entorno gateway:"):
            info["entorno"] = dict(x.split("=", 1) for x in l.split(":", 1)[1].split() if "=" in x)
    # Corridas invalidadas por una causa externa (p. ej. reposo del equipo).
    f = os.path.join(d, "DESCARTADA.txt")
    if os.path.exists(f):
        info["descartada"] = open(f).read().strip()
    r = os.path.join(d, "resumen.json")
    if os.path.exists(r):
        m = json.load(open(r))["metrics"]
        info["k6"] = {
            "peticiones": m["http_reqs"]["count"],
            "fallidas": m["http_req_failed"]["value"],
            "p95": m["http_req_duration"]["p(95)"],
            "p99": m["http_req_duration"]["p(99)"],
            "descartadas": m.get("dropped_iterations", {}).get("count", 0),
            "estados": {k[len("http_reqs{status:"):-1]: v["count"] for k, v in m.items()
                        if k.startswith("http_reqs{status:") and v["count"]},
        }
    p = os.path.join(d, "percentiles.txt")
    if os.path.exists(p):
        txt = open(p).read()
        info["valida"] = "CORRIDA DESCARTADA" not in txt
        info["lineas"] = txt.splitlines()[0] if txt else ""
    return info


def lado_servidor(d):
    """Percentiles del registro por petición (2xx y 404) y CPU por petición
    del proceso, para la comparativa y el costo de observar."""
    total, propio = [], []
    with gzip.open(os.path.join(d, "gateway.log.gz"), "rt") as g:
        for l in g:
            if '"peticion_completada"' not in l:
                continue
            j = json.loads(l)
            e = j["codigo_estado"]
            if 200 <= e < 300 or e == 404:
                total.append(j["duracion_total_ns"])
                propio.append(j.get("duracion_gateway_propio_ns", j["duracion_total_ns"]))
    ms = lambda v, p: round(pct(v, p) / 1e6, 3) if v else None
    out = {"n": len(total)}
    for k, v in (("total", total), ("propio", propio)):
        for p in (50, 95, 99):
            out[f"{k}_p{p}"] = ms(v, p)
    cpu = []
    f = os.path.join(d, "metricas.txt.gz")
    if os.path.exists(f):
        with gzip.open(f, "rt") as g:
            cpu = [float(l.split()[-1]) for l in g if l.startswith("process_cpu_seconds_total")]
    if len(cpu) > 1 and total:
        out["cpu_ms_por_peticion"] = round((cpu[-1] - cpu[0]) / len(total) * 1e3, 3)
    return out


def recursos(d):
    filas = []
    f = os.path.join(d, "recursos.csv")
    if not os.path.exists(f):
        return filas

    def mb(s):
        v = s.split("/")[0].strip()
        for suf, m in (("KiB", 1 / 1024), ("MiB", 1), ("GiB", 1024), ("B", 1 / 1048576)):
            if v.endswith(suf):
                return float(v[: -len(suf)]) * m
        return 0.0

    for x in list(csv.reader(open(f)))[1:]:
        if len(x) < 4:
            continue
        nombre = x[1]
        rol = ("gateway" if "gateway-estres" in nombre else "oracle" if "oracle" in nombre
               else "k6" if "k6" in nombre else None)
        if rol:
            filas.append((int(x[0]), rol, float(x[2].rstrip("%") or 0), mb(x[3])))
    return filas


def incremental(d, info):
    """Por escalón, con las peticiones atendidas separadas de los rechazos."""
    esc = [int(x) for x in "100,200,400,600,800,1000,1300,1600,2000,2500,3000,4000".split(",")]
    meseta, rampa = 90, 20
    args = dict(x.split("=", 1) for x in info.get("argumentos", "").split() if "=" in x)
    if "MESETA" in args or "RAMPA" in args:
        return None  # otra duración de escalón: esta agrupación no aplica
    if "ESCALONES" in args:
        esc = [int(x) for x in args["ESCALONES"].split(",")]
    # El primer escalón arranca cuando k6 envía la primera petición.
    lineas = []
    with gzip.open(os.path.join(d, "gateway.log.gz"), "rt") as g:
        for l in g:
            if '"peticion_completada"' not in l:
                continue
            j = json.loads(l)
            t = instante(j["time"])
            lineas.append((t, j))
    t0 = min(t for t, _ in lineas)
    grupos = [{"ok": {"total": [], "propio": [], "runtime": [], "adq": []}, "n": 0, "sat": 0, "otros5xx": 0}
              for _ in esc]
    for t, j in lineas:
        rel = t - t0
        i = int(rel // (meseta + rampa))
        if i >= len(esc) or rel - i * (meseta + rampa) < rampa + 10:
            continue  # rampa y los primeros 10 s de meseta quedan fuera
        g = grupos[i]
        g["n"] += 1
        e = j["codigo_estado"]
        if 200 <= e < 300:
            g["ok"]["total"].append(j["duracion_total_ns"])
            g["ok"]["propio"].append(j["duracion_gateway_propio_ns"])
            if "duracion_runtime_ns" in j:
                g["ok"]["runtime"].append(j["duracion_runtime_ns"])
            if "duracion_adquisicion_ns" in j:
                g["ok"]["adq"].append(j["duracion_adquisicion_ns"])
        elif j.get("codigo") == "SATURACION":
            g["sat"] += 1
        elif e >= 500:
            g["otros5xx"] += 1
    rec = recursos(d)
    t0r = rec[0][0] if rec else 0
    out = []
    for i, r in enumerate(esc):
        g = grupos[i]
        dur = meseta - 10
        a, b = t0 + i * (meseta + rampa) + rampa + 10, t0 + (i + 1) * (meseta + rampa)

        def prom(rol, k):
            v = [x[k] for x in rec if a <= x[0] < b and x[1] == rol]
            return round(sum(v) / len(v), 1) if v else None

        ms = lambda v, p: round(pct(v, p) / 1e6, 3) if v else None
        out.append({
            "objetivo": r, "real": round(g["n"] / dur), "n": g["n"],
            "total_p50": ms(g["ok"]["total"], 50), "total_p95": ms(g["ok"]["total"], 95), "total_p99": ms(g["ok"]["total"], 99),
            "propio_p50": ms(g["ok"]["propio"], 50), "propio_p95": ms(g["ok"]["propio"], 95), "propio_p99": ms(g["ok"]["propio"], 99),
            "runtime_p95": ms(g["ok"]["runtime"], 95), "adq_p95": ms(g["ok"]["adq"], 95),
            "sat_pct": round(100 * g["sat"] / g["n"], 2) if g["n"] else 0, "sat": g["sat"], "otros5xx": g["otros5xx"],
            "cpu_gw": prom("gateway", 2), "mem_gw": prom("gateway", 3), "cpu_ora": prom("oracle", 2), "cpu_k6": prom("k6", 2),
        })
    return out


def series(d, info):
    """Ventanas de 10 s (totales y por fuente), recursos del gateway y eventos."""
    def leer(nombre):
        f = os.path.join(d, nombre)
        if not os.path.exists(f):
            return []
        out = []
        for r in csv.DictReader(open(f)):
            out.append({k: (v if k in ("inicio", "fuente_id") else (float(v) if v != "" else None)) for k, v in r.items()})
        return out
    v = leer("ventanas.csv")
    if not v:
        return None
    t0 = instante(v[0]["inicio"])
    num = lambda r, ks: {k: r[k] for k in ks}
    ks = ["n", "rps", "total_p50_ms", "total_p95_ms", "total_p99_ms", "propio_p95_ms", "adquisicion_p95_ms",
          "2xx", "4xx", "5xx", "SATURACION", "FUENTE_NO_DISPONIBLE", "TIEMPO_AGOTADO"]
    nombres = {}
    for e in ("estado_inicial.json", "estado_final.json"):
        f = os.path.join(d, e)
        try:
            for x in json.load(open(f)).get("fuentes", []):
                nombres[str(x["fuente_id"])] = x["nombre"]
        except Exception:
            pass
    fuentes = {}
    for r in leer("ventanas_fuente.csv"):
        n = nombres.get(r["fuente_id"], r["fuente_id"])
        fuentes.setdefault(n, []).append(dict(t=round(instante(r["inicio"]) - t0), **num(r, ks)))
    rec = [dict(t=round(x[0] - t0), cpu=x[2], mem=round(x[3], 1)) for x in recursos(d) if x[1] == "gateway"]
    ev = []
    f = os.path.join(d, "eventos.txt")
    if os.path.exists(f):
        for l in open(f):
            ts, _, txt = l.strip().partition(" ")
            ev.append({"t": round(int(ts) - t0), "txt": txt})
    return {"t": [round(instante(r["inicio"]) - t0) for r in v], "v": [num(r, ks) for r in v],
            "fuentes": fuentes, "recursos": rec, "eventos": ev}


def seguridad():
    dirs = sorted(glob.glob(os.path.join(raiz, "docs/release3/seguridad/*/resultados.tsv")))
    if not dirs:
        return None
    f = dirs[-1]
    filas = list(csv.DictReader(open(f), delimiter="\t"))
    return {"corrida": os.path.basename(os.path.dirname(f)), "casos": filas}


datos = {"generado": datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M UTC"), "corridas": [], "incremental": None,
         "incrementales": []}
for d in sorted(glob.glob(os.path.join(corridas_dir, "*"))):
    if not os.path.exists(os.path.join(d, "corrida.txt")):
        continue
    info = leer_corrida(d)
    if info.get("perfil") == "humo":
        continue
    datos["corridas"].append(info)
    if info.get("perfil") == "incremental" and "fin" in info:
        inc = incremental(d, info)
        if inc:
            # Todas se guardan para comparar CPU; la principal es la última con 2 CPU.
            datos["incrementales"].append({"dir": info["dir"], "cpus": info.get("cpus", 2.0), "escalones": inc})
            if info.get("cpus", 2.0) == 2.0:
                datos["incremental"] = {"dir": info["dir"], "escalones": inc}
    elif "fin" in info and not info.get("descartada"):
        info["series"] = series(d, info)
        if info.get("perfil") in ("rechazo", "sostenida") and os.path.exists(os.path.join(d, "gateway.log.gz")):
            info["servidor"] = lado_servidor(d)
datos["seguridad"] = seguridad()

plantilla = open(os.path.join(aqui, "plantilla.html")).read()
html = plantilla.replace("/*__DATOS__*/null", json.dumps(datos, ensure_ascii=False))
open(salida, "w").write(html)
print("escrito", salida, "·", len(datos["corridas"]), "corridas")
