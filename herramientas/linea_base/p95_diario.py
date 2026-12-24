"""Variabilidad diaria del p95 de api-helios a partir de la salida de p95_diario.sql.

    python3 -I herramientas/linea_base/p95_diario.py p95_diario.csv

También lee la salida de p95_diario_reducido.sql (DIA, PERFIL, N, P50, P95, P99),
con los percentiles ya calculados en la base, y la de instana_json.py. Lo distingue
por el encabezado.

Imprime el p50/p95/p99 de cada día y perfil, y por perfil la dispersión del p95
diario (mínimo, máximo, rango, desvío estándar, rango intercuartílico y desvío
robusto), separando días hábiles y fines de semana.

Veredicto según R21 (05/12, fijado antes de ver los datos):
- margen de variabilidad = desvío robusto (RIQ ÷ 1,349) del p95 diario, solo
  días hábiles (lunes a viernes);
- sobrecarga = propio p95 global a 1000 rps con 1,5 CPU (1,60 ms), exigida
  también en registro único (1,34 ms);
- cumple si la sobrecarga es menor que el margen en GLOBAL y en REGISTRO_UNICO;
- no concluyente si margen y sobrecarga difieren en menos de 1 ms, la
  resolución de las cubetas por encima de 10 ms.

El percentil de un histograma es el límite inferior de la cubeta donde la
acumulada alcanza la fracción pedida: el mismo criterio que la línea base
(error ≤ 0,1 ms por debajo de 10 ms y ≤ 1 ms hasta 1 s).
"""
import csv
import datetime
import statistics
import sys
from collections import defaultdict

PERFILES = ["GLOBAL", "REGISTRO_UNICO", "ESCRITURA", "CONJUNTO", "SIN_CLASIFICAR"]


def percentil(hist, q):
    total = sum(hist.values())
    objetivo = q * total
    acumulado = 0
    for cubeta in sorted(hist):
        acumulado += hist[cubeta]
        if acumulado >= objetivo:
            return cubeta
    return max(hist)


def leer(ruta):
    """Devuelve {(dia, perfil): (n, p50, p95, p99)} de cualquiera de las dos consultas."""
    with open(ruta, newline="", encoding="utf-8-sig") as f:
        texto = f.read()
    encabezado = texto.lstrip().split("\n", 1)[0]
    separador = next((c for c in "\t;" if c in encabezado), ",")
    filas = []
    for fila in csv.DictReader(texto.strip().splitlines(), delimiter=separador):
        fila = {k.strip().upper(): (v or "").strip() for k, v in fila.items() if k}
        if fila["DIA"] and fila["DIA"].upper() != "DIA":  # encabezado repetido al juntar tramos
            filas.append(fila)
    if not filas:
        sys.exit(f"{ruta}: sin filas")

    def numero(v):
        return float(v.replace(",", ".")) if v else float("nan")  # Instana: sin P50 ni P99

    if "P95" in filas[0]:
        resumen = {}
        for fila in filas:
            clave = (fila["DIA"][:10], fila["PERFIL"])
            if clave in resumen:
                sys.exit(f"{clave} repetido: los tramos deben ser de días completos, sin solaparse")
            resumen[clave] = (int(fila["N"]), *(numero(fila[c]) for c in ("P50", "P95", "P99")))
        return resumen

    hist = defaultdict(lambda: defaultdict(int))
    for fila in filas:
        hist[(fila["DIA"][:10], fila["PERFIL"])][numero(fila["INTERVALO_MS"])] += int(fila["CANTIDAD"])
    return {clave: (sum(h.values()), *(percentil(h, q) for q in (0.50, 0.95, 0.99)))
            for clave, h in hist.items()}


def dispersion(valores):
    q = statistics.quantiles(valores, n=4) if len(valores) >= 2 else [valores[0]] * 3
    return {
        "dias": len(valores),
        "min": min(valores),
        "max": max(valores),
        "rango": max(valores) - min(valores),
        "desvio": statistics.stdev(valores) if len(valores) >= 2 else 0.0,
        "riq": q[2] - q[0],
        "robusto": (q[2] - q[0]) / 1.349,
    }


# R21: sobrecarga del gateway (propio p95, ms) que se compara en cada perfil.
SOBRECARGA = {"GLOBAL": 1.60, "REGISTRO_UNICO": 1.34}
RESOLUCION_MS = 1.0
DIAS_PERIODO = 61  # 01/08 al 30/09/2026


def veredicto(margen, sobrecarga):
    if abs(margen - sobrecarga) < RESOLUCION_MS:
        return "no concluyente"
    return "cumple" if sobrecarga < margen else "no cumple"


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    resumen = leer(sys.argv[1])
    dias = {dia for dia, _ in resumen}
    if len(dias) != DIAS_PERIODO:
        print(f"AVISO: {len(dias)} días con datos; el período tiene {DIAS_PERIODO}. Veredicto provisorio.\n")

    print("dia\tperfil\tn\tp50\tp95\tp99")
    p95 = defaultdict(lambda: {"habil": [], "finde": [], "todos": []})
    for (dia, perfil), (n, p50, v, p99) in sorted(resumen.items()):
        print(f"{dia}\t{perfil}\t{n}\t{p50:.1f}\t{v:.1f}\t{p99:.1f}")
        tipo = "finde" if datetime.date.fromisoformat(dia).weekday() >= 5 else "habil"
        p95[perfil][tipo].append(v)
        p95[perfil]["todos"].append(v)

    print("\nDispersión del p95 diario (ms)")
    print("perfil\tdías\tmin\tmax\trango\tdesvío\tRIQ\tdesvío robusto")
    for perfil in PERFILES:
        for tipo in ("todos", "habil", "finde"):
            valores = p95[perfil][tipo]
            if not valores:
                continue
            d = dispersion(valores)
            print(f"{perfil}/{tipo}\t{d['dias']}\t{d['min']:.1f}\t{d['max']:.1f}\t{d['rango']:.1f}"
                  f"\t{d['desvio']:.2f}\t{d['riq']:.2f}\t{d['robusto']:.2f}")

    print("\nCriterio de aceptación (R21): desvío robusto, días hábiles")
    resultados = []
    for perfil, sobrecarga in SOBRECARGA.items():
        valores = p95[perfil]["habil"]
        if not valores:
            print(f"{perfil}: sin datos")
            resultados.append("sin datos")
            continue
        margen = dispersion(valores)["robusto"]
        v = veredicto(margen, sobrecarga)
        resultados.append(v)
        print(f"{perfil}: margen {margen:.2f} ms · sobrecarga {sobrecarga:.2f} ms · {v}")
    final = ("cumple" if all(r == "cumple" for r in resultados)
             else "no cumple" if "no cumple" in resultados
             else "no concluyente")
    print(f"Veredicto: {final}")


if __name__ == "__main__":
    main()
