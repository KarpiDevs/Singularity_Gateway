// Carga incremental (2.3.6): escalones de tasa de llegada hasta encontrar el
// punto donde la latencia se degrada o crecen los errores. La capacidad máxima
// operativa se lee por escalón en el análisis (gateway propio, runtime, errores).
//
//   ESCALONES=100,200,...  (peticiones/s)   MESETA=90s   RAMPA=20s
import { mezcla, umbralesResumen, lista, RESUMEN } from './comun.js';

const escalones = lista('ESCALONES', '100,200,400,600,800,1000,1300,1600,2000,2500,3000,4000');
const meseta = __ENV.MESETA || '90s';
const rampa = __ENV.RAMPA || '20s';

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: RESUMEN,
  scenarios: {
    incremental: {
      executor: 'ramping-arrival-rate',
      startRate: escalones[0],
      timeUnit: '1s',
      preAllocatedVUs: 200,
      maxVUs: Number(__ENV.MAX_VUS || 4000),
      stages: escalones.flatMap((r) => [{ target: r, duration: rampa }, { target: r, duration: meseta }]),
    },
  },
  thresholds: umbralesResumen(),
};

export default mezcla;
