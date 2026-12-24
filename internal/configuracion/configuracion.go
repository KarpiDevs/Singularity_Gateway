// Package configuracion lee y valida las variables de entorno del proceso.
//
// Solo contiene lo que el diseño declara configurable por despliegue. Las
// constantes que el diseño declara no sobrescribibles —tolerancia de reloj
// (A25), ventana de rate limiting (A34), buckets (A30)— no pasan por acá.
package configuracion

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// Nombres de las variables de entorno.
const (
	VarDSNCatalogo           = "SING_CATALOGO_DSN"
	VarDireccionPublica      = "SING_DIRECCION_PUBLICA"
	VarDireccionAdmin        = "SING_DIRECCION_ADMIN"
	VarCredencialAdmin       = "SING_CREDENCIAL_ADMIN"
	VarJWKS                  = "SING_JWKS"
	VarAudiencia             = "SING_AUDIENCIA"
	VarProxiesConfiables     = "SING_PROXIES_CONFIABLES"
	VarRutaSnapshot          = "SING_SNAPSHOT_RUTA"
	VarAntiguedadMaxSnapshot = "SING_SNAPSHOT_ANTIGUEDAD_MAX"
	VarIgnorarAntiguedad     = "SING_SNAPSHOT_IGNORAR_ANTIGUEDAD"
	VarIntervaloPolling      = "SING_POLLING_INTERVALO"
	VarPprof                 = "SING_PPROF_HABILITADO"
	VarProporcionTrazas      = "SING_TRAZAS_PROPORCION"
	VarCuerpoMaxBytes        = "SING_CUERPO_MAX_BYTES"
	VarRespuestaMaxBytes     = "SING_RESPUESTA_MAX_BYTES"
	VarCuerposEnVueloMax     = "SING_CUERPOS_EN_VUELO_MAX_BYTES"
	VarNivelLog              = "SING_LOG_NIVEL"
	VarTiempoMaxVerificacion = "SING_VERIFICACION_TIEMPO_MAX"
	VarLimiteCardinalidad    = "SING_METRICAS_LIMITE_CARDINALIDAD"
	VarOTLPEndpoint          = "SING_OTLP_ENDPOINT"
)

// Config es la configuración del proceso ya validada.
type Config struct {
	// DSNCatalogo es la cadena de conexión a la base de configuración.
	// Nunca se registra: puede contener credenciales.
	DSNCatalogo string

	DireccionPublica string // A42: listener público
	DireccionAdmin   string // A42: listener administrativo, puerto no publicado

	// CredencialAdmin protege las operaciones mutantes del listener
	// administrativo (A42 §3). Nunca se registra.
	CredencialAdmin string

	JWKS      string // A44: JWK Set en variable de entorno
	Audiencia string // A37: identificador lógico por entorno

	// ProxiesConfiables son los rangos desde los que se interpreta
	// X-Forwarded-For. Vacío: la cabecera se ignora (A42 §1).
	ProxiesConfiables []netip.Prefix

	RutaSnapshot          string        // A43 §6
	AntiguedadMaxSnapshot time.Duration // A43 §3: 24 h por defecto
	IgnorarAntiguedad     bool          // A43 §3: anulación operativa explícita
	IntervaloPolling      time.Duration // A43 §5: 60 s

	PprofHabilitado  bool    // A42 §3: deshabilitado por defecto
	ProporcionTrazas float64 // A33: 10 % por defecto

	CuerpoMaxBytes    int64 // A42 §4: 10 MB
	RespuestaMaxBytes int64 // A42 §4: 32 MB
	// CuerposEnVueloMax acota la suma de cuerpos entrantes en vuelo (D1):
	// 64 MB. No puede ser menor que CuerpoMaxBytes.
	CuerposEnVueloMax int64

	NivelLog string // DEBUG | INFO | WARN | ERROR

	// TiempoMaxVerificacion es el defecto del core para la verificación de
	// una fuente en inicializar; la fuente lo sobrescribe en
	// detalles_conexion (A20, §7).
	TiempoMaxVerificacion time.Duration

	// LimiteCardinalidad fija de forma explícita el límite de combinaciones
	// por métrica del SDK de OpenTelemetry (A29).
	LimiteCardinalidad int

	// OTLPEndpoint es la URL del colector de trazas (OTLP/HTTP). Vacía: las
	// trazas se muestrean pero no se exportan (A33).
	OTLPEndpoint string
}

// Valores por defecto (§7 del documento de decisiones).
const (
	DefectoDireccionPublica      = ":8080"
	DefectoDireccionAdmin        = ":9090"
	DefectoRutaSnapshot          = "/var/lib/singularity/snapshot.json"
	DefectoAntiguedadMaxSnapshot = 24 * time.Hour
	DefectoIntervaloPolling      = 60 * time.Second
	DefectoProporcionTrazas      = 0.10
	DefectoCuerpoMaxBytes        = 10 << 20
	DefectoRespuestaMaxBytes     = 32 << 20
	DefectoCuerposEnVueloMax     = 64 << 20
	DefectoNivelLog              = "INFO"
	DefectoTiempoMaxVerificacion = 10 * time.Second
	DefectoLimiteCardinalidad    = 2000
)

