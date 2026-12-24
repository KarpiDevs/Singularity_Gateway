// Package abm es la administración visual del catálogo (alta, baja y
// modificación de fuentes, servicios y parámetros). Corre como binario
// aparte (cmd/abm): el gateway sigue sin escribir en la base de
// configuración (Bloque A.4). Las reglas del catálogo las imponen los
// triggers de la base (A44 §2); acá solo se muestran sus rechazos.
package abm

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"singularity/internal/nucleo/fuentes"
	"singularity/internal/nucleo/snapshot"
)

// Campo es un dato del formulario de detalles_conexion.
type Campo struct {
	Ruta      string // ruta en el JSON, separada por puntos
	Etiqueta  string
	Ayuda     string
	Tipo      string   // texto | numero | secreto | opcion
	Opciones  []string // para tipo opcion
	Requerido bool
	// Defecto es el valor que aplica el gateway si el campo queda vacío. En
	// el alta se precarga; en la edición se muestra como indicación.
	Defecto string
}

// Defectos del núcleo (§7, R6): se toman de las constantes, no se repiten.
var (
	defIntervalo = strconv.Itoa(int(fuentes.DefectosCore.IntervaloRecuperacion.Seconds()))
	defIntentos  = strconv.Itoa(fuentes.DefectosCore.IntentosRecuperacion)
	defVerif     = strconv.Itoa(int(fuentes.DefectosCore.TiempoMaxVerificacion.Seconds()))
	defCola      = strconv.Itoa(fuentes.DefectosCore.FactorCola)
)

// Defectos propios de cada conector. El ABM no importa los conectores (el de
// Oracle exige cgo): cada conector tiene un test que falla si estos valores
// dejan de coincidir con los suyos.
const (
	DefectoOracleMaxAbiertas   = "10"
	DefectoOracleMaxOciosas    = "2"
	DefectoOracleVidaMaximaS   = "900"
	DefectoPostgresMaxAbiertas = "10"
	DefectoHTTPMaxAbiertas     = "20"
)

// Tipos de fuente con formulario propio. El ABM conoce los tipos; el
// núcleo del gateway no (A15): este conocimiento vive fuera de él.
var Tipos = []string{"oracle", "postgres", "http"}

