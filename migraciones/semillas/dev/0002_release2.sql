-- Semilla de desarrollo de Release 2: fuente PostgreSQL (R7, R8) y el
-- passthrough HTTP publicado (A14). Las funciones de la fuente PostgreSQL
-- están en internal/pruebas/pgprueba/fuente_demo.sql (base fuente_demo).

INSERT INTO sing_fuentes_servicios (nombre, descripcion, tipo_fuente, estado, detalles_conexion) VALUES
('postgres-demo', 'Funciones de ejemplo en PostgreSQL', 'postgres', 'PUBLICADO', '{
  "conexion": {"cadena": "postgres://catalogo:5432/fuente_demo?sslmode=disable", "usuario": "singularity",
               "clave": {"$secreto": "POSTGRES_DEMO_CLAVE"}},
  "pool": {"max_abiertas": 10, "factor_cola": 2},
  "verificacion": {"operacion": "fuente.salud"}
}');

INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno, estado)
SELECT id_fuente, v.nombre, v.metodo, v.endpoint, v.operacion, v.forma, 'PUBLICADO'
FROM sing_fuentes_servicios f,
     (VALUES ('pg-clientes-consultar', 'GET',  '/pg/clientes/{cedula}', 'fuente.consultar_cliente', 'TERNA'),
             ('pg-clientes-alta',      'POST', '/pg/clientes',          'fuente.alta_cliente',      'JSON_CLOB')
     ) AS v(nombre, metodo, endpoint, operacion, forma)
WHERE f.nombre = 'postgres-demo';

INSERT INTO sing_servicios_parametros
    (id_servicio, orden, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato, obligatorio, valor_defecto)
SELECT s.id_servicio, v.orden, v.origen, v.nombre_origen, v.nombre_destino, 'PARAM_DB', v.tipo, v.obligatorio, v.defecto
FROM sing_servicios s
JOIN (VALUES
    ('pg-clientes-consultar', 1, 'PATH',     'cedula',    'p_cedula',    'CADENA',   true,  NULL),
    ('pg-clientes-consultar', 2, 'QUERY',    'monto',     'p_monto',     'DECIMAL',  false, NULL),
    ('pg-clientes-consultar', 3, 'QUERY',    'inactivos', 'p_inactivos', 'BOOLEANO', false, 'false'),
    ('pg-clientes-alta',      1, 'BODY',     NULL,        'p_cuerpo',    'JSON',     true,  NULL),
    ('pg-clientes-alta',      2, 'CONTEXTO', 'token.sub', 'p_usuario',   'CADENA',   false, NULL)
) AS v(servicio, orden, origen, nombre_origen, nombre_destino, tipo, obligatorio, defecto) ON v.servicio = s.nombre;

-- Passthrough: el conector HTTP reconoce el wildcard por el sufijo /** de la operación (fase 10).
UPDATE sing_fuentes_servicios SET estado = 'PUBLICADO',
       detalles_conexion = '{"base": "http://upstream:80", "verificacion": {"ruta": "/"}}'
 WHERE nombre = 'erp-http';
UPDATE sing_servicios SET operacion = '/**', estado = 'PUBLICADO' WHERE nombre = 'erp-passthrough';

INSERT INTO sing_clientes_servicios (id_cliente, id_servicio)
SELECT c.id_cliente, s.id_servicio FROM sing_clientes c, sing_servicios s
WHERE c.nombre = 'app-demo' AND s.nombre IN ('pg-clientes-consultar', 'pg-clientes-alta')
ON CONFLICT DO NOTHING;

UPDATE sing_catalogo_version SET version = version + 1;
