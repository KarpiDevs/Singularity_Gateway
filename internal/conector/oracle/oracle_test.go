package oracle

import (
	"strconv"

	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"singularity/internal/abm"
	"strings"
	"testing"
	"time"

	"github.com/godror/godror"

	"singularity/internal/conector/comun"
	"singularity/internal/contrato"
)

const detallesMinimos = `{"conexion":{"cadena":"h:1521/s","usuario":"u","clave":"x"}}`

func cfg(t *testing.T, d string) *config {
	t.Helper()
	c, err := leerConfig(json.RawMessage(d))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestConfigDefectosYPolitica(t *testing.T) {
	c := cfg(t, detallesMinimos)
	if c.Pool.MaxAbiertas != 10 || c.ModoInvocacion != ModoDirect || c.Retorno.SalidaCodigo != "P_CODIGO" || c.Retorno.ClaveRespuesta != "respuesta" {
		t.Errorf("defectos: %+v", c)
	}
	def := contrato.PoliticaFuente{IntervaloRecuperacion: time.Minute, IntentosRecuperacion: 5, TiempoMaxVerificacion: 10 * time.Second, FactorCola: 2, RespuestaMaxBytes: 32 << 20}
	if p := c.politica(def); p.FactorCola != 2 || p.TiempoMaxVerificacion != 10*time.Second || p.IntervaloRecuperacion != 0 {
		t.Errorf("sin sobrescritura: %+v", p)
	}
	c2 := cfg(t, `{"conexion":{"cadena":"h","usuario":"u"},"pool":{"factor_cola":3},
		"verificacion":{"operacion":"A.PKG.SALUD","tiempo_maximo_s":5},"recuperacion":{"intervalo_s":30,"intentos_maximos":10}}`)
	p := c2.politica(def)
	if p.FactorCola != 3 || p.TiempoMaxVerificacion != 5*time.Second || p.IntervaloRecuperacion != 30*time.Second || p.IntentosRecuperacion != 10 {
		t.Errorf("sobrescrita (R6): %+v", p)
	}
	for _, malo := range []string{`{`, `{"conexion":{"usuario":"u"}}`, `{"conexion":{"cadena":"h","usuario":"u"},"verificacion":{"operacion":"x; drop"}}`,
		`{"conexion":{"cadena":"h","usuario":"u"},"retorno":{"salida_codigo":"P X"}}`} {
		if _, err := leerConfig(json.RawMessage(malo)); err == nil {
			t.Errorf("config inválida aceptada: %s", malo)
		}
	}
}

// A41: ningún valor se concatena; solo la operación y los nombres de argumento, validados.
func TestConstruirSinConcatenarValores(t *testing.T) {
	c := cfg(t, detallesMinimos)
	valorMalicioso := "'); DROP TABLE X; --"
	st, err := construir("FUENTE.PKG.CONSULTAR", FormaTerna, []contrato.Parametro{
		{NombreDestino: "P_CEDULA", Destino: contrato.DestinoParamDB, Valor: contrato.Cadena(valorMalicioso)},
		{NombreDestino: "P_MONTO", Destino: contrato.DestinoParamDB, Valor: contrato.Decimal("12345678901234567890.123456789012345678")},
	}, c)
	if err != nil {
		t.Fatal(err)
	}
	quiero := "BEGIN FUENTE.PKG.CONSULTAR(P_CEDULA => :e1, P_MONTO => :e2, P_CODIGO => :s_codigo, P_CABECERAS => :s_cabeceras, P_RESPUESTA => :s_respuesta); END;"
	if st.texto != quiero {
		t.Errorf("texto:\n%s\nquiero\n%s", st.texto, quiero)
	}
	if strings.Contains(st.texto, "DROP") {
		t.Fatal("un valor se concatenó al texto")
	}
	if v := st.args[1].(sql.NamedArg).Value; v != godror.Number("12345678901234567890.123456789012345678") {
		t.Errorf("DECIMAL enlazado como %T %v", v, v)
	}
	st, _ = construir("PKG.SIN_ARGS", FormaJSONClob, nil, c)
	if st.texto != "BEGIN PKG.SIN_ARGS(P_RESPUESTA => :s_documento); END;" {
		t.Errorf("JSON_CLOB: %s", st.texto)
	}
	for _, caso := range []struct{ op, arg string }{{"PKG.X; DROP", "P"}, {"A.B.C.D", "P"}, {`"PKG"."X"`, "P"}, {"PKG.X", "P => 1); DROP"}, {"PKG.X", "1P"}} {
		_, err := construir(caso.op, FormaTerna, []contrato.Parametro{{NombreDestino: caso.arg, Destino: contrato.DestinoParamDB, Valor: contrato.Cadena("v")}}, c)
		if err == nil {
			t.Errorf("identificador inválido aceptado: %q / %q", caso.op, caso.arg)
		}
	}
	if _, err := construir("PKG.X", FormaObjeto, nil, c); err == nil {
		t.Error("OBJETO es de la fase 7.2")
	}
}

func TestEnlaces(t *testing.T) {
	zona := time.FixedZone("PY", -3*3600)
	casos := []struct {
		v    contrato.Valor
		tipo string
	}{
		{contrato.Cadena("a"), "string"}, {contrato.Entero(7), "int64"}, {contrato.Decimal("1.5"), "godror.Number"},
		{contrato.Booleano(true), "bool"}, {contrato.Fecha{Anio: 2026, Mes: 9, Dia: 5}, "string"},
		{contrato.FechaHora{Time: time.Date(2026, 9, 5, 10, 0, 0, 0, zona)}, "string"}, {contrato.DocumentoJSON(`{}`), "godror.Lob"},
	}
	for _, c := range casos {
		v, _, err := enlace(c.v)
		if err != nil {
			t.Fatal(err)
		}
		if got := typeName(v); got != c.tipo {
			t.Errorf("%T -> %s, quiero %s", c.v, got, c.tipo)
		}
	}
	if f, conv, _ := enlace(contrato.Fecha{Anio: 2026, Mes: 9, Dia: 5}); f != "2026-09-05" || conv != convFecha {
		t.Errorf("FECHA: %v %s", f, conv)
	}
	if fh, _, _ := enlace(contrato.FechaHora{Time: time.Date(2026, 9, 5, 10, 0, 0, 5, zona)}); fh != "2026-09-05T10:00:00.000000005-03:00" {
		t.Errorf("FECHA_HORA: %v", fh)
	}
	if _, _, err := enlace(nil); !errors.Is(err, errTipoNoContemplado) {
		t.Errorf("nil: %v", err)
	}
}

func typeName(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case int64:
		return "int64"
	case bool:
		return "bool"
	case time.Time:
		return "time.Time"
	case godror.Number:
		return "godror.Number"
	case godror.Lob:
		return "godror.Lob"
	}
	return "?"
}

