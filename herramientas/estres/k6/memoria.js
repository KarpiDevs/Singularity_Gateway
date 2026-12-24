// Memoria frente a límite de cuerpo × concurrencia (2.3.6, A42): peticiones
// en curso con cuerpos de TAMANO_MB, con concurrencia creciente. El límite
// global es 10 MB; el contenedor tiene 512 MB.
//
//   TAMANO_MB=9.5   VUS=5,10,25,50   MESETA=60s
import http from 'k6/http';
import { check } from 'k6';
import { BASE, parametros, umbralesResumen, lista, RESUMEN } from './comun.js';

const mb = Number(__ENV.TAMANO_MB || 9.5);
// Cuerpo JSON bien formado (A40): {"d":"xxx…"}.
const cuerpo = `{"d":"${'x'.repeat(Math.floor(mb * 1048576) - 8)}"}`;
const meseta = __ENV.MESETA || '60s';

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: RESUMEN,
  scenarios: {
    memoria: {
      executor: 'ramping-vus',
      startVUs: 1,
      stages: lista('VUS', '5,10,25,50').flatMap((v) => [{ target: v, duration: '5s' }, { target: v, duration: meseta }]),
    },
  },
  thresholds: umbralesResumen(),
};

export default function () {
  const res = http.post(`${BASE}/e/largo`, cuerpo, parametros('largo'));
  check(res, { '2xx': (r) => r.status >= 200 && r.status < 300 });
}
