// Carga sostenida (2.3.6): tasa constante durante un período prolongado para
// detectar degradación acumulativa (memoria, goroutines o conexiones no
// liberadas). La tasa se fija por debajo de la capacidad que encontró la
// carga incremental.
//
//   TASA=300 (peticiones/s)   DURACION=30m
import { mezcla, umbralesResumen, RESUMEN } from './comun.js';

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: RESUMEN,
  scenarios: {
    sostenida: {
      executor: 'constant-arrival-rate',
      rate: Number(__ENV.TASA || 300),
      timeUnit: '1s',
      duration: __ENV.DURACION || '30m',
      preAllocatedVUs: 200,
      maxVUs: Number(__ENV.MAX_VUS || 2000),
    },
  },
  thresholds: umbralesResumen(),
};

export default mezcla;
