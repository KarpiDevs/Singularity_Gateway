-- Caso de prueba ORDS: protege el módulo `estres` con OAuth2 client credentials
-- (ORDS_SECURITY, ORDS 24.3+). El módulo `estres_libre` queda sin protección.
-- Se ejecuta como FUENTE después de publicar_modulo.sql. Idempotente.
--
-- Equivale, en el gateway, a la fila de sing_clientes y su grant: ahí el token
-- es un JWT RS256 validado localmente (A10, A11); acá, un token opaco que
-- emite y valida el propio ORDS.
WHENEVER SQLERROR EXIT FAILURE
SET FEEDBACK OFF

DECLARE
  v_roles   sys.owa.vc_arr;
  v_vacio   sys.owa.vc_arr;
  v_modulos sys.owa.vc_arr;
  n         NUMBER;
BEGIN
  SELECT COUNT(*) INTO n FROM user_ords_clients WHERE name = 'app-estres';
  IF n > 0 THEN
    ORDS_SECURITY.DELETE_CLIENT(p_name => 'app-estres');
  END IF;

  ORDS.CREATE_ROLE(p_role_name => 'estres_rol');
  v_roles(1)   := 'estres_rol';
  v_modulos(1) := 'estres';
  ORDS.DEFINE_PRIVILEGE(
    p_privilege_name => 'estres_priv',
    p_roles          => v_roles,
    p_patterns       => v_vacio,
    p_modules        => v_modulos,
    p_label          => 'Consulta de clientes');

  ORDS_SECURITY.REGISTER_CLIENT(
    p_name            => 'app-estres',
    p_grant_type      => 'client_credentials',
    p_support_email   => 'estres@singularity.dev',
    p_description     => 'Consumidor del caso de prueba',
    p_privilege_names => 'estres_priv',
    p_token_duration  => 14400);
  ORDS_SECURITY.GRANT_CLIENT_ROLE(p_client_name => 'app-estres', p_role_name => 'estres_rol');
  -- Secreto fijo de laboratorio: no es un secreto real.
  ORDS_SECURITY.REGISTER_CLIENT_SECRET(p_name => 'app-estres', p_client_secret => 'estres-ords-laboratorio');
  COMMIT;
END;
/
SET PAGESIZE 0
SELECT 'CLIENT_ID=' || client_id FROM user_ords_clients WHERE name = 'app-estres';
EXIT
