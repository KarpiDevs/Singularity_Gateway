// Genera el informe final .docx a partir de docs/final/libro/*.md (subconjunto de Markdown).
// Formato de la plantilla de Proyecto II de la FP-UNA (PROY2_GESTIONATALENTO.docx):
// Times New Roman 12, interlineado doble, justificado, márgenes de 2,54 cm, capítulos
// en mayúsculas centrados con numeración romana y número de página abajo a la derecha.
// Uso: npm install docx@9 (fuera del módulo Go) y
//   node herramientas/libro/generar.js docs/final/libro docs/final/Informe_Final_borrador.docx
const fs = require('fs');
const path = require('path');
const d = require('docx');
const {
  Document, Packer, Paragraph, TextRun, HeadingLevel, Table, TableRow, TableCell, WidthType,
  ShadingType, AlignmentType, PageBreak, TableOfContents, Footer, PageNumber, LevelFormat,
  BorderStyle, ImageRun, StyleLevel, PageOrientation,
} = d;

const [dirLibro, salida] = process.argv.slice(2);
const FUENTE = 'Times New Roman';
const NEGRO = '111111';
const SANGRIA = 720; // sangría izquierda del cuerpo, como la plantilla
const ANCHO_VERTICAL = 11906 - 2 * 1440 - SANGRIA; // A4, márgenes de 2,54 cm, menos la sangría
const ANCHO_HORIZONTAL = 16838 - 2 * 1440 - SANGRIA; // A4 apaisada, para las tablas anchas
let ANCHO = ANCHO_VERTICAL;
const DOBLE = { line: 480, before: 0, after: 0 };

const ROMANOS = ['I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X', 'XI', 'XII'];
let capitulo = 0;
let enReferencias = false; // APA: sin viñetas, sangría francesa, sin justificar
let nTabla = 0, nFigura = 0;

// Epígrafes como en la plantilla: «Figura N.» en negrita y el título en redonda, 11 pt.
// Las tablas lo llevan arriba; las figuras, abajo. Cada uno tiene su estilo para que
// los índices de figuras y de tablas sean campos TOC por estilo.
function epigrafe(tipo, n, titulo) {
  const tabla = tipo === 'Tabla';
  return new Paragraph({
    style: tabla ? 'EpigrafeTabla' : 'EpigrafeFigura',
    keepNext: tabla,
    children: [new TextRun({ text: `${tipo} ${n}. `, bold: true }), new TextRun(titulo)],
  });
}

// Tamaño del PNG (cabecera IHDR) para escalarlo al ancho del cuerpo.
function imagen(ruta) {
  const datos = fs.readFileSync(ruta);
  const w = datos.readUInt32BE(16), h = datos.readUInt32BE(20);
  // DXA → píxeles a 96 ppp; una imagen vertical (p. ej. un documento escaneado)
  // se limita en alto para que entre en la página junto con su epígrafe.
  const altoMax = 760;
  let ancho = Math.round(ANCHO / 15);
  if ((ancho * h) / w > altoMax) ancho = Math.round((altoMax * w) / h);
  return new Paragraph({
    alignment: AlignmentType.CENTER, keepNext: true, indent: { left: SANGRIA, firstLine: 0 },
    spacing: { line: 240, before: 240, after: 60 },
    children: [new ImageRun({ type: 'png', data: datos, transformation: { width: ancho, height: Math.round((ancho * h) / w) } })],
  });
}

function inline(texto, base = {}) {
  // **negrita**, *cursiva*, `código`, [texto](url)
  const runs = [];
  const re = /(\*\*[^*]+\*\*|`[^`]+`|\*[^*\s][^*]*\*|\[[^\]]+\]\([^)]+\))/g;
  let i = 0, m;
  while ((m = re.exec(texto))) {
    if (m.index > i) runs.push(new TextRun({ text: texto.slice(i, m.index), ...base }));
    const t = m[0];
    if (t.startsWith('**')) runs.push(...inline(t.slice(2, -2), { ...base, bold: true }));
    else if (t.startsWith('`')) runs.push(new TextRun({ text: t.slice(1, -1), font: 'Consolas', ...base, size: (base.size || 24) - 4 }));
    else if (t.startsWith('[')) { const mm = t.match(/\[([^\]]+)\]\(([^)]+)\)/); runs.push(new TextRun({ text: mm[1], ...base })); }
    else runs.push(new TextRun({ text: t.slice(1, -1), italics: true, ...base }));
    i = m.index + t.length;
  }
  if (i < texto.length) runs.push(new TextRun({ text: texto.slice(i), ...base }));
  return runs;
}

