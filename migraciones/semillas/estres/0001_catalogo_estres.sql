-- Catálogo de las pruebas de estrés de Release 3 (2.3.6). Toda corrida usa este
-- catálogo y solo este (A44 §3): una diferencia de configuración entre corridas
-- se confundiría con una diferencia de rendimiento.
--
-- Sin cuotas (A34): un 429 cortaría la carga antes del límite que se busca.
-- Pool 10 · factor de cola 2 en todas las fuentes: cola máxima de 20 (A27).
-- Las operaciones Oracle están en herramientas/estres/fuentes/pkg_estres.sql;
-- las de PostgreSQL, en internal/pruebas/pgprueba/fuente_demo.sql.

INSERT INTO sing_fuentes_servicios (nombre, descripcion, tipo_fuente, estado, detalles_conexion) VALUES
('oracle-estres', 'Mezcla de la línea base: registro único, escritura, conjunto', 'oracle', 'PUBLICADO', '{
  "conexion": {"cadena": "oracle:1521/FREEPDB1", "usuario": "fuente", "clave": {"$secreto": "ORACLE_ESTRES_CLAVE"}},
  "pool": {"max_abiertas": 10, "max_ociosas": 10, "vida_maxima_s": 900, "factor_cola": 2},
  "verificacion": {"operacion": "FUENTE.PKG_ESTRES.SALUD", "forma_retorno": "TERNA", "tiempo_maximo_s": 5},
  "modo_invocacion": "direct"
}'),
-- Misma base, pool propio: saturarla no debe afectar a oracle-estres (A27, el tope es por fuente).
('oracle-lento', 'Runtime fijo para saturar el pool', 'oracle', 'PUBLICADO', '{
  "conexion": {"cadena": "oracle:1521/FREEPDB1", "usuario": "fuente", "clave": {"$secreto": "ORACLE_ESTRES_CLAVE"}},
  "pool": {"max_abiertas": 10, "max_ociosas": 10, "vida_maxima_s": 900, "factor_cola": 2},
  "verificacion": {"operacion": "FUENTE.PKG_ESTRES.SALUD", "forma_retorno": "TERNA", "tiempo_maximo_s": 5},
  "modo_invocacion": "direct"
}'),
('postgres-estres', 'Funciones de ejemplo en PostgreSQL', 'postgres', 'PUBLICADO', '{
  "conexion": {"cadena": "postgres://catalogo:5432/fuente_demo?sslmode=disable", "usuario": "singularity",
               "clave": {"$secreto": "POSTGRES_ESTRES_CLAVE"}},
  "pool": {"max_abiertas": 10, "factor_cola": 2},
  "verificacion": {"operacion": "fuente.salud"}
}'),
('http-estres', 'nginx del compose', 'http', 'PUBLICADO', '{
  "base": "http://upstream:80",
  "verificacion": {"ruta": "/"}
}');

INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno, estado)
SELECT f.id_fuente, v.nombre, v.metodo, v.endpoint, v.operacion, v.forma, 'PUBLICADO'
FROM sing_fuentes_servicios f
JOIN (VALUES
    ('oracle-estres',   'e-consultar', 'GET',  '/e/clientes/{id}',             'FUENTE.PKG_ESTRES.CONSULTAR', 'TERNA'),
    ('oracle-estres',   'e-registrar', 'POST', '/e/clientes/{id}/movimientos', 'FUENTE.PKG_ESTRES.REGISTRAR', 'JSON_CLOB'),
    ('oracle-estres',   'e-listar',    'GET',  '/e/clientes/{id}/movimientos', 'FUENTE.PKG_ESTRES.LISTAR',    'TERNA'),
    ('oracle-estres',   'e-largo',     'POST', '/e/largo',                     'FUENTE.PKG_ESTRES.LARGO',     'JSON_CLOB'),
    ('oracle-lento',    'e-lento',     'GET',  '/e/lento',                     'FUENTE.PKG_ESTRES.LENTO',     'TERNA'),
    ('postgres-estres', 'e-pg',        'GET',  '/e/pg/clientes/{cedula}',      'fuente.consultar_cliente',    'TERNA'),
    ('http-estres',     'e-http',      'GET',  '/e/http/**',                   '/**',                         NULL)
) AS v(fuente, nombre, metodo, endpoint, operacion, forma) ON v.fuente = f.nombre;

INSERT INTO sing_servicios_parametros
    (id_servicio, orden, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato, obligatorio, valor_defecto)
SELECT s.id_servicio, v.orden, v.origen, v.nombre_origen, v.nombre_destino, 'PARAM_DB', v.tipo, v.obligatorio, v.defecto
FROM sing_servicios s
JOIN (VALUES
    ('e-consultar', 1, 'PATH',     'id',          'P_ID',       'ENTERO', true,  NULL),
    ('e-registrar', 1, 'PATH',     'id',          'P_CLIENTE',  'ENTERO', true,  NULL),
    ('e-registrar', 2, 'BODY',     NULL,          'P_CUERPO',   'JSON',   true,  NULL),
    ('e-registrar', 3, 'CONTEXTO', 'peticion.id', 'P_PETICION', 'CADENA', true,  NULL),
    ('e-listar',    1, 'PATH',     'id',          'P_ID',       'ENTERO', true,  NULL),
    ('e-listar',    2, 'QUERY',    'filas',       'P_FILAS',    'ENTERO', false, '60'),
    ('e-largo',     1, 'BODY',     NULL,          'P_CUERPO',   'JSON',   true,  NULL),
    ('e-lento',     1, 'QUERY',    'ms',          'P_MS',       'ENTERO', false, '50'),
    ('e-pg',        1, 'PATH',     'cedula',      'p_cedula',   'CADENA', true,  NULL)
) AS v(servicio, orden, origen, nombre_origen, nombre_destino, tipo, obligatorio, defecto) ON v.servicio = s.nombre;

INSERT INTO sing_clientes (nombre, emisor, claim_valor) VALUES
('app-estres', 'https://emisor.dev.singularity', 'app-estres');

INSERT INTO sing_clientes_servicios (id_cliente, id_servicio)
SELECT c.id_cliente, s.id_servicio FROM sing_clientes c CROSS JOIN sing_servicios s
WHERE c.nombre = 'app-estres';

-- A44 §3: toda semilla concluye incrementando la versión del catálogo.
UPDATE sing_catalogo_version SET version = version + 1;
