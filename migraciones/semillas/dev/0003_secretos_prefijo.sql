-- D3 (Release 3): las referencias {"$secreto":"NOMBRE"} solo resuelven nombres
-- con el prefijo SING_SECRETO_, para que una fuente no alcance la
-- configuración del propio proceso (SING_CATALOGO_DSN, SING_CREDENCIAL_ADMIN).
-- Las semillas anteriores ya están aplicadas y protegidas por su resumen, así
-- que se renombran las referencias acá. Idempotente: no toca las que ya llevan
-- el prefijo.
UPDATE sing_fuentes_servicios
SET detalles_conexion = regexp_replace(detalles_conexion::text,
        '("\$secreto"\s*:\s*")(?!SING_SECRETO_)', '\1SING_SECRETO_', 'g')::json
WHERE detalles_conexion::text ~ '"\$secreto"\s*:\s*"(?!SING_SECRETO_)';

-- A44 §3: toda semilla concluye incrementando la versión del catálogo.
UPDATE sing_catalogo_version SET version = version + 1;
