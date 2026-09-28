package contrato

import "time"

// Interfaces opcionales. No forman parte de Conector (que conserva sus cuatro
// operaciones, A17): el núcleo comprueba si la implementación las satisface.

// ServicioDeclarado es la vista de un servicio que recibe el validador del
// tipo de conector: lo que el conector necesita para decidir si puede
// servirlo, sin el resto del catálogo.
type ServicioDeclarado struct {
	Nombre       string
	Operacion    string
	FormaRetorno string
	Wildcard     bool // el endpoint termina en ** (A14)
	Parametros   []ParametroDeclarado
}

// ParametroDeclarado es un parámetro tal como lo declara el catálogo.
type ParametroDeclarado struct {
	Origen        string // PATH | QUERY | HEADER | BODY | CONTEXTO | CONSTANTE
	NombreDestino string
	Destino       Destino
	TipoDato      string
}

// ValidadorServicios lo implementa el tipo de conector que tiene reglas
// propias sobre los servicios que sirve —identificador de operación y forma
// de retorno en Oracle (A41), wildcard solo en HTTP (A14), destinos según el
// tipo (§6)—. El núcleo lo invoca al construir el snapshot sin saber qué
// valida; una violación rechaza el candidato completo (A44 §2).
//
// Resolución R5: satisface la revalidación de A44 sin que el núcleo
// discrimine por tipo de fuente (A15), y hace de la validación del
// identificador un fallo de construcción y no de petición (A41).
//
// El método se invoca sobre una instancia recién fabricada, sin
// inicializar: no debe realizar entrada/salida.
type ValidadorServicios interface {
	ValidarServicio(s ServicioDeclarado) error
}

// ValidarServicio aplica el validador del tipo, si existe. validado es falso
// cuando el tipo no está registrado o no declara reglas propias.
func ValidarServicio(tipo string, s ServicioDeclarado) (validado bool, err error) {
	c, err := Nuevo(tipo)
	if err != nil {
		return false, nil // tipo sin conector: la fuente queda NO_DISPONIBLE (A21)
	}
	v, ok := c.(ValidadorServicios)
	if !ok {
		return false, nil
	}
	return true, v.ValidarServicio(s)
}

// PoliticaFuente son los parámetros operativos de una fuente que se declaran
// en detalles_conexion pero que el núcleo necesita para planificar (A20,
// A21, A27). Resolución R6: el núcleo no lee detalles_conexion (A22); le
// entrega al conector los valores por defecto del core y el conector
// informa la política efectiva.
type PoliticaFuente struct {
	IntervaloRecuperacion time.Duration // A21: 1 min por defecto
	IntentosRecuperacion  int           // A21: 5 por defecto
	TiempoMaxVerificacion time.Duration // A20: 10 s por defecto; lo aplica el conector en Inicializar
	FactorCola            int           // A27: 2 por defecto; lo aplica el conector
	// RespuestaMaxBytes es el límite de respuesta aceptada (A42 §4: 32 MB).
	// El conector corta la lectura al superarlo, sin materializar el
	// excedente, y devuelve ENVELOPE_NO_CONFORME. No es sobrescribible.
	RespuestaMaxBytes int64
}

// InformantePolitica lo implementa el conector que admite sobrescribir la
// política en detalles_conexion. Se consulta después de Inicializar, haya
// tenido éxito o no; un campo en cero significa «usar el defecto del core».
type InformantePolitica interface {
	Politica() PoliticaFuente
}

// Ocupacion es el estado del pool de una fuente (A27, A29: db.Stats()).
type Ocupacion struct {
	Abiertas, EnUso, Ociosas int
	EnCola                   int // solicitudes esperando conexión (A27)
}

// InformanteOcupacion lo implementa el conector con pool propio. El núcleo lo
// lee al exponer las métricas de saturación, sin conocer el driver.
type InformanteOcupacion interface {
	Ocupacion() Ocupacion
}
