// Package postgres es el conector PostgreSQL (Release 2). Invoca funciones
// existentes con notación nombrada y lee la terna en las mismas formas que
// el conector Oracle (R8): TERNA y JSON_CLOB. Se incorpora por import en
// blanco (A8), sin tocar el núcleo ni el contrato.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"singularity/internal/conector/comun"
	"singularity/internal/contrato"
)

// Tipo es tipo_fuente del conector.
const Tipo = "postgres"

// DefectoMaxAbiertas es el tamaño del pool si la fuente no lo declara. El
// ABM lo muestra en su formulario; postgres_test verifica que coincida.
const DefectoMaxAbiertas = 10

// Formas de retorno admitidas (R8).
const (
	FormaTerna    = "TERNA"
	FormaJSONClob = "JSON_CLOB"
)

func init() {
	contrato.Registrar(Tipo, func() contrato.Conector { return &Conector{} })
}

var (
	// Función calificada sin comillas: esquema.funcion (hasta dos componentes).
	reOperacion = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$]{0,62}(\.[A-Za-z_][A-Za-z0-9_$]{0,62})?$`)
	// Nombre de argumento para la notación nombrada (arg => $n).
	reArgumento = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$]{0,62}$`)

	errAdquisicion       = errors.New("falla al adquirir conexión")
	errConfig            = errors.New("configuración del servicio ilegible")
	errTipoNoContemplado = errors.New("tipo de parámetro no contemplado")
	errExcedida          = errors.New("respuesta de la fuente excede el límite")
)

// config es detalles_conexion de una fuente PostgreSQL (supuestos en fase10.md).
type config struct {
	Conexion struct {
		Cadena  string `json:"cadena"` // URL o DSN de pgx, sin la clave
		Usuario string `json:"usuario"`
		Clave   string `json:"clave"`
	} `json:"conexion"`
	Pool struct {
		MaxAbiertas int `json:"max_abiertas"`
		MinAbiertas int `json:"min_abiertas"`
		VidaMaximaS int `json:"vida_maxima_s"`
		FactorCola  int `json:"factor_cola"`
	} `json:"pool"`
	Retorno struct {
		SalidaCodigo    string `json:"salida_codigo"`
		SalidaCabeceras string `json:"salida_cabeceras"`
		SalidaRespuesta string `json:"salida_respuesta"`
		ClaveCodigo     string `json:"clave_codigo"`
		ClaveCabeceras  string `json:"clave_cabeceras"`
		ClaveRespuesta  string `json:"clave_respuesta"`
	} `json:"retorno"`
	Verificacion *struct {
		Operacion     string `json:"operacion"`
		FormaRetorno  string `json:"forma_retorno"`
		TiempoMaximoS int    `json:"tiempo_maximo_s"`
	} `json:"verificacion"`
	Recuperacion struct {
		IntervaloS      int `json:"intervalo_s"`
		IntentosMaximos int `json:"intentos_maximos"`
	} `json:"recuperacion"`
}

func porDefecto(s *string, v string) {
	if *s == "" {
		*s = v
	}
}

func leerConfig(d json.RawMessage) (*config, error) {
	var c config
	if err := json.Unmarshal(d, &c); err != nil {
		return nil, fmt.Errorf("detalles_conexion ilegible: %w", err)
	}
	if c.Conexion.Cadena == "" {
		return nil, errors.New("detalles_conexion.conexion.cadena es obligatoria")
	}
	if c.Pool.MaxAbiertas <= 0 {
		c.Pool.MaxAbiertas = DefectoMaxAbiertas
	}
	r := &c.Retorno
	porDefecto(&r.SalidaCodigo, "codigo_http")
	porDefecto(&r.SalidaCabeceras, "cabeceras")
	porDefecto(&r.SalidaRespuesta, "respuesta")
	porDefecto(&r.ClaveCodigo, "codigo_http")
	porDefecto(&r.ClaveCabeceras, "cabeceras")
	porDefecto(&r.ClaveRespuesta, "respuesta")
	for _, id := range []string{r.SalidaCodigo, r.SalidaCabeceras, r.SalidaRespuesta} {
		if !reArgumento.MatchString(id) {
			return nil, fmt.Errorf("columna de salida %q no es un identificador válido", id)
		}
	}
	if v := c.Verificacion; v != nil && v.Operacion != "" {
		if !reOperacion.MatchString(v.Operacion) {
			return nil, fmt.Errorf("verificacion.operacion %q no es un identificador válido", v.Operacion)
		}
		porDefecto(&v.FormaRetorno, FormaTerna)
	}
	return &c, nil
}