// FormulariosPorTipo describe detalles_conexion de cada tipo (A20, A21, A27, A41, R6, R8, fase 10).
var FormulariosPorTipo = map[string][]Campo{
	"oracle": {
		{Ruta: "conexion.cadena", Etiqueta: "Cadena de conexión", Ayuda: "Easy Connect: host:1521/servicio", Tipo: "texto", Requerido: true},
		{Ruta: "conexion.usuario", Etiqueta: "Usuario", Tipo: "texto", Requerido: true},
		{Ruta: "conexion.clave", Etiqueta: "Clave: referencia a secreto", Ayuda: "Nombre de la variable de entorno del gateway (A22). Nunca el valor.", Tipo: "secreto"},
		{Ruta: "modo_invocacion", Etiqueta: "Modo de invocación", Tipo: "opcion", Opciones: []string{"direct", "legacy_dispatch"}, Defecto: "direct"},
		{Ruta: "pool.max_abiertas", Etiqueta: "Máx. conexiones abiertas", Tipo: "numero", Defecto: DefectoOracleMaxAbiertas},
		{Ruta: "pool.max_ociosas", Etiqueta: "Máx. conexiones ociosas", Tipo: "numero", Defecto: DefectoOracleMaxOciosas},
		{Ruta: "pool.vida_maxima_s", Etiqueta: "Vida máxima de conexión (s)", Tipo: "numero", Defecto: DefectoOracleVidaMaximaS},
		{Ruta: "pool.factor_cola", Etiqueta: "Factor de cola (A27)", Ayuda: "Solicitudes en espera = factor × máx. abiertas", Tipo: "numero", Defecto: defCola},
		{Ruta: "verificacion.operacion", Etiqueta: "Método de prueba", Ayuda: "ESQUEMA.PAQUETE.PROC idempotente y sin efectos (A20). Vacío: la fuente queda NO_VALIDADO", Tipo: "texto"},
		{Ruta: "verificacion.forma_retorno", Etiqueta: "Forma de retorno del método de prueba", Tipo: "opcion", Opciones: []string{"", "TERNA", "JSON_CLOB"}},
		{Ruta: "verificacion.tiempo_maximo_s", Etiqueta: "Tiempo máximo de verificación (s)", Tipo: "numero", Defecto: defVerif},
		{Ruta: "recuperacion.intervalo_s", Etiqueta: "Intervalo de reintento (s)", Tipo: "numero", Defecto: defIntervalo},
		{Ruta: "recuperacion.intentos_maximos", Etiqueta: "Intentos de recuperación", Tipo: "numero", Defecto: defIntentos},
	},
	"postgres": {
		{Ruta: "conexion.cadena", Etiqueta: "Cadena de conexión", Ayuda: "postgres://host:5432/base?sslmode=disable (sin clave)", Tipo: "texto", Requerido: true},
		{Ruta: "conexion.usuario", Etiqueta: "Usuario", Tipo: "texto"},
		{Ruta: "conexion.clave", Etiqueta: "Clave: referencia a secreto", Ayuda: "Nombre de la variable de entorno del gateway (A22). Nunca el valor.", Tipo: "secreto"},
		{Ruta: "pool.max_abiertas", Etiqueta: "Máx. conexiones abiertas", Tipo: "numero", Defecto: DefectoPostgresMaxAbiertas},
		{Ruta: "pool.min_abiertas", Etiqueta: "Mín. conexiones abiertas", Tipo: "numero", Defecto: "0"},
		{Ruta: "pool.vida_maxima_s", Etiqueta: "Vida máxima de conexión (s)", Ayuda: "Vacío: la del driver (1 h)", Tipo: "numero"},
		{Ruta: "pool.factor_cola", Etiqueta: "Factor de cola (A27)", Ayuda: "Solicitudes en espera = factor × máx. abiertas", Tipo: "numero", Defecto: defCola},
		{Ruta: "verificacion.operacion", Etiqueta: "Método de prueba", Ayuda: "esquema.funcion idempotente y sin efectos (A20). Vacío: la fuente queda NO_VALIDADO", Tipo: "texto"},
		{Ruta: "verificacion.forma_retorno", Etiqueta: "Forma de retorno del método de prueba", Tipo: "opcion", Opciones: []string{"", "TERNA", "JSON_CLOB"}},
		{Ruta: "verificacion.tiempo_maximo_s", Etiqueta: "Tiempo máximo de verificación (s)", Tipo: "numero", Defecto: defVerif},
		{Ruta: "recuperacion.intervalo_s", Etiqueta: "Intervalo de reintento (s)", Tipo: "numero", Defecto: defIntervalo},
		{Ruta: "recuperacion.intentos_maximos", Etiqueta: "Intentos de recuperación", Tipo: "numero", Defecto: defIntentos},
	},
	"http": {
		{Ruta: "base", Etiqueta: "URL base del upstream", Ayuda: "http(s)://host:puerto/prefijo", Tipo: "texto", Requerido: true},
		{Ruta: "credencial", Etiqueta: "Credencial: referencia a secreto", Ayuda: "Se envía como Authorization: Bearer. Nombre de variable, nunca el valor.", Tipo: "secreto"},
		{Ruta: "pool.max_abiertas", Etiqueta: "Máx. conexiones por host", Tipo: "numero", Defecto: DefectoHTTPMaxAbiertas},
		{Ruta: "pool.factor_cola", Etiqueta: "Factor de cola (A27)", Ayuda: "Solicitudes en espera = factor × máx. conexiones", Tipo: "numero", Defecto: defCola},
		{Ruta: "verificacion.ruta", Etiqueta: "Ruta de verificación", Ayuda: "GET que debe responder 2xx (A20). Vacío: sin tráfico al inicializar", Tipo: "texto"},
		{Ruta: "verificacion.tiempo_maximo_s", Etiqueta: "Tiempo máximo de verificación (s)", Tipo: "numero", Defecto: defVerif},
		{Ruta: "recuperacion.intervalo_s", Etiqueta: "Intervalo de reintento (s)", Tipo: "numero", Defecto: defIntervalo},
		{Ruta: "recuperacion.intentos_maximos", Etiqueta: "Intentos de recuperación", Tipo: "numero", Defecto: defIntentos},
	},
}

// DefectosDe devuelve los valores con que se precarga el alta de una fuente.
func DefectosDe(tipo string) map[string]string {
	v := map[string]string{}
	for _, c := range FormulariosPorTipo[tipo] {
		if c.Defecto != "" {
			v[c.Ruta] = c.Defecto
		}
	}
	return v
}

