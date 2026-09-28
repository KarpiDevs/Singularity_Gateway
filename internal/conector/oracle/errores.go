package oracle

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/godror/godror"

	"singularity/internal/conector/comun"
	"singularity/internal/contrato"
)

var (
	errSaturacion  = comun.ErrSaturacion
	errAdquisicion = errors.New("falla al adquirir conexión")
	errConfig      = errors.New("configuración del servicio ilegible")
)

// Rango reservado de la aplicación (A4, A26).
const (
	rangoAplicacionDesde = 20000
	rangoAplicacionHasta = 20999
	oraCancelacion       = 1013
)

var rePrefijo = regexp.MustCompile(`^ORA-\d{5}:\s*`)

// TraducirError mapea al vocabulario cerrado de A26 según la tabla de A41,
// sin introducir símbolos propios (A17).
func (c *Conector) TraducirError(err error) *contrato.ErrorGateway {
	var eg *contrato.ErrorGateway
	switch {
	case err == nil:
		return nil
	case errors.As(err, &eg):
		return eg
	case errors.Is(err, errSaturacion):
		return contrato.ErrSaturacion(err)
	case errors.Is(err, errExcedida):
		return contrato.ErrEnvelopeNoConforme(err)
	case errors.Is(err, errTipoNoContemplado), errors.Is(err, errConfig):
		return contrato.ErrFalloInterno(err)
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return contrato.ErrTiempoAgotado(err)
	case errors.Is(err, errAdquisicion):
		return contrato.ErrFuenteNoDisponible(err)
	}
	if oe, ok := godror.AsOraErr(err); ok {
		return traducirCodigo(oe.Code(), oe.Message(), err)
	}
	if errors.Is(err, driver.ErrBadConn) {
		return contrato.ErrFalloServicio("", err) // falla de red durante la ejecución
	}
	return contrato.ErrFalloServicio("", err)
}

// traducirCodigo es la parte de la tabla de A41 que depende del número ORA.
func traducirCodigo(codigo int, mensaje string, causa error) *contrato.ErrorGateway {
	nativo := fmt.Sprintf("ORA-%05d", codigo)
	switch {
	case codigo == oraCancelacion:
		return contrato.ErrTiempoAgotado(causa)
	case codigo >= rangoAplicacionDesde && codigo <= rangoAplicacionHasta:
		// A26: 400 con el texto, recortado su prefijo para no exponer el
		// número de excepción; se descartan las líneas de pila (ORA-06512).
		return contrato.ErrFalloServicioAplicacion(recortar(mensaje), nativo, causa)
	}
	return contrato.ErrFalloServicio(nativo, causa)
}

func recortar(m string) string {
	primera, _, _ := strings.Cut(m, "\n")
	return strings.TrimSpace(rePrefijo.ReplaceAllString(strings.TrimSpace(primera), ""))
}
