// Package borde contiene los servidores HTTP público y administrativo, sus
// límites y la construcción del contexto de la petición (A42, Bloque A.6).
package borde

import (
	"net"
	"net/netip"
	"regexp"
	"strings"

	"singularity/internal/nucleo/peticion"
)

// ResolverOrigen determina la IP de origen y el protocolo del consumidor
// (A42 §1). X-Forwarded-For y X-Forwarded-Proto se interpretan solo si el
// par pertenece a los rangos confiables; la cadena se recorre de derecha a
// izquierda y se toma el primer valor que no es confiable. Con la lista
// vacía, las cabeceras se ignoran: el defecto es el seguro.
func ResolverOrigen(remoteAddr string, xff []string, xfp string, confiables []netip.Prefix) (netip.Addr, string) {
	par := direccion(remoteAddr)
	if !par.IsValid() || !confiable(par, confiables) {
		return par, "http"
	}
	proto := "http"
	if p := strings.ToLower(strings.TrimSpace(xfp)); p == "https" || p == "http" {
		proto = p
	}
	var saltos []string
	for _, h := range xff {
		for _, s := range strings.Split(h, ",") {
			if s = strings.TrimSpace(s); s != "" {
				saltos = append(saltos, s)
			}
		}
	}
	origen := par
	for i := len(saltos) - 1; i >= 0; i-- {
		a := direccion(saltos[i])
		if !a.IsValid() {
			// Un valor ilegible corta la cadena: lo anterior no es confiable.
			return origen, proto
		}
		origen = a
		if !confiable(a, confiables) {
			return a, proto
		}
	}
	return origen, proto
}

func direccion(s string) netip.Addr {
	s = strings.TrimSpace(s)
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap()
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	a, err := netip.ParseAddr(strings.Trim(s, "[]"))
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap()
}

func confiable(a netip.Addr, confiables []netip.Prefix) bool {
	for _, p := range confiables {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

var (
	reRequestID   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	reTraceparent = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$`)
)

// Identificadores devuelve request_id, trace_id y span_id (Bloque A.6). Se
// continúa el trace_id de un traceparent válido (A33); request_id se toma de
// X-Request-Id si es admisible, del trace_id entrante si no, o se genera.
func Identificadores(xRequestID, traceparent string) (requestID, traceID, spanID string) {
	if m := reTraceparent.FindStringSubmatch(strings.TrimSpace(traceparent)); m != nil && m[1] != strings.Repeat("0", 32) {
		traceID = m[1]
	} else {
		traceID = peticion.NuevoID(16)
	}
	spanID = peticion.NuevoID(8)
	switch rid := strings.TrimSpace(xRequestID); {
	case reRequestID.MatchString(rid):
		requestID = rid
	default:
		requestID = traceID
	}
	return requestID, traceID, spanID
}