// Conector es la instancia ligada a una fuente PostgreSQL.
type Conector struct {
	cfg      *config
	politica contrato.PoliticaFuente
	pool     *pgxpool.Pool
	cola     *comun.Cola
	cerrar   sync.Once
}

// Inicializar crea el pool y verifica en dos niveles (A20): método declarado
// (DECLARADO) o sesión efectiva (BASE).
func (c *Conector) Inicializar(ctx context.Context, f contrato.DescriptorFuente) (contrato.NivelVerificacion, error) {
	c.politica = f.Defectos
	cfg, err := leerConfig(f.Detalles)
	if err != nil {
		return "", err
	}
	c.cfg = cfg
	// R6: política efectiva.
	if cfg.Recuperacion.IntervaloS > 0 {
		c.politica.IntervaloRecuperacion = time.Duration(cfg.Recuperacion.IntervaloS) * time.Second
	}
	if cfg.Recuperacion.IntentosMaximos > 0 {
		c.politica.IntentosRecuperacion = cfg.Recuperacion.IntentosMaximos
	}
	if cfg.Pool.FactorCola > 0 {
		c.politica.FactorCola = cfg.Pool.FactorCola
	}
	if cfg.Verificacion != nil && cfg.Verificacion.TiempoMaximoS > 0 {
		c.politica.TiempoMaxVerificacion = time.Duration(cfg.Verificacion.TiempoMaximoS) * time.Second
	}

	pc, err := pgxpool.ParseConfig(cfg.Conexion.Cadena)
	if err != nil {
		return "", fmt.Errorf("conexion.cadena: %w", err)
	}
	if cfg.Conexion.Usuario != "" {
		pc.ConnConfig.User = cfg.Conexion.Usuario
	}
	if cfg.Conexion.Clave != "" {
		pc.ConnConfig.Password = cfg.Conexion.Clave
	}
	pc.MaxConns = int32(cfg.Pool.MaxAbiertas)
	pc.MinConns = int32(min(cfg.Pool.MinAbiertas, cfg.Pool.MaxAbiertas))
	if cfg.Pool.VidaMaximaS > 0 {
		pc.MaxConnLifetime = time.Duration(cfg.Pool.VidaMaximaS) * time.Second
	}
	c.pool, err = pgxpool.NewWithConfig(context.Background(), pc) // no conecta hasta usarse
	if err != nil {
		return "", err
	}
	c.cola = comun.NuevaCola(cfg.Pool.MaxAbiertas, c.politica.FactorCola)

	ctx, cancelar := context.WithTimeout(ctx, c.politica.TiempoMaxVerificacion)
	defer cancelar()
	// Sin operación declarada no hay método de prueba: queda el nivel base.
	if v := cfg.Verificacion; v != nil && v.Operacion != "" {
		env, err := c.invocar(ctx, v.Operacion, v.FormaRetorno, nil)
		if err != nil {
			return contrato.NivelBase, fmt.Errorf("método de prueba %s: %w", v.Operacion, err)
		}
		if env.CodigoHTTP < 100 || env.CodigoHTTP > 599 || env.CodigoHTTP == 500 {
			return contrato.NivelBase, fmt.Errorf("método de prueba %s: envelope no conforme (código %d)", v.Operacion, env.CodigoHTTP)
		}
		return contrato.NivelDeclarado, nil
	}
	if err := c.pool.Ping(ctx); err != nil {
		return "", fmt.Errorf("sesión: %w", err)
	}
	return contrato.NivelBase, nil
}

// Politica informa la política efectiva (R6).
func (c *Conector) Politica() contrato.PoliticaFuente { return c.politica }

// Ejecutar invoca la función y devuelve la terna (R8).
func (c *Conector) Ejecutar(ctx context.Context, s contrato.Solicitud) (contrato.Envelope, error) {
	contrato.GrabadorDe(ctx).InformarIntentos(1)
	env, err := c.invocar(ctx, s.Operacion, s.FormaRetorno, s.Parametros)
	if err != nil {
		return contrato.Envelope{}, c.TraducirError(err)
	}
	return env, nil
}

