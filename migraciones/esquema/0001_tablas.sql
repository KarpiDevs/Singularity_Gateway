-- Esquema de configuración de Singularity Gateway.
-- Derivado de §6, Bloque A, A11, A14, A15, A31, A34, A35, A37, A40–A44
-- (R3: no existe DER final; las columnas inferidas se listan en docs/fase1.md).

-- Campos de auditoría comunes (inferidos, ver fase1.md).
--   creado_en / creado_por / modificado_en / modificado_por

-- Versión global del catálogo (Bloque A, A31, A43). Una sola fila.
CREATE TABLE sing_catalogo_version (
    id       smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    version  bigint   NOT NULL DEFAULT 0 CHECK (version >= 0),
    modificado_en timestamptz NOT NULL DEFAULT now()
);
COMMENT ON COLUMN sing_catalogo_version.version IS
    'Entero monótono creciente (A31). Toda semilla y toda publicación lo incrementa; las réplicas lo consultan cada 60 s (A43).';
INSERT INTO sing_catalogo_version (id, version) VALUES (1, 0);

-- Fuentes (A22). detalles_conexion es opaco para el núcleo.
CREATE TABLE sing_fuentes_servicios (
    id_fuente         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nombre            varchar(100) NOT NULL UNIQUE,
    descripcion       varchar(500),
    -- Sin lista cerrada: agregar un tipo de conector no exige migración (A8).
    -- El núcleo rechaza en la inicialización un tipo sin conector registrado.
    tipo_fuente       varchar(30)  NOT NULL CHECK (tipo_fuente ~ '^[a-z][a-z0-9_]*$'),
    estado            varchar(10)  NOT NULL DEFAULT 'BORRADOR' CHECK (estado IN ('BORRADOR', 'PUBLICADO')),
    detalles_conexion json         NOT NULL,
    creado_en         timestamptz  NOT NULL DEFAULT now(),
    creado_por        varchar(100) NOT NULL DEFAULT current_user,
    modificado_en     timestamptz  NOT NULL DEFAULT now(),
    modificado_por    varchar(100) NOT NULL DEFAULT current_user
);
COMMENT ON COLUMN sing_fuentes_servicios.detalles_conexion IS
    'Opaco para el core (A22): conexión con referencias {"$secreto":"NOMBRE"}, pooling y factor de cola (A27), '
    'método de prueba opcional y tiempo máximo de verificación (A20), parámetros de reintento (A21), '
    'y en Oracle retorno y modo_invocacion (A41). Solo lo lee la implementación de conector.';

-- Servicios.
CREATE TABLE sing_servicios (
    id_servicio        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    id_fuente          bigint       NOT NULL REFERENCES sing_fuentes_servicios (id_fuente),
    nombre             varchar(100) NOT NULL UNIQUE,
    descripcion        varchar(500),
    metodo             varchar(7)   NOT NULL CHECK (metodo IN ('GET', 'POST', 'PUT', 'PATCH', 'DELETE')),
    endpoint           varchar(500) NOT NULL CHECK (endpoint LIKE '/%'),
    -- Derivado por trigger (Bloque A, A14, A44); no se escribe a mano.
    patron_normalizado varchar(500) NOT NULL,
    -- A15: el núcleo no lo interpreta. En Oracle, identificador PL/SQL calificado (A41).
    operacion          varchar(400) NOT NULL,
    -- A41: obligatoria en fuentes oracle, nula en el resto (trigger).
    forma_retorno      varchar(10)  CHECK (forma_retorno IN ('OBJETO', 'TERNA', 'JSON_CLOB')),
    estado             varchar(10)  NOT NULL DEFAULT 'BORRADOR' CHECK (estado IN ('BORRADOR', 'PUBLICADO')),
    -- A34: peticiones por minuto, por consumidor y por réplica. Nulo: sin cuota.
    cuota_por_minuto   integer      CHECK (cuota_por_minuto > 0),
    -- Bloque D, A24, A30: plazo por solicitud; nulo = 60 s, techo 60 s.
    plazo_ms           integer      CHECK (plazo_ms BETWEEN 1 AND 60000),
    -- A42: anulación por servicio del límite de cuerpo entrante.
    cuerpo_max_bytes   bigint       CHECK (cuerpo_max_bytes > 0),
    creado_en          timestamptz  NOT NULL DEFAULT now(),
    creado_por         varchar(100) NOT NULL DEFAULT current_user,
    modificado_en      timestamptz  NOT NULL DEFAULT now(),
    modificado_por     varchar(100) NOT NULL DEFAULT current_user
);
-- A44: la ambigüedad de patrones se rechaza por índice único sobre método y patrón normalizado.
CREATE UNIQUE INDEX uq_servicio_ruta ON sing_servicios (metodo, patron_normalizado);
CREATE INDEX ix_servicios_fuente ON sing_servicios (id_fuente);

