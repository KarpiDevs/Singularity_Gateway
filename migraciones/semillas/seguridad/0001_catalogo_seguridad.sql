-- Catálogo de la verificación de seguridad de Release 3 (2.3.5), contra la
-- imagen y fuentes reales. Lo usa herramientas/seguridad/verificar.sh.
-- Operaciones: PKG_DEMO (internal/pruebas/oraprueba/pkg_demo.sql) y
-- fuente_demo (internal/pruebas/pgprueba/fuente_demo.sql), que hacen eco de
-- los valores recibidos y provocan errores nativos a pedido. Las fuentes
-- usan usuarios propios (seg, seg_lector) con claves distintivas, para poder
-- buscarlas en logs, endpoints y disco.

INSERT INTO sing_fuentes_servicios (nombre, descripcion, tipo_fuente, estado, detalles_conexion) VALUES
('oracle-seg', 'PKG_DEMO', 'oracle', 'PUBLICADO', '{
  "conexion": {"cadena": "oracle:1521/FREEPDB1", "usuario": "seg", "clave": {"$secreto": "ORACLE_SEG_CLAVE"}},
  "pool": {"max_abiertas": 4, "factor_cola": 2},
  "verificacion": {"operacion": "FUENTE.PKG_DEMO.SALUD", "forma_retorno": "TERNA", "tiempo_maximo_s": 5},
  "modo_invocacion": "direct"
}'),
('postgres-seg', 'fuente_demo', 'postgres', 'PUBLICADO', '{
  "conexion": {"cadena": "postgres://catalogo:5432/fuente_demo?sslmode=disable", "usuario": "seg_lector",
               "clave": {"$secreto": "POSTGRES_SEG_CLAVE"}},
  "pool": {"max_abiertas": 4, "factor_cola": 2},
  "verificacion": {"operacion": "fuente.salud"}
}'),
('http-seg', 'nginx del compose', 'http', 'PUBLICADO', '{
  "base": "http://upstream:80",
  "verificacion": {"ruta": "/"}
}');

INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno, estado, cuota_por_minuto)
SELECT f.id_fuente, v.nombre, v.metodo, v.endpoint, v.operacion, v.forma, 'PUBLICADO', v.cuota
FROM sing_fuentes_servicios f
JOIN (VALUES
    ('oracle-seg',   's-ora-consultar', 'GET',  '/s/ora/clientes/{cedula}', 'FUENTE.PKG_DEMO.CONSULTAR_CLIENTE', 'TERNA',     NULL),
    ('oracle-seg',   's-ora-alta',      'POST', '/s/ora/clientes',          'FUENTE.PKG_DEMO.ALTA_CLIENTE',      'JSON_CLOB', NULL),
    ('oracle-seg',   's-ora-500',       'GET',  '/s/ora/quinientos',        'FUENTE.PKG_DEMO.DEVUELVE_500',      'TERNA',     NULL),
    -- A34: 60 por minuto por consumidor. Lo excede app-abusador; app-victima no debe notarlo.
    ('oracle-seg',   's-ora-cuota',     'GET',  '/s/ora/cuota/{cedula}',    'FUENTE.PKG_DEMO.CONSULTAR_CLIENTE', 'TERNA',     60),
    ('postgres-seg', 's-pg-consultar',  'GET',  '/s/pg/clientes/{cedula}',  'fuente.consultar_cliente',          'TERNA',     NULL),
    ('http-seg',     's-http',          'GET',  '/s/http/**',               '/**',                               NULL,        NULL)
) AS v(fuente, nombre, metodo, endpoint, operacion, forma, cuota) ON v.fuente = f.nombre;

INSERT INTO sing_servicios_parametros
    (id_servicio, orden, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato, obligatorio, valor_defecto)
SELECT s.id_servicio, v.orden, v.origen, v.nombre_origen, v.nombre_destino, 'PARAM_DB', v.tipo, v.obligatorio, v.defecto
FROM sing_servicios s
JOIN (VALUES
    ('s-ora-consultar', 1, 'PATH',     'cedula',        'P_CEDULA',     'CADENA',  true,  NULL),
    ('s-ora-consultar', 2, 'HEADER',   'X-Canal',       'P_CANAL',      'CADENA',  false, NULL),
    ('s-ora-consultar', 3, 'QUERY',    'monto',         'P_MONTO',      'DECIMAL', false, NULL),
    ('s-ora-consultar', 4, 'CONTEXTO', 'consumidor.id', 'P_CONSUMIDOR', 'CADENA',  true,  NULL),
    ('s-ora-alta',      1, 'BODY',     NULL,            'P_CUERPO',     'JSON',    true,  NULL),
    ('s-ora-cuota',     1, 'PATH',     'cedula',        'P_CEDULA',     'CADENA',  true,  NULL),
    ('s-pg-consultar',  1, 'PATH',     'cedula',        'p_cedula',     'CADENA',  true,  NULL)
) AS v(servicio, orden, origen, nombre_origen, nombre_destino, tipo, obligatorio, defecto) ON v.servicio = s.nombre;

INSERT INTO sing_clientes (nombre, emisor, claim_valor) VALUES
('app-seguridad',    'https://emisor.dev.singularity', 'app-seguridad'),
('app-sin-permisos', 'https://emisor.dev.singularity', 'app-sin-permisos'),
('app-abusador',     'https://emisor.dev.singularity', 'app-abusador'),
('app-victima',      'https://emisor.dev.singularity', 'app-victima');

-- app-seguridad: todo menos la cuota; abusador y víctima: solo el servicio con cuota.
-- app-sin-permisos: ningún grant (A11).
INSERT INTO sing_clientes_servicios (id_cliente, id_servicio)
SELECT c.id_cliente, s.id_servicio FROM sing_clientes c CROSS JOIN sing_servicios s
WHERE (c.nombre = 'app-seguridad' AND s.nombre <> 's-ora-cuota')
   OR (c.nombre IN ('app-abusador', 'app-victima') AND s.nombre = 's-ora-cuota');

UPDATE sing_catalogo_version SET version = version + 1;
