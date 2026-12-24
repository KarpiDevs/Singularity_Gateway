// Ruptura de una fuente (2.3.6, A27): una fuente con runtime fijo recibe más de
// lo que su pool atiende (10 conexiones × 50 ms ≈ 200 rps). El exceso debe
// rechazarse con 503 SATURACION en el acto, sin que la cola crezca sin tope,
// y las demás fuentes —incluida otra sobre la misma base— no deben notarlo.
//
//   MS=50   MAX_RPS=800
import { mezcla, postgres, lento, umbralesResumen, RESUMEN } from './comun.js';

const ms = Number(__ENV.MS || 50);

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: RESUMEN,
  scenarios: {
    lento: {
      executor: 'ramping-arrival-rate',
      exec: 'fuenteLenta',
      startRate: 20,
      timeUnit: '1s',
      preAllocatedVUs: 100,
      maxVUs: 2000,
      stages: [
        { target: Number(__ENV.MAX_RPS || 800), duration: '4m' },
        { target: Number(__ENV.MAX_RPS || 800), duration: '2m' },
        { target: 0, duration: '10s' },
      ],
    },
    testigo_oracle: { executor: 'constant-arrival-rate', exec: 'testigoOracle', rate: 100, timeUnit: '1s', duration: '7m', preAllocatedVUs: 50, maxVUs: 500 },
    testigo_pg: { executor: 'constant-arrival-rate', exec: 'testigoPg', rate: 50, timeUnit: '1s', duration: '7m', preAllocatedVUs: 20, maxVUs: 200 },
  },
  thresholds: {
    ...umbralesResumen(['lento', 'testigo_oracle', 'testigo_pg']),
    'http_req_failed{scenario:testigo_oracle}': ['rate<0.01'],
    'http_req_failed{scenario:testigo_pg}': ['rate<0.01'],
  },
};

export function fuenteLenta() {
  lento(ms);
}
export const testigoOracle = mezcla;
export const testigoPg = postgres;