func TestCabeceras(t *testing.T) {
	h, err := comun.Cabeceras([]byte(`{"Content-Type":"application/json","X-SyN-A":["1","2"]}`))
	if err != nil || h["Content-Type"][0] != "application/json" || len(h["X-SyN-A"]) != 2 {
		t.Errorf("%v %v", h, err)
	}
	for _, vacio := range []string{"", "  ", "null"} {
		if h, err := comun.Cabeceras([]byte(vacio)); h != nil || err != nil {
			t.Errorf("vacío %q es ausencia (A16): %v %v", vacio, h, err)
		}
	}
	for _, malo := range []string{`[1]`, `{"a":1}`, `{"a":`} {
		if _, err := comun.Cabeceras([]byte(malo)); !errors.Is(err, errEnvelopeInvalido) {
			t.Errorf("malformado %q: %v", malo, err)
		}
	}
}

// A41/A5: el cuerpo del documento JSON_CLOB se traslada sin reserializar.
func TestDocumentoSinReserializar(t *testing.T) {
	c := cfg(t, detallesMinimos)
	env, err := comun.Documento([]byte(`{"codigo_http":201,"cabeceras":{"Location":"/x"},"respuesta":{ "b" : 1.50, "a":[ "é" ] }}`), claves(c))
	if err != nil {
		t.Fatal(err)
	}
	if env.CodigoHTTP != 201 || env.Cabeceras["Location"][0] != "/x" || string(env.Respuesta) != `{ "b" : 1.50, "a":[ "é" ] }` {
		t.Errorf("%d %v %q", env.CodigoHTTP, env.Cabeceras, env.Respuesta)
	}
	if _, err := comun.Documento([]byte(`{"respuesta":1}`), claves(c)); !errors.Is(err, errEnvelopeInvalido) {
		t.Errorf("sin código: %v", err)
	}
}

