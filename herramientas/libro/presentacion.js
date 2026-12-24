// Genera docs/final/Presentacion_Final.pptx (defensa de 10 minutos).
// Uso: npm install pptxgenjs@4 (fuera del módulo Go) y
//   node herramientas/libro/presentacion.js <salida.pptx> <eraser_arquitectura.png> <apply_theme.js>
const pptxgen = require('pptxgenjs');
const [salida, imgEraser, rutaTema] = process.argv.slice(2);
const { applyTheme } = require(rutaTema);

const THEME = {
  name: 'Singularity',
  headFontFace: 'Cambria',
  bodyFontFace: 'Calibri',
  colors: {
    dk1: '14181F', lt1: 'FFFFFF', dk2: '2B323C', lt2: 'F3F4F6',
    accent1: 'C2660B', accent2: '6B7480', accent3: 'D9DCE1', accent4: 'FBEEE0', accent5: '2E7D5B', accent6: '9AA3AE',
    hlink: 'C2660B', folHlink: '6B7480',
  },
};

const pres = new pptxgen();
pres.layout = 'LAYOUT_16x9';
pres.author = 'Brian Nicolás Duré Aquino';
pres.title = 'Singularity Gateway';
pres.theme = { headFontFace: THEME.headFontFace, bodyFontFace: THEME.bodyFontFace };
const C = pres.SchemeColor;
const HEX = THEME.colors;
const CAB = '+mj-lt'; // fuente de títulos del tema, para cifras destacadas

pres.defineSlideMaster({
  title: 'CONTENIDO',
  background: { color: C.background1 },
  objects: [
    { placeholder: { options: { name: 'rotulo', type: 'body', x: 0.5, y: 0.28, w: 9, h: 0.28, fontSize: 11, bold: true, color: C.accent1, margin: 0 }, text: '' } },
    { placeholder: { options: { name: 'title', type: 'title', x: 0.5, y: 0.6, w: 9, h: 0.62, fontSize: 24, bold: true, color: C.text1, margin: 0, valign: 'middle', align: 'left' }, text: '' } },
    { text: { text: 'Singularity Gateway', options: { x: 0.5, y: 5.22, w: 5, h: 0.25, fontSize: 10, color: C.accent2, margin: 0 } } },
  ],
  slideNumber: { x: 9.0, y: 5.22, w: 0.5, h: 0.25, fontSize: 10, color: C.accent2, align: 'right' },
});
pres.defineSlideMaster({
  title: 'OSCURO',
  background: { color: C.text1 },
  objects: [
    { placeholder: { options: { name: 'rotulo', type: 'body', x: 0.6, y: 1.1, w: 9, h: 0.3, fontSize: 12, bold: true, color: C.accent1, margin: 0 }, text: '' } },
    { placeholder: { options: { name: 'title', type: 'title', x: 0.6, y: 1.5, w: 8.8, h: 0.95, fontSize: 40, bold: true, color: C.background1, margin: 0, valign: 'middle', align: 'left' }, text: '' } },
  ],
});

pres.defineSlideMaster({
  title: 'OSCURO_CONTENIDO',
  background: { color: C.text1 },
  objects: [
    { placeholder: { options: { name: 'rotulo', type: 'body', x: 0.5, y: 0.28, w: 9, h: 0.28, fontSize: 11, bold: true, color: C.accent1, margin: 0 }, text: '' } },
    { placeholder: { options: { name: 'title', type: 'title', x: 0.5, y: 0.6, w: 9, h: 0.62, fontSize: 24, bold: true, color: C.background1, margin: 0, valign: 'middle', align: 'left' }, text: '' } },
    { text: { text: 'Singularity Gateway', options: { x: 0.5, y: 5.22, w: 5, h: 0.25, fontSize: 10, color: C.accent6, margin: 0 } } },
  ],
  slideNumber: { x: 9.0, y: 5.22, w: 0.5, h: 0.25, fontSize: 10, color: C.accent6, align: 'right' },
});

// ---------- utilidades ----------
const t = (s, texto, o) => s.addText(texto, {
  isTextBox: true, margin: 0, valign: 'top', fontSize: 13, color: C.text2, ...o,
  objectName: o.objectName || undefined,
});
const caja = (s, o) => s.addShape(pres.shapes.ROUNDED_RECTANGLE, {
  x: o.x, y: o.y, w: o.w, h: o.h, rectRadius: o.r ?? 0.08,
  fill: { color: o.fill ?? C.background2 }, line: o.borde ? { color: o.borde, width: 1 } : { type: 'none' },
  objectName: o.objectName,
});
const flecha = (s, x1, y1, x2, y2, color = C.accent2, ancho = 1.25) => s.addShape(pres.shapes.LINE, {
  x: Math.min(x1, x2), y: Math.min(y1, y2), w: Math.abs(x2 - x1), h: Math.abs(y2 - y1),
  flipH: x2 < x1, flipV: y2 < y1, line: { color, width: ancho, endArrowType: 'triangle' },
});
const circulo = (s, x, y, d, n, fill = C.accent1) => {
  s.addShape(pres.shapes.OVAL, { x, y, w: d, h: d, fill: { color: fill }, line: { type: 'none' } });
  t(s, String(n), { x, y, w: d, h: d, align: 'center', valign: 'middle', fontSize: 13, bold: true, color: C.background1 });
};
const nueva = (rotulo, titulo, notas, master = 'CONTENIDO') => {
  const s = pres.addSlide({ masterName: master, sectionTitle: seccion });
  s.addText(rotulo, { placeholder: 'rotulo' });
  s.addText(titulo, { placeholder: 'title' });
  if (notas) s.addNotes(notas);
  return s;
};
let seccion = 'Apertura';
const sec = (n) => { seccion = n; pres.addSection({ title: n }); };

// =====================================================================
sec('Apertura');
{
  const s = nueva('PROYECTO II', 'Singularity Gateway', '[0:00–0:20] Presentación: título, autor y tutor.', 'OSCURO');
  t(s, 'Modelo unificado para la gestión de fuentes de servicios heterogéneos mediante ejecución derivada al runtime nativo', { x: 0.6, y: 2.55, w: 8.4, h: 0.9, fontSize: 18, color: C.accent3 });
  t(s, 'Brian Nicolás Duré Aquino · Tutor: [Nombre del tutor] · Facultad Politécnica — UNA · San Lorenzo, 2026', { x: 0.6, y: 4.65, w: 8.8, h: 0.4, fontSize: 12, color: C.accent6 });
}

