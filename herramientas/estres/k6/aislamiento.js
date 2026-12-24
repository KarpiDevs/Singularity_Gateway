// Indisponibilidad de una fuente (2.3.6, A21): tráfico constante a las tres
// fuentes; correr.sh detiene Oracle a los CAIDA_EN segundos y lo restituye a
// los VUELTA_EN. PostgreSQL y HTTP deben seguir sirviendo; Oracle debe
// responder 503 FUENTE_NO_DISPONIBLE y reincorporarse sin intervención.
//
//   DURACION=14m
import { mezcla, postgres, passthrough, umbralesResumen, RESUMEN } from './comun.js';

const dur = __ENV.DURACION || '14m';
const constante = (exec, rate) => ({
  executor: 'constant-arrival-rate', exec, rate, timeUnit: '1s', duration: dur, preAllocatedVUs: 50, maxVUs: 1000,
});

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: RESUMEN,
  scenarios: {
    oracle: constante('oracle', 100),
    pg: constante('pg', 50),
    http: constante('http', 50),
  },
  thresholds: {
    ...umbralesResumen(['oracle', 'pg', 'http']),
    'http_req_failed{scenario:pg}': ['rate<0.01'],
    'http_req_failed{scenario:http}': ['rate<0.01'],
  },
};

export const oracle = mezcla;
export const pg = postgres;
export const http = passthrough;
