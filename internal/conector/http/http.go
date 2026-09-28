// Package conectorhttp es el conector HTTP (Release 2): invocación de un
// upstream con parámetros distribuidos por destino (A15), passthrough
// wildcard (A14) —la única parte del gateway que consume la petición
// original—, reintento único antes de escribir la petición (A38) y las cuatro
// marcas con httptrace (A28). Se incorpora por import en blanco (A8).
package conectorhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"singularity/internal/conector/comun"
	"singularity/internal/contrato"
)

// Tipo es tipo_fuente del conector.
const Tipo = "http"

// DefectoMaxAbiertas es el máximo de conexiones por host si la fuente no lo
// declara. El ABM lo muestra; http_test verifica que coincida.
const DefectoMaxAbiertas = 20

// SufijoWildcard marca en operacion un passthrough: el remanente del path se
// agrega al prefijo (ver fase10.md).
const SufijoWildcard = "/**"

func init() {
	contrato.Registrar(Tipo, func() contrato.Conector { return &Conector{} })
}

var (
	errAdquisicion       = errors.New("falla de conexión con el upstream")
	errConfig            = errors.New("configuración del servicio ilegible")
	errTipoNoContemplado = errors.New("tipo de parámetro no contemplado")
	errExcedida          = errors.New("respuesta de la fuente excede el límite")
	reVariable           = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

// Cabeceras de conexión (hop-by-hop): pertenecen a la conexión, no al
// mensaje; un reenvío no las propaga en ningún sentido (A13, RFC 9110 §7.6.1).
var hopByHop = []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
	"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}

type config struct {
	Base       string            `json:"base"`
	Credencial string            `json:"credencial"` // se envía como Authorization: Bearer
	Cabeceras  map[string]string `json:"cabeceras"`  // cabeceras fijas hacia el upstream
	Pool       struct {
		MaxAbiertas int `json:"max_abiertas"`
		FactorCola  int `json:"factor_cola"`
	} `json:"pool"`
	Verificacion *struct {
		Ruta          string `json:"ruta"`
		TiempoMaximoS int    `json:"tiempo_maximo_s"`
	} `json:"verificacion"`
	Recuperacion struct {
		IntervaloS      int `json:"intervalo_s"`
		IntentosMaximos int `json:"intentos_maximos"`
	} `json:"recuperacion"`
}

// Conector es la instancia ligada a un upstream.
type Conector struct {
	cfg      *config
	base     *url.URL
	cliente  *http.Client
	politica contrato.PoliticaFuente
	cola     *comun.Cola
	cerrar   sync.Once
}

// Inicializar construye el cliente. El nivel base no genera tráfico de red
// (A20): valida la dirección y construye el cliente. El declarado ejecuta
// una solicitud a la ruta de verificación.
func (c *Conector) Inicializar(ctx context.Context, f contrato.DescriptorFuente) (contrato.NivelVerificacion, error) {
	c.politica = f.Defectos
	var cfg config
	if err := json.Unmarshal(f.Detalles, &cfg); err != nil {
		return "", fmt.Errorf("detalles_conexion ilegible: %w", err)
	}
	c.cfg = &cfg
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
	b, err := url.Parse(cfg.Base)
	if err != nil || (b.Scheme != "http" && b.Scheme != "https") || b.Host == "" {
		return "", fmt.Errorf("detalles_conexion.base %q no es una URL http(s) válida", cfg.Base)
	}
	c.base = b
	if cfg.Pool.MaxAbiertas <= 0 {
		cfg.Pool.MaxAbiertas = DefectoMaxAbiertas
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxConnsPerHost = cfg.Pool.MaxAbiertas
	tr.MaxIdleConnsPerHost = cfg.Pool.MaxAbiertas
	c.cliente = &http.Client{
		Transport: tr,
		// R10: las redirecciones no se siguen; viajan en el envelope.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	c.cola = comun.NuevaCola(cfg.Pool.MaxAbiertas, c.politica.FactorCola)

	v := cfg.Verificacion
	if v == nil || v.Ruta == "" {
		return contrato.NivelBase, nil
	}
	ctx, cancelar := context.WithTimeout(ctx, c.politica.TiempoMaxVerificacion)
	defer cancelar()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.JoinPath(v.Ruta).String(), nil)
	if err != nil {
		return contrato.NivelBase, err
	}
	c.cabecerasFijas(req.Header)
	resp, err := c.cliente.Do(req)
	if err != nil {
		return contrato.NivelBase, fmt.Errorf("verificación %s: %w", v.Ruta, err)
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return contrato.NivelBase, fmt.Errorf("verificación %s: código %d", v.Ruta, resp.StatusCode)
	}
	return contrato.NivelDeclarado, nil
}

// Politica informa la política efectiva (R6).
func (c *Conector) Politica() contrato.PoliticaFuente { return c.politica }

func (c *Conector) cabecerasFijas(h http.Header) {
	for k, v := range c.cfg.Cabeceras {
		h.Set(k, v)
	}
	if c.cfg.Credencial != "" {
		h.Set("Authorization", "Bearer "+c.cfg.Credencial)
	}
}

// Ejecutar arma la petición al upstream y devuelve su respuesta como
// envelope. Para el núcleo, passthrough e invocación estructurada son la
// misma llamada (A15).
func (c *Conector) Ejecutar(ctx context.Context, s contrato.Solicitud) (contrato.Envelope, error) {
	env, err := c.ejecutar(ctx, s)
	if err != nil {
		return contrato.Envelope{}, c.TraducirError(err)
	}
	return env, nil
}

func (c *Conector) ejecutar(ctx context.Context, s contrato.Solicitud) (contrato.Envelope, error) {
	if c.cliente == nil {
		return contrato.Envelope{}, fmt.Errorf("%w: conector sin inicializar", errConfig)
	}
	g := contrato.GrabadorDe(ctx)
	construir, reintentable, err := c.peticion(s)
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

	// Los callbacks de httptrace corren en goroutines del Transport.
	var (
		intentos atomic.Int32
		escrito  atomic.Bool
		resp     *http.Response
	)
	traza := &httptrace.ClientTrace{
		// A38: cada intento de conexión cuenta, incluidos los reintentos
		// automáticos del Transport.
		GetConn: func(string) { intentos.Add(1) },
		GotConn: func(httptrace.GotConnInfo) {
			g.MarcarPostConexion()
			g.MarcarPreRuntime() // A28: inmediatamente después de GotConn
		},
		WroteRequest: func(httptrace.WroteRequestInfo) { escrito.Store(true) },
	}
	for vuelta := 0; ; vuelta++ {
		req, err := construir(httptrace.WithClientTrace(ctx, traza))
		if err != nil {
			return contrato.Envelope{}, err
		}
		resp, err = c.cliente.Do(req)
		if err == nil {
			break
		}
		g.InformarIntentos(max(int(intentos.Load()), 1))
		if ctx.Err() != nil {
			if !escrito.Load() {
				g.MarcarRechazoConexion()
			} else {
				g.MarcarPostRuntime()
			}
			return contrato.Envelope{}, ctx.Err()
		}
		if escrito.Load() {
			// A38: después de escribir la petición no se reintenta.
			g.MarcarPostRuntime()
			return contrato.Envelope{}, err
		}
		if vuelta == 0 && reintentable {
			continue // A38: un único reintento, dentro del plazo, en adquisicion_conexion
		}
		g.MarcarRechazoConexion()
		return contrato.Envelope{}, fmt.Errorf("%w: %w", errAdquisicion, err) // R9
	}
	defer resp.Body.Close()
	g.InformarIntentos(max(int(intentos.Load()), 1))

	// A28, A19: el runtime cierra con el cuerpo leído por completo. A42: se
	// corta al superar el límite sin materializar el excedente.
	max := c.politica.RespuestaMaxBytes
	var lector io.Reader = resp.Body
	if max > 0 {
		lector = io.LimitReader(resp.Body, max+1)
	}
	cuerpo, err := io.ReadAll(lector)
	g.MarcarPostRuntime()
	if err != nil {
		return contrato.Envelope{}, err
	}
	if max > 0 && int64(len(cuerpo)) > max {
		return contrato.Envelope{}, errExcedida
	}
	cab := resp.Header.Clone()
	quitarHopByHop(cab)
	cab.Del("Content-Length") // lo recalcula el núcleo al escribir
	return contrato.Envelope{CodigoHTTP: resp.StatusCode, Cabeceras: cab, Respuesta: cuerpo}, nil
}

// peticion devuelve una función que construye la petición (se llama de nuevo
// en el reintento) y si el reintento es posible sin reenviar un flujo ya
// consumido.
func (c *Conector) peticion(s contrato.Solicitud) (func(context.Context) (*http.Request, error), bool, error) {
	passthrough := strings.HasSuffix(s.Operacion, SufijoWildcard)
	ruta := s.Operacion
	consulta := url.Values{}
	cab := http.Header{}
	var cuerpo []byte
	cuerpoDoc := false
	objeto := map[string]any{}

	for _, p := range s.Parametros {
		switch p.Destino {
		case contrato.DestinoPath:
			ruta = strings.ReplaceAll(ruta, "{"+p.NombreDestino+"}", url.PathEscape(p.Valor.Texto()))
		case contrato.DestinoQuery:
			consulta.Set(p.NombreDestino, p.Valor.Texto())
		case contrato.DestinoHeader:
			cab.Set(p.NombreDestino, p.Valor.Texto())
		case contrato.DestinoBody:
			if doc, ok := p.Valor.(contrato.DocumentoJSON); ok {
				cuerpo, cuerpoDoc = doc, true
				continue
			}
			v, err := valorJSON(p.Valor)
			if err != nil {
				return nil, false, err
			}
			objeto[p.NombreDestino] = v
		default:
			return nil, false, fmt.Errorf("%w: destino %s en fuente http", errTipoNoContemplado, p.Destino)
		}
	}
	if len(objeto) > 0 {
		if cuerpoDoc {
			return nil, false, fmt.Errorf("%w: cuerpo completo y campos de cuerpo en el mismo servicio", errConfig)
		}
		cuerpo, _ = json.Marshal(objeto)
	}

	// La ruta se arma en su forma escapada: los valores de PATH ya viajan
	// escapados y el remanente del wildcard, sin decodificar (A15).
	crudo := strings.TrimSuffix(c.base.EscapedPath(), "/")
	var flujo io.Reader
	metodo := s.Original.Metodo
	if metodo == "" {
		metodo = http.MethodGet
	}
	if passthrough {
		// A14/A15: reenvío (proxy inverso), no redirección.
		crudo += strings.TrimSuffix(strings.TrimSuffix(ruta, SufijoWildcard), "/")
		if s.Original.PathRemanente != "" {
			crudo += "/" + s.Original.PathRemanente
		}
		original := http.Header(s.Original.Cabeceras).Clone()
		quitarHopByHop(original)
		original.Del("Authorization") // A35: el token nunca se reenvía
		original.Del("Host")
		original.Del("Content-Length")
		for k, v := range cab { // las constantes declaradas prevalecen
			original[k] = v
		}
		cab = original
		q, _ := url.ParseQuery(s.Original.Consulta)
		for k, v := range consulta {
			q[k] = v
		}
		consulta = q
		flujo = s.Original.Cuerpo
	} else {
		crudo += ruta
		if cuerpo != nil {
			cab.Set("Content-Type", "application/json")
		}
	}
	u, err := url.Parse(crudo)
	if err != nil {
		return nil, false, fmt.Errorf("%w: ruta %q", errConfig, crudo)
	}
	destino := *c.base
	destino.Path, destino.RawPath = u.Path, u.RawPath
	destino.RawQuery = consulta.Encode()
	c.cabecerasFijas(cab)

	reintentable := flujo == nil || flujo == http.NoBody
	construir := func(ctx context.Context) (*http.Request, error) {
		var b io.Reader
		switch {
		case flujo != nil:
			b = flujo
		case cuerpo != nil:
			b = bytes.NewReader(cuerpo)
		}
		req, err := http.NewRequestWithContext(ctx, metodo, destino.String(), b)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", errConfig, err)
		}
		req.Header = cab.Clone()
		return req, nil
	}
	return construir, reintentable, nil
}

func valorJSON(v contrato.Valor) (any, error) {
	switch x := v.(type) {
	case contrato.Cadena:
		return string(x), nil
	case contrato.Entero:
		return int64(x), nil
	case contrato.Booleano:
		return bool(x), nil
	case contrato.Decimal:
		return json.Number(x), nil // sin punto flotante (A40)
	case contrato.Fecha, contrato.FechaHora:
		return x.Texto(), nil
	}
	return nil, fmt.Errorf("%w: %T", errTipoNoContemplado, v)
}

func quitarHopByHop(h http.Header) {
	for _, v := range h.Values("Connection") {
		for _, k := range strings.Split(v, ",") {
			h.Del(strings.TrimSpace(k))
		}
	}
	for _, k := range hopByHop {
		h.Del(k)
	}
}

// TraducirError mapea al vocabulario cerrado (A17, A26, R9).
func (c *Conector) TraducirError(err error) *contrato.ErrorGateway {
	var eg *contrato.ErrorGateway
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
		return contrato.ErrFuenteNoDisponible(err) // R9
	}
	return contrato.ErrFalloServicio("", err) // falla después de escribir la petición
}

