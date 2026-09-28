-- Validaciones del catálogo en la base (A44 §2): restricciones y triggers.
-- El núcleo las revalida al construir el snapshot (defensa secundaria).
-- Los triggers de validación son CONSTRAINT TRIGGER diferidos: permiten dar de
-- alta un servicio y sus parámetros en una misma transacción y validan el
-- conjunto al confirmar. Fuera de una transacción explícita, cada sentencia
-- se valida al terminar.

-- ---------------------------------------------------------------------------
-- Auditoría
-- ---------------------------------------------------------------------------
CREATE FUNCTION sing_auditar() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.modificado_en := now();
    NEW.modificado_por := current_user;
    RETURN NEW;
END $$;

CREATE TRIGGER tr_fuentes_auditar    BEFORE UPDATE ON sing_fuentes_servicios    FOR EACH ROW EXECUTE FUNCTION sing_auditar();
CREATE TRIGGER tr_servicios_auditar  BEFORE UPDATE ON sing_servicios            FOR EACH ROW EXECUTE FUNCTION sing_auditar();
CREATE TRIGGER tr_parametros_auditar BEFORE UPDATE ON sing_servicios_parametros FOR EACH ROW EXECUTE FUNCTION sing_auditar();
CREATE TRIGGER tr_clientes_auditar   BEFORE UPDATE ON sing_clientes             FOR EACH ROW EXECUTE FUNCTION sing_auditar();
CREATE TRIGGER tr_grants_auditar     BEFORE UPDATE ON sing_clientes_servicios   FOR EACH ROW EXECUTE FUNCTION sing_auditar();

-- ---------------------------------------------------------------------------
-- A31: la versión del catálogo solo crece.
-- ---------------------------------------------------------------------------
CREATE FUNCTION sing_version_monotona() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.version < OLD.version THEN
        RAISE EXCEPTION 'sing_catalogo_version.version no puede decrecer (% -> %)', OLD.version, NEW.version
            USING ERRCODE = 'check_violation';
    END IF;
    NEW.modificado_en := now();
    RETURN NEW;
END $$;
CREATE TRIGGER tr_version_monotona BEFORE UPDATE ON sing_catalogo_version
    FOR EACH ROW EXECUTE FUNCTION sing_version_monotona();

-- ---------------------------------------------------------------------------
-- Bloque A, A14: derivación del patrón normalizado.
--   · la barra final se elimina; los literales se comparan sin distinguir
--     mayúsculas (se guardan en minúscula);
--   · {variable} -> {}; cambiar el nombre de la variable no cambia la ruta;
--   · ** solo como último segmento y una única vez (A14 reglas 2 y 3).
-- El núcleo aplica la misma función al construir el snapshot
-- (internal/nucleo/ruta), y un test compara ambas.
-- ---------------------------------------------------------------------------
CREATE FUNCTION sing_normalizar_patron(p_endpoint text) RETURNS text
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
    v_ruta      text := p_endpoint;
    v_segmentos text[];
    v_seg       text;
    v_salida    text[] := '{}';
    v_vars      text[] := '{}';
    v_var       text;
    i           int;
    n           int;
