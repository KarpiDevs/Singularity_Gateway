// Verificación previa: una petición a cada ruta del catálogo estres, con el
// código esperado. Se corre antes de cada tanda de perfiles.
import http from 'k6/http';
import { check } from 'k6';
import { BASE, parametros } from './comun.js';

export const options = { iterations: 1, vus: 1, thresholds: { checks: ['rate==1'] } };

export default function () {
  const casos = [
    ['registro único', http.get(`${BASE}/e/clientes/42`, parametros('registro_unico')), 200],
    ['cliente inexistente', http.get(`${BASE}/e/clientes/99999999`, parametros('registro_unico')), 404],
    ['escritura', http.post(`${BASE}/e/clientes/42/movimientos`, '{"monto":1}', parametros('escritura')), 201],
    ['conjunto', http.get(`${BASE}/e/clientes/42/movimientos?filas=60`, parametros('conjunto')), 200],
    ['lento', http.get(`${BASE}/e/lento?ms=10`, parametros('lento')), 200],
    ['largo', http.post(`${BASE}/e/largo`, `{"d":"${'x'.repeat(1024)}"}`, parametros('largo')), 200],
    ['postgres', http.get(`${BASE}/e/pg/clientes/42`, parametros('postgres')), 200],
    ['passthrough', http.get(`${BASE}/e/http/`, parametros('http')), 200],
  ];
  for (const [nombre, res, esperado] of casos) {
    const ok = check(res, { [`${nombre} → ${esperado}`]: (r) => r.status === esperado });
    if (!ok) console.error(`${nombre}: ${res.status} ${res.body && res.body.slice(0, 200)}`);
  }
  const conjunto = http.get(`${BASE}/e/clientes/42/movimientos?filas=60`, parametros('conjunto'));
  console.log(`conjunto: ${conjunto.body.length} bytes`);
}
