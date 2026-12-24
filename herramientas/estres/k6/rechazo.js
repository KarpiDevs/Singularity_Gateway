// Costo mínimo de la capa (comparativa con la línea base, Entrega 2 §1.e):
// peticiones a una ruta que no existe. api-helios las rechaza en p50 2,8 ms /
// p95 5,6 ms sin llegar a la base; acá se mide lo mismo en el gateway:
// recibir, no resolver la ruta, responder 404 y registrar (Bloque A.7).
//
//   TASA=90 (la carga sostenida de producción)   DURACION=3m
import http from 'k6/http';
import { check } from 'k6';
import { BASE, umbralesResumen, RESUMEN } from './comun.js';

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: RESUMEN,
  scenarios: {
    rechazo: {
      executor: 'constant-arrival-rate',
      rate: Number(__ENV.TASA || 90),
      timeUnit: '1s',
      duration: __ENV.DURACION || '3m',
      preAllocatedVUs: 20,
      maxVUs: 200,
    },
  },
  thresholds: umbralesResumen(),
};

const params = {
  headers: { Authorization: `Bearer ${__ENV.TOKEN}` },
  tags: { tipo: 'inexistente', name: 'GET /e/no-existe/{id}' },
};

export default function () {
  const res = http.get(`${BASE}/e/no-existe/${Math.floor(Math.random() * 10000)}`, params);
  check(res, { '404': (r) => r.status === 404 });
}