BEGIN
    IF v_ruta IS NULL OR left(v_ruta, 1) <> '/' THEN
        RAISE EXCEPTION 'endpoint % debe comenzar con /', p_endpoint USING ERRCODE = 'check_violation';
    END IF;
    IF v_ruta = '/' THEN
        RETURN '/';
    END IF;
    IF right(v_ruta, 1) = '/' THEN
        v_ruta := left(v_ruta, -1);
    END IF;
    v_segmentos := string_to_array(substr(v_ruta, 2), '/');
    n := array_length(v_segmentos, 1);
    FOR i IN 1 .. n LOOP
        v_seg := v_segmentos[i];
        IF v_seg = '' THEN
            RAISE EXCEPTION 'endpoint % tiene un segmento vacío', p_endpoint USING ERRCODE = 'check_violation';
        ELSIF v_seg = '**' THEN
            IF i <> n THEN
                RAISE EXCEPTION 'endpoint %: el wildcard solo puede ocupar el último segmento (A14)', p_endpoint
                    USING ERRCODE = 'check_violation';
            END IF;
            v_salida := v_salida || '**'::text;
        ELSIF v_seg ~ '^\{[A-Za-z_][A-Za-z0-9_]*\}$' THEN
            v_var := substr(v_seg, 2, length(v_seg) - 2);
            IF v_var = ANY (v_vars) THEN
                RAISE EXCEPTION 'endpoint %: variable {%} repetida', p_endpoint, v_var USING ERRCODE = 'check_violation';
            END IF;
            v_vars := v_vars || v_var;
            v_salida := v_salida || '{}'::text;
        ELSIF v_seg ~ '^[A-Za-z0-9._~!$&''()+,;=:@-]+$' THEN
            v_salida := v_salida || lower(v_seg);
        ELSE
            RAISE EXCEPTION 'endpoint %: segmento inválido "%"', p_endpoint, v_seg USING ERRCODE = 'check_violation';
        END IF;
    END LOOP;
    RETURN '/' || array_to_string(v_salida, '/');
END $$;

CREATE FUNCTION sing_derivar_patron() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.patron_normalizado := sing_normalizar_patron(NEW.endpoint);
    RETURN NEW;
END $$;
CREATE TRIGGER tr_servicios_patron BEFORE INSERT OR UPDATE OF endpoint, patron_normalizado ON sing_servicios
    FOR EACH ROW EXECUTE FUNCTION sing_derivar_patron();

-- ---------------------------------------------------------------------------
-- Validación integral de un servicio (A14, A40, A41, A44, §6).
-- ---------------------------------------------------------------------------
CREATE FUNCTION sing_validar_servicio(p_id_servicio bigint) RETURNS void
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

    -- A41: identificador de operación y forma de retorno según el tipo de fuente.
    IF f.tipo_fuente = 'oracle' THEN
        IF s.operacion !~ '^[A-Za-z][A-Za-z0-9_$#]{0,127}(\.[A-Za-z][A-Za-z0-9_$#]{0,127}){0,2}$' THEN
            RAISE EXCEPTION 'servicio %: operacion "%" no es un identificador PL/SQL válido (A41)', s.nombre, s.operacion
                USING ERRCODE = 'check_violation';
        END IF;
        IF s.forma_retorno IS NULL THEN
            RAISE EXCEPTION 'servicio %: forma_retorno es obligatoria en fuentes oracle (A41)', s.nombre
                USING ERRCODE = 'check_violation';
        END IF;
    ELSIF s.forma_retorno IS NOT NULL THEN
        RAISE EXCEPTION 'servicio %: forma_retorno solo aplica a fuentes oracle (A41)', s.nombre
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

CREATE FUNCTION sing_tr_validar_servicio() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM sing_validar_servicio(NEW.id_servicio);
    RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER tr_servicios_validar AFTER INSERT OR UPDATE ON sing_servicios
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION sing_tr_validar_servicio();

CREATE FUNCTION sing_tr_validar_parametro() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM sing_validar_servicio(NEW.id_servicio);
    IF TG_OP = 'UPDATE' AND OLD.id_servicio <> NEW.id_servicio THEN
        PERFORM sing_validar_servicio(OLD.id_servicio);
    END IF;
    RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER tr_parametros_validar AFTER INSERT OR UPDATE ON sing_servicios_parametros
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION sing_tr_validar_parametro();

-- Cambiar el tipo de una fuente revalida sus servicios. El cambio de estado de
-- la fuente no se bloquea acá: la despublicación en cascada es de A36 (diferida
-- con el ABM) y la inconsistencia la rechaza el snapshot (A36, condición 3).
CREATE FUNCTION sing_tr_validar_fuente() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    v_id bigint;
BEGIN
    FOR v_id IN SELECT id_servicio FROM sing_servicios WHERE id_fuente = NEW.id_fuente LOOP
        PERFORM sing_validar_servicio(v_id);
    END LOOP;
    RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER tr_fuentes_validar AFTER UPDATE OF tipo_fuente ON sing_fuentes_servicios
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION sing_tr_validar_fuente();