-- Parámetros de servicio (Bloque A.1, A15, A35, A40, §6).
CREATE TABLE sing_servicios_parametros (
    id_parametro      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    id_servicio       bigint       NOT NULL REFERENCES sing_servicios (id_servicio) ON DELETE CASCADE,
    -- A40: el primer parámetro que falla se informa en el orden declarado.
    orden             smallint     NOT NULL DEFAULT 0,
    origen_parametro  varchar(10)  NOT NULL
        CHECK (origen_parametro IN ('PATH', 'QUERY', 'HEADER', 'BODY', 'CONTEXTO', 'CONSTANTE')),
    -- Nulo solo en origen BODY (A44). En CONSTANTE, igual a nombre_destino (§6).
    nombre_origen     varchar(100),
    nombre_destino    varchar(128) NOT NULL,
    destino_parametro varchar(10)  NOT NULL
        CHECK (destino_parametro IN ('QUERY', 'HEADER', 'BODY', 'PATH', 'PARAM_DB')),
    tipo_dato         varchar(10)  NOT NULL
        CHECK (tipo_dato IN ('CADENA', 'ENTERO', 'DECIMAL', 'BOOLEANO', 'FECHA', 'FECHA_HORA', 'JSON')),
    obligatorio       boolean      NOT NULL DEFAULT false,
    -- A40: texto; se convierte al construir el snapshot.
    valor_defecto     text,
    creado_en         timestamptz  NOT NULL DEFAULT now(),
    creado_por        varchar(100) NOT NULL DEFAULT current_user,
    modificado_en     timestamptz  NOT NULL DEFAULT now(),
    modificado_por    varchar(100) NOT NULL DEFAULT current_user,

    CONSTRAINT ck_param_nombre_origen CHECK ((origen_parametro = 'BODY') = (nombre_origen IS NULL)),
    -- A35: vocabulario cerrado de origen CONTEXTO.
    CONSTRAINT ck_param_contexto CHECK (
        origen_parametro <> 'CONTEXTO' OR nombre_origen IN
            ('consumidor.id', 'consumidor.nombre', 'peticion.id', 'peticion.ip', 'peticion.instante', 'token.sub')),
    -- §6: una constante declara su valor en valor_defecto.
    CONSTRAINT ck_param_constante CHECK (origen_parametro <> 'CONSTANTE' OR valor_defecto IS NOT NULL),
    -- A44: el parámetro de cuerpo exige tipo JSON (también lo verifica el trigger).
    CONSTRAINT ck_param_cuerpo_json CHECK (origen_parametro <> 'BODY' OR tipo_dato = 'JSON')
);
COMMENT ON COLUMN sing_servicios_parametros.destino_parametro IS
    'Destino del parámetro en el runtime; PARAM_DB designa una clave del documento JSON de parámetros de la función '
    'o procedimiento, mientras que los restantes valores designan la ubicación dentro de la petición HTTP construida hacia el upstream (§6).';
COMMENT ON COLUMN sing_servicios_parametros.nombre_origen IS
    'Nombre en la petición (o en el vocabulario de CONTEXTO). Nulo en BODY. En CONSTANTE se completa con nombre_destino y el core lo ignora (§6).';
-- Plan fase 1: clave natural como índice único parcial (BODY no tiene nombre de origen).
CREATE UNIQUE INDEX uq_param_origen ON sing_servicios_parametros (id_servicio, origen_parametro, nombre_origen)
    WHERE nombre_origen IS NOT NULL;
-- §6: dos parámetros no colisionan en el mismo destino.
CREATE UNIQUE INDEX uq_param_destino ON sing_servicios_parametros (id_servicio, destino_parametro, nombre_destino);

-- Consumidores (A11, A12, A25, A37).
CREATE TABLE sing_clientes (
    id_cliente          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nombre              varchar(100) NOT NULL UNIQUE,
    -- A12: validación adicional de iss.
    emisor              varchar(300) NOT NULL,
    -- A37: client_id por defecto; se conserva por fila.
    claim_identificador varchar(100) NOT NULL DEFAULT 'client_id',
    claim_valor         varchar(300) NOT NULL,
    -- A25: un consumidor deshabilitado recibe 403.
    habilitado          boolean      NOT NULL DEFAULT true,
    creado_en           timestamptz  NOT NULL DEFAULT now(),
    creado_por          varchar(100) NOT NULL DEFAULT current_user,
    modificado_en       timestamptz  NOT NULL DEFAULT now(),
    modificado_por      varchar(100) NOT NULL DEFAULT current_user
);
CREATE UNIQUE INDEX uq_cliente_identidad ON sing_clientes (emisor, claim_identificador, claim_valor);

-- Grants (A11) con cuota por par (A34).
CREATE TABLE sing_clientes_servicios (
    id_cliente       bigint      NOT NULL REFERENCES sing_clientes (id_cliente) ON DELETE CASCADE,
    id_servicio      bigint      NOT NULL REFERENCES sing_servicios (id_servicio) ON DELETE CASCADE,
    habilitado       boolean     NOT NULL DEFAULT true,
    -- A34: reemplaza la cuota del servicio para este consumidor.
    cuota_por_minuto integer     CHECK (cuota_por_minuto > 0),
    creado_en        timestamptz NOT NULL DEFAULT now(),
    creado_por       varchar(100) NOT NULL DEFAULT current_user,
    modificado_en    timestamptz NOT NULL DEFAULT now(),
    modificado_por   varchar(100) NOT NULL DEFAULT current_user,
    PRIMARY KEY (id_cliente, id_servicio)
);
CREATE INDEX ix_grants_servicio ON sing_clientes_servicios (id_servicio);