// Cargar lee la configuración a partir de una función de búsqueda de
// variables (os.LookupEnv en producción). Devuelve todos los problemas
// encontrados juntos, para que un arranque fallido se corrija de una vez.
func Cargar(buscar func(string) (string, bool)) (Config, error) {
	l := lector{buscar: buscar}
	c := Config{
		DSNCatalogo:           l.requerida(VarDSNCatalogo),
		DireccionPublica:      l.cadena(VarDireccionPublica, DefectoDireccionPublica),
		DireccionAdmin:        l.cadena(VarDireccionAdmin, DefectoDireccionAdmin),
		CredencialAdmin:       l.requerida(VarCredencialAdmin),
		JWKS:                  l.requerida(VarJWKS),
		Audiencia:             l.requerida(VarAudiencia),
		ProxiesConfiables:     l.prefijos(VarProxiesConfiables),
		RutaSnapshot:          l.cadena(VarRutaSnapshot, DefectoRutaSnapshot),
		AntiguedadMaxSnapshot: l.duracion(VarAntiguedadMaxSnapshot, DefectoAntiguedadMaxSnapshot),
		IgnorarAntiguedad:     l.booleano(VarIgnorarAntiguedad, false),
		IntervaloPolling:      l.duracion(VarIntervaloPolling, DefectoIntervaloPolling),
		PprofHabilitado:       l.booleano(VarPprof, false),
		ProporcionTrazas:      l.proporcion(VarProporcionTrazas, DefectoProporcionTrazas),
		CuerpoMaxBytes:        l.bytes(VarCuerpoMaxBytes, DefectoCuerpoMaxBytes),
		RespuestaMaxBytes:     l.bytes(VarRespuestaMaxBytes, DefectoRespuestaMaxBytes),
		CuerposEnVueloMax:     l.bytes(VarCuerposEnVueloMax, DefectoCuerposEnVueloMax),
		NivelLog:              l.nivel(VarNivelLog, DefectoNivelLog),
		TiempoMaxVerificacion: l.duracion(VarTiempoMaxVerificacion, DefectoTiempoMaxVerificacion),
		LimiteCardinalidad:    int(l.bytes(VarLimiteCardinalidad, DefectoLimiteCardinalidad)),
		OTLPEndpoint:          l.cadena(VarOTLPEndpoint, ""),
	}
	if c.DireccionPublica != "" && c.DireccionPublica == c.DireccionAdmin {
		// A42 §3: el listener administrativo va en puerto separado.
		l.errs = append(l.errs, fmt.Errorf("%s y %s no pueden coincidir", VarDireccionPublica, VarDireccionAdmin))
	}
	if c.CuerposEnVueloMax < c.CuerpoMaxBytes {
		// D1: con un presupuesto menor que el límite de cuerpo, un cuerpo
		// admitido por A42 no entraría nunca.
		l.errs = append(l.errs, fmt.Errorf("%s (%d) no puede ser menor que %s (%d)",
			VarCuerposEnVueloMax, c.CuerposEnVueloMax, VarCuerpoMaxBytes, c.CuerpoMaxBytes))
	}
	if err := errors.Join(l.errs...); err != nil {
		return Config{}, fmt.Errorf("configuración inválida: %w", err)
	}
	return c, nil
}

type lector struct {
	buscar func(string) (string, bool)
	errs   []error
}

func (l *lector) valor(nombre string) (string, bool) {
	v, ok := l.buscar(nombre)
	v = strings.TrimSpace(v)
	return v, ok && v != ""
}

func (l *lector) requerida(nombre string) string {
	v, ok := l.valor(nombre)
	if !ok {
		l.errs = append(l.errs, fmt.Errorf("%s es obligatoria", nombre))
	}
	return v
}

func (l *lector) cadena(nombre, defecto string) string {
	if v, ok := l.valor(nombre); ok {
		return v
	}
	return defecto
}

func (l *lector) duracion(nombre string, defecto time.Duration) time.Duration {
	v, ok := l.valor(nombre)
	if !ok {
		return defecto
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		l.errs = append(l.errs, fmt.Errorf("%s: duración positiva inválida %q", nombre, v))
		return defecto
	}
	return d
}

func (l *lector) booleano(nombre string, defecto bool) bool {
	v, ok := l.valor(nombre)
	if !ok {
		return defecto
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("%s: booleano inválido %q", nombre, v))
		return defecto
	}
	return b
}

func (l *lector) proporcion(nombre string, defecto float64) float64 {
	v, ok := l.valor(nombre)
	if !ok {
		return defecto
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 || f > 1 {
		l.errs = append(l.errs, fmt.Errorf("%s: proporción en [0,1] inválida %q", nombre, v))
		return defecto
	}
	return f
}

func (l *lector) bytes(nombre string, defecto int64) int64 {
	v, ok := l.valor(nombre)
	if !ok {
		return defecto
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		l.errs = append(l.errs, fmt.Errorf("%s: entero positivo inválido %q", nombre, v))
		return defecto
	}
	return n
}

func (l *lector) nivel(nombre, defecto string) string {
	v, ok := l.valor(nombre)
	if !ok {
		return defecto
	}
	v = strings.ToUpper(v)
	switch v {
	case "DEBUG", "INFO", "WARN", "ERROR":
		return v
	}
	l.errs = append(l.errs, fmt.Errorf("%s: nivel inválido %q", nombre, v))
	return defecto
}

func (l *lector) prefijos(nombre string) []netip.Prefix {
	v, ok := l.valor(nombre)
	if !ok {
		return nil // A42 §1: lista vacía, se ignora X-Forwarded-For
	}
	var out []netip.Prefix
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		pref, err := netip.ParsePrefix(p)
		if err != nil {
			// Se admite una dirección suelta como prefijo de host.
			addr, errAddr := netip.ParseAddr(p)
			if errAddr != nil {
				l.errs = append(l.errs, fmt.Errorf("%s: rango inválido %q", nombre, p))
				continue
			}
			pref = netip.PrefixFrom(addr, addr.BitLen())
		}
		out = append(out, pref.Masked())
	}
	return out
}
