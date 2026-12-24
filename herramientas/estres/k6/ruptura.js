// Punto de ruptura (2.3.6): rampa hasta provocar la falla y retiro de la carga.
// Se verifica que la degradación es controlada (rechazo explícito, sin caída
// del proceso) y que el gateway vuelve a servir a la tasa normal.
//
//   MAX_RPS=6000   SUBIDA=10m
//   Escenario `recuperacion`: 90 rps durante 3 min, 30 s después del retiro.
import { mezcla, umbralesResumen, RESUMEN } from './comun.js';

const max = Number(__ENV.MAX_RPS || 6000);
const subida = __ENV.SUBIDA || '10m';
const minutosSubida = parseInt(subida, 10);

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: RESUMEN,
  scenarios: {
    carga: {
      executor: 'ramping-arrival-rate',
      startRate: 100,
      timeUnit: '1s',
      preAllocatedVUs: 500,
      maxVUs: Number(__ENV.MAX_VUS || 6000),
      stages: [
        { target: max, duration: subida },
        { target: max, duration: '1m' },
        { target: 0, duration: '10s' },
      ],
    },
    recuperacion: {
      executor: 'constant-arrival-rate',
      rate: 90,
      timeUnit: '1s',
      duration: '3m',
      startTime: `${(minutosSubida + 1) * 60 + 40}s`,
      preAllocatedVUs: 50,
      maxVUs: 500,
    },
  },
  thresholds: {
    ...umbralesResumen(['carga', 'recuperacion']),
    // Criterio: al retirar la carga, el gateway sirve sin errores.
    'http_req_failed{scenario:recuperacion}': ['rate<0.01'],
  },
};

export default mezcla;
