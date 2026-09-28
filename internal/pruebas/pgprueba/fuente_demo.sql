-- Funciones de prueba del conector PostgreSQL (R7, R8). Esquema "fuente".
CREATE SCHEMA IF NOT EXISTS fuente;

CREATE OR REPLACE FUNCTION fuente.salud(OUT codigo_http int, OUT cabeceras json, OUT respuesta text)
LANGUAGE sql AS $$ SELECT 200, NULL::json, '{"estado":"ok"}' $$;

CREATE OR REPLACE FUNCTION fuente.consultar_cliente(
    p_cedula text, p_monto numeric DEFAULT NULL, p_inactivos boolean DEFAULT false,
    OUT codigo_http int, OUT cabeceras json, OUT respuesta text)
LANGUAGE plpgsql AS $$
DECLARE v int;
BEGIN
  IF p_cedula = 'BLOQUEADO' THEN
    RAISE EXCEPTION 'Cliente bloqueado';                    -- P0001: error de aplicación (R7)
  ELSIF p_cedula = 'SIN_TABLA' THEN
    EXECUTE 'SELECT count(*) FROM tabla_inexistente' INTO v; -- 42P01
  ELSIF p_cedula = 'NEGOCIO' THEN
    codigo_http := 422; cabeceras := '{"Content-Type":"application/json"}'; respuesta := '{"error":"CEDULA_INVALIDA"}';
    RETURN;
  END IF;
  codigo_http := 200;
  cabeceras := '{"Content-Type":"application/json","X-SyN-Version":["1","2"]}';
  respuesta := json_build_object('cedula', p_cedula, 'monto', p_monto::text, 'inactivos', p_inactivos)::text;
END $$;

CREATE OR REPLACE FUNCTION fuente.alta_cliente(p_cuerpo json, p_usuario text DEFAULT NULL)
RETURNS json LANGUAGE sql AS $$
  SELECT json_build_object('codigo_http', 201, 'cabeceras', json_build_object('Content-Type', 'application/json'),
    'respuesta', json_build_object('largo', length(p_cuerpo::text), 'usuario', p_usuario, 'cuerpo', p_cuerpo))
$$;

CREATE OR REPLACE FUNCTION fuente.movimientos(p_desde date, p_hasta timestamptz DEFAULT NULL)
RETURNS json LANGUAGE sql AS $$
  SELECT json_build_object('codigo_http', 200, 'respuesta',
    json_build_object('desde', p_desde::text, 'hasta_utc', to_char(p_hasta AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS')))
$$;

CREATE OR REPLACE FUNCTION fuente.lento(p_segundos int, OUT codigo_http int, OUT cabeceras json, OUT respuesta text)
LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(p_segundos); codigo_http := 200; respuesta := '{}'; END $$;