// ---------- 2 · qué es api-helios ----------
sec('Introducción');
{
  const s = nueva('INTRODUCCIÓN · API-HELIOS', 'api-helios publica procedimientos PL/SQL por HTTP',
    '[0:20–1:00] api-helios es la capa de integración que hoy está en producción. Las aplicaciones le piden un servicio por HTTP; api-helios llama a un paquete PL/SQL, el core, que busca en tablas de configuración qué procedimiento atiende esa ruta, lo invoca y registra la petición. El procedimiento devuelve tres cosas: código HTTP, cabeceras y cuerpo, y eso vuelve al consumidor. Publicar un servicio es cargar filas de configuración y escribir el procedimiento: no hay una API nueva por servicio. Ese es el modelo que este trabajo toma como punto de partida.');
  const pasos = [
    ['Aplicaciones', 'web, móvil, sistemas internos', C.background2, C.text1, C.accent2],
    ['api-helios', 'recibe la petición HTTP · 2 réplicas en OpenShift', C.text1, C.background1, C.accent3],
    ['Core PL/SQL', 'busca la ruta en tablas de configuración, despacha y registra', C.accent4, C.text1, C.accent2],
    ['Procedimiento', 'devuelve código + cabeceras + cuerpo', C.background2, C.text1, C.accent2],
  ];
  const w = 2.0, g = 0.33;
  pasos.forEach(([tit, sub, fill, ct, cs], i) => {
    const x = 0.5 + i * (w + g);
    caja(s, { x, y: 1.45, w, h: 1.3, fill });
    t(s, tit, { x: x + 0.15, y: 1.58, w: w - 0.3, h: 0.32, fontSize: 14, bold: true, color: ct });
    t(s, sub, { x: x + 0.15, y: 1.95, w: w - 0.3, h: 0.75, fontSize: 12, color: cs });
    if (i < pasos.length - 1) flecha(s, x + w + 0.03, 2.1, x + w + g - 0.03, 2.1, C.accent1, 1.5);
  });
  // Llave "dentro de Oracle"
  caja(s, { x: 0.5 + 2 * (w + g), y: 2.85, w: 2 * w + g, h: 0.3, fill: C.background1, borde: C.accent1 });
  t(s, 'dentro de Oracle', { x: 0.5 + 2 * (w + g), y: 2.85, w: 2 * w + g, h: 0.3, align: 'center', valign: 'middle', fontSize: 11, bold: true, color: C.accent1 });
  const datos = [['122', 'servicios catalogados; 68 con tráfico'], ['4,7 M', 'solicitudes por día (285 M en 61 días)'], ['Sin API nueva', 'por servicio: se publica con filas de configuración y su procedimiento']];
  datos.forEach(([n, d], i) => {
    const x = 0.5 + i * 3.05;
    caja(s, { x, y: 3.4, w: 2.9, h: 1.5, fill: C.background2 });
    t(s, n, { x: x + 0.2, y: 3.5, w: 2.5, h: 0.6, fontSize: 28, bold: true, color: C.accent1, fontFace: CAB });
    t(s, d, { x: x + 0.2, y: 4.12, w: 2.5, h: 0.7, fontSize: 12, color: C.text2 });
  });
}

// ---------- 3 · problema ----------
{
  const s = nueva('PROBLEMA', 'api-helios funciona, pero su core vive dentro de Oracle',
    '[1:00–1:30] El modelo funciona, pero el despachador es un paquete PL/SQL: lógica de gateway alojada dentro de una de las fuentes. Por eso no puede despachar hacia PostgreSQL o hacia un servicio HTTP sin hacer de Oracle una dependencia de toda petición. La propuesta no es envolver a api-helios: es extraerle el despachador a una capa neutral.');
  [[0.5, C.background2, 'HOY · api-helios', '285 M', C.text1, 'solicitudes en producción en 61 días; 100+ servicios', 'El core es un paquete PL/SQL: enrutamiento y registro de tipos viven dentro de una de las fuentes. No puede despachar a PostgreSQL o HTTP sin depender de Oracle.', C.accent2],
   [5.1, C.accent4, 'PROPUESTA · Singularity', '×1', C.accent1, 'un conector por tipo de fuente, no un wrapper por servicio', 'Se extrae el despachador a una capa neutral respecto del runtime. En Oracle quedan las operaciones; la ejecución sigue en el motor nativo.', C.accent1]]
    .forEach(([x, fill, rot, num, cnum, sub, cuerpo, crot]) => {
      caja(s, { x, y: 1.45, w: 4.4, h: 3.45, fill });
      t(s, rot, { x: x + 0.25, y: 1.62, w: 3.9, h: 0.3, fontSize: 12, bold: true, color: crot });
      t(s, num, { x: x + 0.25, y: 1.95, w: 3.9, h: 0.7, fontSize: 40, bold: true, color: cnum, fontFace: CAB });
      t(s, sub, { x: x + 0.25, y: 2.65, w: 3.9, h: 0.5, fontSize: 13, color: C.text2 });
      t(s, cuerpo, { x: x + 0.25, y: 3.3, w: 3.9, h: 1.4, fontSize: 14, color: C.text2 });
    });
}

// ---------- 3b · frente a lo existente: la singularidad ----------
{
  const s = nueva('FRENTE A LO EXISTENTE', 'Lo que hoy está repartido converge en un solo punto',
    '[1:30–2:00] La imagen alude al nombre: una singularidad es el punto donde todo converge. Cada solución existente resuelve una parte. Kong y APISIX resuelven lo transversal, pero solo para backends HTTP. ORDS y PostgREST delegan la ejecución en el motor, pero cada uno sirve para un solo motor. MuleSoft y WSO2 cubren fuentes heterogéneas, pero ejecutan la lógica en su propio runtime. api-helios publica servicios sin escribir una API por cada uno, pero su core vive dentro de Oracle. Singularity junta las cuatro propiedades: lo transversal una sola vez, para fuentes heterogéneas, delegando la ejecución en el runtime nativo y publicando por configuración.',
    'OSCURO_CONTENIDO');
  const cx = 5.0, cy = 3.12;
  // Estrellas de fondo (posiciones fijas).
  [[1.2, 1.3], [3.6, 1.42], [8.7, 1.35], [6.3, 1.55], [9.3, 2.9], [0.3, 2.95], [0.3, 4.4], [9.6, 4.45], [8.9, 4.85], [0.9, 4.95], [4.4, 1.6], [2.6, 3.0]]
    .forEach(([x, y], i) => s.addShape(pres.shapes.OVAL, { x, y, w: i % 3 ? 0.04 : 0.06, h: i % 3 ? 0.04 : 0.06, fill: { color: C.accent6, transparency: i % 2 ? 50 : 20 }, line: { type: 'none' } }));
  // Halo: anillos concéntricos cada vez más intensos hacia el centro.
  [[3.1, 92], [2.6, 85], [2.15, 72], [1.85, 55]].forEach(([d, tr]) =>
    s.addShape(pres.shapes.OVAL, { x: cx - d / 2, y: cy - d / 2, w: d, h: d, fill: { color: C.accent1, transparency: tr }, line: { type: 'none' } }));
  // Disco de acreción: elipse completa detrás, mitad delantera por encima del horizonte.
  const dw = 4.0, dh = 0.7, rot = -10;
  const disco = { x: cx - dw / 2, y: cy - dh / 2, w: dw, h: dh, rotate: rot };
  s.addShape(pres.shapes.OVAL, { ...disco, fill: { type: 'none' }, line: { color: C.accent1, width: 3 } });
  s.addShape(pres.shapes.OVAL, { x: cx - 0.8, y: cy - 0.8, w: 1.6, h: 1.6, fill: { color: C.text1 }, line: { color: C.accent1, width: 1.5 }, objectName: 'Horizonte' });
  s.addShape(pres.shapes.ARC, { ...disco, angleRange: [0, 180], fill: { type: 'none' }, line: { color: C.accent1, width: 3 } });
  s.addShape(pres.shapes.ARC, { x: cx - 1.75, y: cy - 0.25, w: 3.5, h: 0.5, rotate: rot, angleRange: [0, 180], fill: { type: 'none' }, line: { color: C.accent4, width: 1 } });
  t(s, 'Singularity', { x: cx - 0.8, y: cy - 0.6, w: 1.6, h: 0.4, fontSize: 16, bold: true, color: C.background1, align: 'center', valign: 'middle', fontFace: CAB });
  t(s, 'un contrato', { x: cx - 0.8, y: cy - 0.22, w: 1.6, h: 0.25, fontSize: 10.5, color: C.accent3, align: 'center' });
  // Lo que cada solución aporta y dónde se queda corta.
  const cuerpos = [
    [0.5, 1.45, 'Kong · APISIX', 'lo transversal: token y cuotas', 'solo backends HTTP', [3.3, 2.05], [4.2, 2.62]],
    [0.5, 3.6, 'ORDS · PostgREST', 'la ejecución delegada en el motor', 'un solo motor cada uno', [3.3, 4.15], [4.2, 3.62]],
    [6.7, 1.45, 'MuleSoft · WSO2', 'fuentes heterogéneas', 'la lógica corre en su runtime', [6.7, 2.05], [5.8, 2.62]],
    [6.7, 3.6, 'api-helios', 'publicar sin una API por servicio', 'su core vive dentro de Oracle', [6.7, 4.15], [5.8, 3.62]],
  ];
  cuerpos.forEach(([x, y, nom, aporta, pero, [x1, y1], [x2, y2]]) => {
    caja(s, { x, y, w: 2.8, h: 1.15, fill: C.text2 });
    t(s, nom, { x: x + 0.18, y: y + 0.1, w: 2.45, h: 0.28, fontSize: 13, bold: true, color: C.background1 });
    s.addText([
      { text: '+ ', options: { bold: true, color: C.accent1 } }, { text: aporta, options: { color: C.accent3, breakLine: true } },
      { text: '− ', options: { bold: true, color: C.accent6 } }, { text: pero, options: { color: C.accent6 } },
    ], { x: x + 0.18, y: y + 0.42, w: 2.5, h: 0.66, fontSize: 11, margin: 0, isTextBox: true, valign: 'top', paraSpaceAfter: 2 });
    s.addShape(pres.shapes.LINE, { x: Math.min(x1, x2), y: Math.min(y1, y2), w: Math.abs(x2 - x1), h: Math.abs(y2 - y1), flipH: x2 < x1, flipV: y2 < y1,
      line: { color: C.accent1, width: 1.5, dashType: 'dash', endArrowType: 'triangle' } });
  });
  t(s, 'transversal + heterogéneo + delegado + por configuración, en un mismo punto', { x: 0.5, y: 4.88, w: 9, h: 0.26, fontSize: 12, italic: true, color: C.accent3, align: 'center' });
}