var reReferencia = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ValoresDeFormulario lleva detalles_conexion a los campos del formulario
// del tipo y devuelve en JSON lo que el formulario no cubre (sección
// avanzada). Un secreto guardado como valor literal no se muestra jamás.
func ValoresDeFormulario(tipo string, detalles []byte) (map[string]string, string, error) {
	doc := map[string]any{}
	if len(detalles) > 0 {
		if err := json.Unmarshal(detalles, &doc); err != nil {
			return nil, "", fmt.Errorf("detalles_conexion ilegible: %w", err)
		}
	}
	valores := map[string]string{}
	for _, c := range FormulariosPorTipo[tipo] {
		v, ok := extraer(doc, c.Ruta)
		if !ok {
			continue
		}
		switch c.Tipo {
		case "secreto":
			if m, ok := v.(map[string]any); ok && len(m) == 1 {
				if ref, ok := m["$secreto"].(string); ok {
					valores[c.Ruta] = ref
				}
			} else if v != nil {
				valores[c.Ruta+".literal"] = "1" // se avisa, sin mostrar el valor
			}
		default:
			valores[c.Ruta] = texto(v)
		}
	}
	avanzado := ""
	if len(doc) > 0 {
		b, _ := json.MarshalIndent(doc, "", "  ")
		avanzado = string(b)
	}
	return valores, avanzado, nil
}

// DetallesDeFormulario arma detalles_conexion: parte del JSON avanzado y le
// aplica los campos del formulario, que prevalecen. anterior son los
// detalles guardados: de ahí se conserva un secreto literal que no se mostró.
func DetallesDeFormulario(tipo string, form url.Values, anterior []byte) ([]byte, error) {
	doc := map[string]any{}
	if av := strings.TrimSpace(form.Get("avanzado")); av != "" {
		if err := json.Unmarshal([]byte(av), &doc); err != nil {
			return nil, fmt.Errorf("la sección avanzada no es JSON válido: %v", err)
		}
	}
	campos, ok := FormulariosPorTipo[tipo]
	if !ok {
		return nil, fmt.Errorf("tipo de fuente %q sin formulario", tipo)
	}
	for _, c := range campos {
		v := strings.TrimSpace(form.Get("d." + c.Ruta))
		switch {
		case v == "" && c.Tipo == "secreto" && form.Get("d."+c.Ruta+".literal") == "1":
			// Se conserva el valor literal existente: no se mostró ni se pisa.
			ant := map[string]any{}
			_ = json.Unmarshal(anterior, &ant)
			if lit, ok := extraer(ant, c.Ruta); ok {
				poner(doc, c.Ruta, lit)
			}
		case v == "":
			if c.Requerido {
				return nil, fmt.Errorf("%s es obligatorio", c.Etiqueta)
			}
			quitar(doc, c.Ruta)
		case c.Tipo == "numero":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("%s debe ser un entero no negativo", c.Etiqueta)
			}
			poner(doc, c.Ruta, n)
		case c.Tipo == "secreto":
			// A22: se guarda la referencia, nunca el valor.
			if !reReferencia.MatchString(v) {
				return nil, fmt.Errorf("%s: escribí el nombre de la variable de entorno (letras, dígitos y _), no el valor", c.Etiqueta)
			}
			// D3: el gateway solo resuelve nombres del espacio SING_SECRETO_*.
			if !strings.HasPrefix(v, snapshot.PrefijoSecreto) || v == snapshot.PrefijoSecreto {
				return nil, fmt.Errorf("%s: el nombre debe empezar con %s (p. ej. %sORACLE_CLAVE)", c.Etiqueta, snapshot.PrefijoSecreto, snapshot.PrefijoSecreto)
			}
			poner(doc, c.Ruta, map[string]any{"$secreto": v})
		default:
			poner(doc, c.Ruta, v)
		}
	}
	return json.Marshal(doc)
}

func extraer(doc map[string]any, ruta string) (any, bool) {
	partes := strings.Split(ruta, ".")
	var cur any = doc
	for _, p := range partes {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[p]; !ok {
			return nil, false
		}
	}
	quitar(doc, ruta) // lo cubierto por el formulario no va a la sección avanzada
	return cur, true
}

func poner(doc map[string]any, ruta string, v any) {
	partes := strings.Split(ruta, ".")
	m := doc
	for _, p := range partes[:len(partes)-1] {
		h, ok := m[p].(map[string]any)
		if !ok {
			h = map[string]any{}
			m[p] = h
		}
		m = h
	}
	m[partes[len(partes)-1]] = v
}

func quitar(doc map[string]any, ruta string) {
	partes := strings.Split(ruta, ".")
	pila := []map[string]any{doc}
	m := doc
	for _, p := range partes[:len(partes)-1] {
		h, ok := m[p].(map[string]any)
		if !ok {
			return
		}
		m = h
		pila = append(pila, m)
	}
	delete(m, partes[len(partes)-1])
	// Limpia objetos intermedios que quedaron vacíos.
	for i := len(pila) - 1; i > 0; i-- {
		if len(pila[i]) == 0 {
			delete(pila[i-1], partes[i-1])
		}
	}
}

func texto(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case nil:
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}
