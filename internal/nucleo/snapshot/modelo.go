// Package snapshot construye, valida y persiste el snapshot inmutable del
// catálogo (Bloque A, punto 4; A23, A40, A43, A44).
//
// Catalogo es la forma leída de la base —joins ya materializados: cada
// servicio con sus parámetros y grants— y es también lo que se persiste en
// disco. Snapshot es la forma que consume el núcleo en caliente: indexada
// por método y patrón, con defectos convertidos y referencias directas.
package snapshot

import (
	"encoding/json"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/ruta"
)

// Catalogo es el catálogo publicado leído de la base de configuración.
type Catalogo struct {
	VersionCatalogo int64          `json:"version_catalogo"`
	Fuentes         []FuenteFila   `json:"fuentes"`
	Servicios       []ServicioFila `json:"servicios"`
	Clientes        []ClienteFila  `json:"clientes"`
}

// FuenteFila es una fila de sing_fuentes_servicios.
type FuenteFila struct {
	ID          int64  `json:"id_fuente"`
	Nombre      string `json:"nombre"`
	Descripcion string `json:"descripcion,omitempty"`
	Tipo        string `json:"tipo_fuente"`
	Estado      string `json:"estado"`
	// Detalles conserva las referencias {"$secreto":…} sin resolver (A22, A43).
	Detalles json.RawMessage `json:"detalles_conexion"`
}

// ServicioFila es un servicio publicado con sus parámetros y grants.
type ServicioFila struct {
	ID                int64           `json:"id_servicio"`
	FuenteID          int64           `json:"id_fuente"`
	Nombre            string          `json:"nombre"`
	Metodo            string          `json:"metodo"`
	Endpoint          string          `json:"endpoint"`
	PatronNormalizado string          `json:"patron_normalizado"`
	Operacion         string          `json:"operacion"`
	FormaRetorno      string          `json:"forma_retorno,omitempty"`
	Estado            string          `json:"estado"`
	CuotaPorMinuto    *int            `json:"cuota_por_minuto,omitempty"`
	PlazoMs           *int            `json:"plazo_ms,omitempty"`
	CuerpoMaxBytes    *int64          `json:"cuerpo_max_bytes,omitempty"`
	Parametros        []ParametroFila `json:"parametros"`
	Grants            []GrantFila     `json:"grants"`
}

// ParametroFila es una fila de sing_servicios_parametros.
type ParametroFila struct {
	ID            int64   `json:"id_parametro"`
	Orden         int     `json:"orden"`
	Origen        string  `json:"origen_parametro"`
	NombreOrigen  string  `json:"nombre_origen,omitempty"`
	NombreDestino string  `json:"nombre_destino"`
	Destino       string  `json:"destino_parametro"`
	TipoDato      string  `json:"tipo_dato"`
	Obligatorio   bool    `json:"obligatorio"`
	ValorDefecto  *string `json:"valor_defecto,omitempty"`
}

// GrantFila es un grant habilitado (A11) con su cuota por par (A34).
type GrantFila struct {
	ClienteID      int64 `json:"id_cliente"`
	CuotaPorMinuto *int  `json:"cuota_por_minuto,omitempty"`
}

// ClienteFila es una fila de sing_clientes (A11, A12, A37).
type ClienteFila struct {
	ID                 int64  `json:"id_cliente"`
	Nombre             string `json:"nombre"`
	Emisor             string `json:"emisor"`
	ClaimIdentificador string `json:"claim_identificador"`
	ClaimValor         string `json:"claim_valor"`
	Habilitado         bool   `json:"habilitado"`
}

// Orígenes de parámetro (Bloque A.1).
const (
	OrigenPath      = "PATH"
	OrigenQuery     = "QUERY"
	OrigenHeader    = "HEADER"
	OrigenBody      = "BODY"
	OrigenContexto  = "CONTEXTO"
	OrigenConstante = "CONSTANTE"
)

