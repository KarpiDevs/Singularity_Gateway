-- Catálogo del caso de prueba ORDS (relevamiento, anteproyecto §2.3.1): el
-- servicio de registro único del laboratorio de estrés, contra el Oracle del
-- experimento (oracle-ords). Misma fuente, mismo pool y mismos parámetros que
-- semillas/estres, para que la única diferencia con ORDS sea la capa.
--
-- Esto es todo lo que hace falta para publicar el procedimiento en el gateway:
-- una fuente, un servicio, un parámetro y el grant del consumidor.

INSERT INTO sing_fuentes_servicios (nombre, descripcion, tipo_fuente, estado, detalles_conexion) VALUES
('oracle-ords', 'Oracle del caso de prueba ORDS', 'oracle', 'PUBLICADO', '{
  "conexion": {"cadena": "oracle-ords:1521/FREEPDB1", "usuario": "fuente", "clave": {"$secreto": "SING_SECRETO_ORACLE_ESTRES_CLAVE"}},
  "pool": {"max_abiertas": 10, "max_ociosas": 10, "vida_maxima_s": 900, "factor_cola": 2},
  "verificacion": {"operacion": "FUENTE.PKG_ESTRES.SALUD", "forma_retorno": "TERNA", "tiempo_maximo_s": 5},
  "modo_invocacion": "direct"
}');

INSERT INTO sing_servicios (id_fuente, nombre, metodo, endpoint, operacion, forma_retorno, estado)
SELECT id_fuente, 'e-consultar', 'GET', '/e/clientes/{id}', 'FUENTE.PKG_ESTRES.CONSULTAR', 'TERNA', 'PUBLICADO'
FROM sing_fuentes_servicios WHERE nombre = 'oracle-ords';

INSERT INTO sing_servicios_parametros
    (id_servicio, orden, origen_parametro, nombre_origen, nombre_destino, destino_parametro, tipo_dato, obligatorio, valor_defecto)
SELECT id_servicio, 1, 'PATH', 'id', 'P_ID', 'PARAM_DB', 'ENTERO', true, NULL
FROM sing_servicios WHERE nombre = 'e-consultar';

INSERT INTO sing_clientes (nombre, emisor, claim_valor) VALUES
('app-estres', 'https://emisor.dev.singularity', 'app-estres');

INSERT INTO sing_clientes_servicios (id_cliente, id_servicio)
SELECT c.id_cliente, s.id_servicio FROM sing_clientes c CROSS JOIN sing_servicios s
WHERE c.nombre = 'app-estres';

-- A44 §3: toda semilla concluye incrementando la versión del catálogo.
UPDATE sing_catalogo_version SET version = version + 1;