// sentencia arma la consulta: SELECT … FROM op(arg => $1, …). Los valores
// viajan siempre como parámetros; solo se concatenan la función y los
// nombres de argumento, validados. Los parámetros no llevan tipo: el motor lo
// infiere de la firma por nombre y pgx codifica el valor en ese tipo.
func (c *Conector) sentencia(op, forma string, ps []contrato.Parametro) (string, []any, error) {
	if !reOperacion.MatchString(op) {
		return "", nil, fmt.Errorf("%w: operación %q", errConfig, op)
	}
	var args []string
	var vals []any
	for i, p := range ps {
		if p.Destino != contrato.DestinoParamDB {
			return "", nil, fmt.Errorf("%w: destino %s en fuente postgres", errTipoNoContemplado, p.Destino)
		}
		if !reArgumento.MatchString(p.NombreDestino) {
			return "", nil, fmt.Errorf("%w: argumento %q", errConfig, p.NombreDestino)
		}
		v, err := enlace(p.Valor)
		if err != nil {
			return "", nil, err
		}
		args = append(args, p.NombreDestino+" => $"+strconv.Itoa(i+1))
		vals = append(vals, v)
	}
	llamada := op + "(" + strings.Join(args, ", ") + ")"
	r := c.cfg.Retorno
	switch forma {
	case FormaTerna:
		return "SELECT " + r.SalidaCodigo + ", " + r.SalidaCabeceras + "::text, " + r.SalidaRespuesta + "::text FROM " + llamada, vals, nil
	case FormaJSONClob:
		// ::text conserva el documento tal como lo produjo la función (json,
		// no jsonb, para no normalizarlo; ver guía).
		return "SELECT " + llamada + "::text", vals, nil
	}
	return "", nil, fmt.Errorf("%w: forma de retorno %q", errConfig, forma)
}

// enlace convierte el Valor de A40 al tipo que pgx codifica.
func enlace(v contrato.Valor) (any, error) {
	switch x := v.(type) {
	case contrato.Cadena:
		return string(x), nil
	case contrato.Entero:
		return int64(x), nil
	case contrato.Booleano:
		return bool(x), nil
	case contrato.Decimal, contrato.Fecha, contrato.FechaHora, contrato.DocumentoJSON:
		// Texto: el motor lo convierte al tipo del argumento (numeric, date,
		// timestamptz, json) sin pasar por punto flotante ni por la zona del
		// proceso (A40).
		return x.Texto(), nil
	}
	return nil, fmt.Errorf("%w: %T", errTipoNoContemplado, v)
}

func (c *Conector) invocar(ctx context.Context, op, forma string, ps []contrato.Parametro) (contrato.Envelope, error) {
	if c.pool == nil {
		return contrato.Envelope{}, fmt.Errorf("%w: conector sin inicializar", errConfig)
	}
	g := contrato.GrabadorDe(ctx)
	sql, vals, err := c.sentencia(op, forma, ps)
	if err != nil {
		return contrato.Envelope{}, err
	}

	g.MarcarPreConexion()
	salir, err := c.cola.Entrar(g)
	if err != nil {
		g.MarcarRechazoConexion()
		return contrato.Envelope{}, err
	}
	defer salir()
	conn, err := c.pool.Acquire(ctx)
	if err != nil {
		g.MarcarRechazoConexion()
		if ctx.Err() != nil {
			return contrato.Envelope{}, ctx.Err()
		}
		return contrato.Envelope{}, fmt.Errorf("%w: %w", errAdquisicion, err)
	}
	defer conn.Release()
	g.MarcarPostConexion()

	max := c.politica.RespuestaMaxBytes
	g.MarcarPreRuntime()
	// La fila llega completa con el resultado: su lectura es parte de la
	// devolución del control por el driver (A28).
	switch forma {
	case FormaTerna:
		var codigo *int32
		var cab, resp *string
		err = conn.QueryRow(ctx, sql, vals...).Scan(&codigo, &cab, &resp)
		g.MarcarPostRuntime()
		if err != nil {
			return contrato.Envelope{}, err
		}
		if codigo == nil {
			return contrato.Envelope{}, fmt.Errorf("%w: código nulo", comun.ErrEnvelopeInvalido)
		}
		var cabeceras map[string][]string
		if cab != nil {
			if cabeceras, err = comun.Cabeceras([]byte(*cab)); err != nil {
				return contrato.Envelope{}, err
			}
		}
		var cuerpo []byte
		if resp != nil {
			cuerpo = []byte(*resp)
		}
		if max > 0 && int64(len(cuerpo)) > max {
			return contrato.Envelope{}, errExcedida
		}
		return contrato.Envelope{CodigoHTTP: int(*codigo), Cabeceras: cabeceras, Respuesta: cuerpo}, nil
	default:
		var doc *string
		err = conn.QueryRow(ctx, sql, vals...).Scan(&doc)
		g.MarcarPostRuntime()
		if err != nil {
			return contrato.Envelope{}, err
		}
		if doc == nil {
			return contrato.Envelope{}, fmt.Errorf("%w: documento nulo", comun.ErrEnvelopeInvalido)
		}
		if max > 0 && int64(len(*doc)) > max {
			return contrato.Envelope{}, errExcedida
		}
		r := c.cfg.Retorno
		return comun.Documento([]byte(*doc), comun.Claves{Codigo: r.ClaveCodigo, Cabeceras: r.ClaveCabeceras, Respuesta: r.ClaveRespuesta})
	}
}

