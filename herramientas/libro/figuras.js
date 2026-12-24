// Genera las figuras del informe final (PNG) en docs/final/libro/figuras/.
// Cada figura se dibuja como SVG y se rasteriza con @resvg/resvg-js (npm, fuera del
// módulo Go, como docx). Los datos de los gráficos son los de las tablas del capítulo 6
// y docs/release3/instana/p95_diario.csv; los diagramas siguen docs/diagramas.md,
// actualizados al alcance final (sin conector LLM).
// Uso: node herramientas/libro/figuras.js docs/final/libro/figuras
const fs = require('fs');
const path = require('path');
const { Resvg } = require('@resvg/resvg-js');

const salida = process.argv[2] || 'docs/final/libro/figuras';
fs.mkdirSync(salida, { recursive: true });
const RAIZ = path.resolve(__dirname, '..', '..');

// Paleta: texto en tintas neutras; series en los dos primeros colores categóricos.
const TXT = '#191919', TXT2 = '#666666', GRILLA = '#e3e3e3', BORDE = '#9a9a9a';
const AZUL = '#257de0', NARANJA = '#f47230';
const AZUL_SUAVE = '#eaf3fd', GRIS_SUAVE = '#f4f4f4', NARANJA_SUAVE = '#fdebe1';
const FUENTE = 'Arial';

const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
const num = (v, d = 1) => v.toFixed(d).replace('.', ',');

function texto(x, y, s, o = {}) {
  const a = [`x="${x}"`, `y="${y}"`, `font-size="${o.size || 14}"`, `fill="${o.color || TXT}"`];
  if (o.anchor) a.push(`text-anchor="${o.anchor}"`);
  if (o.bold) a.push('font-weight="bold"');
  if (o.italic) a.push('font-style="italic"');
  if (o.halo) a.push(`paint-order="stroke" stroke="${o.halo}" stroke-width="6" stroke-linejoin="round"`);
  if (o.rotate) a.push(`transform="rotate(${o.rotate} ${x} ${y})"`);
  return `<text ${a.join(' ')}>${esc(s)}</text>`;
}
function rect(x, y, w, h, o = {}) {
  return `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${o.r ?? 6}" fill="${o.fill || '#fff'}" stroke="${o.stroke || BORDE}" stroke-width="${o.sw || 1.2}"${o.dash ? ` stroke-dasharray="${o.dash}"` : ''}/>`;
}
// Caja con líneas centradas; la primera en negrita salvo que se indique.
function caja(x, y, w, h, lineas, o = {}) {
  const size = o.size || 14, paso = size * 1.3;
  const y0 = y + h / 2 - ((lineas.length - 1) * paso) / 2 + size * 0.35;
  return rect(x, y, w, h, o) + lineas.map((l, i) => texto(x + w / 2, y0 + i * paso, l, {
    size: i === 0 ? size : size - 1.5, anchor: 'middle', bold: i === 0 && !o.sinNegrita, color: i === 0 ? TXT : TXT2,
  })).join('');
}
function rombo(cx, cy, w, h, lineas, o = {}) {
  const size = o.size || 13, paso = size * 1.25;
  const y0 = cy - ((lineas.length - 1) * paso) / 2 + size * 0.35;
  return `<polygon points="${cx},${cy - h / 2} ${cx + w / 2},${cy} ${cx},${cy + h / 2} ${cx - w / 2},${cy}" fill="${o.fill || '#fff'}" stroke="${BORDE}" stroke-width="1.2"/>`
    + lineas.map((l, i) => texto(cx, y0 + i * paso, l, { size, anchor: 'middle', bold: true })).join('');
}
function flecha(pts, o = {}) {
  const d = pts.map((p, i) => `${i ? 'L' : 'M'}${p[0]},${p[1]}`).join(' ');
  return `<path d="${d}" fill="none" stroke="${o.color || '#555'}" stroke-width="${o.sw || 1.4}"${o.dash ? ` stroke-dasharray="${o.dash}"` : ''} marker-end="url(#punta)"/>`;
}
function etiquetaFlecha(x, y, s, o = {}) { return texto(x, y, s, { size: 12, color: TXT2, ...o }); }