// ---------- 4 · objetivos e hipótesis ----------
{
  const s = nueva('OBJETIVOS E HIPÓTESIS', 'Qué se buscó demostrar',
    '[2:00–2:30] Objetivo general y los cinco específicos: el 2 y el 5 se contrastan al final (línea base y evaluación frente a ella). La hipótesis: delegar la ejecución en el runtime nativo permite unificar fuentes heterogéneas sin degradar significativamente el rendimiento. Cómo se mide: el costo propio del gateway en el p95, separado del tiempo de la fuente con cuatro marcas tomadas por el conector. El criterio se fijó antes de ver los datos de producción (R21): esa sobrecarga tiene que ser menor que la variación natural del p95 de api-helios de un día hábil a otro.');
  caja(s, { x: 0.5, y: 1.38, w: 9, h: 0.78, fill: C.text1 });
  t(s, 'OBJETIVO GENERAL', { x: 0.75, y: 1.45, w: 8.5, h: 0.22, fontSize: 10, bold: true, color: C.accent1 });
  t(s, 'Diseñar e implementar un modelo unificado de gestión de fuentes heterogéneas mediante conectores que deriven la ejecución al runtime nativo, validándolo frente a api-helios.', { x: 0.75, y: 1.68, w: 8.5, h: 0.45, fontSize: 12, color: C.background1 });
  const obj = ['Analizar las soluciones existentes', 'Relevar la línea base de api-helios', 'Diseñar el contrato de conectores', 'Implementar núcleo y conectores', 'Evaluar frente a la línea base'];
  obj.forEach((o, i) => {
    const y = 2.3 + i * 0.47;
    circulo(s, 0.5, y, 0.34, i + 1);
    t(s, o, { x: 0.98, y: y - 0.02, w: 3.6, h: 0.38, fontSize: 13, color: C.text2, valign: 'middle' });
  });
  caja(s, { x: 4.75, y: 2.3, w: 4.75, h: 2.65, fill: C.accent4 });
  t(s, 'HIPÓTESIS', { x: 5.0, y: 2.42, w: 4.3, h: 0.25, fontSize: 11, bold: true, color: C.accent1 });
  t(s, 'Delegar la ejecución en el runtime nativo de cada fuente permite unificarlas bajo un contrato único, sin degradar significativamente el rendimiento frente a la línea base de producción.', { x: 5.0, y: 2.72, w: 4.3, h: 1.05, fontSize: 13, color: C.text1 });
  t(s, 'CRITERIO DE ACEPTACIÓN (R21)', { x: 5.0, y: 3.85, w: 4.3, h: 0.25, fontSize: 11, bold: true, color: C.accent1 });
  t(s, 'Costo propio del gateway en el p95 < variación del p95 diario de api-helios (desvío robusto, días hábiles)', { x: 5.0, y: 4.12, w: 4.3, h: 0.75, fontSize: 12, color: C.text2 });
}

