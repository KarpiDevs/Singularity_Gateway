-- Release 2 (R8): PostgreSQL devuelve la terna en las mismas formas que
-- Oracle, así que forma_retorno pasa a ser obligatoria también en fuentes
-- postgres, y se valida el identificador de función (mismo criterio que A41).
-- Reemplaza la función de 0002 sin editar ese script ya aplicado.

CREATE OR REPLACE FUNCTION sing_validar_servicio(p_id_servicio bigint) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE
    s        record;
    f        record;
    p        record;
    v_cuerpo int := 0;
BEGIN
    SELECT * INTO s FROM sing_servicios WHERE id_servicio = p_id_servicio;
    IF NOT FOUND THEN
        RETURN; -- borrado en la misma transacción
    END IF;
    SELECT * INTO f FROM sing_fuentes_servicios WHERE id_fuente = s.id_fuente;

    -- A14 regla 1: wildcard solo en fuentes http.
    IF s.patron_normalizado LIKE '%**' AND f.tipo_fuente <> 'http' THEN
        RAISE EXCEPTION 'servicio %: el wildcard solo se admite en fuentes http (A14)', s.nombre
            USING ERRCODE = 'check_violation';
    END IF;

    -- A41 y R8: identificador de operación y forma de retorno según el tipo.
    IF f.tipo_fuente = 'oracle' THEN
        IF s.operacion !~ '^[A-Za-z][A-Za-z0-9_$#]{0,127}(\.[A-Za-z][A-Za-z0-9_$#]{0,127}){0,2}$' THEN
            RAISE EXCEPTION 'servicio %: operacion "%" no es un identificador PL/SQL válido (A41)', s.nombre, s.operacion
                USING ERRCODE = 'check_violation';
        END IF;
    ELSIF f.tipo_fuente = 'postgres' THEN
        IF s.operacion !~ '^[A-Za-z_][A-Za-z0-9_$]{0,62}(\.[A-Za-z_][A-Za-z0-9_$]{0,62})?$' THEN
            RAISE EXCEPTION 'servicio %: operacion "%" no es un identificador de función válido (R8)', s.nombre, s.operacion
                USING ERRCODE = 'check_violation';
        END IF;
        IF s.forma_retorno = 'OBJETO' THEN
            RAISE EXCEPTION 'servicio %: OBJETO solo aplica a fuentes oracle (R8)', s.nombre
                USING ERRCODE = 'check_violation';
        END IF;
    END IF;
    IF f.tipo_fuente IN ('oracle', 'postgres') THEN
        IF s.forma_retorno IS NULL THEN
            RAISE EXCEPTION 'servicio %: forma_retorno es obligatoria en fuentes de base de datos (A41, R8)', s.nombre
                USING ERRCODE = 'check_violation';
        END IF;
    ELSIF s.forma_retorno IS NOT NULL THEN
        RAISE EXCEPTION 'servicio %: forma_retorno solo aplica a fuentes de base de datos (A41, R8)', s.nombre
            USING ERRCODE = 'check_violation';
    END IF;

    -- §6, A21/A23: un servicio publicado exige su fuente publicada.
    IF s.estado = 'PUBLICADO' AND f.estado <> 'PUBLICADO' THEN
        RAISE EXCEPTION 'servicio %: no puede publicarse con la fuente % en estado %', s.nombre, f.nombre, f.estado
            USING ERRCODE = 'check_violation';
    END IF;

    FOR p IN SELECT * FROM sing_servicios_parametros WHERE id_servicio = p_id_servicio LOOP
        -- A14 regla 4: servicios wildcard solo admiten CONSTANTE.
        IF s.patron_normalizado LIKE '%**' AND p.origen_parametro <> 'CONSTANTE' THEN
            RAISE EXCEPTION 'servicio %: un servicio wildcard solo admite parámetros CONSTANTE (A14)', s.nombre
                USING ERRCODE = 'check_violation';
        END IF;
        -- A40: parámetro de cuerpo.
        IF p.origen_parametro = 'BODY' THEN
            v_cuerpo := v_cuerpo + 1;
            IF p.tipo_dato <> 'JSON' OR p.nombre_origen IS NOT NULL THEN
                RAISE EXCEPTION 'servicio %: el parámetro BODY exige tipo_dato JSON y nombre_origen nulo (A40)', s.nombre
                    USING ERRCODE = 'check_violation';
            END IF;
        END IF;
        -- §6: PARAM_DB en fuentes de base de datos; el resto en fuentes http.
        IF p.destino_parametro = 'PARAM_DB' AND f.tipo_fuente NOT IN ('oracle', 'postgres') THEN
            RAISE EXCEPTION 'servicio %: destino PARAM_DB solo en fuentes oracle o postgres (§6)', s.nombre
                USING ERRCODE = 'check_violation';
        ELSIF p.destino_parametro <> 'PARAM_DB' AND f.tipo_fuente <> 'http' THEN
            RAISE EXCEPTION 'servicio %: destino % solo en fuentes http (§6)', s.nombre, p.destino_parametro
                USING ERRCODE = 'check_violation';
        END IF;
    END LOOP;

    IF v_cuerpo > 1 THEN
        RAISE EXCEPTION 'servicio %: a lo sumo un parámetro BODY por servicio (A40)', s.nombre
            USING ERRCODE = 'check_violation';
    END IF;
END $$;