// Tabla de A41 para los códigos ORA.
func TestTraducirCodigo(t *testing.T) {
	causa := errors.New("nativo")
	e := traducirCodigo(20001, "ORA-20001: Saldo insuficiente\nORA-06512: at \"FUENTE.PKG\", line 12", causa)
	if e.Estado != 400 || e.Codigo != contrato.FalloServicio || e.Detalles != "Saldo insuficiente" || e.CodigoNativo != "ORA-20001" {
		t.Errorf("rango reservado: %+v", e)
	}
	if e := traducirCodigo(20999, "Sin prefijo", causa); e.Detalles != "Sin prefijo" || e.Estado != 400 {
		t.Errorf("sin prefijo: %+v", e)
	}
	if e := traducirCodigo(942, "ORA-00942: table or view does not exist", causa); e.Estado != 502 || e.Detalles != "" {
		t.Errorf("fuera del rango: %+v", e)
	}
	if e := traducirCodigo(19999, "x", causa); e.Estado != 502 {
		t.Errorf("borde inferior: %+v", e)
	}
	if e := traducirCodigo(21000, "x", causa); e.Estado != 502 {
		t.Errorf("borde superior: %+v", e)
	}
	if e := traducirCodigo(1013, "cancel", causa); e.Codigo != contrato.TiempoAgotado {
		t.Errorf("ORA-01013: %+v", e)
	}
	if e := traducirCodigo(942, "x", causa); e.ConexionPerdida {
		t.Errorf("ORA-00942 no es pérdida de conexión: %+v", e)
	}
	// D2: los códigos observados en la corrida de aislamiento (ORA-01089,
	// ORA-03135) y los de fin de canal: 502 sin detalle, cuentan para A41.
	for _, c := range []int{1089, 3113, 3114, 3135, 1092, 28} {
		e := traducirCodigo(c, "ORA-x: DPI-1080: connection was closed", causa)
		if e.Estado != 502 || e.Codigo != contrato.FalloServicio || e.Detalles != "" || !e.ConexionPerdida {
			t.Errorf("ORA-%05d: %+v", c, e)
		}
	}
}

func TestTraducirError(t *testing.T) {
	c := &Conector{}
	casos := map[string]struct {
		err    error
		codigo contrato.CodigoError
		estado int
	}{
		"saturación":          {errSaturacion, contrato.Saturacion, 503},
		"adquisición":         {errors.Join(errAdquisicion, errors.New("ORA-12541")), contrato.FuenteNoDisponible, 503},
		"plazo":               {context.DeadlineExceeded, contrato.TiempoAgotado, 504},
		"tipo":                {errTipoNoContemplado, contrato.FalloInterno, 500},
		"configuración":       {errConfig, contrato.FalloInterno, 500},
		"respuesta grande":    {errExcedida, contrato.EnvelopeNoConforme, 502},
		"cabeceras ilegibles": {errEnvelopeInvalido, contrato.FalloServicio, 502},
		"desconocido":         {errors.New("x"), contrato.FalloServicio, 502},
		"conexión cerrada":    {sql.ErrConnDone, contrato.FalloServicio, 502},
		"conexión inválida":   {driver.ErrBadConn, contrato.FalloServicio, 502},
	}
	for n, k := range casos {
		e := c.TraducirError(k.err)
		if e.Codigo != k.codigo || e.Estado != k.estado || e.Detalles != "" {
			t.Errorf("%s: %+v", n, e)
		}
		if perdida := n == "conexión cerrada" || n == "conexión inválida"; e.ConexionPerdida != perdida {
			t.Errorf("%s: ConexionPerdida=%v", n, e.ConexionPerdida)
		}
	}
}