// ---------- 5 · estructura ----------
sec('Singularity');
{
  const s = nueva('ESTRUCTURA DE SINGULARITY', 'Lo transversal una vez; lo específico en un conector por tipo',
    '[2:30–3:20] De arriba abajo. Los consumidores llegan a un único punto de entrada. El núcleo resuelve lo que es igual para todas las fuentes: ruta, token, permiso, cuota, parámetros, validación de la respuesta y observabilidad; no conoce ningún driver ni interpreta el cuerpo. Debajo, un conector por tipo de fuente con un contrato de cuatro operaciones; el motor ejecuta. A la derecha, la configuración: el catálogo vive en PostgreSQL y se administra con el ABM, pero el núcleo no lo consulta en cada petición: arma un snapshot inmutable en memoria y lo reemplaza de forma atómica cuando cambia. Agregar un tipo de fuente es un conector nuevo; publicar un servicio, cargar filas.');
  const X = 0.5, W = 6.15;
  // Consumidores
  caja(s, { x: X, y: 1.35, w: W, h: 0.55, fill: C.background2 });
  t(s, 'Consumidores', { x: X + 0.2, y: 1.35, w: 1.6, h: 0.55, fontSize: 13, bold: true, color: C.text1, valign: 'middle' });
  t(s, 'web · móvil · sistemas internos · terceros', { x: X + 1.85, y: 1.35, w: 4.1, h: 0.55, fontSize: 12, color: C.accent2, valign: 'middle' });
  flecha(s, X + W / 2, 1.92, X + W / 2, 2.07, C.accent2);
  // Núcleo
  caja(s, { x: X, y: 2.08, w: W, h: 1.12, fill: C.text1 });
  t(s, 'Núcleo del gateway  ·  no conoce ningún driver', { x: X + 0.2, y: 2.14, w: 5.8, h: 0.28, fontSize: 13, bold: true, color: C.background1 });
  const mods = ['Ruta', 'Token y permiso', 'Cuota', 'Parámetros', 'Envelope', 'Logs y métricas'];
  mods.forEach((m, i) => {
    const w = 0.92, x = X + 0.2 + i * (w + 0.06);
    caja(s, { x, y: 2.5, w, h: 0.55, fill: C.text2, r: 0.05 });
    t(s, m, { x: x + 0.03, y: 2.5, w: w - 0.06, h: 0.55, fontSize: 11, color: C.background1, align: 'center', valign: 'middle' });
  });
  flecha(s, X + W / 2, 3.22, X + W / 2, 3.37, C.accent2);
  // Conectores
  caja(s, { x: X, y: 3.38, w: W, h: 0.78, fill: C.accent4 });
  t(s, 'Conectores · inicializar · ejecutar · traducirError · liberar', { x: X + 0.2, y: 3.43, w: 5.8, h: 0.26, fontSize: 12, bold: true, color: C.text1 });
  ['Oracle', 'PostgreSQL', 'HTTP'].forEach((c, i) => {
    const w = 1.85, x = X + 0.2 + i * (w + 0.07);
    caja(s, { x, y: 3.74, w, h: 0.33, fill: C.background1, r: 0.05 });
    t(s, c, { x, y: 3.74, w, h: 0.33, fontSize: 12, bold: true, color: C.accent1, align: 'center', valign: 'middle' });
  });
  flecha(s, X + W / 2, 4.18, X + W / 2, 4.33, C.accent1);
  t(s, 'delega', { x: X + W / 2 + 0.08, y: 4.15, w: 1, h: 0.2, fontSize: 10, color: C.accent1 });
  // Runtimes
  caja(s, { x: X, y: 4.34, w: W, h: 0.6, fill: C.background2 });
  t(s, 'Runtimes nativos', { x: X + 0.2, y: 4.34, w: 1.8, h: 0.6, fontSize: 13, bold: true, color: C.text1, valign: 'middle' });
  t(s, 'Oracle PL/SQL · PostgreSQL · servicios HTTP: ejecutan', { x: X + 1.95, y: 4.34, w: 4.0, h: 0.6, fontSize: 12, color: C.accent2, valign: 'middle' });
  // Lateral: configuración
  const LX = 6.95, LW = 2.55;
  caja(s, { x: LX, y: 1.35, w: LW, h: 2.4, fill: C.background1, borde: C.accent3 });
  t(s, 'CONFIGURACIÓN', { x: LX + 0.15, y: 1.43, w: LW - 0.3, h: 0.22, fontSize: 10, bold: true, color: C.accent1 });
  caja(s, { x: LX + 0.15, y: 1.72, w: LW - 0.3, h: 0.62, fill: C.background2, r: 0.05 });
  t(s, 'Catálogo en PostgreSQL', { x: LX + 0.25, y: 1.76, w: LW - 0.5, h: 0.26, fontSize: 12, bold: true, color: C.text1 });
  t(s, 'fuentes · servicios · parámetros', { x: LX + 0.25, y: 2.02, w: LW - 0.5, h: 0.26, fontSize: 11, color: C.accent2 });
  flecha(s, LX + LW / 2, 2.36, LX + LW / 2, 2.6, C.accent2);
  t(s, 'sondeo 60 s', { x: LX + LW / 2 + 0.08, y: 2.36, w: 1.1, h: 0.22, fontSize: 10, color: C.accent2 });
  caja(s, { x: LX + 0.15, y: 2.62, w: LW - 0.3, h: 0.95, fill: C.text1, r: 0.05 });
  t(s, 'Snapshot en memoria', { x: LX + 0.25, y: 2.67, w: LW - 0.5, h: 0.26, fontSize: 12, bold: true, color: C.background1 });
  t(s, 'inmutable, reemplazo atómico; persistido en disco sin secretos', { x: LX + 0.25, y: 2.94, w: LW - 0.5, h: 0.58, fontSize: 11, color: C.accent3 });
  flecha(s, LX - 0.02, 3.1, X + W + 0.02, 2.65, C.accent1, 1.5);
  caja(s, { x: LX, y: 3.9, w: LW, h: 1.04, fill: C.background2 });
  t(s, 'ABM', { x: LX + 0.15, y: 3.97, w: LW - 0.3, h: 0.25, fontSize: 12, bold: true, color: C.text1 });
  t(s, 'administración visual del catálogo, binario aparte: el gateway no escribe en la base', { x: LX + 0.15, y: 4.23, w: LW - 0.3, h: 0.68, fontSize: 11, color: C.text2 });
}

// ---------- 6 · cómo funciona (1/2) ----------
{
  const s = nueva('CÓMO FUNCIONA · 1 DE 2', 'Antes de tocar la fuente, el núcleo decide en memoria',
    '[3:20–4:00] Llega GET /clientes/123. El borde aplica límites de tamaño, asigna el identificador de petición y toma la marca de inicio. Después, todo pasa en memoria: la ruta se resuelve contra el snapshot; el token se valida localmente, con la clave pública del emisor, sin consultar a nadie; se verifica el permiso explícito del consumidor sobre el servicio; la cuota; y los parámetros se validan y convierten a su tipo. Cada paso puede rechazar, con un código propio, y siempre antes de pedir una conexión: una petición rechazada no le cuesta nada a la fuente.');
  caja(s, { x: 0.5, y: 1.4, w: 1.25, h: 1.55, fill: C.background2 });
  t(s, 'Consumidor', { x: 0.55, y: 1.5, w: 1.15, h: 0.3, fontSize: 12, bold: true, color: C.text1, align: 'center' });
  t(s, 'GET /clientes/123\nBearer eyJ…', { x: 0.55, y: 1.85, w: 1.15, h: 0.8, fontSize: 10, color: C.accent2, align: 'center', fontFace: 'Courier New' });
  const pasos = [
    ['Borde', 'límites · id de petición · marca de inicio', null],
    ['Ruta', 'árbol de rutas del snapshot', '404'],
    ['Token', 'firma validada localmente', '401'],
    ['Permiso', 'consumidor → servicio', '403'],
    ['Cuota', 'ventana deslizante', '429'],
    ['Parámetros', 'tipo y obligatoriedad', '400'],
  ];
  const x0 = 2.0, w = 1.12, g = 0.13;
  flecha(s, 1.77, 2.15, x0 - 0.03, 2.15, C.accent1, 1.5);
  pasos.forEach(([tit, sub, rech], i) => {
    const x = x0 + i * (w + g);
    caja(s, { x, y: 1.4, w, h: 1.55, fill: i === 0 ? C.background2 : C.text1 });
    circulo(s, x + 0.1, 1.5, 0.3, i + 1);
    t(s, tit, { x: x + 0.08, y: 1.88, w: w - 0.16, h: 0.28, fontSize: 13, bold: true, color: i === 0 ? C.text1 : C.background1 });
    t(s, sub, { x: x + 0.08, y: 2.17, w: w - 0.16, h: 0.72, fontSize: 10.5, color: i === 0 ? C.accent2 : C.accent3 });
    if (i < pasos.length - 1) flecha(s, x + w + 0.01, 2.15, x + w + g - 0.01, 2.15, C.accent1, 1.5);
    if (rech) {
      flecha(s, x + w / 2, 2.97, x + w / 2, 3.25, C.accent2);
      caja(s, { x: x + 0.08, y: 3.27, w: w - 0.16, h: 0.45, fill: C.accent4 });
      t(s, rech, { x: x + 0.08, y: 3.27, w: w - 0.16, h: 0.45, fontSize: 16, bold: true, color: C.accent1, align: 'center', valign: 'middle', fontFace: CAB });
    }
  });
  t(s, 'rechazo', { x: 0.5, y: 3.35, w: 1.25, h: 0.3, fontSize: 11, color: C.accent2, align: 'center' });
  caja(s, { x: 0.5, y: 3.95, w: 9, h: 0.95, fill: C.background2 });
  s.addText([
    { text: 'Todo en memoria.  ', options: { bold: true, color: C.text1 } },
    { text: 'No se consulta la base de configuración ni un servicio de identidad por petición. Cada rechazo sale por el mismo camino de error, con un código del vocabulario cerrado, y antes de pedir una conexión: la fuente no se entera.', options: { color: C.text2 } },
  ], { x: 0.75, y: 3.95, w: 8.5, h: 0.95, fontSize: 13, valign: 'middle', margin: 0, isTextBox: true });
}

