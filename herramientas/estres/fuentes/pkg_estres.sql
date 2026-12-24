-- Fuente Oracle de las pruebas de estrés (2.3.6). Esquema FUENTE del Oracle
-- Free del compose. Reproduce los tres perfiles de la línea base de api-helios
-- (Entrega 2, §1): registro único, escritura y conjunto de resultados.
-- Idempotente: herramientas/estres/preparar.sh lo reaplica sin efectos.
DECLARE
  n NUMBER;
BEGIN
  SELECT COUNT(*) INTO n FROM user_tables WHERE table_name = 'T_ESTRES_CLIENTES';
  IF n = 0 THEN
    EXECUTE IMMEDIATE 'CREATE TABLE T_ESTRES_CLIENTES (
      ID        NUMBER PRIMARY KEY,
      CEDULA    VARCHAR2(20) NOT NULL,
      NOMBRE    VARCHAR2(100) NOT NULL,
      ESTADO    VARCHAR2(10) NOT NULL,
      LIMITE    NUMBER(14,2) NOT NULL)';
    EXECUTE IMMEDIATE 'INSERT INTO T_ESTRES_CLIENTES
      SELECT LEVEL, TO_CHAR(1000000 + LEVEL), ''Cliente '' || LEVEL,
             CASE MOD(LEVEL, 7) WHEN 0 THEN ''INACTIVO'' ELSE ''ACTIVO'' END,
             MOD(LEVEL * 7919, 100000) + 0.5
      FROM DUAL CONNECT BY LEVEL <= 10000';
    COMMIT;
  END IF;
  SELECT COUNT(*) INTO n FROM user_tables WHERE table_name = 'T_ESTRES_MOVIMIENTOS';
  IF n = 0 THEN
    EXECUTE IMMEDIATE 'CREATE TABLE T_ESTRES_MOVIMIENTOS (
      ID         NUMBER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
      ID_CLIENTE NUMBER NOT NULL,
      PETICION   VARCHAR2(64),
      CUERPO     CLOB,
      CREADO_EN  TIMESTAMP DEFAULT SYSTIMESTAMP NOT NULL)';
  END IF;
END;
/
CREATE OR REPLACE PACKAGE PKG_ESTRES AS
  -- Método de prueba (A20, A41).
  PROCEDURE SALUD(P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB);

  -- Registro único: lectura por clave primaria; respuesta de decenas de caracteres.
  PROCEDURE CONSULTAR(P_ID IN NUMBER, P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB);

  -- Escritura: inserta el cuerpo y confirma.
  PROCEDURE REGISTRAR(P_CLIENTE IN NUMBER, P_CUERPO IN CLOB, P_PETICION IN VARCHAR2 DEFAULT NULL,
                      P_RESPUESTA OUT CLOB);

  -- Conjunto de resultados: P_FILAS filas de ~225 caracteres (60 ≈ 13,7 KB, la
  -- mediana de SERVICIO_OLP en la línea base).
  PROCEDURE LISTAR(P_ID IN NUMBER, P_FILAS IN NUMBER DEFAULT 60,
                   P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB);

  -- Espera P_MS milisegundos: fija el tiempo de runtime para saturar el pool (A27).
  PROCEDURE LENTO(P_MS IN NUMBER, P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB);

  -- Recibe un cuerpo grande y devuelve solo su largo: aísla la memoria del
  -- cuerpo entrante (A42) de la de la respuesta.
  PROCEDURE LARGO(P_CUERPO IN CLOB, P_RESPUESTA OUT CLOB);
END PKG_ESTRES;
/
CREATE OR REPLACE PACKAGE BODY PKG_ESTRES AS
  PROCEDURE SALUD(P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB) IS
  BEGIN
    P_CODIGO := 200;
    P_RESPUESTA := '{"estado":"ok"}';
  END;

  PROCEDURE CONSULTAR(P_ID IN NUMBER, P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB) IS
  BEGIN
    P_CABECERAS := '{"Content-Type":"application/json"}';
    SELECT JSON_OBJECT('id' VALUE ID, 'cedula' VALUE CEDULA, 'estado' VALUE ESTADO RETURNING CLOB)
      INTO P_RESPUESTA FROM T_ESTRES_CLIENTES WHERE ID = P_ID;
    P_CODIGO := 200;
  EXCEPTION
    WHEN NO_DATA_FOUND THEN
      P_CODIGO := 404;
      P_RESPUESTA := '{"error":"CLIENTE_NO_ENCONTRADO"}';
  END;

  PROCEDURE REGISTRAR(P_CLIENTE IN NUMBER, P_CUERPO IN CLOB, P_PETICION IN VARCHAR2 DEFAULT NULL,
                      P_RESPUESTA OUT CLOB) IS
    v_id NUMBER;
  BEGIN
    INSERT INTO T_ESTRES_MOVIMIENTOS (ID_CLIENTE, PETICION, CUERPO)
      VALUES (P_CLIENTE, P_PETICION, P_CUERPO) RETURNING ID INTO v_id;
    COMMIT;
    P_RESPUESTA := '{"codigo_http":201,"cabeceras":{"Content-Type":"application/json"},"respuesta":{"id":'
      || v_id || '}}';
  END;

  PROCEDURE LISTAR(P_ID IN NUMBER, P_FILAS IN NUMBER DEFAULT 60,
                   P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB) IS
  BEGIN
    P_CODIGO := 200;
    P_CABECERAS := '{"Content-Type":"application/json"}';
    SELECT JSON_ARRAYAGG(JSON_OBJECT(
             'cliente' VALUE c.ID,
             'linea' VALUE l.n,
             'fecha' VALUE TO_CHAR(DATE '2026-01-01' + l.n, 'YYYY-MM-DD'),
             'monto' VALUE TO_CHAR(MOD(c.LIMITE * l.n, 99999) + 0.25, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,'''),
             'concepto' VALUE RPAD('Movimiento ' || l.n || ' de ' || c.NOMBRE, 120, '.'),
             'estado' VALUE c.ESTADO)
           ORDER BY l.n RETURNING CLOB)
      INTO P_RESPUESTA
      FROM T_ESTRES_CLIENTES c,
           (SELECT LEVEL n FROM DUAL CONNECT BY LEVEL <= LEAST(GREATEST(P_FILAS, 1), 1000)) l
     WHERE c.ID = P_ID;
    IF P_RESPUESTA IS NULL THEN
      P_CODIGO := 404;
      P_RESPUESTA := '{"error":"CLIENTE_NO_ENCONTRADO"}';
    END IF;
  END;

  PROCEDURE LENTO(P_MS IN NUMBER, P_CODIGO OUT NUMBER, P_CABECERAS OUT CLOB, P_RESPUESTA OUT CLOB) IS
  BEGIN
    DBMS_SESSION.SLEEP(P_MS / 1000);
    P_CODIGO := 200;
    P_RESPUESTA := '{"ms":' || P_MS || '}';
  END;

  PROCEDURE LARGO(P_CUERPO IN CLOB, P_RESPUESTA OUT CLOB) IS
  BEGIN
    P_RESPUESTA := '{"codigo_http":200,"cabeceras":{"Content-Type":"application/json"},"respuesta":{"largo":'
      || DBMS_LOB.GETLENGTH(P_CUERPO) || '}}';
  END;
END PKG_ESTRES;
/
