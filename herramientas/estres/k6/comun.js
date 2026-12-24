// Piezas comunes de los perfiles de estrés (2.3.6). Las corre
// herramientas/estres/correr.sh; TOKEN lo firma herramientas/tokens.
import http from 'k6/http';
import { check } from 'k6';

export const BASE = __ENV.BASE || 'http://gateway-estres:8080';
const TOKEN = __ENV.TOKEN;
if (!TOKEN) {
  throw new Error('falta TOKEN (correr.sh lo genera)');
}

const N_CLIENTES = 10000; // filas de T_ESTRES_CLIENTES

// Mezcla de la línea base de api-helios (Entrega 2, §1.c): registro único
// 85,7 %, escritura 9,6 %, conjunto de resultados 4,7 % (resto).
const P_REGISTRO_UNICO = 0.857;
const P_ESCRITURA = 0.096;

// Cuerpo de escritura de ~500 bytes (supuesto: la línea base no registra el
// tamaño del cuerpo entrante).
const CUERPO_ESCRITURA = JSON.stringify({
  tipo: 'DEBITO',
  moneda: 'PYG',
  monto: 150000.5,
  referencia: 'REF-0000000000',
  canal: 'estres',
  detalle: 'x'.repeat(380),
});

// Las rutas de cada tipo: k6 agrupa por la etiqueta `name`, no por la URL con
// el id (sin esto, cada id es una serie y el generador se vuelve el cuello).
const RUTAS = {
  registro_unico: 'GET /e/clientes/{id}',
  escritura: 'POST /e/clientes/{id}/movimientos',
  conjunto: 'GET /e/clientes/{id}/movimientos',
  postgres: 'GET /e/pg/clientes/{cedula}',
  http: 'GET /e/http/**',
  lento: 'GET /e/lento',
  largo: 'POST /e/largo',
};

export function parametros(tipo) {
  return {
    headers: { Authorization: `Bearer ${TOKEN}`, 'Content-Type': 'application/json' },
    tags: { tipo, name: RUTAS[tipo] },
    timeout: '65s', // por encima del plazo máximo por solicitud (60 s)
  };
}

function cliente() {
  return 1 + Math.floor(Math.random() * N_CLIENTES);
}

function verificar(res) {
  check(res, { '2xx': (r) => r.status >= 200 && r.status < 300 });
}

// mezcla ejecuta una petición según la distribución de la línea base.
export function mezcla() {
  const r = Math.random();
  const id = cliente();
  let res;
  if (r < P_REGISTRO_UNICO) {
    res = http.get(`${BASE}/e/clientes/${id}`, parametros('registro_unico'));
  } else if (r < P_REGISTRO_UNICO + P_ESCRITURA) {
    res = http.post(`${BASE}/e/clientes/${id}/movimientos`, CUERPO_ESCRITURA, parametros('escritura'));
  } else {
    res = http.get(`${BASE}/e/clientes/${id}/movimientos?filas=60`, parametros('conjunto'));
  }
  verificar(res);
}

export function postgres() {
  verificar(http.get(`${BASE}/e/pg/clientes/${cliente()}`, parametros('postgres')));
}

export function passthrough() {
  verificar(http.get(`${BASE}/e/http/`, parametros('http')));
}

export function lento(ms) {
  verificar(http.get(`${BASE}/e/lento?ms=${ms}`, parametros('lento')));
}

// Umbrales que siempre se cumplen: fuerzan a k6 a exportar en el resumen las
// submétricas por código de estado y por tipo de petición.
const CODIGOS = ['0', '200', '201', '400', '401', '404', '413', '429', '500', '502', '503', '504'];
const TIPOS = ['registro_unico', 'escritura', 'conjunto', 'postgres', 'http', 'lento', 'largo'];

export function umbralesResumen(escenarios = []) {
  const u = {};
  for (const c of CODIGOS) u[`http_reqs{status:${c}}`] = ['count>=0'];
  for (const t of TIPOS) u[`http_req_duration{tipo:${t}}`] = ['p(95)>=0'];
  for (const e of escenarios) {
    u[`http_req_duration{scenario:${e}}`] = ['p(95)>=0'];
    u[`http_req_failed{scenario:${e}}`] = ['rate>=0'];
  }
  return u;
}

export function lista(nombre, defecto) {
  return (__ENV[nombre] || defecto).split(',').map(Number);
}

export const RESUMEN = ['avg', 'min', 'med', 'p(90)', 'p(95)', 'p(99)', 'max', 'count'];