// ---------- 7 · cómo funciona (2/2) ----------
{
  const s = nueva('CÓMO FUNCIONA · 2 DE 2', 'La fuente ejecuta; el conector mide y el núcleo devuelve',
    '[4:00–4:50] El núcleo entrega la solicitud estructurada al conector del tipo de fuente. El conector toma cuatro marcas de tiempo: al pedir la conexión, al obtenerla, justo antes de ejecutar y cuando el motor devuelve el control. Con eso se separa lo que tarda la fuente (runtime), la espera por una conexión y el costo propio del gateway: total menos runtime menos espera. Si el pool está lleno, rechaza con 503 en vez de acumular. La respuesta vuelve como terna: código, cabeceras filtradas por una lista permitida y el cuerpo sin interpretar. Un error del motor se traduce: 502 sin detalle, o 400 con el mensaje de la aplicación. Una fuente caída responde 503 al instante y se reintenta sola. Después de responder se escribe una sola línea de log por petición.');
  // Línea de tiempo segmentada
  const segs = [
    ['propio', 1.15, C.accent3, C.text1, 'ruta, auth, parámetros'],
    ['espera de conexión', 1.45, C.accent4, C.accent1, 'pool y cola · llena → 503'],
    ['propio', 1.4, C.accent3, C.text1, 'enlace de parámetros'],
    ['runtime: ejecuta la fuente', 2.2, C.text1, C.background1, 'Oracle / PostgreSQL / HTTP'],
    ['propio', 1.6, C.accent3, C.text1, 'envelope, respuesta'],
  ];
  let x = 0.75;
  const y = 1.95;
  const marcas = [];
  segs.forEach(([nom, w, fill, col, sub], i) => {
    s.addShape(pres.shapes.RECTANGLE, { x, y, w, h: 0.55, fill: { color: fill }, line: { color: C.background1, width: 1.5 } });
    t(s, nom, { x: x + 0.05, y, w: w - 0.1, h: 0.55, fontSize: 11.5, bold: true, color: col, align: 'center', valign: 'middle' });
    t(s, sub, { x: x + 0.02, y: y + 0.6, w: w - 0.04, h: 0.3, fontSize: 10, color: C.accent2, align: 'center' });
    if (i >= 1 && i <= 4) marcas.push(x);
    x += w;
  });
  ['t_pre_conexion', 't_post_conexion', 't_pre_runtime', 't_post_runtime'].forEach((m, i) => {
    const mx = marcas[i];
    s.addShape(pres.shapes.LINE, { x: mx, y: y - (i % 2 ? 0.14 : 0.36), w: 0, h: i % 2 ? 0.7 : 0.92, line: { color: C.accent1, width: 1.5, dashType: 'dash' } });
    t(s, m, { x: mx - 0.75, y: y - (i % 2 ? 0.34 : 0.56), w: 1.5, h: 0.2, fontSize: 10, color: C.accent1, align: 'center', fontFace: 'Courier New', bold: true });
  });
  t(s, 'Las cuatro marcas las toma el conector, con reloj monótono', { x: 0.5, y: 1.22, w: 9, h: 0.22, fontSize: 11, color: C.accent2, italic: true });
  caja(s, { x: 0.5, y: 2.98, w: 9, h: 0.38, fill: C.background2 });
  s.addText([
    { text: 'costo propio del gateway  =  total  −  runtime  −  espera de conexión', options: { bold: true, color: C.text1 } },
    { text: '     (lo que se compara con api-helios)', options: { color: C.accent2 } },
  ], { x: 0.75, y: 2.98, w: 8.5, h: 0.38, fontSize: 12.5, valign: 'middle', margin: 0, isTextBox: true });
  const res = [
    ['Ejecución correcta', 'código + cabeceras filtradas + cuerpo intacto: el núcleo no lo deserializa', C.background2, C.text1],
    ['Error del motor', 'traducirError: 502 sin detalle; 400 con el mensaje de la aplicación. El error nativo, solo al log', C.background2, C.text1],
    ['Fuente caída', '503 en menos de 0,5 ms, sin intentar; reintento programado y vuelta sola', C.accent4, C.accent1],
  ];
  res.forEach(([tit, d, fill, ct], i) => {
    const bx = 0.5 + i * 3.05;
    caja(s, { x: bx, y: 3.52, w: 2.9, h: 1.38, fill });
    t(s, tit, { x: bx + 0.18, y: 3.62, w: 2.55, h: 0.28, fontSize: 13, bold: true, color: ct });
    t(s, d, { x: bx + 0.18, y: 3.93, w: 2.55, h: 0.92, fontSize: 11.5, color: C.text2 });
  });
}