func TestValidarServicio(t *testing.T) {
	c := &Conector{}
	ok := contrato.ServicioDeclarado{Operacion: "A.PKG.OP", FormaRetorno: FormaTerna,
		Parametros: []contrato.ParametroDeclarado{{NombreDestino: "P_A", Destino: contrato.DestinoParamDB}}}
	if err := c.ValidarServicio(ok); err != nil {
		t.Fatal(err)
	}
	malos := []func(s *contrato.ServicioDeclarado){
		func(s *contrato.ServicioDeclarado) { s.Wildcard = true },
		func(s *contrato.ServicioDeclarado) { s.Operacion = "A.B; X" },
		func(s *contrato.ServicioDeclarado) { s.FormaRetorno = "" },
		func(s *contrato.ServicioDeclarado) { s.FormaRetorno = FormaObjeto },
		func(s *contrato.ServicioDeclarado) { s.Parametros[0].Destino = contrato.DestinoHeader },
		func(s *contrato.ServicioDeclarado) { s.Parametros[0].NombreDestino = "P A" },
	}
	for i, m := range malos {
		s := ok
		s.Parametros = append([]contrato.ParametroDeclarado(nil), ok.Parametros...)
		m(&s)
		if err := c.ValidarServicio(s); err == nil {
			t.Errorf("caso %d aceptado", i)
		}
	}
}

func TestLegacyDispatchPendiente(t *testing.T) {
	c := &Conector{}
	_, err := c.Inicializar(context.Background(), contrato.DescriptorFuente{
		Detalles: json.RawMessage(`{"conexion":{"cadena":"h","usuario":"u"},"modo_invocacion":"legacy_dispatch"}`)})
	if err == nil || !strings.Contains(err.Error(), "legacy_dispatch") {
		t.Errorf("err = %v", err)
	}
}

// A27/A28: con la cola llena se rechaza sin pedir conexión ni registrar runtime.
func TestSaturacionSinConexion(t *testing.T) {
	c := &Conector{cfg: cfg(t, detallesMinimos), db: sql.OpenDB(godror.NewConnector(godror.ConnectionParams{})), cola: comun.NuevaCola(0, 0)}
	defer c.db.Close()
	g := contrato.NuevoGrabador()
	_, err := c.Ejecutar(contrato.ConGrabador(context.Background(), g), contrato.Solicitud{Operacion: "PKG.X", FormaRetorno: FormaTerna})
	var eg *contrato.ErrorGateway
	if !errors.As(err, &eg) || eg.Codigo != contrato.Saturacion {
		t.Fatalf("err = %v", err)
	}
	d := g.Descomponer(time.Millisecond)
	if d.HuboRuntime || !d.AdquisicionRechazada {
		t.Errorf("descomposición: %+v", d)
	}
	if c.db.Stats().OpenConnections != 0 {
		t.Error("se abrió una conexión")
	}
}

func claves(c *config) comun.Claves {
	return comun.Claves{Codigo: c.Retorno.ClaveCodigo, Cabeceras: c.Retorno.ClaveCabeceras, Respuesta: c.Retorno.ClaveRespuesta}
}

// Los defectos que muestra el ABM deben ser los que aplica este conector.
func TestDefectosCoincidenConABM(t *testing.T) {
	d := abm.DefectosDe(Tipo)
	quiero := map[string]string{
		"pool.max_abiertas":  strconv.Itoa(DefectoMaxAbiertas),
		"pool.max_ociosas":   strconv.Itoa(DefectoMaxOciosas),
		"pool.vida_maxima_s": strconv.Itoa(int(DefectoVidaMaxima.Seconds())),
		"modo_invocacion":    ModoDirect,
	}
	for k, v := range quiero {
		if d[k] != v {
			t.Errorf("ABM muestra %s = %q; el conector aplica %q", k, d[k], v)
		}
	}
}

// Una verificación sin operación (p. ej. solo el tiempo máximo, como la deja
// el alta del ABM) no es un método de prueba: la configuración es válida.
func TestVerificacionSinOperacion(t *testing.T) {
	c := cfg(t, `{"conexion":{"cadena":"h","usuario":"u"},"verificacion":{"tiempo_maximo_s":10}}`)
	def := contrato.PoliticaFuente{TiempoMaxVerificacion: 3 * time.Second, FactorCola: 2}
	if p := c.politica(def); p.TiempoMaxVerificacion != 10*time.Second {
		t.Errorf("tiempo de verificación: %v", p.TiempoMaxVerificacion)
	}
}
