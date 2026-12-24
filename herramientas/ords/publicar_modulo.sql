-- Caso de prueba del relevamiento (anteproyecto §2.3.1): publicar
-- FUENTE.PKG_ESTRES.CONSULTAR en ORDS. Se ejecuta como FUENTE en oracle-ords.
--
-- Esto es lo equivalente a la semilla migraciones/semillas/ords/0001 del gateway:
-- lo que un desarrollador escribe para exponer el procedimiento. El handler
-- traduce la terna (código, cabeceras, respuesta) a HTTP a mano: ORDS no
-- conoce esa forma de retorno.
--
-- Dos módulos con el mismo handler:
--   /ords/fuente/e/clientes/:id   protegido con OAuth2 (client credentials)
--   /ords/fuente/l/clientes/:id   sin autenticación (aísla el costo de la auth)
WHENEVER SQLERROR EXIT FAILURE
SET FEEDBACK OFF

BEGIN
  ORDS.ENABLE_SCHEMA(
    p_enabled             => TRUE,
    p_schema              => 'FUENTE',
    p_url_mapping_type    => 'BASE_PATH',
    p_url_mapping_pattern => 'fuente',
    p_auto_rest_auth      => TRUE);

  FOR m IN (SELECT 'estres' AS nombre, '/e/' AS base FROM dual
            UNION ALL SELECT 'estres_libre', '/l/' FROM dual) LOOP
    ORDS.DEFINE_MODULE(
      p_module_name    => m.nombre,
      p_base_path      => m.base,
      p_items_per_page => 0,
      p_status         => 'PUBLISHED');
    ORDS.DEFINE_TEMPLATE(
      p_module_name => m.nombre,
      p_pattern     => 'clientes/:id');
    ORDS.DEFINE_HANDLER(
      p_module_name => m.nombre,
      p_pattern     => 'clientes/:id',
      p_method      => 'GET',
      p_source_type => ORDS.source_type_plsql,
      p_source      => q'[
DECLARE
  v_codigo    NUMBER;
  v_cabeceras CLOB;
  v_respuesta CLOB;
BEGIN
  PKG_ESTRES.CONSULTAR(P_ID        => :id,
                       P_CODIGO    => v_codigo,
                       P_CABECERAS => v_cabeceras,
                       P_RESPUESTA => v_respuesta);
  owa_util.mime_header('application/json', FALSE);
  owa_util.status_line(v_codigo, NULL, TRUE);
  htp.prn(v_respuesta);
END;]');
  END LOOP;
  COMMIT;
END;
/
EXIT