// ---------- 8 · ejemplo ----------
{
  const s = nueva('EJEMPLO', 'Publicar un servicio es configurarlo, no programarlo',
    '[4:50–5:30] Servicio de la semilla de desarrollo. A la izquierda, lo que se carga en el catálogo o desde el ABM: la fuente Oracle, el servicio con su ruta y su operación, y de dónde sale cada argumento. A la derecha, qué pasa al invocarlo: token y permiso, cuota, argumentos tipados enlazados por nombre, nunca concatenados; el procedimiento responde y esa respuesta vuelve sin tocar. No hubo que escribir código para este servicio.');
  t(s, '1 · CONFIGURACIÓN (catálogo)', { x: 0.5, y: 1.4, w: 4.4, h: 0.25, fontSize: 11, bold: true, color: C.accent1 });
  caja(s, { x: 0.5, y: 1.7, w: 4.4, h: 3.25, fill: C.background2 });
  const filas = [['Fuente', 'oracle-demo · tipo oracle'], ['Servicio', 'GET /clientes/{cedula}'], ['Operación', 'FUENTE.PKG_DEMO.CONSULTAR_CLIENTE'], ['Retorno', 'TERNA'],
    ['Parámetros', 'ruta cedula → P_CEDULA'], ['', 'cabecera X-Canal → P_CANAL'], ['', 'token consumidor.id → P_CONSUMIDOR'], ['Acceso', 'app-demo · 1200/min']];
  filas.forEach(([k, v], i) => {
    const y = 1.83 + i * 0.37;
    t(s, k, { x: 0.65, y, w: 1.05, h: 0.3, fontSize: 12, color: C.accent2 });
    t(s, v, { x: 1.7, y, w: 3.15, h: 0.3, fontSize: 10.5, color: C.text1, fontFace: 'Courier New' });
  });
  t(s, '2 · EJECUCIÓN', { x: 5.2, y: 1.4, w: 4.3, h: 0.25, fontSize: 11, bold: true, color: C.accent1 });
  caja(s, { x: 5.2, y: 1.7, w: 4.3, h: 0.66, fill: C.text1 });
  t(s, 'GET /clientes/4512887\nAuthorization: Bearer eyJ…\nX-Canal: movil', { x: 5.35, y: 1.74, w: 4.0, h: 0.6, fontSize: 10, color: C.background1, fontFace: 'Courier New' });
  t(s, 'token y permiso ✓ · cuota ✓ · argumentos tipados', { x: 5.2, y: 2.42, w: 4.3, h: 0.26, fontSize: 11, color: C.accent2 });
  caja(s, { x: 5.2, y: 2.73, w: 4.3, h: 0.62, fill: C.accent4 });
  t(s, 'CONSULTAR_CLIENTE(P_CEDULA => :1,\n  P_CANAL => :2, P_CONSUMIDOR => :3)', { x: 5.35, y: 2.78, w: 4.0, h: 0.55, fontSize: 10, color: C.text1, fontFace: 'Courier New' });
  t(s, 'valores enlazados, nunca concatenados', { x: 5.2, y: 3.4, w: 4.3, h: 0.26, fontSize: 11, color: C.accent2 });
  caja(s, { x: 5.2, y: 3.72, w: 4.3, h: 1.23, fill: C.text1 });
  t(s, 'HTTP/1.1 200 OK\nContent-Type: application/json\n\n{ …respuesta del procedimiento, sin tocar… }', { x: 5.35, y: 3.78, w: 4.0, h: 1.1, fontSize: 10, color: C.background1, fontFace: 'Courier New' });
}

// ---------- 9 · evaluación: capacidad ----------
sec('Evaluación');
{
  const s = nueva('EVALUACIÓN · CAPACIDAD', 'Con 1,5 CPU atiende 1300 rps con rechazos aislados',
    '[5:30–6:15] Carga incremental del 04/12 con el código final y el gateway limitado a 1,5 CPU y 512 MB: la misma cuota de CPU que una réplica de api-helios. Hasta 1300 peticiones por segundo los rechazos son aislados (3 de 104.002, el 0,003 %): p95 total de 3,2 ms, 2,1 ms propios del gateway. Desde 1600 domina la espera de conexión: el límite es el pool de 10 conexiones de la fuente, no la CPU (con 2 CPU el codo está en el mismo lugar). El exceso sale como 503; ningún 500, 502 ni 504.');
  caja(s, { x: 0.5, y: 1.4, w: 5.9, h: 3.55, fill: C.background2 });
  t(s, 'p95 total (ms) por carga (rps) · incremental con 1,5 CPU · 04/12', { x: 0.7, y: 1.5, w: 5.5, h: 0.26, fontSize: 11, bold: true, color: C.text1 });
  s.addText([
    { text: '■ ', options: { color: C.accent1 } }, { text: 'dentro de la capacidad   ', options: { color: C.accent2 } },
    { text: '■ ', options: { color: C.accent6 } }, { text: 'saturación: el exceso sale como 503', options: { color: C.accent2 } },
  ], { x: 0.7, y: 1.78, w: 5.5, h: 0.22, fontSize: 10, margin: 0, isTextBox: true });
  const datos = [[100, 3.73], [200, 2.41], [400, 1.60], [600, 1.79], [800, 2.11], [1000, 2.20], [1300, 3.19], [1600, 15.7], [2000, 40.7], [2500, 46.0]];
  const base = 4.5, alto = 2.15, k = alto / 46.0;
  s.addShape(pres.shapes.LINE, { x: 0.7, y: base, w: 5.5, h: 0, line: { color: C.accent3, width: 1 } });
  datos.forEach(([rps, v], i) => {
    const h = Math.max(v * k, 0.03), bx = 0.82 + i * 0.55;
    s.addShape(pres.shapes.RECTANGLE, { x: bx, y: base - h, w: 0.38, h, fill: { color: rps <= 1300 ? C.accent1 : C.accent6 }, line: { type: 'none' } });
    t(s, (v < 10 ? v.toFixed(2) : v.toFixed(1)).replace('.', ','), { x: bx - 0.1, y: base - h - 0.22, w: 0.58, h: 0.2, fontSize: 9.5, color: C.text2, align: 'center' });
    t(s, String(rps), { x: bx - 0.1, y: base + 0.05, w: 0.58, h: 0.2, fontSize: 9.5, color: C.accent2, align: 'center' });
  });
  const kpi = [['1300 rps', 'rechazos < 0,05 %: 2,5× el pico de producción de las dos réplicas', C.accent4], ['3,2 ms', 'p95 total a 1300 rps (2,1 ms propios del gateway)', C.background2], ['0', 'respuestas 500, 502 o 504: el exceso sale como 503', C.background2]];
  kpi.forEach(([n, d, fill], i) => {
    const y = 1.4 + i * 1.2;
    caja(s, { x: 6.7, y, w: 2.8, h: 1.08, fill });
    t(s, n, { x: 6.88, y: y + 0.08, w: 2.5, h: 0.45, fontSize: 22, bold: true, color: C.accent1, fontFace: CAB });
    t(s, d, { x: 6.88, y: y + 0.52, w: 2.5, h: 0.52, fontSize: 11, color: C.text2 });
  });
}

// ---------- 10 · evaluación: resiliencia y seguridad ----------
{
  const s = nueva('EVALUACIÓN · RESILIENCIA Y SEGURIDAD', 'Ante sobrecarga o fallas rechaza rápido y aísla',
    '[6:15–6:55] Rampa hasta 6000 rps: el proceso no cae y se recupera solo. Oracle detenido 3 minutos con carga: sus rutas responden 503 en menos de 0,5 ms y PostgreSQL y HTTP no tienen errores. Seguridad: los 62 casos de caja negra se cumplen. Extensión: dos conectores nuevos en 971 líneas sin tocar el núcleo ni el contrato. Las pruebas encontraron cuatro problemas que el diseño no cubría (R15–R18); el principal, falta de memoria con cuerpos grandes concurrentes, ya corregido.');
  const k = [['6000 rps', 'el exceso sale como 503; el proceso no cae y se recupera solo', C.background2],
    ['3 min', 'Oracle caído: sus rutas dan 503 en < 0,5 ms; PostgreSQL y HTTP sin errores', C.background2],
    ['62/62', 'casos de seguridad de caja negra: autenticación, permisos, inyección, credenciales, errores, tráfico', C.accent4],
    ['971 líneas', 'dos conectores nuevos sin tocar el núcleo ni el contrato', C.accent4]];
  k.forEach(([n, d, fill], i) => {
    const x = 0.5 + (i % 2) * 4.6, y = 1.45 + Math.floor(i / 2) * 1.45;
    caja(s, { x, y, w: 4.4, h: 1.3, fill });
    t(s, n, { x: x + 0.25, y: y + 0.15, w: 1.75, h: 1.0, fontSize: 22, bold: true, color: C.accent1, fontFace: CAB, valign: 'middle' });
    t(s, d, { x: x + 2.05, y: y + 0.15, w: 2.15, h: 1.0, fontSize: 12, color: C.text2, valign: 'middle' });
  });
  t(s, 'Las pruebas encontraron 4 problemas que el diseño no cubría (R15–R18), ya corregidos.', { x: 0.5, y: 4.5, w: 9, h: 0.4, fontSize: 13, color: C.accent2 });
}

