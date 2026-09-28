package oracle

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/godror/godror"

	"singularity/internal/conector/comun"
	"singularity/internal/contrato"
)

var (
	// A41: hasta tres componentes separados por punto, cada uno un
	// identificador PL/SQL sin comillas. Mismo patrón que el trigger.
	reOperacion = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_$#]{0,127}(\.[A-Za-z][A-Za-z0-9_$#]{0,127}){0,2}$`)
	// Nombre de argumento: el enlace por nombre exige escribirlo en el texto
	// (notación ARG => :bind), así que se valida con el mismo criterio.
	reArgumento = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_$#]{0,127}$`)
)

// errTipoNoContemplado: un Valor fuera del catálogo de A40 es fallo de la
// capa de integración (FALLO_INTERNO).
var errTipoNoContemplado = errors.New("tipo de parámetro no contemplado")

// errEnvelopeInvalido: terna ilegible (A16), compartido con los demás conectores.
var errEnvelopeInvalido = comun.ErrEnvelopeInvalido

// sentencia es el bloque anónimo y sus enlaces.
type sentencia struct {
	texto     string
	args      []any
	codigo    *sql.NullInt64
	cabeceras *godror.Lob
	respuesta *godror.Lob
	documento *godror.Lob
}

// construir arma el bloque anónimo. Ningún valor de parámetro se concatena:
// todos viajan como enlaces (A41). Solo se concatenan el identificador de la
// operación y los nombres de argumento, ambos validados contra un patrón
// estricto.
func construir(op, forma string, params []contrato.Parametro, r *config) (*sentencia, error) {
	if !reOperacion.MatchString(op) {
		return nil, fmt.Errorf("operación %q no es un identificador PL/SQL válido", op)
	}
	s := &sentencia{}
	var partes []string
	for i, p := range params {
		if p.Destino != contrato.DestinoParamDB {
			return nil, fmt.Errorf("%w: destino %s en fuente oracle", errTipoNoContemplado, p.Destino)
		}
		if !reArgumento.MatchString(p.NombreDestino) {
			return nil, fmt.Errorf("argumento %q no es un identificador PL/SQL válido", p.NombreDestino)
		}
		v, conversion, err := enlace(p.Valor)
		if err != nil {
			return nil, err
		}
		b := "e" + strconv.Itoa(i+1)
		expr := ":" + b
		if conversion != "" {
			expr = fmt.Sprintf(conversion, expr)
		}
		partes = append(partes, p.NombreDestino+" => "+expr)
		s.args = append(s.args, sql.Named(b, v))
	}
	switch forma {
	case FormaTerna:
		s.codigo, s.cabeceras, s.respuesta = &sql.NullInt64{}, &godror.Lob{IsClob: true}, &godror.Lob{IsClob: true}
		partes = append(partes, r.Retorno.SalidaCodigo+" => :s_codigo", r.Retorno.SalidaCabeceras+" => :s_cabeceras",
			r.Retorno.SalidaRespuesta+" => :s_respuesta")
		s.args = append(s.args, sql.Named("s_codigo", sql.Out{Dest: s.codigo}),
			sql.Named("s_cabeceras", sql.Out{Dest: s.cabeceras}), sql.Named("s_respuesta", sql.Out{Dest: s.respuesta}))
	case FormaJSONClob:
		s.documento = &godror.Lob{IsClob: true}
		partes = append(partes, r.Retorno.SalidaDocumento+" => :s_documento")
		s.args = append(s.args, sql.Named("s_documento", sql.Out{Dest: s.documento}))
	case FormaObjeto:
		return nil, errors.New("forma de retorno OBJETO pendiente del relevamiento de api-helios (fase 7.2)")
	default:
		return nil, fmt.Errorf("forma de retorno %q no admitida (A41)", forma)
	}
	s.texto = "BEGIN " + op + "(" + strings.Join(partes, ", ") + "); END;"
	return s, nil
}

// Máscaras de conversión de fechas. Son constantes del conector: el valor
// viaja siempre como enlace y el motor lo convierte, sin depender de la zona
// del proceso ni de NLS_DATE_FORMAT (A40).
const (
	convFecha       = "TO_DATE(%s, 'YYYY-MM-DD')"
	convFechaHora   = `TO_TIMESTAMP_TZ(%s, 'YYYY-MM-DD"T"HH24:MI:SS.FF9TZH:TZM')`
	layoutFechaHora = "2006-01-02T15:04:05.000000000-07:00"
)

// enlace convierte un Valor del catálogo de A40 al tipo que godror enlaza y,
// si corresponde, la conversión que aplica el motor sobre el enlace.
func enlace(v contrato.Valor) (any, string, error) {
	switch x := v.(type) {
	case contrato.Cadena:
		return string(x), "", nil
	case contrato.Entero:
		return int64(x), "", nil
	case contrato.Decimal:
		// Texto numérico enlazado como NUMBER, sin punto flotante (A40).
		return godror.Number(x), "", nil
	case contrato.Booleano:
		return bool(x), "", nil // BOOLEAN de PL/SQL
	case contrato.Fecha:
		return x.Texto(), convFecha, nil
	case contrato.FechaHora:
		// Conserva el desplazamiento recibido; enlazar time.Time lo
		// normaliza a la zona de la conexión (verificado en fase 7).
		return x.Time.Format(layoutFechaHora), convFechaHora, nil
	case contrato.DocumentoJSON:
		// A40/A41: el cuerpo se enlaza como CLOB tal como llegó.
		return godror.Lob{IsClob: true, Reader: bytes.NewReader(x)}, "", nil
	}
	return nil, "", fmt.Errorf("%w: %T", errTipoNoContemplado, v)
}

// leerLob lee un CLOB de salida hasta max bytes; al superarlo corta sin
// materializar el excedente (A42 §4). Un LOB nulo es ausencia.
func leerLob(l *godror.Lob, max int64) ([]byte, bool, error) {
	if l == nil || l.Reader == nil {
		return nil, false, nil
	}
	r := io.Reader(l)
	if max > 0 {
		r = io.LimitReader(l, max+1)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, false, err
	}
	if max > 0 && int64(len(b)) > max {
		return nil, true, errExcedida
	}
	return b, true, nil
}

var errExcedida = errors.New("respuesta de la fuente excede el límite")