function svg(w, h, cuerpo) {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" font-family="${FUENTE}">
<defs><marker id="punta" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="#555"/></marker></defs>
<rect width="${w}" height="${h}" fill="#ffffff"/>${cuerpo}</svg>`;
}
const fuentes = ['Arial.ttf', 'Arial Bold.ttf', 'Arial Italic.ttf'].map((f) => path.join('/System/Library/Fonts/Supplemental', f));
function png(nombre, contenido, ancho) {
  const r = new Resvg(contenido, { fitTo: { mode: 'width', value: ancho * 2.5 }, font: { fontFiles: fuentes, loadSystemFonts: false, defaultFontFamily: FUENTE } });
  const datos = r.render().asPng();
  fs.writeFileSync(path.join(salida, nombre + '.png'), datos);
  fs.writeFileSync(path.join(salida, nombre + '.svg'), contenido);
  console.log(nombre, datos.length, 'bytes');
}

// ---------- Figura 1: arquitectura en capas ----------
function figura1() {
  const W = 850, H = 800;
  let s = '';
  s += caja(40, 20, 220, 46, ['Consumidor', 'web · móvil · sistemas internos']);
  s += caja(40, 104, 220, 46, ['Balanceador', 'termina TLS']);
  s += flecha([[150, 66], [150, 102]]);
  s += etiquetaFlecha(158, 89, 'HTTPS');
  s += caja(580, 20, 200, 46, ['Operación', 'orquestador, monitoreo']);
  // Contenedor del proceso
  s += rect(20, 180, 780, 470, { fill: '#fbfbfb', stroke: '#444', sw: 1.6, r: 10 });

  s += flecha([[150, 150], [150, 226]]);
  s += etiquetaFlecha(158, 172, 'HTTP :8080');
  s += `<rect x="32" y="188" width="300" height="20" fill="#fbfbfb"/>`;
  s += texto(36, 202, 'Singularity Gateway · un único proceso Go', { size: 15, bold: true, halo: '#fbfbfb' });
  s += flecha([[680, 66], [680, 226]]);
  s += etiquetaFlecha(688, 130, 'HTTP :9090');
  s += etiquetaFlecha(688, 146, '(no publicado)');
  s += caja(40, 228, 490, 50, ['Borde HTTP público', 'límites de tamaño y tiempo · id de petición · IP confiable'], { fill: GRIS_SUAVE });
  s += caja(570, 228, 210, 50, ['Listener administrativo', 'métricas · estado · recarga'], { fill: GRIS_SUAVE });
  // Núcleo
  s += rect(40, 296, 490, 166, { fill: AZUL_SUAVE, stroke: AZUL, sw: 1.4, r: 8 });
  s += texto(52, 316, 'Núcleo · independiente del tipo de fuente', { size: 14, bold: true });
  s += flecha([[285, 278], [285, 294]]);
  const pasos = [['Ruta', 'árbol'], ['Token y', 'permiso'], ['Cuota', 'ventana'], ['Parámetros', 'tipos'], ['Delegación', 'plazo']];
  pasos.forEach((p, i) => {
    const x = 52 + i * 96;
    s += caja(x, 330, 82, 50, p, { size: 13 });
    if (i < pasos.length - 1) s += flecha([[x + 82, 355], [x + 94, 355]]);
  });
  s += caja(52, 396, 224, 50, ['Validación del envelope', 'código · cabeceras admitidas'], { size: 13 });
  s += caja(290, 396, 150, 50, ['Gestor de fuentes', 'estados · drenaje'], { size: 13 });
  s += caja(570, 300, 210, 66, ['Snapshot inmutable', 'en memoria · reemplazo atómico', 'árbol de rutas resuelto']);
  s += flecha([[570, 322], [532, 322]]);
  s += caja(570, 396, 210, 50, ['Observabilidad', 'registro JSON · métricas · trazas']);
  // Contrato y conectores
  s += caja(40, 480, 490, 48, ['Contrato de ejecución · solo biblioteca estándar', 'Inicializar · Ejecutar · TraducirError · Liberar'], { fill: '#fff', stroke: '#444', sw: 1.6 });
  s += flecha([[476, 380], [476, 478]]);
  s += flecha([[365, 446], [365, 478]]);
  s += rect(40, 544, 490, 92, { fill: '#fff', stroke: BORDE, r: 8, dash: '5 4' });
  const con = [['oracle', 'godror · Instant Client'], ['postgres', 'pgx v5'], ['http', 'net/http']];
  con.forEach((c, i) => {
    const x = 52 + i * 158;
    s += caja(x, 574, 148, 50, c, { size: 14, fill: NARANJA_SUAVE, stroke: NARANJA });
    s += flecha([[x + 74, 528], [x + 74, 572]]);
    s += flecha([[x + 74, 624], [x + 74, 690]]);
  });
  const src = [['Oracle', 'procedimientos existentes'], ['PostgreSQL', 'funciones'], ['Servicio HTTP', 'upstream']];
  src.forEach((c, i) => { s += caja(52 + i * 158, 692, 148, 50, c, { fill: GRIS_SUAVE }); });
  s += texto(52 + 158 * 1.5 + 74, 770, 'Runtimes nativos: ejecutan la operación', { size: 13, anchor: 'middle', color: TXT2, italic: true });
  // Configuración
  s += caja(570, 692, 210, 46, ['Catálogo de configuración', 'PostgreSQL']);
  s += caja(570, 748, 210, 40, ['snapshot.json en disco', 'sin secretos'], { size: 13 });
  s += flecha([[600, 692], [600, 672], [552, 672], [552, 352], [568, 352]], { dash: '6 4' });
  s += etiquetaFlecha(608, 686, 'sondeo de versión cada 60 s');
  s += flecha([[780, 768], [814, 768], [814, 333], [782, 333]], { dash: '6 4' });
  s += etiquetaFlecha(832, 550, 'arranque degradado (A43)', { anchor: 'middle', rotate: -90 });
  s += `<rect x="48" y="550" width="330" height="18" fill="#fff"/>`;
  s += texto(52, 563, 'Conectores · uno por tipo, registrados al compilar', { size: 13, bold: true, halo: '#fff' });
  png('figura1_arquitectura', svg(W, H, s), W);
}

// ---------- Figura 2: flujo de una petición ----------
function figura2() {
  const W = 820, H = 900;
  let s = '';
  const X = 60, A = 380, XR = 490, AR = 310;
  const pasos = [
    ['1. Borde', 'marca de inicio · id de petición · IP · límites de tamaño', null],
    ['2. Ruta', 'árbol de segmentos del snapshot', ['404', 'RUTA_INEXISTENTE']],
    ['3. Autenticación', 'token validado localmente (clave pública)', ['401', 'NO_AUTENTICADO']],
    ['4. Autorización', 'permiso explícito consumidor → servicio', ['403', 'SIN_PERMISO']],
    ['5. Cuota', 'ventana deslizante por consumidor y servicio', ['429', 'CUOTA_EXCEDIDA + Retry-After']],
    ['6. Parámetros', 'extracción, validación y conversión de tipos', ['400', 'PARAMETRO_INVALIDO']],
  ];
  s += caja(X, 20, A, 44, ['Consumidor', 'GET /clientes/123 · Authorization: Bearer …'], { fill: GRIS_SUAVE });
  let y = 90;
  s += flecha([[X + A / 2, 64], [X + A / 2, y - 2]]);
  const yMem = y;
  for (const [t, d, r] of pasos) {
    s += caja(X, y, A, 48, [t, d], { fill: AZUL_SUAVE, stroke: AZUL });
    if (r) {
      s += flecha([[X + A, y + 24], [XR - 2, y + 24]]);
      s += caja(XR, y + 4, AR, 40, [`${r[0]} · ${r[1]}`], { size: 13, sinNegrita: true, r: 20 });
    }
    s += flecha([[X + A / 2, y + 48], [X + A / 2, y + 68]]);
    y += 70;
  }
  // Llave «en memoria»
  s += `<path d="M${X - 14},${yMem + 70} h-8 v${y - yMem - 92} h8" fill="none" stroke="${AZUL}" stroke-width="1.4"/>`;
  s += texto(X - 30, (yMem + 70 + y - 22) / 2, 'en memoria, sin tocar la fuente', { size: 12, anchor: 'middle', color: TXT2, rotate: -90 });
  // Delegación (alto)
  s += rect(X, y, A, 150, { fill: NARANJA_SUAVE, stroke: NARANJA });
  s += texto(X + A / 2, y + 22, '7. Delegación al conector (con plazo)', { size: 14, anchor: 'middle', bold: true });
  const marcas = [['t_pre_conexion', 'pide una conexión al pool'], ['t_post_conexion', 'conexión obtenida; enlaza parámetros'], ['t_pre_runtime', 'invoca la operación en la fuente'], ['t_post_runtime', 'la fuente devuelve la terna']];
  marcas.forEach(([m, d], i) => {
    s += texto(X + 16, y + 48 + i * 24, m, { size: 12.5, bold: true, color: TXT });
    s += texto(X + 138, y + 48 + i * 24, d, { size: 12.5, color: TXT2 });
  });
  s += texto(X + A / 2, y + 142, 'marcas con reloj monótono, tomadas por el conector', { size: 11.5, anchor: 'middle', color: TXT2, italic: true });
  const rech = [['503 · SATURACION o', 'FUENTE_NO_DISPONIBLE'], ['504 · TIEMPO_AGOTADO'], ['400 / 502 · FALLO_SERVICIO', 'error del motor, traducido']];
  rech.forEach((l, i) => {
    const yy = y + 4 + i * 49;
    s += flecha([[X + A, yy + 21], [XR - 2, yy + 21]]);
    s += caja(XR, yy, AR, 42, l, { size: 13, sinNegrita: true, r: 21 });
  });
  s += flecha([[X + A / 2, y + 150], [X + A / 2, y + 170]]);
  y += 172;
  s += caja(X, y, A, 48, ['8. Validación del envelope', '500 → 502 · cabeceras admitidas · cuerpo opaco'], { fill: AZUL_SUAVE, stroke: AZUL });
  s += flecha([[X + A, y + 24], [XR - 2, y + 24]]);
  s += caja(XR, y + 4, AR, 40, ['502 · ENVELOPE_NO_CONFORME'], { size: 13, sinNegrita: true, r: 20 });
  s += flecha([[X + A / 2, y + 48], [X + A / 2, y + 68]]);
  y += 70;
  s += caja(X, y, A, 48, ['9. Respuesta', 'código + cabeceras admitidas + cuerpo intacto'], { fill: GRIS_SUAVE });
  s += flecha([[X + A / 2, y + 48], [X + A / 2, y + 68]]);
  y += 70;
  s += caja(X, y, A, 48, ['Después de responder', 'línea peticion_completada · métricas · traza'], { fill: '#fff', dash: '5 4' });
  // Nota sobre los rechazos
  s += rect(XR, y - 70, AR, 118, { fill: '#fff', stroke: BORDE, dash: '5 4' });
  ['Todo rechazo sale por el mismo', 'camino de error, con un código del', 'vocabulario cerrado:', '{codigo, mensaje, detalles}', 'El error nativo va solo al registro.'].forEach((l, i) => {
    s += texto(XR + 14, y - 46 + i * 21, l, { size: 12.5, color: i === 3 ? TXT : TXT2, bold: i === 3 });
  });
  png('figura2_peticion', svg(W, Math.max(H, y + 70), s), W);
}

// ---------- Figura 3: arranque y recarga ----------
function figura3() {
  const W = 820, H = 850;
  let s = '';
  const X = 30, A = 330, CX = X + A / 2;
  s += texto(CX, 24, 'Arranque', { size: 16, bold: true, anchor: 'middle' });
  s += caja(X, 40, A, 46, ['Registro de conectores por tipo', 'init() de cada paquete, al cargar el programa']);
  s += flecha([[CX, 86], [CX, 104]]);
  s += caja(X, 106, A, 46, ['Validación del entorno', 'variables obligatorias y JWK Set del emisor']);
  s += flecha([[CX, 152], [CX, 170]]);
  s += rombo(CX, 214, 250, 84, ['¿Base de configuración', 'disponible y', 'catálogo válido?']);
  s += flecha([[CX, 256], [CX, 312]]);
  s += etiquetaFlecha(CX + 8, 284, 'sí');
  s += flecha([[CX + 125, 214], [335, 214], [335, 244]]);
  s += etiquetaFlecha(CX + 131, 206, 'no');
  s += caja(255, 246, 160, 56, ['snapshot.json', 'en disco, ≤ 24 h', 'formato y hash'], { size: 13 });
  s += flecha([[335, 302], [335, 312]]);
  s += caja(X, 314, A, 46, ['Construir y validar el snapshot', 'validación completa, defensa secundaria']);
  s += flecha([[CX, 360], [CX, 378]]);
  s += caja(X, 380, A, 62, ['Inicializar un conector por fuente', 'en paralelo; la que falla queda NO_DISPONIBLE', 'y el resto del catálogo sirve'], { fill: NARANJA_SUAVE, stroke: NARANJA });
  s += flecha([[CX, 442], [CX, 460]]);
  s += caja(X, 462, A, 46, ['Reemplazo atómico de la generación', 'snapshot + conectores inicializados']);
  s += flecha([[CX, 508], [CX, 526]]);
  s += caja(X, 528, A, 46, ['Persistir el snapshot en disco', 'escritura atómica, secretos sin resolver']);
  s += flecha([[CX, 574], [CX, 592]]);
  s += caja(X, 594, A, 46, ['Sirviendo peticiones', 'generación vigente en memoria'], { fill: AZUL_SUAVE, stroke: AZUL, sw: 1.8 });

  // Recarga
  const X2 = 470, A2 = 320, C2 = X2 + A2 / 2;
  s += texto(C2, 24, 'Recarga (cada 60 s o forzada)', { size: 16, bold: true, anchor: 'middle' });
  s += caja(X2, 40, A2, 46, ['Consultar la versión del catálogo', 'un contador en sing_catalogo_version']);
  s += flecha([[C2, 86], [C2, 104]]);
  s += rombo(C2, 140, 200, 70, ['¿Cambió?']);
  s += flecha([[C2 + 100, 140], [808, 140], [808, 63], [X2 + A2 + 2, 63]]);
  s += etiquetaFlecha(C2 + 108, 132, 'no');
  s += etiquetaFlecha(C2 + 8, 194, 'sí');
  s += flecha([[C2, 175], [C2, 208]]);
  s += caja(X2, 210, A2, 46, ['Construir el candidato', 'leer y validar el catálogo completo']);
  s += flecha([[C2, 256], [C2, 272]]);
  s += rombo(C2, 306, 200, 64, ['¿Válido?']);
  s += flecha([[C2 + 100, 306], [750, 306], [750, 342]]);
  s += etiquetaFlecha(C2 + 106, 298, 'no');
  s += caja(690, 344, 120, 62, ['Rechazar', 'sigue la', 'generación vigente'], { size: 13 });
  s += flecha([[C2, 338], [C2, 428]]);
  s += etiquetaFlecha(C2 + 8, 364, 'sí');
  s += caja(X2, 430, A2, 46, ['Inicializar los conectores nuevos', 'una instancia por fuente, como al arrancar'], { fill: NARANJA_SUAVE, stroke: NARANJA });
  s += flecha([[C2, 476], [C2, 494]]);
  s += caja(X2, 496, A2, 46, ['Reemplazo atómico de la generación', 'las peticiones nuevas toman la nueva']);
  s += flecha([[C2, 542], [C2, 560]]);
  s += caja(X2, 562, A2, 62, ['Drenar la generación anterior', 'termina lo que tiene en curso y libera', 'sus conexiones, con un plazo máximo'], { size: 14 });
  s += flecha([[C2, 624], [C2, 670], [CX, 670], [CX, 642]]);
  s += flecha([[X + A, 617], [440, 617], [440, 63], [X2 - 2, 63]], { dash: '6 4' });
  s += etiquetaFlecha(X + A + 6, 609, 'cada 60 s', { anchor: 'start' });
  s += texto(W / 2, 708, 'Si la base no responde en una recarga, el gateway sigue sirviendo con la generación vigente.', { size: 13, anchor: 'middle', color: TXT2, italic: true });
  png('figura3_arranque_recarga', svg(W, 726, s), W);
}

// ---------- Ejes y utilidades de gráficos ----------
function grillaY(x0, x1, ys, fmt, yOf) {
  return ys.map((v) => {
    const y = yOf(v);
    return `<line x1="${x0}" x2="${x1}" y1="${y}" y2="${y}" stroke="${GRILLA}" stroke-width="1"/>` + texto(x0 - 8, y + 4.5, fmt(v), { size: 13, anchor: 'end', color: TXT2 });
  }).join('');
}
function serie(pts, color) {
  const d = pts.map((p, i) => `${i ? 'L' : 'M'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ');
  return `<path d="${d}" fill="none" stroke="${color}" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/>`
    + pts.map((p) => `<circle cx="${p[0].toFixed(1)}" cy="${p[1].toFixed(1)}" r="4.5" fill="${color}" stroke="#fff" stroke-width="2"/>`).join('');
}
function leyenda(x, y, items) {
  let s = '', dx = x;
  for (const [nombre, color, tipo] of items) {
    if (tipo === 'punto') s += `<circle cx="${dx + 6}" cy="${y - 4}" r="5" fill="${color}"/>`;
    else if (tipo === 'hueco') s += `<circle cx="${dx + 6}" cy="${y - 4}" r="4.5" fill="#fff" stroke="${color}" stroke-width="1.8"/>`;
    else if (tipo === 'banda') s += `<rect x="${dx}" y="${y - 11}" width="16" height="12" fill="${color}" fill-opacity="0.18" stroke="${color}" stroke-width="1"/>`;
    else if (tipo === 'trazo') s += `<line x1="${dx}" x2="${dx + 18}" y1="${y - 4}" y2="${y - 4}" stroke="${color}" stroke-width="1.5" stroke-dasharray="6 4"/>`;
    else s += `<rect x="${dx}" y="${y - 11}" width="14" height="12" rx="2" fill="${color}"/>`;
    s += texto(dx + 22, y, nombre, { size: 13.5, color: TXT });
    dx += 22 + nombre.length * 7.2 + 24;
  }
  return s;
}

// Datos de la sección 6.2.1 (p95 en ms; rechazos en %)
const ESCALONES = [100, 400, 600, 800, 1000, 1300, 1600, 2000, 2500, 4000];
const CPU15 = { total: [3.73, 1.60, 1.79, 2.11, 2.20, 3.19, 15.7, 40.7, 46.0], propio: [1.98, 0.94, 1.21, 1.54, 1.60, 2.06, 7.32, 10.1, 12.0], rech: [0, 0, 0, 0.2, 0, 0.003, 0.35, 22, 42] };
const CPU2 = { total: [3.80, 1.66, 1.81, 1.97, 2.14, 3.37, 13.7, 38.4, 41.6, 51.0], propio: [2.13, 1.05, 1.26, 1.49, 1.56, 2.15, 6.60, 8.55, 9.01, 10.9], rech: [0, 0, 0, 0, 0, 0.02, 0.3, 19, 38, 67] };

// ---------- Figura 4: latencia p95 por escalón ----------
function figura4() {
  const W = 820, H = 440;
  let s = leyenda(70, 26, [['p95 total', AZUL, 'punto'], ['sobrecarga p95 del gateway', NARANJA, 'punto']]);
  const paneles = [['Con 1,5 CPU (cuota de una réplica de api-helios)', CPU15, 60], ['Con 2 CPU', CPU2, 445]];
  const yT = 70, yB = 370, lo = Math.log10(0.5), hi = Math.log10(60);
  const yOf = (v) => yB - ((Math.log10(v) - lo) / (hi - lo)) * (yB - yT);
  for (const [titulo, d, x0] of paneles) {
    const x1 = x0 + 345, paso = (x1 - x0 - 20) / (ESCALONES.length - 1);
    const xOf = (i) => x0 + 10 + i * paso;
    s += texto(x0, 56, titulo, { size: 14, bold: true });
    // Codo: entre 1300 y 1600
    s += `<rect x="${xOf(5)}" y="${yT}" width="${paso}" height="${yB - yT}" fill="#000" fill-opacity="0.05"/>`;
    s += texto(xOf(5) + paso / 2, yB - 10, 'codo', { size: 12, anchor: 'middle', color: TXT2 });
    s += grillaY(x0, x1, [1, 2, 5, 10, 20, 50], (v) => String(v), yOf);
    s += `<line x1="${x0}" x2="${x1}" y1="${yB}" y2="${yB}" stroke="${BORDE}"/>`;
    ESCALONES.forEach((e, i) => { s += texto(xOf(i), yB + 18, String(e), { size: 11.5, anchor: 'middle', color: TXT2 }); });
    const pT = d.total.map((v, i) => [xOf(i), yOf(v)]), pP = d.propio.map((v, i) => [xOf(i), yOf(v)]);
    s += serie(pT, AZUL) + serie(pP, NARANJA);
    // Valores a 1300 rps
    s += texto(xOf(5) - 4, yOf(d.total[5]) - 10, num(d.total[5], 2), { size: 12.5, anchor: 'end', color: TXT });
    s += texto(xOf(5) - 4, yOf(d.propio[5]) + 20, num(d.propio[5], 2), { size: 12.5, anchor: 'end', color: TXT });
  }
  s += texto(26, (yT + yB) / 2, 'p95 en ms (escala logarítmica)', { size: 13, anchor: 'middle', color: TXT2, rotate: -90 });
  s += texto(W / 2, yB + 44, 'Peticiones ofrecidas por segundo (escalones de 90 s)', { size: 13, anchor: 'middle', color: TXT2 });
  png('figura4_latencia_escalones', svg(W, H, s), W);
}

// ---------- Figura 5: rechazos por escalón ----------
function figura5() {
  const W = 820, H = 420;
  let s = leyenda(70, 26, [['1,5 CPU', AZUL, 'barra'], ['2 CPU', NARANJA, 'barra']]);
  const x0 = 70, x1 = 790, yT = 60, yB = 350, max = 70;
  const yOf = (v) => yB - (v / max) * (yB - yT);
  s += grillaY(x0, x1, [0, 10, 20, 30, 40, 50, 60, 70], (v) => `${v} %`, yOf);
  const banda = (x1 - x0) / ESCALONES.length, ancho = 22;
  ESCALONES.forEach((e, i) => {
    const cx = x0 + banda * (i + 0.5);
    s += texto(cx, yB + 20, String(e), { size: 12.5, anchor: 'middle', color: TXT2 });
    [[CPU15.rech[i], AZUL, -1], [CPU2.rech[i], NARANJA, 1]].forEach(([v, color, lado]) => {
      if (v === undefined) return;
      const x = cx + (lado < 0 ? -ancho - 1 : 1);
      if (v > 0) {
        const h = Math.max(2, yB - yOf(v)), y = yB - h, r = Math.min(4, h / 2);
        s += `<path d="M${x},${yB} V${y + r} Q${x},${y} ${x + r},${y} H${x + ancho - r} Q${x + ancho},${y} ${x + ancho},${y + r} V${yB} Z" fill="${color}"/>`;
        s += texto(x + ancho / 2, y - 6, num(v, v < 1 ? (v < 0.1 ? 2 : (v === 0.35 ? 2 : 1)) : 0), { size: 12, anchor: 'middle', color: TXT });
      }
    });
  });
  s += `<line x1="${x0}" x2="${x1}" y1="${yB}" y2="${yB}" stroke="${BORDE}"/>`;
  // Referencias: pico de producción (entre 400 y 600) y capacidad (1300, rechazos < 0,05 %)
  const xPico = x0 + banda * (1.5 + (518 - 400) / 200);
  s += `<line x1="${xPico}" x2="${xPico}" y1="${yT}" y2="${yB}" stroke="${TXT2}" stroke-width="1.5" stroke-dasharray="6 4"/>`;
  s += texto(xPico + 6, yT + 14, 'pico de producción', { size: 12, color: TXT2 });
  s += texto(xPico + 6, yT + 29, '(518 rps, dos réplicas)', { size: 12, color: TXT2 });
  const xCap = x0 + banda * 6;
  s += `<line x1="${xCap}" x2="${xCap}" y1="${yT}" y2="${yB}" stroke="${TXT2}" stroke-width="1.5" stroke-dasharray="6 4"/>`;
  s += texto(xCap - 6, yT + 14, 'hasta 1300 rps:', { size: 12, color: TXT2, anchor: 'end' });
  s += texto(xCap - 6, yT + 29, 'rechazos < 0,05 % en la meseta', { size: 12, color: TXT2, anchor: 'end' });
  s += texto(24, (yT + yB) / 2, 'Peticiones rechazadas con 503', { size: 13, anchor: 'middle', color: TXT2, rotate: -90 });
  s += texto((x0 + x1) / 2, yB + 46, 'Peticiones ofrecidas por segundo', { size: 13, anchor: 'middle', color: TXT2 });
  png('figura5_rechazos_escalones', svg(W, H, s), W);
}

// ---------- Figura 6: sobrecarga frente al p95 de producción (barras separadas: no se suman percentiles) ----------
function figura6() {
  const W = 820, H = 380;
  const filas = [['Registro único', 74.9, 1.34], ['Escritura', 82.0, 0.73], ['Conjunto de resultados', 149.0, 1.56], ['Global (1000 rps, 1,5 CPU)', 94.4, 1.60]];
  let s = leyenda(200, 26, [['p95 de api-helios (producción)', AZUL, 'barra'], ['sobrecarga p95 del gateway (laboratorio)', NARANJA, 'barra']]);
  const x0 = 200, x1 = 640, max = 160, xOf = (v) => x0 + (v / max) * (x1 - x0);
  const yT = 56, alto = 20, sep = 68;
  for (const v of [0, 40, 80, 120, 160]) {
    s += `<line x1="${xOf(v)}" x2="${xOf(v)}" y1="${yT}" y2="${yT + sep * filas.length}" stroke="${GRILLA}"/>`;
    s += texto(xOf(v), yT + sep * filas.length + 18, `${v} ms`, { size: 12.5, anchor: 'middle', color: TXT2 });
  }
  filas.forEach(([n, p95, propio], i) => {
    const y = yT + 16 + i * sep;
    s += texto(x0 - 10, y + 27, n, { size: 13.5, anchor: 'end' });
    s += `<rect x="${x0}" y="${y}" width="${xOf(p95) - x0}" height="${alto}" fill="${AZUL}"/>`;
    s += texto(xOf(p95) + 8, y + 15, `${num(p95)} ms`, { size: 13 });
    const w = Math.max(3, xOf(propio) - x0);
    s += `<rect x="${x0}" y="${y + alto + 4}" width="${w}" height="${alto}" fill="${NARANJA}"/>`;
    s += texto(x0 + w + 8, y + alto + 19, `${num(propio, 2)} ms (${num((propio / p95) * 100)} % del p95)`, { size: 13 });
  });
  s += `<line x1="${x0}" x2="${x0}" y1="${yT}" y2="${yT + sep * filas.length}" stroke="${BORDE}"/>`;
  png('figura6_sobrecarga', svg(W, H, s), W);
}

// ---------- Figura 7: p95 diario de api-helios con el margen ----------
function cuartiles(v) { // statistics.quantiles(n=4), método exclusive, como p95_diario.py
  const a = [...v].sort((x, y) => x - y), n = a.length;
  const q = (p) => { const h = p * (n + 1), j = Math.floor(h), d = h - j; return j < 1 ? a[0] : j >= n ? a[n - 1] : a[j - 1] + d * (a[j] - a[j - 1]); };
  return [q(0.25), q(0.5), q(0.75)];
}
function figura7() {
  const csv = fs.readFileSync(path.join(RAIZ, 'docs/release3/instana/p95_diario.csv'), 'utf8').trim().split('\n').slice(1).map((l) => l.split(','));
  const perfiles = [['GLOBAL', 'Global', 1.60], ['REGISTRO_UNICO', 'Registro único', 1.34]];
  const W = 860, H = 640;
  let s = leyenda(70, 24, [['día hábil', AZUL, 'punto'], ['fin de semana', TXT2, 'hueco'], ['mediana de los días hábiles', TXT2, 'trazo'], ['± margen (R21)', AZUL, 'banda']]);
  const d0 = Date.UTC(2026, 7, 1), dias = 61;
  const x0 = 70, x1 = 700;
  const xOf = (fecha) => x0 + ((Date.parse(fecha + 'T00:00:00Z') - d0) / 864e5 + 0.5) / dias * (x1 - x0);
  const resumen = [];
  perfiles.forEach(([clave, nombre, sobrecarga], k) => {
    const filas = csv.filter((r) => r[1] === clave).map((r) => ({ dia: r[0], p95: parseFloat(r[4]), habil: new Date(r[0] + 'T00:00:00Z').getUTCDay() % 6 !== 0 }));
    const hab = filas.filter((f) => f.habil).map((f) => f.p95);
    const [q1, med, q3] = cuartiles(hab), margen = (q3 - q1) / 1.349;
    resumen.push({ clave, dias: hab.length, med, riq: q3 - q1, margen });
    const yT = 70 + k * 290, yB = yT + 220, lo = 50, hi = 180;
    const yOf = (v) => yB - ((v - lo) / (hi - lo)) * (yB - yT);
    s += texto(x0, yT - 12, `${nombre} · ${hab.length} días hábiles`, { size: 14, bold: true });
    s += grillaY(x0, x1, [60, 80, 100, 120, 140, 160, 180], (v) => String(v), yOf);
    s += `<rect x="${x0}" y="${yOf(med + margen)}" width="${x1 - x0}" height="${yOf(med - margen) - yOf(med + margen)}" fill="${AZUL}" fill-opacity="0.12"/>`;
    s += `<line x1="${x0}" x2="${x1}" y1="${yOf(med)}" y2="${yOf(med)}" stroke="${TXT2}" stroke-width="1.5" stroke-dasharray="6 4"/>`;
    s += texto(x1 + 22, yOf(med) + 16, `mediana ${num(med)} ms`, { size: 12.5, color: TXT });
    // Comparación de escalas: margen frente a sobrecarga del gateway
    const xb = x1 + 14;
    s += `<line x1="${xb}" x2="${xb}" y1="${yOf(med + margen)}" y2="${yOf(med)}" stroke="${AZUL}" stroke-width="2"/>`;
    s += `<line x1="${xb - 4}" x2="${xb + 4}" y1="${yOf(med + margen)}" y2="${yOf(med + margen)}" stroke="${AZUL}" stroke-width="2"/>`;
    s += texto(xb + 8, yOf(med + margen) - 2, `margen ${num(margen, 2)} ms`, { size: 12.5 });
    const xg = xb, yg = yOf(med - margen) + 22;
    s += `<rect x="${xg - 3}" y="${yg - (yOf(0) - yOf(sobrecarga))}" width="6" height="${yOf(0) - yOf(sobrecarga)}" fill="${NARANJA}"/>`;
    s += texto(xb + 8, yg + 2, `gateway ${num(sobrecarga, 2)} ms`, { size: 12.5 });
    s += `<line x1="${x0}" x2="${x1}" y1="${yB}" y2="${yB}" stroke="${BORDE}"/>`;
    // Días hábiles unidos por una línea fina; fines de semana como puntos huecos
    filas.forEach((f) => {
      const x = xOf(f.dia), y = yOf(f.p95);
      s += f.habil
        ? `<circle cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="4.5" fill="${AZUL}" stroke="#fff" stroke-width="1.5"/>`
        : `<circle cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="4" fill="#fff" stroke="${TXT2}" stroke-width="1.6"/>`;
    });
    for (const [f, t] of [['2026-08-01', '1 ago'], ['2026-08-15', '15 ago'], ['2026-09-01', '1 sep'], ['2026-09-15', '15 sep'], ['2026-09-30', '30 sep']]) {
      s += `<line x1="${xOf(f)}" x2="${xOf(f)}" y1="${yB}" y2="${yB + 5}" stroke="${BORDE}"/>`;
      s += texto(xOf(f), yB + 20, t, { size: 12.5, anchor: 'middle', color: TXT2 });
    }
    s += texto(26, (yT + yB) / 2, 'p95 diario (ms)', { size: 13, anchor: 'middle', color: TXT2, rotate: -90 });
  });
  png('figura7_p95_diario', svg(W, H, s), W);
  return resumen;
}


// ---------- Modelo conceptual ----------
function figuraConceptual() {
  const W = 860, H = 430;
  let s = '';
  const y = 70, h = 70;
  const cajas = [
    [20, 'Consumidor', ['identificado por', 'client_id del JWT']],
    [190, 'Servicio', ['método + ruta pública', 'parámetros · cuota']],
    [360, 'Fuente', ['instancia concreta:', 'conexión · pool · estado']],
    [530, 'Conector', ['uno por tipo de fuente', 'oracle · postgres · http']],
    [700, 'Runtime nativo', ['ejecuta la operación', 'PL/SQL · función · HTTP']],
  ];
  cajas.forEach(([x, t, d], i) => {
    const fill = i === 3 ? NARANJA_SUAVE : i === 4 ? GRIS_SUAVE : AZUL_SUAVE, stroke = i === 3 ? NARANJA : i === 4 ? BORDE : AZUL;
    s += caja(x, y, 140, h, [t, ...d], { fill, stroke });
    if (i < cajas.length - 1) s += flecha([[x + 140, y + h / 2], [x + 168, y + h / 2]]);
  });
  const rot = ['permiso', 'pertenece a', 'es de un tipo', 'delega en'];
  rot.forEach((r, i) => { s += texto(160 + i * 170, y - 10, r, { size: 12.5, anchor: 'middle', color: TXT2, italic: true }); });
  // Catálogo y núcleo
  s += rect(20, 190, 480, 96, { fill: '#fff', stroke: AZUL, dash: '5 4' });
  s += texto(32, 212, 'Contrato declarativo · catálogo de configuración (qué se expone)', { size: 13.5, bold: true });
  ['Consumidores y permisos · servicios y parámetros · fuentes', 'Publicar un servicio sobre un tipo ya soportado = filas nuevas,', 'sin compilar ni desplegar'].forEach((l, i) => { s += texto(32, 236 + i * 19, l, { size: 13, color: TXT2 }); });
  s += rect(530, 190, 310, 96, { fill: '#fff', stroke: NARANJA, dash: '5 4' });
  s += texto(542, 212, 'Contrato de ejecución (cómo se invoca)', { size: 13.5, bold: true });
  ['Inicializar · Ejecutar · TraducirError · Liberar', 'Agregar un tipo de fuente = un paquete nuevo', 'y recompilar; el núcleo no cambia'].forEach((l, i) => { s += texto(542, 236 + i * 19, l, { size: 13, color: TXT2 }); });
  s += flecha([[260, 188], [260, 142]], { dash: '5 4' });
  s += flecha([[685, 188], [685, 142]], { dash: '5 4' });
  // Envelope de vuelta
  s += rect(20, 310, 820, 96, { fill: GRIS_SUAVE, stroke: BORDE });
  s += texto(32, 334, 'Núcleo independiente del tipo de fuente: lo transversal, una sola vez', { size: 13.5, bold: true });
  ['Autenticación y autorización · cuotas · validación y conversión de parámetros · vocabulario cerrado de errores · observabilidad', 'La respuesta vuelve como envelope: código HTTP + cabeceras admitidas + cuerpo opaco (no se deserializa)'].forEach((l, i) => { s += texto(32, 360 + i * 22, l, { size: 13, color: TXT2 }); });
  png('figura_conceptual', svg(W, H, s), W);
}

// ---------- Esquema de configuración (entidad-relación) ----------
function figuraER() {
  const W = 860, H = 560;
  let s = '';
  const tabla = (x, y, w, nombre, cols) => {
    const fila = 19, h = 30 + cols.length * fila + 8;
    let t = rect(x, y, w, h, { fill: '#fff', stroke: '#444', sw: 1.4, r: 4 });
    t += `<rect x="${x}" y="${y}" width="${w}" height="28" rx="4" fill="${AZUL_SUAVE}" stroke="#444" stroke-width="1.4"/>`;
    t += texto(x + w / 2, y + 19, nombre, { size: 13.5, bold: true, anchor: 'middle' });
    cols.forEach((c, i) => {
      const clave = /^(PK|FK|PK, FK)/.test(c[1] || '');
      t += texto(x + 10, y + 46 + i * fila, c[0], { size: 12.5, bold: clave });
      if (c[1]) t += texto(x + w - 10, y + 46 + i * fila, c[1], { size: 11.5, anchor: 'end', color: TXT2 });
    });
    return [t, h];
  };
  const fuentes = tabla(20, 30, 250, 'sing_fuentes_servicios', [['id_fuente', 'PK'], ['nombre', ''], ['tipo_fuente', 'oracle · postgres · http'], ['estado', 'publicación'], ['detalles_conexion', 'JSON por tipo'], ['creado_* / modificado_*', 'auditoría']]);
  const servicios = tabla(320, 30, 250, 'sing_servicios', [['id_servicio', 'PK'], ['id_fuente', 'FK'], ['metodo, endpoint', 'ruta pública'], ['patron_normalizado', 'unicidad de ruta'], ['operacion', 'procedimiento · función · ruta'], ['forma_retorno', 'TERNA · JSON_CLOB · …'], ['estado', 'publicación'], ['cuota_por_minuto', ''], ['plazo_ms, cuerpo_max_bytes', '']]);
  const params = tabla(610, 30, 240, 'sing_servicios_parametros', [['id_parametro', 'PK'], ['id_servicio', 'FK'], ['orden', ''], ['origen_parametro', 'PATH · BODY · …'], ['nombre_origen', ''], ['nombre_destino', ''], ['destino_parametro', ''], ['tipo_dato', 'tipos cerrados'], ['obligatorio, valor_defecto', '']]);
  const clientes = tabla(20, 330, 250, 'sing_clientes', [['id_cliente', 'PK'], ['nombre', ''], ['emisor', 'iss del token'], ['claim_identificador', 'client_id'], ['claim_valor', ''], ['habilitado', '']]);
  const grants = tabla(320, 330, 250, 'sing_clientes_servicios', [['id_cliente', 'PK, FK'], ['id_servicio', 'PK, FK'], ['habilitado', ''], ['cuota_por_minuto', 'reemplaza la del servicio']]);
  const version = tabla(620, 330, 220, 'sing_catalogo_version', [['id', 'PK'], ['version', 'contador'], ['modificado_en', '']]);
  s += fuentes[0] + servicios[0] + params[0] + clientes[0] + grants[0] + version[0];
  const rel = (pts, a, b, pa, pb) => flecha(pts, {}) + texto(pa[0], pa[1], a, { size: 12.5, bold: true }) + texto(pb[0], pb[1], b, { size: 12.5, bold: true });
  s += rel([[270, 70], [318, 70]], '1', 'N', [276, 64], [304, 64]);
  s += rel([[570, 70], [608, 70]], '1', 'N', [576, 64], [594, 64]);
  s += rel([[270, 370], [318, 370]], '1', 'N', [276, 364], [304, 364]);
  s += rel([[445, 30 + servicios[1]], [445, 328]], '1', 'N', [452, 30 + servicios[1] + 16], [452, 322]);
  s += texto(630, 30 + 330 + version[1] + 22, 'Toda escritura del catálogo incrementa', { size: 12, color: TXT2 });
  s += texto(630, 30 + 330 + version[1] + 38, 'la versión; las réplicas la sondean (A43).', { size: 12, color: TXT2 });
  s += texto(20, 528, 'Restricciones y triggers de la base (A44) imponen rutas no ambiguas, operaciones válidas, wildcard solo en fuentes HTTP (A14)', { size: 12, color: TXT2, italic: true });
  s += texto(20, 546, 'y formas de retorno compatibles con el tipo de fuente. Los secretos de detalles_conexion se guardan como referencias.', { size: 12, color: TXT2, italic: true });
  png('figura_er', svg(W, H, s), W);
}

// ---------- Estados de una fuente ----------
function figuraEstados() {
  const W = 900, H = 520;
  let s = '';
  const est = (x, y, t, d, o = {}) => caja(x, y, 200, 56, [t, d], { r: 28, ...o });
  s += `<circle cx="40" cy="250" r="10" fill="#444"/>`;
  s += caja(70, 222, 150, 56, ['Inicialización', 'nivel base + prueba'], { fill: GRIS_SUAVE });
  s += flecha([[50, 250], [68, 250]]);
  s += est(430, 70, 'DISPONIBLE', 'sirve peticiones', { fill: AZUL_SUAVE, stroke: AZUL });
  s += est(430, 222, 'NO_VALIDADO', 'sirve; sin método de prueba', { fill: AZUL_SUAVE, stroke: AZUL });
  s += est(430, 390, 'NO_DISPONIBLE', 'responde 503 de inmediato', { fill: NARANJA_SUAVE, stroke: NARANJA });
  s += est(690, 390, 'INACTIVO', 'reactivación manual', { fill: GRIS_SUAVE });
  s += flecha([[220, 236], [300, 98], [428, 98]]);
  s += etiquetaFlecha(420, 90, 'base y prueba correctas', { anchor: 'end' });
  s += flecha([[220, 250], [428, 250]]);
  s += etiquetaFlecha(240, 242, 'base correcta, sin prueba');
  s += flecha([[220, 264], [300, 418], [428, 418]]);
  s += etiquetaFlecha(306, 410, 'falla la inicialización');
  // Tres fallas de conexión consecutivas
  s += flecha([[630, 98], [660, 98], [660, 404], [632, 404]]);
  s += flecha([[630, 250], [658, 250]]);
  s += etiquetaFlecha(668, 200, '3 fallas de conexión');
  s += etiquetaFlecha(668, 216, 'consecutivas (A41, R16)');
  // Reintento programado
  s += flecha([[500, 388], [500, 280]], { dash: '6 4' });
  s += etiquetaFlecha(370, 330, 'reintento programado', { anchor: 'start' });
  s += etiquetaFlecha(370, 346, 'exitoso (A21)', { anchor: 'start' });
  s += flecha([[630, 432], [688, 432]]);
  s += etiquetaFlecha(634, 466, 'reintentos agotados');
  s += flecha([[870, 392], [870, 30], [145, 30], [145, 220]], { dash: '6 4' });
  s += etiquetaFlecha(460, 22, 'POST /fuentes/{id}/reactivar: se inicializa de nuevo', { anchor: 'middle' });
  s += texto(20, 504, 'Las fallas de ejecución (el motor respondió con un error) no cambian el estado. Una recarga reconstruye todas las fuentes (A23).', { size: 12.5, color: TXT2, italic: true });
  png('figura_estados', svg(W, H, s), W);
}

// ---------- Descomposición de la latencia ----------
function figuraLatencia() {
  const W = 860, H = 360;
  let s = '';
  const y = 120, h = 46;
  const tramos = [
    [40, 150, 'núcleo', 'ruta · token · cuota…', AZUL_SUAVE, AZUL],
    [190, 110, 'adquisición', 'espera de conexión', GRIS_SUAVE, BORDE],
    [300, 90, 'enlace', 'parámetros', AZUL_SUAVE, AZUL],
    [390, 230, 'runtime', 'la fuente ejecuta', NARANJA_SUAVE, NARANJA],
    [620, 200, 'envelope y respuesta', 'validación · escritura', AZUL_SUAVE, AZUL],
  ];
  tramos.forEach(([x, w, t, d, f, st]) => { s += caja(x, y, w, h, [t, d], { fill: f, stroke: st, r: 2, size: 13 }); });
  const marcas = [[40, 'inicio (borde)'], [190, 't_pre_conexion'], [300, 't_post_conexion'], [390, 't_pre_runtime'], [620, 't_post_runtime'], [820, 'fin']];
  marcas.forEach(([x, m], i) => {
    s += `<line x1="${x}" x2="${x}" y1="${y - 26}" y2="${y + h + 6}" stroke="#444" stroke-width="1.2"/>`;
    const alto = i === 3 ? y - 14 : y - 32;
    if (i === 3) s += `<rect x="${x - 50}" y="${alto - 13}" width="100" height="17" fill="#fff"/>`;
    s += texto(x, i === 2 ? y - 50 : alto, m, { size: 12, anchor: i === 0 ? 'start' : i === marcas.length - 1 ? 'end' : 'middle', bold: i > 0 && i < 5 });
  });
  const llave = (x0, x1, yy, t, color) => `<path d="M${x0},${yy - 8} v8 h${x1 - x0} v-8" fill="none" stroke="${color}" stroke-width="1.6"/>` + texto((x0 + x1) / 2, yy + 18, t, { size: 13, anchor: 'middle', color, bold: true });
  s += `<path d="M40,58 v-8 h780 v8" fill="none" stroke="#444" stroke-width="1.6"/>` + texto(430, 44, 'Total = fin − inicio', { size: 13.5, anchor: 'middle', bold: true });
  s += llave(190, 300, y + h + 22, 'Adquisición', TXT2);
  s += llave(390, 620, y + h + 22, 'Runtime', NARANJA);
  s += texto(430, y + h + 74, 'Sobrecarga de procesamiento del gateway = Total − Runtime − Adquisición', { size: 14, anchor: 'middle', bold: true, color: AZUL });
  s += texto(430, y + h + 96, '(los tramos azules: núcleo, enlace, envelope y respuesta)', { size: 13, anchor: 'middle', color: TXT2 });
  s += texto(20, 330, 'Las cuatro marcas las toma el conector con reloj monótono (A28). La sobrecarga se calcula para cada petición y sus percentiles se obtienen de', { size: 12, color: TXT2, italic: true });
  s += texto(20, 348, 'esos valores individuales: el p95 de la sobrecarga no es la resta de los p95 del total, del runtime y de la adquisición.', { size: 12, color: TXT2, italic: true });
  png('figura_latencia', svg(W, H, s), W);
}

// ---------- Metodología ----------
function figuraMetodologia() {
  const W = 860, H = 600;
  let s = '';
  s += texto(205, 26, 'Metodología de desarrollo', { size: 15, bold: true, anchor: 'middle' });
  s += texto(640, 26, 'Diseño experimental de la evaluación', { size: 15, bold: true, anchor: 'middle' });
  const izq = [
    ['Release 1 · diseño y núcleo', 'decisiones A1–A44 · conector Oracle'],
    ['Release 2 · gateway funcional', 'PostgreSQL y HTTP · línea base de api-helios'],
    ['Release 3 · evaluación', 'estrés · seguridad · comparación'],
  ];
  izq.forEach((c, i) => {
    s += caja(30, 50 + i * 86, 350, 56, c, { fill: AZUL_SUAVE, stroke: AZUL });
    if (i < izq.length - 1) s += flecha([[205, 106 + i * 86], [205, 134 + i * 86]]);
  });
  s += rect(30, 316, 350, 200, { fill: '#fff', stroke: BORDE, dash: '5 4' });
  s += texto(42, 340, 'En cada release', { size: 13.5, bold: true });
  ['• Fases 0–11 con criterio de terminación verificable', '• Registro de decisiones (A1–A44) y resoluciones', '  tomadas durante la implementación (R1–R21)', '• Verificación en cinco niveles: unidad, integración,', '  invariantes como tests, caja negra de seguridad', '  y estrés', '• Hallazgos de las pruebas → corrección → repetición'].forEach((l, i) => { s += texto(42, 366 + i * 21, l, { size: 13, color: TXT2 }); });
  const der = [
    ['Hipótesis', 'unificar sin degradación significativa'],
    ['Variable de respuesta', 'sobrecarga p95 por petición (A28)'],
    ['Criterio fijado antes de los datos', 'R21 · margen = RIQ ÷ 1,349 (05/12/2026)'],
    ['Experimentos en laboratorio', 'incremental · sostenida · picos · ruptura · aislamiento'],
    ['Referencia de producción', 'línea base de api-helios · serie diaria'],
    ['Veredicto y sensibilidad', 'cumple / no concluyente · amenazas a la validez'],
  ];
  der.forEach((c, i) => {
    s += caja(470, 50 + i * 86, 340, 56, c, { fill: i === 2 ? NARANJA_SUAVE : GRIS_SUAVE, stroke: i === 2 ? NARANJA : BORDE });
    if (i < der.length - 1) s += flecha([[640, 106 + i * 86], [640, 134 + i * 86]]);
  });
  s += flecha([[380, 250], [425, 250], [425, 336], [468, 336]], { dash: '6 4' });
  s += etiquetaFlecha(386, 228, 'prototipo');
  s += etiquetaFlecha(386, 242, 'evaluado');
  png('figura_metodologia', svg(W, H, s), W);
}

// ---------- Despliegue ----------
function figuraDespliegue() {
  const W = 860, H = 520;
  let s = '';
  s += caja(30, 30, 200, 50, ['Consumidores', 'JWT del emisor central']);
  s += caja(30, 120, 200, 50, ['Balanceador', 'termina TLS · proxy confiable']);
  s += flecha([[130, 80], [130, 118]]);
  s += rect(270, 100, 330, 230, { fill: '#fbfbfb', stroke: '#444', sw: 1.6, r: 10 });
  s += texto(284, 124, 'Réplicas del gateway (N, sin estado compartido)', { size: 13.5, bold: true });
  [0, 1].forEach((i) => {
    const x = 290 + i * 155;
    s += caja(x, 140, 140, 76, ['gateway', ':8080 público', ':9090 administrativo'], { fill: AZUL_SUAVE, stroke: AZUL, size: 13 });
    s += caja(x, 236, 140, 42, ['volumen', 'snapshot.json'], { size: 12.5 });
    s += flecha([[x + 70, 216], [x + 70, 234]]);
  });
  s += texto(284, 312, 'Variables SING_* · secretos SING_SECRETO_*', { size: 12.5, color: TXT2 });
  s += flecha([[230, 145], [288, 170]]);
  s += caja(650, 120, 190, 56, ['Catálogo', 'PostgreSQL de configuración'], { fill: GRIS_SUAVE });
  s += flecha([[600, 160], [648, 150]], { dash: '6 4' });
  s += etiquetaFlecha(600, 112, 'lectura y sondeo', { size: 12, anchor: 'end' });
  s += caja(650, 30, 190, 56, ['ABM (binario aparte)', 'única vía de escritura'], { fill: '#fff' });
  s += flecha([[745, 86], [745, 118]]);
  s += caja(650, 230, 190, 50, ['Prometheus', 'lee :9090/metricas']);
  s += flecha([[648, 255], [602, 200]], { dash: '6 4' });
  s += caja(650, 300, 190, 50, ['Colector OTLP', 'opcional; no evaluado'], { dash: '5 4' });
  s += flecha([[602, 300], [648, 320]], { dash: '6 4' });
  const fuentes = [['Oracle', 'procedimientos'], ['PostgreSQL', 'funciones'], ['Servicios HTTP', 'upstream']];
  fuentes.forEach((f, i) => {
    const x = 270 + i * 115;
    s += caja(x, 400, 100, 50, f, { fill: NARANJA_SUAVE, stroke: NARANJA, size: 13 });
    s += flecha([[435, 330], [x + 50, 398]]);
  });
  s += texto(270, 478, 'Un pool por fuente y por réplica; durante una recarga conviven dos pools,', { size: 12.5, color: TXT2, italic: true });
  s += texto(270, 496, 'por lo que cada base debe admitir el doble de sesiones por réplica.', { size: 12.5, color: TXT2, italic: true });
  png('figura_despliegue', svg(W, H, s), W);
}

// ---------- Gráficos de barras horizontales simples ----------
function barrasH(nombre, filas, o) {
  const W = 820, x0 = o.x0 || 240, x1 = 720, yT = 50, alto = 22, sep = 36;
  const H = yT + filas.length * sep + 50;
  const xOf = (v) => x0 + ((v - o.min) / (o.max - o.min)) * (x1 - x0);
  let s = o.leyenda ? leyenda(x0, 26, o.leyenda) : '';
  for (const v of o.ticks) {
    s += `<line x1="${xOf(v)}" x2="${xOf(v)}" y1="${yT}" y2="${yT + filas.length * sep}" stroke="${GRILLA}"/>`;
    s += texto(xOf(v), yT + filas.length * sep + 18, o.fmt(v), { size: 12.5, anchor: 'middle', color: TXT2 });
  }
  filas.forEach(([n, v, color], i) => {
    const y = yT + 7 + i * sep;
    s += texto(x0 - 10, y + 16, n, { size: 13.5, anchor: 'end', bold: !!o.negrita && o.negrita(n) });
    s += `<rect x="${x0}" y="${y}" width="${xOf(v) - x0}" height="${alto}" fill="${color || AZUL}"/>`;
    s += texto(xOf(v) + 8, y + 16, o.valor(v), { size: 13 });
  });
  s += `<line x1="${x0}" x2="${x0}" y1="${yT}" y2="${yT + filas.length * sep}" stroke="${BORDE}"/>`;
  if (o.eje) s += texto((x0 + x1) / 2, H - 8, o.eje, { size: 13, anchor: 'middle', color: TXT2 });
  png(nombre, svg(W, H, s), W);
}

function figuraCobertura() {
  barrasH('figura_cobertura', [
    ['Autenticación', 93.3], ['Borde HTTP y límites', 91.4], ['Control de tráfico', 90.7], ['Conector Oracle', 88.8],
    ['Conector HTTP', 85.5], ['Observabilidad', 83.9], ['Conector PostgreSQL', 77.3], ['Total del proyecto', 85.5, NARANJA],
  ], { min: 0, max: 100, ticks: [0, 20, 40, 60, 80, 100], fmt: (v) => `${v} %`, valor: (v) => `${num(v)} %`, eje: 'Cobertura de sentencias (pruebas unitarias e integración, Release 3)', negrita: (n) => n === 'Total del proyecto' });
}

function figuraSensibilidad() {
  const W = 820, H = 430;
  const casos = [['Todos los días hábiles (R21)', 8.52, 8.52], ['Sin días con pérdida de llamadas', 9.45, 10.19], ['Sin días de pico', 7.60, 7.41], ['Solo agosto', 3.71, 2.97], ['Solo septiembre', 7.41, 10.75]];
  let s = leyenda(250, 26, [['margen, global', AZUL, 'barra'], ['margen, registro único', '#7fb3ec', 'barra'], ['sobrecarga del gateway', NARANJA, 'trazo']]);
  const x0 = 250, x1 = 760, yT = 50, sep = 62, max = 12, xOf = (v) => x0 + (v / max) * (x1 - x0);
  for (const v of [0, 2, 4, 6, 8, 10, 12]) {
    s += `<line x1="${xOf(v)}" x2="${xOf(v)}" y1="${yT}" y2="${yT + casos.length * sep}" stroke="${GRILLA}"/>`;
    s += texto(xOf(v), yT + casos.length * sep + 18, `${v} ms`, { size: 12.5, anchor: 'middle', color: TXT2 });
  }
  casos.forEach(([n, g, r], i) => {
    const y = yT + 8 + i * sep;
    s += texto(x0 - 10, y + 24, n, { size: 13.5, anchor: 'end' });
    s += `<rect x="${x0}" y="${y}" width="${xOf(g) - x0}" height="20" fill="${AZUL}"/>` + texto(xOf(g) + 6, y + 15, num(g, 2), { size: 12.5 });
    s += `<rect x="${x0}" y="${y + 22}" width="${xOf(r) - x0}" height="20" fill="#7fb3ec"/>` + texto(xOf(r) + 6, y + 37, num(r, 2), { size: 12.5 });
  });
  for (const [v, t, dy] of [[1.60, '1,60 global', 0], [1.34, '1,34 registro único', 16]]) {
    s += `<line x1="${xOf(v)}" x2="${xOf(v)}" y1="${yT}" y2="${yT + casos.length * sep}" stroke="${NARANJA}" stroke-width="1.8" stroke-dasharray="6 4"/>`;
  }
  s += texto(xOf(1.6) + 4, yT + casos.length * sep + 36, 'sobrecarga: 1,34 (registro único) y 1,60 ms (global)', { size: 12.5, color: NARANJA });
  s += `<line x1="${x0}" x2="${x0}" y1="${yT}" y2="${yT + casos.length * sep}" stroke="${BORDE}"/>`;
  png('figura_sensibilidad', svg(W, H, s), W);
}

function figuraMemoria() {
  const lineas = fs.readFileSync(path.join(RAIZ, 'docs/release3/estres/corridas/20261204-013226-sostenida/recursos.csv'), 'utf8').trim().split('\n').slice(1)
    .map((l) => l.split(',')).filter((r) => /gateway-estres/.test(r[1]));
  const t0 = +lineas[0][0];
  const pts = lineas.map((r) => {
    const m = r[3].match(/([\d.]+)(MiB|GiB|KiB)/);
    const mib = parseFloat(m[1]) * (m[2] === 'GiB' ? 1024 : m[2] === 'KiB' ? 1 / 1024 : 1);
    return [(+r[0] - t0) / 60, mib, parseFloat(r[2])];
  });
  const W = 820, H = 380, x0 = 70, x1 = 780, yT = 50, yB = 300;
  const tMax = pts[pts.length - 1][0];
  const xOf = (t) => x0 + (t / tMax) * (x1 - x0), yOf = (v) => yB - (v / 128) * (yB - yT);
  let s = leyenda(x0, 26, [['memoria del contenedor del gateway (MiB), límite 512 MiB', AZUL, 'barra']]);
  s += grillaY(x0, x1, [0, 32, 64, 96, 128], (v) => String(v), yOf);
  const d = pts.map((p, i) => `${i ? 'L' : 'M'}${xOf(p[0]).toFixed(1)},${yOf(p[1]).toFixed(1)}`).join(' ');
  s += `<path d="${d}" fill="none" stroke="${AZUL}" stroke-width="1.8"/>`;
  for (const t of [0, 5, 10, 15, 20, 25, 30]) {
    if (t > tMax + 0.5) continue;
    s += texto(xOf(Math.min(t, tMax)), yB + 20, `${t} min`, { size: 12.5, anchor: 'middle', color: TXT2 });
  }
  s += `<line x1="${x0}" x2="${x1}" y1="${yB}" y2="${yB}" stroke="${BORDE}"/>`;
  const max = Math.max(...pts.map((p) => p[1]));
  s += texto(x1, yOf(max) - 10, `máximo ${num(max, 0)} MiB`, { size: 12.5, anchor: 'end' });
  s += texto(26, (yT + yB) / 2, 'MiB', { size: 13, anchor: 'middle', color: TXT2, rotate: -90 });
  s += texto((x0 + x1) / 2, H - 22, 'Carga sostenida: 600 rps durante 30 minutos, 2 CPU (04/12/2026)', { size: 13, anchor: 'middle', color: TXT2 });
  png('figura_memoria', svg(W, H, s), W);
  return { muestras: pts.length, max, minutos: tMax };
}

function figuraTrazado() {
  const W = 820, H = 380;
  const datos = [['0 %', [0.58, 1.40, 1.77]], ['10 % (defecto)', [0.55, 1.30, 1.66]], ['100 %', [0.62, 1.38, 1.73]]];
  const cols = [AZUL, '#7fb3ec', NARANJA];
  let s = leyenda(90, 26, [['p50', AZUL, 'barra'], ['p95', '#7fb3ec', 'barra'], ['p99', NARANJA, 'barra']]);
  const x0 = 80, x1 = 780, yT = 50, yB = 300, max = 2;
  const yOf = (v) => yB - (v / max) * (yB - yT);
  s += grillaY(x0, x1, [0, 0.5, 1, 1.5, 2], (v) => num(v, 1), yOf);
  const banda = (x1 - x0) / datos.length, ancho = 46;
  datos.forEach(([n, vs], i) => {
    const cx = x0 + banda * (i + 0.5);
    vs.forEach((v, j) => {
      const x = cx + (j - 1.5) * (ancho + 4) + 2;
      s += `<rect x="${x}" y="${yOf(v)}" width="${ancho}" height="${yB - yOf(v)}" fill="${cols[j]}"/>`;
      s += texto(x + ancho / 2, yOf(v) - 6, num(v, 2), { size: 12.5, anchor: 'middle' });
    });
    s += texto(cx, yB + 20, `trazado ${n}`, { size: 13, anchor: 'middle', color: TXT2 });
  });
  s += `<line x1="${x0}" x2="${x1}" y1="${yB}" y2="${yB}" stroke="${BORDE}"/>`;
  s += texto(26, (yT + yB) / 2, 'Sobrecarga (ms)', { size: 13, anchor: 'middle', color: TXT2, rotate: -90 });
  s += texto((x0 + x1) / 2, H - 22, '600 rps durante 8 minutos por corrida (31/10/2026); la variación entre corridas es de unos 0,1 ms', { size: 13, anchor: 'middle', color: TXT2 });
  png('figura_trazado', svg(W, H, s), W);
}

figura1(); figura2(); figura3(); figura4(); figura5(); figura6();
figuraConceptual(); figuraER(); figuraEstados(); figuraLatencia(); figuraMetodologia(); figuraDespliegue(); figuraCobertura(); figuraSensibilidad(); figuraTrazado(); console.log('memoria', figuraMemoria());
for (const r of figura7()) console.log('control R21', r.clave, 'días', r.dias, 'mediana', r.med, 'RIQ', r.riq, 'margen', r.margen.toFixed(2));
