package oracle

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"singularity/internal/contrato"
)

// Modos de invocación (A6, A41). Los declara la fuente.
const (
	ModoDirect         = "direct"
	ModoLegacyDispatch = "legacy_dispatch"
)

// Formas de retorno (A41).
const (
	FormaTerna    = "TERNA"
	FormaJSONClob = "JSON_CLOB"
	FormaObjeto   = "OBJETO"
)

// config es detalles_conexion de una fuente Oracle (A41), con las
// referencias a secretos ya resueltas por el núcleo (A22).
type config struct {
	Conexion struct {
		Cadena  string `json:"cadena"`
		Usuario string `json:"usuario"`
		Clave   string `json:"clave"`
	} `json:"conexion"`
	Pool struct {
		MaxAbiertas int `json:"max_abiertas"`
		MaxOciosas  int `json:"max_ociosas"`
		VidaMaximaS int `json:"vida_maxima_s"`
		FactorCola  int `json:"factor_cola"`
	} `json:"pool"`
	Retorno struct {
		// OBJETO (7.2): nombres de atributos del object type.
		TipoObjeto        string `json:"tipo_objeto"`
		AtributoCodigo    string `json:"atributo_codigo"`
		AtributoCabeceras string `json:"atributo_cabeceras"`
		AtributoRespuesta string `json:"atributo_respuesta"`
		// TERNA: nombres de los tres argumentos OUT.
		SalidaCodigo    string `json:"salida_codigo"`
		SalidaCabeceras string `json:"salida_cabeceras"`
		SalidaRespuesta string `json:"salida_respuesta"`
		// JSON_CLOB: argumento OUT y claves del documento.
		SalidaDocumento string `json:"salida_documento"`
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
	ModoInvocacion string `json:"modo_invocacion"`
}

// Valores por defecto propios del conector (ver fase7.md, supuestos). El ABM
// los muestra en sus formularios; oracle_test verifica que coincidan.
const (
	DefectoMaxAbiertas = 10
	DefectoMaxOciosas  = 2
	DefectoVidaMaxima  = 15 * time.Minute
)

func leerConfig(detalles json.RawMessage) (*config, error) {
	var c config
	if err := json.Unmarshal(detalles, &c); err != nil {
		return nil, fmt.Errorf("detalles_conexion ilegible: %w", err)
	}
	if c.Conexion.Cadena == "" || c.Conexion.Usuario == "" {
		return nil, errors.New("detalles_conexion.conexion requiere cadena y usuario (A41)")
	}
	if c.Pool.MaxAbiertas <= 0 {
		c.Pool.MaxAbiertas = DefectoMaxAbiertas
	}
	if c.Pool.MaxOciosas <= 0 {
		c.Pool.MaxOciosas = min(DefectoMaxOciosas, c.Pool.MaxAbiertas)
	}
	r := &c.Retorno
	porDefecto(&r.AtributoCodigo, "CODIGO_HTTP")
	porDefecto(&r.AtributoCabeceras, "CABECERAS")
	porDefecto(&r.AtributoRespuesta, "RESPUESTA")
	porDefecto(&r.SalidaCodigo, "P_CODIGO")
	porDefecto(&r.SalidaCabeceras, "P_CABECERAS")
	porDefecto(&r.SalidaRespuesta, "P_RESPUESTA")
	porDefecto(&r.SalidaDocumento, "P_RESPUESTA")
	porDefecto(&r.ClaveCodigo, "codigo_http")
	porDefecto(&r.ClaveCabeceras, "cabeceras")
	porDefecto(&r.ClaveRespuesta, "respuesta")
	porDefecto(&c.ModoInvocacion, ModoDirect)
	for _, id := range []string{r.SalidaCodigo, r.SalidaCabeceras, r.SalidaRespuesta, r.SalidaDocumento} {
		if !reArgumento.MatchString(id) {
			return nil, fmt.Errorf("argumento de salida %q no es un identificador PL/SQL válido", id)
		}
	}
	if v := c.Verificacion; v != nil && v.Operacion != "" {
		if !reOperacion.MatchString(v.Operacion) {
			return nil, fmt.Errorf("verificacion.operacion %q no es un identificador PL/SQL válido (A41)", v.Operacion)
		}
		porDefecto(&v.FormaRetorno, FormaTerna)
	}
	return &c, nil
}

func porDefecto(s *string, v string) {
	if *s == "" {
		*s = v
	}
}

// politica es la política efectiva informada al núcleo (R6).
func (c *config) politica(def contrato.PoliticaFuente) contrato.PoliticaFuente {
	p := contrato.PoliticaFuente{FactorCola: c.Pool.FactorCola, RespuestaMaxBytes: def.RespuestaMaxBytes}
	if c.Recuperacion.IntervaloS > 0 {
		p.IntervaloRecuperacion = time.Duration(c.Recuperacion.IntervaloS) * time.Second
	}
	p.IntentosRecuperacion = c.Recuperacion.IntentosMaximos
	if c.Verificacion != nil && c.Verificacion.TiempoMaximoS > 0 {
		p.TiempoMaxVerificacion = time.Duration(c.Verificacion.TiempoMaximoS) * time.Second
	}
	if p.FactorCola <= 0 {
		p.FactorCola = def.FactorCola
	}
	if p.TiempoMaxVerificacion <= 0 {
		p.TiempoMaxVerificacion = def.TiempoMaxVerificacion
	}
	return p
}