function celdas(linea) {
  return linea.trim().replace(/^\|/, '').replace(/\|$/, '').split('|').map((c) => c.trim());
}

function tabla(filas) {
  const enc = celdas(filas[0]);
  const cuerpo = filas.slice(2).map(celdas);
  const n = enc.length;
  // Peso por columna: la palabra más larga (para no partirla) o la mitad del
  // texto más largo, lo que sea mayor; tope de 60 caracteres.
  const limpio = (t) => (t || '').replace(/[*`]/g, '');
  const largo = Array.from({ length: n }, (_, j) => {
    const textos = [enc, ...cuerpo].map((r) => limpio(r[j]));
    const palabra = Math.max(4, ...textos.flatMap((t) => t.split(/\s+/).map((w) => w.length)));
    const texto = Math.min(60, Math.max(...textos.map((t) => t.length)));
    return Math.max(palabra + 2, texto / 2);
  });
  const total = largo.reduce((a, b) => a + b, 0);
  const anchos = largo.map((l) => Math.floor((l / total) * ANCHO));
  anchos[n - 1] += ANCHO - anchos.reduce((a, b) => a + b, 0);
  const borde = { style: BorderStyle.SINGLE, size: 4, color: '000000' };
  const bordes = { top: borde, bottom: borde, left: borde, right: borde };
  const fila = (cs, esEnc) => new TableRow({
    tableHeader: esEnc,
    cantSplit: true,
    children: Array.from({ length: n }, (_, j) => new TableCell({
      width: { size: anchos[j], type: WidthType.DXA },
      borders: bordes,
      shading: esEnc ? { type: ShadingType.CLEAR, color: 'auto', fill: 'D9D9D9' } : undefined,
      margins: { top: 40, bottom: 40, left: 80, right: 80 },
      children: [new Paragraph({ spacing: { before: 0, after: 0, line: 240 }, alignment: AlignmentType.LEFT, children: inline(cs[j] || '', { size: 20, bold: esEnc || undefined }) })],
    })),
  });
  return new Table({
    width: { size: ANCHO, type: WidthType.DXA },
    columnWidths: anchos,
    indent: { size: SANGRIA, type: WidthType.DXA },
    rows: [fila(enc, true), ...cuerpo.map((c) => fila(c, false))],
  });
}

// «1. Introducción» → «I. INTRODUCCIÓN»; un capítulo sin número («Referencias»)
// toma el siguiente romano, como BIBLIOGRAFÍA y ANEXOS en la plantilla.
function tituloCapitulo(t) {
  capitulo++;
  return `${ROMANOS[capitulo - 1]}. ${t.replace(/^\d+\.\s*/, '').toUpperCase()}`;
}

function bloques(md, dir) {
  const out = [];
  const lineas = md.split('\n');
  let k = 0;
  const NIVELES = [HeadingLevel.HEADING_1, HeadingLevel.HEADING_2, HeadingLevel.HEADING_3, HeadingLevel.HEADING_4];
  while (k < lineas.length) {
    const l = lineas[k];
    // «::: horizontal» … «:::» encierra contenido que va en páginas apaisadas.
    if (/^:::\s*horizontal\s*$/.test(l)) { ANCHO = ANCHO_HORIZONTAL; out.push({ seccion: 'horizontal' }); k++; continue; }
    if (/^:::\s*$/.test(l)) { ANCHO = ANCHO_VERTICAL; out.push({ seccion: 'vertical' }); k++; continue; }
    if (/^```/.test(l)) {
      const cod = [];
      k++;
      while (k < lineas.length && !/^```/.test(lineas[k])) cod.push(lineas[k++]);
      k++;
      for (const c of cod) out.push(new Paragraph({ indent: { left: SANGRIA }, spacing: { before: 0, after: 0, line: 240 }, alignment: AlignmentType.LEFT, shading: { type: ShadingType.CLEAR, color: 'auto', fill: 'F2F2F2' }, children: [new TextRun({ text: c || ' ', font: 'Consolas', size: 16 })] }));
      out.push(new Paragraph({ spacing: { before: 0, after: 120 }, children: [] }));
      continue;
    }
    const h = l.match(/^(#{1,4}) (.*)/);
    if (h) {
      const nivel = h[1].length;
      if (nivel === 1) enReferencias = /^Referencias$/i.test(h[2].trim());
      const texto = nivel === 1 ? tituloCapitulo(h[2]) : h[2];
      out.push(new Paragraph({ heading: NIVELES[nivel - 1], pageBreakBefore: nivel === 1, children: inline(texto) }));
      k++; continue;
    }
    const ep = l.match(/^Tabla: (.+)$/);
    if (ep) { out.push(epigrafe('Tabla', ++nTabla, ep[1].trim())); k++; continue; }
    const im = l.match(/^!\[([^\]]+)\]\(([^)]+)\)\s*$/);
    if (im) {
      out.push(imagen(path.join(dir, im[2])));
      out.push(epigrafe('Figura', ++nFigura, im[1].trim()));
      k++; continue;
    }
    if (/^\|/.test(l)) {
      const filas = [];
      while (k < lineas.length && /^\|/.test(lineas[k])) filas.push(lineas[k++]);
      out.push(tabla(filas));
      out.push(new Paragraph({ spacing: { before: 0, after: 240 }, children: [] }));
      continue;
    }
    if (/^> /.test(l)) {
      const txt = [];
      while (k < lineas.length && /^> /.test(lineas[k])) txt.push(lineas[k++].slice(2));
      const pendiente = /PENDIENTE/.test(txt.join(' '));
      out.push(new Paragraph({
        indent: { left: SANGRIA + 360 },
        spacing: { line: 360, before: 120, after: 120 },
        shading: pendiente ? { type: ShadingType.CLEAR, color: 'auto', fill: 'FFF2CC' } : undefined,
        border: { left: { style: BorderStyle.SINGLE, size: 12, color: pendiente ? 'BF9000' : '808080', space: 8 } },
        children: inline(txt.join(' '), { italics: !pendiente || undefined }),
      }));
      continue;
    }
    const li = l.match(/^(\s*)([-*]|\d+\.) (.*)/);
    if (li && enReferencias) {
      out.push(new Paragraph({ alignment: AlignmentType.LEFT, indent: { left: SANGRIA + 720, hanging: 720 }, spacing: { line: 360, before: 0, after: 120 }, children: inline(li[3]) }));
      k++; continue;
    }
    if (li) {
      const nivel = Math.min(1, Math.floor(li[1].length / 2));
      const numerada = /\d+\./.test(li[2]);
      out.push(new Paragraph({
        numbering: { reference: numerada ? 'numeros' : 'vinetas', level: nivel, instance: numerada ? lista : undefined },
        spacing: { line: 360, before: 0, after: 60 },
        children: inline(li[3]),
      }));
      k++;
      if (!(k < lineas.length && /^\s*([-*]|\d+\.) /.test(lineas[k]))) lista++;
      continue;
    }
    if (l.trim() === '') { k++; continue; }
    const par = [];
    while (k < lineas.length && lineas[k].trim() !== '' && !/^(#|\||> |```|:::|\s*([-*]|\d+\.) |Tabla: |!\[)/.test(lineas[k])) par.push(lineas[k++]);
    out.push(new Paragraph({ indent: { left: SANGRIA, firstLine: 284 }, children: inline(par.join(' ')) }));
  }
  return out;
}
let lista = 1;

const linea = (text, opts = {}) => new Paragraph({
  alignment: AlignmentType.CENTER,
  indent: { left: 0, firstLine: 0 },
  spacing: { line: 360, before: opts.antes || 0, after: opts.despues || 0 },
  children: [new TextRun({ text, color: NEGRO, ...opts.run })],
});
const RESUMEN = [
  "La integración de servicios heterogéneos suele requerir componentes intermedios que replican, para cada fuente, responsabilidades de autenticación, autorización, control de tráfico, manejo de errores y observabilidad. Este trabajo presenta el diseño, la implementación y la evaluación de Singularity Gateway, un modelo unificado basado en conectores que derivan la ejecución al runtime nativo de cada fuente y no interpretan el cuerpo de la respuesta.",
  "El modelo separa un núcleo independiente del tipo de fuente de un conector por tipo. El prototipo, escrito en Go, integra procedimientos almacenados de Oracle, funciones de PostgreSQL y servicios HTTP; los conectores de PostgreSQL y HTTP se incorporaron sin modificar el núcleo. Como referencia se analizó api-helios, una capa de integración en producción que registró más de 285 millones de solicitudes en 61 días.",
  "En el laboratorio, con la cuota de CPU de una réplica de api-helios, el prototipo atendió 1300 solicitudes por segundo durante un escalón de carga incremental de 90 segundos, con menos del 0,05 % de rechazos. A 1000 solicitudes por segundo, la sobrecarga de procesamiento del gateway en el percentil 95 fue de 1,60 ms, inferior al margen de variabilidad diaria de producción, de 8,52 ms, que constituía el criterio de aceptación fijado antes de conocer los datos. El prototipo superó además los 62 casos de seguridad definidos.",
  "Los resultados aportan evidencia favorable sobre la viabilidad, la eficiencia y la extensibilidad del modelo para los tres tipos de fuente implementados. Como la comparación cruza mediciones de laboratorio y de producción, el resultado vale como orden de magnitud y no constituye una prueba estadística de equivalencia entre ambos sistemas.",
];
const ABSTRACT = [
  "Integrating heterogeneous services often requires intermediary components that duplicate, for each source, authentication, authorization, traffic control, error handling and observability. This work presents the design, implementation and evaluation of Singularity Gateway, a unified connector-based integration model that delegates execution to each source's native runtime and does not interpret the response body.",
  "The model separates a source-type-independent core from one connector per source type. The Go prototype integrates Oracle stored procedures, PostgreSQL functions and HTTP services; the PostgreSQL and HTTP connectors were added without modifying the core. The production baseline, api-helios, comprised more than 285 million requests over 61 days.",
  "Under laboratory conditions, with the CPU quota of one api-helios replica, the prototype handled 1,300 requests per second during a 90-second incremental load step, with fewer than 0.05% of requests rejected. At 1,000 requests per second, the gateway processing overhead at the 95th percentile was 1.60 ms, below the 8.52 ms daily variability margin of production, which was the acceptance criterion set before the data were known. The prototype also passed all 62 defined security cases.",
  "The results provide favorable evidence of the feasibility, efficiency and extensibility of the model for the three source types implemented. Because the comparison crosses laboratory and production measurements, the result holds as an order of magnitude and is not a statistical test of equivalence between the two systems.",
];
const parrafo = (text) => new Paragraph({ indent: { left: 0, firstLine: 284 }, spacing: { line: 360, after: 120 }, children: [new TextRun(text)] });
// Títulos de las páginas preliminares: como los de capítulo, pero fuera del índice.
const preliminar = (text) => new Paragraph({
  alignment: AlignmentType.CENTER, pageBreakBefore: true, indent: { left: 0, firstLine: 0 }, spacing: { line: 480, after: 240 },
  children: [new TextRun({ text, bold: true, size: 28, color: NEGRO })],
});

const logo = fs.readFileSync(path.join(__dirname, 'logo_fpuna.png'));
const portada = [
  new Paragraph({ alignment: AlignmentType.CENTER, spacing: { before: 0, after: 400 }, children: [new ImageRun({ type: 'png', data: logo, transformation: { width: 147, height: 216 } })] }),
  linea('Singularity Gateway:', { run: { bold: true, size: 32 } }),
  linea('Modelo Unificado para Gestión de Fuentes de Servicios Heterogéneos mediante Ejecución Derivada al Runtime Nativo', { despues: 600, run: { bold: true, size: 32 } }),
  linea('Nombre y Apellido', { despues: 200, run: { bold: true } }),
  linea('Duré Aquino, Brian Nicolás', { despues: 400, run: { size: 26 } }),
  linea('Tutora', { despues: 200, run: { bold: true } }),
  linea('Prof. Romina Rojas Moreno', { despues: 600, run: { size: 26 } }),
  linea('UNIVERSIDAD NACIONAL DE ASUNCIÓN', { run: { bold: true } }),
  linea('FACULTAD POLITÉCNICA', { run: { bold: true } }),
  linea('Licenciatura en Ciencias Informáticas', { despues: 400 }),
  linea('San Lorenzo, Paraguay'),
  linea('Diciembre, 2026'),
];

const preliminares = [
  preliminar('RESUMEN'),
  ...RESUMEN.map(parrafo),
  new Paragraph({ indent: { left: 0, firstLine: 0 }, spacing: { before: 240 }, children: [new TextRun({ text: 'Palabras clave: ', bold: true }), new TextRun('integración de servicios, API gateway, arquitectura de conectores, ejecución delegada, evaluación de rendimiento.')] }),
  preliminar('ABSTRACT'),
  ...ABSTRACT.map(parrafo),
  new Paragraph({ indent: { left: 0, firstLine: 0 }, spacing: { before: 240 }, children: [new TextRun({ text: 'Keywords: ', bold: true }), new TextRun('service integration, API gateway, connector architecture, delegated execution, performance evaluation.')] }),
  preliminar('AGRADECIMIENTOS'),
  preliminar('DEDICATORIAS'),
  preliminar('ÍNDICE DE CONTENIDO'),
  new TableOfContents('Índice de contenido', { hyperlink: true, headingStyleRange: '1-3' }),
  preliminar('ÍNDICE DE FIGURAS'),
  new TableOfContents('Índice de figuras', { hyperlink: true, stylesWithLevels: [new StyleLevel('EpigrafeFigura', 1)] }),
  preliminar('ÍNDICE DE TABLAS'),
  new TableOfContents('Índice de tablas', { hyperlink: true, stylesWithLevels: [new StyleLevel('EpigrafeTabla', 1)] }),
  preliminar('LISTA DE ABREVIATURAS Y SIGLAS'),
  ...bloques(fs.readFileSync(path.join(__dirname, 'siglas.md'), 'utf8'), __dirname),
];

// Referencias cruzadas: «Tabla: … {#tab:id}» y «![…](…){#fig:id}» se numeran en orden de
// aparición; «@tab:id» y «@fig:id» en el texto se reemplazan por su número.
const archivos = fs.readdirSync(dirLibro).filter((f) => f.endsWith('.md')).sort();
const textos = archivos.map((f) => fs.readFileSync(path.join(dirLibro, f), 'utf8'));
const refs = {};
{
  let t = 0, fg = 0;
  for (const md of textos) for (const l of md.split('\n')) {
    if (/^Tabla: /.test(l)) { t++; const m = l.match(/\{#(tab:[\w-]+)\}/); if (m) refs[m[1]] = t; }
    if (/^!\[/.test(l)) { fg++; const m = l.match(/\{#(fig:[\w-]+)\}/); if (m) refs[m[1]] = fg; }
  }
}
const resolver = (md) => md.replace(/\s*\{#(?:tab|fig):[\w-]+\}/g, '').replace(/@((?:tab|fig):[\w-]+)/g, (_, id) => {
  if (!(id in refs)) throw new Error('referencia sin destino: ' + id);
  return String(refs[id]);
});
const cuerpo = [];
for (const md of textos) cuerpo.push(...bloques(resolver(md), dirLibro));
console.log('tablas', nTabla, 'figuras', nFigura);
// El cuerpo se parte en secciones verticales y apaisadas según los marcadores «:::».
const tramos = [{ horizontal: false, hijos: [] }];
for (const b of cuerpo) {
  if (b && b.seccion) tramos.push({ horizontal: b.seccion === 'horizontal', hijos: [] });
  else tramos[tramos.length - 1].hijos.push(b);
}

const negrita = { font: FUENTE, size: 24, bold: true, color: NEGRO };
const titulo = (run, paragraph) => ({ basedOn: 'Normal', next: 'Normal', quickFormat: true, run, paragraph: { keepNext: true, keepLines: true, ...paragraph } });
const toc = (id, nivel) => ({ id, name: `toc ${nivel}`, basedOn: 'Normal', next: 'Normal', paragraph: { indent: { left: (nivel - 1) * 360, firstLine: 0 }, spacing: { before: 60, after: 0, line: 240 }, alignment: AlignmentType.LEFT } });
const pagina = { size: { width: 11906, height: 16838 }, margin: { top: 1440, bottom: 1440, left: 1440, right: 1440, header: 720, footer: 720 } };
const apaisada = { ...pagina, size: { width: 11906, height: 16838, orientation: PageOrientation.LANDSCAPE } };
const pie = () => ({ default: new Footer({ children: [new Paragraph({ alignment: AlignmentType.RIGHT, spacing: { line: 240 }, children: [new TextRun({ children: [PageNumber.CURRENT] })] })] }) });

const doc = new Document({
  creator: 'Brian Nicolás Duré Aquino',
  title: 'Singularity Gateway',
  features: { updateFields: true },
  styles: {
    default: { document: { run: { font: FUENTE, size: 24 }, paragraph: { spacing: DOBLE, alignment: AlignmentType.JUSTIFIED } } },
    paragraphStyles: [
      { id: 'Heading1', name: 'Heading 1', ...titulo({ ...negrita, size: 28 }, { alignment: AlignmentType.CENTER, spacing: { before: 0, after: 240, line: 480 }, indent: { left: 0, firstLine: 0 }, outlineLevel: 0 }) },
      { id: 'Heading2', name: 'Heading 2', ...titulo(negrita, { alignment: AlignmentType.LEFT, spacing: { before: 240, after: 0, line: 480 }, indent: { left: SANGRIA }, outlineLevel: 1 }) },
      { id: 'Heading3', name: 'Heading 3', ...titulo(negrita, { alignment: AlignmentType.LEFT, spacing: { before: 120, after: 0, line: 480 }, indent: { left: SANGRIA }, outlineLevel: 2 }) },
      { id: 'Heading4', name: 'Heading 4', ...titulo({ ...negrita, italics: true }, { alignment: AlignmentType.LEFT, spacing: { before: 120, after: 0, line: 360 }, indent: { left: SANGRIA }, outlineLevel: 3 }) },
      toc('TOC1', 1), toc('TOC2', 2), toc('TOC3', 3),
      { id: 'EpigrafeTabla', name: 'EpigrafeTabla', basedOn: 'Normal', next: 'Normal', run: { size: 22, color: NEGRO }, paragraph: { alignment: AlignmentType.LEFT, indent: { left: SANGRIA, firstLine: 0 }, spacing: { before: 240, after: 120, line: 240 } } },
      { id: 'EpigrafeFigura', name: 'EpigrafeFigura', basedOn: 'Normal', next: 'Normal', run: { size: 22, color: NEGRO }, paragraph: { alignment: AlignmentType.CENTER, indent: { left: SANGRIA, firstLine: 0 }, spacing: { before: 0, after: 360, line: 240 } } },
    ],
  },
  numbering: {
    config: [
      { reference: 'vinetas', levels: [
        { level: 0, format: LevelFormat.BULLET, text: '•', alignment: AlignmentType.LEFT, style: { paragraph: { indent: { left: SANGRIA + 360, hanging: 270 } } } },
        { level: 1, format: LevelFormat.BULLET, text: '◦', alignment: AlignmentType.LEFT, style: { paragraph: { indent: { left: SANGRIA + 900, hanging: 270 } } } },
      ] },
      { reference: 'numeros', levels: [
        { level: 0, format: LevelFormat.DECIMAL, text: '%1.', alignment: AlignmentType.LEFT, style: { paragraph: { indent: { left: SANGRIA + 360, hanging: 360 } } } },
        { level: 1, format: LevelFormat.BULLET, text: '•', alignment: AlignmentType.LEFT, style: { paragraph: { indent: { left: SANGRIA + 900, hanging: 270 } } } },
      ] },
    ],
  },
  sections: [
    // La portada no lleva número, pero cuenta como página 1 (índice de la plantilla).
    { properties: { page: { ...pagina, pageNumbers: { start: 1 } } }, children: portada },
    { properties: { page: pagina }, footers: pie(), children: [...preliminares, ...tramos[0].hijos] },
    ...tramos.slice(1).filter((t) => t.hijos.length).map((t) => ({ properties: { page: t.horizontal ? apaisada : pagina }, footers: pie(), children: t.hijos })),
  ],
});

Packer.toBuffer(doc).then((b) => { fs.writeFileSync(salida, b); console.log('escrito', salida, b.length, 'bytes'); });
