// Package contrato define el contrato de ejecución entre el núcleo y los
// conectores (A2, A15–A17, A20, A22, A28).
//
// Depende únicamente de la biblioteca estándar: es la afirmación que sostiene
// la prueba de extensibilidad (A8) y la verifica TestSoloBibliotecaEstandar.
//
// El contrato declara cuatro operaciones. Tres conforman la interfaz de
// invocación desde el núcleo (Inicializar, Ejecutar, Liberar); la cuarta,
// TraducirError, es la obligación de traducción que cada implementación
// satisface internamente desde Ejecutar. El núcleo nunca la invoca (A17).
package contrato

import (
	"context"
	"encoding/json"
	"io"
)

// Conector es la implementación de un tipo de fuente ligada a una fuente
// concreta. Hay una instancia por fuente, construida al arranque (A20).
type Conector interface {
	// Inicializar construye la instancia a partir del descriptor y verifica
	// la fuente en dos niveles (A20): el nivel base siempre; el declarado si
	// detalles_conexion trae un método de prueba. La verificación no puede
	// exceder el plazo de ctx. Devuelve el nivel alcanzado; ante cualquier
	// fallo, error (la fuente queda NO_DISPONIBLE, A21).
	Inicializar(ctx context.Context, fuente DescriptorFuente) (NivelVerificacion, error)

	// Ejecutar traduce la solicitud al runtime, delega y devuelve el envelope
	// sin interpretar el cuerpo (A5, A16). Ante un fallo del runtime devuelve
	// un *ErrorGateway ya traducido por TraducirError (A17). Toma las cuatro
	// marcas de A28 sobre el Grabador del contexto.
	Ejecutar(ctx context.Context, s Solicitud) (Envelope, error)

	// TraducirError mapea un error nativo al vocabulario cerrado del núcleo
	// (A26). Se invoca desde Ejecutar; existe en la interfaz para concentrar
	// la traducción en un punto único y verificable de forma aislada (A17).
	TraducirError(err error) *ErrorGateway

	// Liberar cierra las conexiones de la instancia. Es idempotente (A24).
	// El drenaje de solicitudes en curso lo coordina el núcleo antes de
	// invocarla.
	Liberar(ctx context.Context) error
}

// NivelVerificacion es el nivel alcanzado por Inicializar (A20, A21).
type NivelVerificacion string

const (
	// NivelBase: la implementación acreditó lo que puede sin un sistema
	// ajeno (sesión en bases de datos; construcción del cliente en HTTP y
	// LLM). La fuente queda NO_VALIDADO.
	NivelBase NivelVerificacion = "BASE"
	// NivelDeclarado: se ejecutó con éxito el método de prueba declarado.
	// La fuente queda DISPONIBLE.
	NivelDeclarado NivelVerificacion = "DECLARADO"
)

// DescriptorFuente es lo que recibe Inicializar (A22). Lo construye el núcleo
// a partir de la fila de la fuente; no la fila misma, para no atar el
// contrato al esquema. Es de solo lectura para el conector.
type DescriptorFuente struct {
	ID          int64
	Tipo        string // tipo_fuente; lo consume el registro
	Nombre      string
	Descripcion string
	Estado      string // estado de publicación
	// Detalles es detalles_conexion con las referencias {"$secreto":…} ya
	// resueltas por el núcleo. Opaco para el núcleo; nunca se registra.
	Detalles json.RawMessage
	// Defectos son los valores por defecto del core para lo que la fuente
	// puede sobrescribir en detalles_conexion (R6).
	Defectos PoliticaFuente
}

// Solicitud es lo que el núcleo entrega a Ejecutar (A15). Los parámetros
// viajan estructurados, sin serializar: cada conector traduce.
type Solicitud struct {
	// Operacion es el campo operacion del servicio. El núcleo no lo
	// interpreta: en Oracle designa el procedimiento, en HTTP el endpoint
	// upstream, en LLM el modelo.
	Operacion string
	// FormaRetorno es forma_retorno del servicio (A41). El núcleo la
	// transporta sin interpretarla; solo la lee el conector Oracle.
	FormaRetorno string
	// Parametros en el orden declarado. Un parámetro ausente y no
	// obligatorio no aparece (A40).
	Parametros []Parametro
	// Original es la petición sin procesar. Solo la necesita el passthrough
	// wildcard; los demás conectores la ignoran (A15).
	Original PeticionOriginal
}

// Destino es destino_parametro (§6).
type Destino string

const (
	DestinoQuery   Destino = "QUERY"
	DestinoHeader  Destino = "HEADER"
	DestinoBody    Destino = "BODY"
	DestinoPath    Destino = "PATH"
	DestinoParamDB Destino = "PARAM_DB" // clave del documento de parámetros de la función o procedimiento
)

// Parametro es un valor ya convertido según tipo_dato (A40).
type Parametro struct {
	NombreDestino string
	Destino       Destino
	Valor         Valor
}

// PeticionOriginal es la petición tal como llegó (A15).
type PeticionOriginal struct {
	Metodo string
	// PathRemanente es lo que capturó el wildcard, sin decodificar. Vacío
	// en servicios sin wildcard.
	PathRemanente string
	Consulta      string // cadena de consulta cruda
	Cabeceras     map[string][]string
	// Cuerpo es el flujo sin leer. Si el servicio declara un parámetro de
	// origen BODY, el núcleo ya lo consumió y Cuerpo es nil (A15, A40).
	Cuerpo io.Reader
}

// Envelope es el contrato de respuesta (A2, A16): código, cabeceras y
// cuerpo. Las cabeceras se interpretan (A13); el cuerpo es opaco (A5).
type Envelope struct {
	CodigoHTTP int
	// Cabeceras como mapa de clave a lista de valores (A16): el protocolo
	// admite repeticiones y un mapa de valor único las perdería.
	Cabeceras map[string][]string
	// Respuesta es el cuerpo opaco. El núcleo nunca lo deserializa (A5);
	// solo lo sustituye en respuestas 5xx de passthrough (A16, A18).
	Respuesta []byte
}
