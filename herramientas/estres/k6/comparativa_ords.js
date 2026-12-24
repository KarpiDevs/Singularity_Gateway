// Caso de prueba del relevamiento (anteproyecto §2.3.1): registro único
// (PKG_ESTRES.CONSULTAR) por el gateway o por ORDS, mismo Oracle, misma cuota
// de CPU. Modelo abierto (tasa de llegada), igual que el laboratorio de estrés.
//
//   BRAZO=gateway | ords | ords_libre
//   ESCALONES=100,100,300,600,1000,1300,1600   (el primero es calentamiento)
//   MESETA=60s  RAMPA=10s
//   TOKEN (gateway) · ORDS_CLIENT_ID y ORDS_SECRETO (ords)
import http from 'k6/http';
import { check } from 'k6';
import encoding from 'k6/encoding';

const BRAZO = __ENV.BRAZO || 'gateway';
const escalones = (__ENV.ESCALONES || '100,100,300,600,1000,1300,1600').split(',').map(Number);
const meseta = __ENV.MESETA || '60s';
const rampa = __ENV.RAMPA || '10s';
const N_CLIENTES = 10000;

const URL = {
  gateway: 'http://gateway-ords:8080/e/clientes/',
  ords: 'http://ords:8080/ords/fuente/e/clientes/',
  ords_libre: 'http://ords:8080/ords/fuente/l/clientes/',
}[BRAZO];

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: ['avg', 'min', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
  scenarios: {
    carga: {
      executor: 'ramping-arrival-rate',
      startRate: escalones[0],
      timeUnit: '1s',
      preAllocatedVUs: 200,
      maxVUs: 3000,
      stages: escalones.flatMap((r) => [{ target: r, duration: rampa }, { target: r, duration: meseta }]),
    },
  },
};

export function setup() {
  if (BRAZO === 'gateway') return { auth: `Bearer ${__ENV.TOKEN}` };
  if (BRAZO === 'ords_libre') return { auth: null };
  // Un token para toda la corrida (vida 4 h), como el JWT del gateway.
  const basic = encoding.b64encode(`${__ENV.ORDS_CLIENT_ID}:${__ENV.ORDS_SECRETO}`);
  const r = http.post('http://ords:8080/ords/fuente/oauth/token', { grant_type: 'client_credentials' },
    { headers: { Authorization: `Basic ${basic}` }, responseType: 'text' });
  if (r.status !== 200) throw new Error(`token ORDS: ${r.status} ${r.body}`);
  return { auth: `Bearer ${r.json('access_token')}` };
}

export default function (d) {
  const id = 1 + Math.floor(Math.random() * N_CLIENTES);
  const headers = d.auth ? { Authorization: d.auth } : {};
  const res = http.get(URL + id, { headers, tags: { name: 'registro_unico' }, timeout: '65s' });
  check(res, { '2xx': (r) => r.status >= 200 && r.status < 300 });
}
