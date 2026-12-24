// Picos de carga (2.3.6): sobre la operación normal de la línea base (88,6 rps),
// saltos abruptos y breves, y la recuperación entre uno y otro. El primero
// supera el pico observado en producción (518 rps, Entrega 2 §1.h).
//
//   BASE_RPS=90   PICOS=600,1200,2400   DURACION_PICO=30s   ENTRE=3m
import { mezcla, umbralesResumen, lista, RESUMEN } from './comun.js';

const base = Number(__ENV.BASE_RPS || 90);
const picos = lista('PICOS', '600,1200,2400');
const durPico = __ENV.DURACION_PICO || '30s';
const entre = __ENV.ENTRE || '3m';

const stages = [{ target: base, duration: '2m' }];
for (const p of picos) {
  stages.push(
    { target: p, duration: '5s' },
    { target: p, duration: durPico },
    { target: base, duration: '5s' },
    { target: base, duration: entre },
  );
}

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: RESUMEN,
  scenarios: {
    picos: {
      executor: 'ramping-arrival-rate',
      startRate: base,
      timeUnit: '1s',
      preAllocatedVUs: 300,
      maxVUs: Number(__ENV.MAX_VUS || 4000),
      stages,
    },
  },
  thresholds: umbralesResumen(),
};

export default mezcla;