// ---------- 11 · api-helios en producción ----------
sec('Comparación');
{
  const s = nueva('LÍNEA BASE · API-HELIOS', 'api-helios en producción: 285 millones de solicitudes',
    '[6:55–7:30] Línea base relevada (objetivo 2): 61 días, del 01/08 al 30/09/2026, dos réplicas fijas de 1,5 CPU y 4 GiB, 68 servicios con tráfico. Son los números contra los que se compara: lo que hoy tarda una petición y la demanda que el gateway tendría que soportar.');
  const k = [['94,4 ms', 'p95 global de producción', C.text1, C.background1, C.accent3], ['88,6 rps', 'carga sostenida en horario hábil', C.background2, C.text1, C.text2],
    ['518 rps', 'pico en un segundo (cierre de mes)', C.background2, C.text1, C.text2], ['0,11 %', 'respuestas 5xx', C.background2, C.text1, C.text2]];
  k.forEach(([n, d, fill, cn, cd], i) => {
    const x = 0.5 + i * 2.3;
    caja(s, { x, y: 1.5, w: 2.1, h: 2.05, fill });
    t(s, n, { x: x + 0.2, y: 1.7, w: 1.8, h: 0.7, fontSize: 26, bold: true, color: cn, fontFace: CAB });
    t(s, d, { x: x + 0.2, y: 2.55, w: 1.75, h: 0.9, fontSize: 12, color: cd });
  });
  t(s, '61 días (01/08 – 30/09/2026) · 68 servicios con tráfico · dos servicios concentran el 40 % de las solicitudes', { x: 0.5, y: 3.7, w: 9, h: 0.3, fontSize: 12, color: C.accent2 });
  caja(s, { x: 0.5, y: 4.15, w: 9, h: 0.75, fill: C.text1 });
  s.addText([
    { text: 'ENTORNO DE PRODUCCIÓN   ', options: { bold: true, color: C.accent1, fontSize: 11 } },
    { text: '2 réplicas fijas en OpenShift, 1,5 CPU y 4 GiB cada una (reserva = límite). Su registro guarda solo inicio y fin de cada petición: el costo propio de api-helios no se puede medir.', options: { color: C.background1, fontSize: 12 } },
  ], { x: 0.75, y: 4.15, w: 8.5, h: 0.75, valign: 'middle', margin: 0, isTextBox: true });
}

// ---------- 12 · comparación ----------
{
  const s = nueva('COMPARATIVA', 'El gateway agrega entre 1 % y 2 % al p95 de producción',
    '[7:30–8:30] Costo propio del gateway en el p95 (laboratorio) frente al p95 que hoy ve un consumidor de api-helios (producción). El tramo naranja es lo que agrega el gateway: entre 1 % y 2 %. Costo fijo de la capa, rechazando una ruta inexistente: 0,12 ms frente a 5,6 ms. Con la cuota de una réplica atiende 1300 rps, 2,5 veces el pico real. Criterio de aceptación (R21, fijado antes de ver los datos): 1,60 ms debe ser menor que el desvío robusto del p95 diario de producción en días hábiles. [Completar el veredicto.] No decir que es más rápido que api-helios: su costo propio no se conoce.');
  const filas = [['Registro único', 74.9, 1.34, '1,8 %'], ['Escritura', 82.0, 0.73, '0,9 %'], ['Conjunto de resultados', 149.0, 1.56, '1,0 %']];
  const esc = 4.9 / 149.0;
  filas.forEach(([n, prod, propio, pct], i) => {
    const y = 1.4 + i * 0.52;
    t(s, n, { x: 0.5, y, w: 2.0, h: 0.42, fontSize: 13, bold: true, color: C.text1, valign: 'middle' });
    s.addShape(pres.shapes.RECTANGLE, { x: 2.6, y: y + 0.07, w: prod * esc, h: 0.28, fill: { color: C.accent3 }, line: { type: 'none' } });
    s.addShape(pres.shapes.RECTANGLE, { x: 2.6, y: y + 0.07, w: Math.max(propio * esc, 0.04), h: 0.28, fill: { color: C.accent1 }, line: { type: 'none' } });
    t(s, `${prod.toFixed(1).replace('.', ',')} ms`, { x: 2.65 + prod * esc, y, w: 1.0, h: 0.42, fontSize: 11, color: C.accent2, valign: 'middle' });
    t(s, pct, { x: 8.5, y, w: 1.0, h: 0.42, fontSize: 20, bold: true, color: C.accent1, align: 'right', valign: 'middle', fontFace: CAB });
  });
  s.addText([
    { text: '■ ', options: { color: C.accent1 } }, { text: 'costo propio del gateway (laboratorio)   ', options: { color: C.accent2 } },
    { text: '■ ', options: { color: C.accent3 } }, { text: 'p95 de api-helios (producción)', options: { color: C.accent2 } },
  ], { x: 2.6, y: 2.95, w: 6.5, h: 0.22, fontSize: 10, margin: 0, isTextBox: true });
  caja(s, { x: 0.5, y: 3.27, w: 9, h: 0.38, fill: C.background2 });
  s.addText([
    { text: 'LABORATORIO   ', options: { bold: true, color: C.accent1, fontSize: 11 } },
    { text: 'gateway con 1,5 CPU (una réplica) y 512 MB · Oracle Free (2 hilos) · una sola Mac de 8 CPU, sin red', options: { color: C.text2, fontSize: 12 } },
  ], { x: 0.75, y: 3.27, w: 8.5, h: 0.38, valign: 'middle', margin: 0, isTextBox: true });
  const cajas = [['Costo fijo de la capa (p95)', '0,12 ms', 'frente a 5,6 ms de api-helios'], ['Capacidad con 1,5 CPU', '1300 rps', 'frente a un pico real de 518 rps'], ['Criterio de aceptación (R21)', '1,60 ms', 'frente al desvío robusto del p95 diario: [PENDIENTE]']];
  cajas.forEach(([r, n, d], i) => {
    const x = 0.5 + i * 3.05;
    caja(s, { x, y: 3.82, w: 2.9, h: 1.1, fill: C.text1 });
    t(s, r, { x: x + 0.2, y: 3.9, w: 2.5, h: 0.25, fontSize: 11, color: C.accent3 });
    s.addText([{ text: `${n}  `, options: { fontSize: 20, bold: true, color: C.background1, fontFace: CAB } }, { text: d, options: { fontSize: 11, color: C.accent6 } }],
      { x: x + 0.2, y: 4.18, w: 2.5, h: 0.68, margin: 0, isTextBox: true, valign: 'top' });
  });
}