// Liberar cierra las conexiones ociosas (idempotente, A24).
func (c *Conector) Liberar(context.Context) error {
	c.cerrar.Do(func() {
		if c.cliente != nil {
			c.cliente.CloseIdleConnections()
		}
	})
	return nil
}

// ValidarServicio (R5): destinos de petición HTTP (§6), operación como ruta,
// wildcard declarado de forma explícita con el sufijo /** y variables de
// ruta presentes en la operación.
func (c *Conector) ValidarServicio(s contrato.ServicioDeclarado) error {
	if !strings.HasPrefix(s.Operacion, "/") {
		return fmt.Errorf("operacion %q debe ser una ruta del upstream que empiece con /", s.Operacion)
	}
	if s.Wildcard != strings.HasSuffix(s.Operacion, SufijoWildcard) {
		return fmt.Errorf("un servicio wildcard declara su operación con el sufijo %s, y solo él (A14)", SufijoWildcard)
	}
	variables := map[string]bool{}
	for _, m := range reVariable.FindAllStringSubmatch(s.Operacion, -1) {
		variables[m[1]] = true
	}
	docs, campos := 0, 0
	for _, p := range s.Parametros {
		switch p.Destino {
		case contrato.DestinoPath:
			if !variables[p.NombreDestino] {
				return fmt.Errorf("parámetro PATH %s sin {%s} en la operación", p.NombreDestino, p.NombreDestino)
			}
		case contrato.DestinoQuery, contrato.DestinoHeader:
		case contrato.DestinoBody:
			if p.TipoDato == "JSON" {
				docs++
			} else {
				campos++
			}
		default:
			return fmt.Errorf("parámetro %s: destino %s; en fuentes http solo QUERY, HEADER, BODY o PATH (§6)", p.NombreDestino, p.Destino)
		}
	}
	if docs > 1 || (docs == 1 && campos > 0) {
		return errors.New("el cuerpo hacia el upstream es un documento completo o un objeto de campos, no ambos")
	}
	return nil
}