// TraducirError mapea al vocabulario cerrado (A17, A26, R7).
func (c *Conector) TraducirError(err error) *contrato.ErrorGateway {
	var eg *contrato.ErrorGateway
	var pe *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &eg):
		return eg
	case errors.Is(err, comun.ErrSaturacion):
		return contrato.ErrSaturacion(err)
	case errors.Is(err, errExcedida):
		return contrato.ErrEnvelopeNoConforme(err)
	case errors.Is(err, errTipoNoContemplado), errors.Is(err, errConfig):
		return contrato.ErrFalloInterno(err)
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return contrato.ErrTiempoAgotado(err)
	case errors.Is(err, errAdquisicion):
		return contrato.ErrFuenteNoDisponible(err)
	case errors.As(err, &pe):
		return traducirSQLState(pe.Code, pe.Message, err)
	case errors.Is(err, pgx.ErrNoRows):
		return contrato.ErrFalloServicio("", fmt.Errorf("%w: la función no devolvió fila", comun.ErrEnvelopeInvalido))
	case conexionPerdida(err):
		// R16: la conexión ya adquirida se perdió durante la ejecución; 502,
		// cuenta para la racha de A41.
		return contrato.ErrFalloServicioConexion("", err)
	}
	return contrato.ErrFalloServicio("", err)
}

// conexionPerdida reconoce, fuera de un PgError, la caída del canal con una
// conexión ya adquirida: fin de flujo o error de red que no es un plazo (los
// plazos ya se tradujeron a TIEMPO_AGOTADO).
func conexionPerdida(err error) bool {
	var ne net.Error
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		(errors.As(err, &ne) && !ne.Timeout())
}

// traducirSQLState aplica R7: P0001 (RAISE EXCEPTION sin ERRCODE) es error
// de aplicación, 400 con el MESSAGE; el resto, 502 sin detalle. R16: los
// códigos de sesión terminada siguen en 502 pero marcan la conexión perdida.
func traducirSQLState(codigo, mensaje string, causa error) *contrato.ErrorGateway {
	nativo := "SQLSTATE " + codigo
	switch codigo {
	case "P0001":
		return contrato.ErrFalloServicioAplicacion(strings.TrimSpace(mensaje), nativo, causa)
	case "57014": // query_canceled: cancelación por plazo
		return contrato.ErrTiempoAgotado(causa)
	case "57P01", "57P02", "57P03": // admin_shutdown, crash_shutdown, cannot_connect_now
		// R16: el servidor terminó la sesión durante la ejecución.
		return contrato.ErrFalloServicioConexion(nativo, causa)
	}
	if strings.HasPrefix(codigo, "08") { // clase 08: connection_exception (R16)
		return contrato.ErrFalloServicioConexion(nativo, causa)
	}
	return contrato.ErrFalloServicio(nativo, causa)
}

// Liberar cierra el pool (idempotente, A24).
func (c *Conector) Liberar(context.Context) error {
	c.cerrar.Do(func() {
		if c.pool != nil {
			c.pool.Close()
		}
	})
	return nil
}

// Ocupacion expone el estado del pool (A29).
func (c *Conector) Ocupacion() contrato.Ocupacion {
	if c.pool == nil {
		return contrato.Ocupacion{}
	}
	st := c.pool.Stat()
	return contrato.Ocupacion{Abiertas: int(st.TotalConns()), EnUso: int(st.AcquiredConns()), Ociosas: int(st.IdleConns()),
		EnCola: max(0, int(c.cola.EnCurso())-int(st.AcquiredConns()))}
}

// ValidarServicio (R5): sin wildcard, función válida, forma admitida,
// destinos PARAM_DB y nombres de argumento válidos.
func (c *Conector) ValidarServicio(s contrato.ServicioDeclarado) error {
	if s.Wildcard {
		return errors.New("el wildcard solo se admite en fuentes http (A14)")
	}
	if !reOperacion.MatchString(s.Operacion) {
		return fmt.Errorf("operacion %q no es un identificador válido de función", s.Operacion)
	}
	if s.FormaRetorno != FormaTerna && s.FormaRetorno != FormaJSONClob {
		return fmt.Errorf("forma_retorno %q no admitida (R8)", s.FormaRetorno)
	}
	for _, p := range s.Parametros {
		if p.Destino != contrato.DestinoParamDB {
			return fmt.Errorf("parámetro %s: destino %s; en fuentes postgres solo PARAM_DB (§6)", p.NombreDestino, p.Destino)
		}
		if !reArgumento.MatchString(p.NombreDestino) {
			return fmt.Errorf("nombre_destino %q no es un identificador válido", p.NombreDestino)
		}
	}
	return nil
}
