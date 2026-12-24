// Package extraccion toma los parámetros declarados de cada origen de la
// petición y los convierte según el catálogo cerrado de A40, en el núcleo y
// antes de la delegación.
package extraccion

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/parametros"
	"singularity/internal/nucleo/peticion"
	"singularity/internal/nucleo/snapshot"
)

// NombreCuerpo es el nombre público con que se informa el parámetro de
// cuerpo en detalles: no tiene nombre de origen (A44) y el nombre de
// destino es interno de la fuente.
const NombreCuerpo = "cuerpo"

// NombreConsulta es el nombre público con que se informa una cadena de
// consulta que no se puede descomponer (D4): el par defectuoso no tiene un
// nombre confiable.
const NombreConsulta = "consulta"

// ErrCuerpoExcedido indica que el cuerpo superó el límite mientras se leía
// (A42 §4): se responde 413.
var ErrCuerpoExcedido = errors.New("cuerpo excede el límite")

// Resultado de la extracción.
type Resultado struct {
	Parametros []contrato.Parametro
	// CuerpoConsumido indica que el núcleo leyó el cuerpo (A15, A40).
	CuerpoConsumido bool
	// Descartados cuenta los parámetros de consulta no declarados (A40).
	Descartados int
}

// Entrada es la petición ya enrutada.
type Entrada struct {
	Peticion  *http.Request
	Variables map[string]string
	Contexto  *peticion.Contexto
	// CuerpoMax es el límite efectivo del servicio; 0 si solo rige el global.
	CuerpoMax int64
}

// Extraer toma cada parámetro declarado de su origen, lo convierte según
// tipo_dato y aplica obligatoriedad y valor por defecto (A40). Se informa
// un único error, el del primer parámetro que falla en el orden declarado.
// El error lleva el nombre del parámetro, nunca su valor.
func Extraer(srv *snapshot.Servicio, e Entrada) (Resultado, error) {
	var res Resultado
	// D4 (Release 3): una consulta que no se descompone limpia —';' sin
	// codificar, escape inválido— se rechaza. URL.Query() descarta el par en
	// silencio y el parámetro llegaría como ausente, o con su defecto.
	consulta, err := url.ParseQuery(e.Peticion.URL.RawQuery)
	if err != nil {
		return res, contrato.ErrParametroInvalido(NombreConsulta, err)
	}
	declaradasQuery := map[string]bool{}

	for _, p := range srv.Parametros {
		var (
			texto    string
			presente bool
			valor    contrato.Valor
		)
		switch p.Origen {
		case snapshot.OrigenPath:
			texto, presente = e.Variables[p.NombreOrigen]
		case snapshot.OrigenQuery:
			declaradasQuery[p.NombreOrigen] = true
			if vs, ok := consulta[p.NombreOrigen]; ok && len(vs) > 0 {
				texto, presente = vs[0], true
			}
		case snapshot.OrigenHeader:
			if vs := e.Peticion.Header.Values(p.NombreOrigen); len(vs) > 0 {
				texto, presente = vs[0], true
			}
		case snapshot.OrigenBody:
			doc, hay, err := leerCuerpo(e.Peticion, e.CuerpoMax)
			res.CuerpoConsumido = true
			if err != nil {
				if errors.Is(err, ErrCuerpoExcedido) {
					return res, err
				}
				return res, contrato.ErrParametroInvalido(NombreCuerpo, err)
			}
			if hay {
				valor, presente = contrato.DocumentoJSON(doc), true
			}
		case snapshot.OrigenContexto:
			texto, presente = contexto(p.NombreOrigen, e.Contexto)
			if !presente && p.NombreOrigen == "token.sub" && p.Obligatorio {
				// A35: credencial válida pero insuficiente para el servicio.
				return res, contrato.ErrSinPermiso(errors.New("el servicio exige token.sub y el token no lo trae"))
			}
		case snapshot.OrigenConstante:
			valor, presente = p.Defecto, true
		}

		if presente && valor == nil {
			v, err := parametros.Convertir(p.TipoDato, texto)
			if err != nil {
				return res, contrato.ErrParametroInvalido(nombrePublico(p), err)
			}
			valor = v
		}
		if !presente {
			switch {
			case p.Defecto != nil:
				valor = p.Defecto
			case p.Obligatorio:
				return res, contrato.ErrParametroInvalido(nombrePublico(p), errors.New("parámetro obligatorio ausente"))
			default:
				continue // A40: ausente y no obligatorio no viaja
			}
		}
		res.Parametros = append(res.Parametros, contrato.Parametro{NombreDestino: p.NombreDestino, Destino: p.Destino, Valor: valor})
	}
	for k := range consulta {
		if !declaradasQuery[k] {
			res.Descartados++
		}
	}
	return res, nil
}

func nombrePublico(p snapshot.Parametro) string {
	if p.Origen == snapshot.OrigenBody {
		return NombreCuerpo
	}
	return p.NombreOrigen
}

// contexto resuelve el vocabulario cerrado de CONTEXTO (A35).
func contexto(nombre string, p *peticion.Contexto) (string, bool) {
	switch nombre {
	case "consumidor.id":
		return strconv.FormatInt(p.ConsumidorID, 10), p.ConsumidorID != 0
	case "consumidor.nombre":
		return p.ConsumidorNombre, p.ConsumidorNombre != ""
	case "peticion.id":
		return p.RequestID, p.RequestID != ""
	case "peticion.ip":
		return p.IP.String(), p.IP.IsValid()
	case "peticion.instante":
		return p.Instante.Format(time.RFC3339Nano), !p.Instante.IsZero()
	case "token.sub":
		return p.TokenSub, p.TieneTokenSub
	}
	return "", false
}

// leerCuerpo lee el cuerpo completo y verifica su buena formación sin
// deserializarlo (A40). Exige application/json. Un cuerpo vacío es ausente.
func leerCuerpo(r *http.Request, max int64) ([]byte, bool, error) {
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return nil, false, nil
	}
	// El tipo de medio se verifica antes de leer: un rechazo no consume el cuerpo.
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return nil, false, errors.New("Content-Type distinto de application/json (A40)")
	}
	lector := io.Reader(r.Body)
	if max > 0 {
		lector = io.LimitReader(r.Body, max+1)
	}
	b, err := io.ReadAll(lector)
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) || (max > 0 && int64(len(b)) > max) {
		return nil, false, ErrCuerpoExcedido
	}
	if err != nil {
		return nil, false, fmt.Errorf("lectura del cuerpo: %w", err)
	}
	if len(b) == 0 {
		return nil, false, nil
	}
	if !parametros.BienFormado(b) {
		return nil, false, errors.New("cuerpo JSON mal formado")
	}
	return b, true, nil
}