// ---------- 13 · conclusión ----------
sec('Cierre');
{
  const s = nueva('CONCLUSIÓN', 'Unifica fuentes heterogéneas con un costo de capa del 1–2 %',
    '[8:30–9:40] Tres fuentes con modelos de invocación distintos se sirven con el mismo contrato, sin que el núcleo conozca ningún driver: Singularity no envuelve a api-helios, le extrae el despachador. Costo pequeño frente a la latencia actual, capacidad de sobra con los mismos recursos, degradación controlada y 62/62 en seguridad. Agregar dos tipos de fuente no tocó el núcleo. Decir las limitaciones antes de que las pregunten: hardware distinto en la comparación y el costo propio de api-helios desconocido. Trabajo futuro: comparar en el mismo ambiente y medir lo que el gateway le quita a Oracle.');
  const ok = [['Un contrato, tres runtimes', 'Oracle, PostgreSQL y HTTP; el núcleo no conoce ningún driver'], ['Costo pequeño', '1,3–1,6 ms propios en el p95; costo fijo 0,12 ms'], ['Capacidad y aislamiento', '1300 rps con 1,5 CPU; rechaza sin caer; una fuente caída no afecta a las demás'], ['Extensible y seguro', '971 líneas para dos conectores sin tocar el núcleo; 62/62 casos de seguridad']];
  ok.forEach(([tit, d], i) => {
    const y = 1.4 + i * 0.88;
    circulo(s, 0.5, y + 0.05, 0.34, '✓', C.accent5);
    t(s, tit, { x: 1.0, y, w: 4.6, h: 0.3, fontSize: 14, bold: true, color: C.text1 });
    t(s, d, { x: 1.0, y: y + 0.32, w: 4.6, h: 0.5, fontSize: 12, color: C.text2 });
  });
  caja(s, { x: 5.95, y: 1.4, w: 3.55, h: 1.6, fill: C.background2 });
  t(s, 'Limitaciones', { x: 6.15, y: 1.5, w: 3.2, h: 0.28, fontSize: 13, bold: true, color: C.text1 });
  t(s, [{ text: 'Comparación con hardware distinto', options: { bullet: { indent: 14 }, breakLine: true } }, { text: 'Costo propio de api-helios desconocido', options: { bullet: { indent: 14 }, breakLine: true } }, { text: 'Secretos sin separación por fuente (R17)', options: { bullet: { indent: 14 } } }],
    { x: 6.15, y: 1.82, w: 3.2, h: 1.1, fontSize: 11.5, color: C.text2, paraSpaceAfter: 3 });
  caja(s, { x: 5.95, y: 3.15, w: 3.55, h: 1.8, fill: C.accent4 });
  t(s, 'Trabajo futuro', { x: 6.15, y: 3.25, w: 3.2, h: 0.28, fontSize: 13, bold: true, color: C.accent1 });
  t(s, [{ text: 'Comparar en el mismo ambiente', options: { bullet: { indent: 14 }, breakLine: true } }, { text: 'Medir lo que se le quita a Oracle', options: { bullet: { indent: 14 }, breakLine: true } }, { text: 'Conector LLM y streaming', options: { bullet: { indent: 14 }, breakLine: true } }, { text: 'legacy_dispatch para migrar api-helios', options: { bullet: { indent: 14 } } }],
    { x: 6.15, y: 3.57, w: 3.2, h: 1.3, fontSize: 11.5, color: C.text2, paraSpaceAfter: 3 });
}

// ---------- 14 · gracias ----------
{
  const s = nueva('SINGULARITY GATEWAY', '¡Muchas gracias!', '[9:40–10:00] Cierre y preguntas.', 'OSCURO');
  t(s, 'Preguntas', { x: 0.6, y: 2.55, w: 8.4, h: 0.5, fontSize: 18, color: C.accent3 });
  t(s, 'Brian Nicolás Duré Aquino · Facultad Politécnica — UNA', { x: 0.6, y: 4.65, w: 8.8, h: 0.4, fontSize: 12, color: C.accent6 });
}

// =====================================================================
sec('Respaldo');
{
  const s = nueva('RESPALDO · TRABAJOS RELACIONADOS', 'Ninguna solución existente ocupa el mismo lugar');
  const col = (x, fill, tit, ct, items) => {
    caja(s, { x, y: 1.4, w: 4.4, h: 3.5, fill });
    t(s, tit, { x: x + 0.25, y: 1.52, w: 3.9, h: 0.3, fontSize: 14, bold: true, color: ct });
    t(s, items.map((it, i) => ({ text: it, options: { bullet: { indent: 14 }, breakLine: i < items.length - 1 } })), { x: x + 0.25, y: 1.9, w: 3.9, h: 2.9, fontSize: 12, color: C.text2, paraSpaceAfter: 6 });
  };
  col(0.5, C.background2, 'Dónde está cada una', C.text1, ['Kong, APISIX: lo transversal, pero solo backends HTTP; un procedimiento exige un servicio intermedio', 'ORDS, PostgREST: delegan la ejecución en el motor, pero cada uno sirve para uno', 'MuleSoft, WSO2: fuentes heterogéneas, ejecutando la lógica en su propio runtime', 'Singularity: heterogéneas y delegadas; no transforma ni orquesta']);
  col(5.1, C.accent4, 'Mismo procedimiento en ORDS', C.accent1, ['ORDS: un script PL/SQL por servicio y la terna traducida a mano; Singularity: una fila en el catálogo', 'Id no numérico: ORDS responde 555; Singularity, 400 antes de tocar la base', 'Cabeceras del procedimiento: ORDS no las transporta; Singularity sí, filtradas', 'Latencia bajo la misma carga: [PENDIENTE]']);
}
{
  const s = nueva('RESPALDO · ANTECEDENTE MÁS CERCANO', '¿No es esto Hasura DDN?');
  const col = (x, fill, tit, ct, items) => {
    caja(s, { x, y: 1.4, w: 4.4, h: 3.5, fill });
    t(s, tit, { x: x + 0.25, y: 1.52, w: 3.9, h: 0.3, fontSize: 14, bold: true, color: ct });
    t(s, items.map((it, i) => ({ text: it, options: { bullet: { indent: 14 }, breakLine: i < items.length - 1 } })), { x: x + 0.25, y: 1.9, w: 3.9, h: 2.9, fontSize: 12, color: C.text2, paraSpaceAfter: 6 });
  };
  col(0.5, C.background2, 'En qué coinciden', C.text1, ['El motor no conoce ninguna fuente', 'Todo pasa por conectores con una especificación abierta', 'La ejecución se empuja a la fuente', 'Un conector por tipo de fuente']);
  col(5.1, C.accent4, 'En qué difieren', C.accent1, ['Hasura: conectores como servicios HTTP aparte, un salto de red por petición; Singularity: en el mismo proceso', 'Hasura planifica y compone consultas sobre un modelo de datos (GraphQL)', 'Singularity invoca servicios que ya existen en la fuente', 'Singularity no interpreta la respuesta: el cuerpo viaja opaco']);
}
{
  const s = nueva('RESPALDO · DIAGRAMA ORIGINAL (ERASER)', 'Arquitectura en capas del diseño de Release 1');
  // 3261 × 2704 px
  const h = 3.55, w = h * 3261 / 2704;
  s.addImage({ path: imgEraser, x: (10 - w) / 2, y: 1.3, w, h, altText: 'Diagrama de arquitectura en capas de Singularity Gateway (Release 1), hecho en Eraser' });
  t(s, 'Incluye el conector LLM previsto en Release 1; quedó para la etapa de mejoras.', { x: 0.5, y: 4.93, w: 9, h: 0.22, fontSize: 10, color: C.accent2, italic: true });
}

pres.writeFile({ fileName: salida }).then(async () => {
  await applyTheme(salida, THEME);
  console.log('escrito', salida);
});
