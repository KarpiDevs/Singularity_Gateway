-- Semilla de desarrollo (A44 §3). Ejercita cada origen de parámetro:
-- PATH, QUERY, HEADER, BODY, CONTEXTO y CONSTANTE, y cada tipo_dato de A40.
-- Las operaciones Oracle existen en la base de pruebas creada por el test de
-- integración del conector (fase 7): esquema FUENTE, paquete PKG_DEMO.

INSERT INTO sing_fuentes_servicios (nombre, descripcion, tipo_fuente, estado, detalles_conexion) VALUES
('oracle-demo', 'Oracle Free del compose de desarrollo', 'oracle', 'PUBLICADO', '{
  "conexion": {
    "cadena": "oracle:1521/FREEPDB1",
    "usuario": "fuente",
    "clave": {"$secreto": "ORACLE_DEMO_CLAVE"}
  },
  "pool": {"max_abiertas": 10, "max_ociosas": 2, "vida_maxima_s": 900, "factor_cola": 2},
  "verificacion": {"operacion": "FUENTE.PKG_DEMO.SALUD", "forma_retorno": "TERNA", "tiempo_maximo_s": 5},
  "modo_invocacion": "direct"
}'),
-- A14: passthrough wildcard. Queda en BORRADOR hasta el conector HTTP (Release 2).
('erp-http', 'API upstream de ejemplo para passthrough', 'http', 'BORRADOR', '{
  "base": "http://erp.interno:8080",
  "credencial": {"$secreto": "ERP_TOKEN"}
}');

INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno, estado, cuota_por_minuto, plazo_ms)
SELECT id_fuente, v.nombre, v.metodo, v.endpoint, v.operacion, v.forma, 'PUBLICADO', v.cuota, v.plazo
FROM sing_fuentes_servicios f,
     (VALUES
        ('clientes-consultar',   'GET',  '/clientes/{cedula}',                'FUENTE.PKG_DEMO.CONSULTAR_CLIENTE', 'TERNA',     600,  5000),
        ('clientes-alta',        'POST', '/clientes',                         'FUENTE.PKG_DEMO.ALTA_CLIENTE',      'JSON_CLOB', 120,  10000),
        ('movimientos-listar',   'GET',  '/cuentas/{numero}/movimientos',     'FUENTE.PKG_DEMO.MOVIMIENTOS',       'JSON_CLOB', NULL, NULL)
     ) AS v(nombre, metodo, endpoint, operacion, forma, cuota, plazo)
WHERE f.nombre = 'oracle-demo';

INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, estado)
SELECT id_fuente, 'erp-passthrough', 'GET', '/proxy/erp/**', '/', 'BORRADOR'
FROM sing_fuentes_servicios WHERE nombre = 'erp-http';

INSERT INTO sing_servicios_parametros
    (id_servicio, orden, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato, obligatorio, valor_defecto)
SELECT s.id_servicio, v.orden, v.origen, v.nombre_origen, v.nombre_destino, v.destino, v.tipo, v.obligatorio, v.defecto
FROM sing_servicios s
JOIN (VALUES
    -- GET /clientes/{cedula}: PATH, QUERY, HEADER, CONTEXTO, CONSTANTE
    ('clientes-consultar', 1, 'PATH',      'cedula',            'P_CEDULA',     'PARAM_DB', 'CADENA',     true,  NULL),
    ('clientes-consultar', 2, 'QUERY',     'incluir_inactivos', 'P_INACTIVOS',  'PARAM_DB', 'BOOLEANO',   false, 'false'),
    ('clientes-consultar', 3, 'HEADER',    'X-Canal',           'P_CANAL',      'PARAM_DB', 'CADENA',     false, NULL),
    ('clientes-consultar', 4, 'CONTEXTO',  'consumidor.id',     'P_CONSUMIDOR', 'PARAM_DB', 'CADENA',     true,  NULL),
    ('clientes-consultar', 5, 'CONSTANTE', 'P_VERSION',         'P_VERSION',    'PARAM_DB', 'ENTERO',     false, '1'),
    -- POST /clientes: BODY, CONTEXTO opcional (token.sub) y obligatorio
    ('clientes-alta',      1, 'BODY',      NULL,                'P_CUERPO',     'PARAM_DB', 'JSON',       true,  NULL),
    ('clientes-alta',      2, 'CONTEXTO',  'token.sub',         'P_USUARIO',    'PARAM_DB', 'CADENA',     false, NULL),
    ('clientes-alta',      3, 'CONTEXTO',  'peticion.id',       'P_PETICION',   'PARAM_DB', 'CADENA',     true,  NULL),
    -- GET /cuentas/{numero}/movimientos: FECHA, FECHA_HORA, DECIMAL, ENTERO
    ('movimientos-listar', 1, 'PATH',      'numero',            'P_CUENTA',     'PARAM_DB', 'CADENA',     true,  NULL),
    ('movimientos-listar', 2, 'QUERY',     'desde',             'P_DESDE',      'PARAM_DB', 'FECHA',      true,  NULL),
    ('movimientos-listar', 3, 'QUERY',     'hasta_instante',    'P_HASTA',      'PARAM_DB', 'FECHA_HORA', false, NULL),
    ('movimientos-listar', 4, 'QUERY',     'monto_minimo',      'P_MONTO_MIN',  'PARAM_DB', 'DECIMAL',    false, '0'),
    ('movimientos-listar', 5, 'QUERY',     'pagina',            'P_PAGINA',     'PARAM_DB', 'ENTERO',     false, '1'),
    ('movimientos-listar', 6, 'CONTEXTO',  'peticion.instante', 'P_INSTANTE',   'PARAM_DB', 'FECHA_HORA', true,  NULL),
    -- Passthrough: solo CONSTANTE (A14)
    ('erp-passthrough',    1, 'CONSTANTE', 'X-Origen',          'X-Origen',     'HEADER',   'CADENA',     false, 'singularity')
) AS v(servicio, orden, origen, nombre_origen, nombre_destino, destino, tipo, obligatorio, defecto)
  ON v.servicio = s.nombre;

INSERT INTO sing_clientes (nombre, emisor, claim_valor) VALUES
('app-demo',         'https://emisor.dev.singularity', 'app-demo'),
('app-sin-permisos', 'https://emisor.dev.singularity', 'app-sin-permisos');

INSERT INTO sing_clientes_servicios (id_cliente, id_servicio, cuota_por_minuto)
SELECT c.id_cliente, s.id_servicio, CASE WHEN s.nombre = 'clientes-consultar' THEN 1200 END
FROM sing_clientes c CROSS JOIN sing_servicios s
WHERE c.nombre = 'app-demo';

-- A44 §3: toda semilla concluye incrementando la versión del catálogo.
UPDATE sing_catalogo_version SET version = version + 1;