// VocabularioContexto es el vocabulario cerrado de origen CONTEXTO (A35).
var VocabularioContexto = map[string]bool{
	"consumidor.id": true, "consumidor.nombre": true, "peticion.id": true,
	"peticion.ip": true, "peticion.instante": true, "token.sub": true,
}

// PlazoMaximoPorSolicitud es el plazo por defecto y techo de un servicio
// (Bloque D, §7). Cierra el último bucket de A30 y la ventana de A24.
const PlazoMaximoPorSolicitud = 60 * time.Second

// Snapshot es el catálogo resuelto e inmutable. Se reemplaza por referencia
// atómica; nunca se modifica después de construido.
type Snapshot struct {
	// Version es version_snapshot: igual a version_catalogo, entero
	// creciente comparable entre réplicas (A31).
	Version         int64
	VersionCatalogo int64
	Catalogo        *Catalogo // forma persistible

	Fuentes   map[int64]*Fuente
	Servicios []*Servicio
	Rutas     *ruta.Arbol[*Servicio]

	// identidades resuelve (emisor, claim, valor) -> consumidor (A25).
	identidades map[claveIdentidad]*Cliente
	// claimsPorEmisor enumera los claims identificadores en uso por emisor.
	claimsPorEmisor map[string][]string

	// PlazoMaximo es el mayor plazo del catálogo: ventana de drenaje (A24).
	PlazoMaximo time.Duration
}

// Fuente es una fuente publicada.
type Fuente struct {
	ID          int64
	Nombre      string
	Descripcion string
	Tipo        string
	Estado      string
	Detalles    json.RawMessage // referencias sin resolver
}

// Servicio es el objeto resuelto de un servicio (Bloque A.5): arrastra todo
// lo que consumen los pasos siguientes, con referencias ya materializadas.
type Servicio struct {
	ID           int64
	Nombre       string
	Metodo       string
	Endpoint     string
	Patron       ruta.Patron
	Operacion    string
	FormaRetorno string
	Fuente       *Fuente
	// Passthrough indica un servicio wildcard. El núcleo lo lee para la
	// sustitución de cuerpos 5xx (A18): es una propiedad del servicio, no
	// una discriminación por tipo de fuente.
	Passthrough    bool
	CuotaPorMinuto int           // 0: sin cuota del servicio
	Plazo          time.Duration // efectivo, nunca mayor a 60 s
	CuerpoMaxBytes int64         // 0: se aplica el global (A42)
	Parametros     []Parametro   // en orden declarado
	// Habilitados es el conjunto de consumidores con grant (A11, A25).
	Habilitados map[int64]Grant
}

// Parametro es un parámetro con su defecto ya convertido (A40).
type Parametro struct {
	Origen        string
	NombreOrigen  string
	NombreDestino string
	Destino       contrato.Destino
	TipoDato      string
	Obligatorio   bool
	Defecto       contrato.Valor // nil si no declara valor_defecto
}

// Grant es la habilitación de un consumidor sobre un servicio.
type Grant struct {
	CuotaPorMinuto int // 0: rige la del servicio (A34)
}

// Cliente es un consumidor (A11).
type Cliente struct {
	ID         int64
	Nombre     string
	Emisor     string
	Habilitado bool
}

type claveIdentidad struct{ emisor, claim, valor string }

// EmisorConocido indica si algún consumidor declara ese emisor (A12: iss se
// contrasta contra sing_clientes.emisor).
func (s *Snapshot) EmisorConocido(emisor string) bool {
	_, ok := s.claimsPorEmisor[emisor]
	return ok
}

// ResolverConsumidor busca el consumidor a partir del emisor y de los claims
// del token (A25, A37). claim devuelve el valor de un claim de texto.
// Devuelve nil si ningún consumidor coincide.
func (s *Snapshot) ResolverConsumidor(emisor string, claim func(nombre string) (string, bool)) *Cliente {
	for _, nombre := range s.claimsPorEmisor[emisor] {
		v, ok := claim(nombre)
		if !ok {
			continue
		}
		if c := s.identidades[claveIdentidad{emisor, nombre, v}]; c != nil {
			return c
		}
	}
	return nil
}
