package snapshot

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/parametros"
	"singularity/internal/nucleo/ruta"
)

// Violacion es una regla del catálogo incumplida, con las filas implicadas
// (A44 §2: el evento registra la regla violada y las filas).
type Violacion struct {
	Regla string `json:"regla"`
	Filas string `json:"filas"`
	Causa string `json:"causa"`
}

func (v Violacion) String() string { return fmt.Sprintf("[%s] %s: %s", v.Regla, v.Filas, v.Causa) }

// ErrCatalogoInvalido rechaza el candidato completo: se conserva el snapshot
// anterior (Bloque A, A44).
type ErrCatalogoInvalido struct{ Violaciones []Violacion }

func (e *ErrCatalogoInvalido) Error() string {
	partes := make([]string, len(e.Violaciones))
	for i, v := range e.Violaciones {
		partes[i] = v.String()
	}
	return "catálogo inválido: " + strings.Join(partes, "; ")
}

// Construir valida el catálogo y construye el snapshot. Revalida las reglas
// de A44 §2 como defensa secundaria —incluidas las no expresables en la
// base— y delega en el validador de cada tipo de conector las reglas propias
// del tipo (R5). Cualquier violación rechaza el candidato íntegro.
func Construir(cat *Catalogo) (*Snapshot, error) {
	var vs []Violacion
	violar := func(regla, filas, causa string, a ...any) {
		vs = append(vs, Violacion{Regla: regla, Filas: filas, Causa: fmt.Sprintf(causa, a...)})
	}

	s := &Snapshot{
		Version:         cat.VersionCatalogo,
		VersionCatalogo: cat.VersionCatalogo,
		Catalogo:        cat,
		Fuentes:         map[int64]*Fuente{},
		Rutas:           ruta.NuevoArbol[*Servicio](),
		identidades:     map[claveIdentidad]*Cliente{},
		claimsPorEmisor: map[string][]string{},
		PlazoMaximo:     0,
	}

	for _, f := range cat.Fuentes {
		s.Fuentes[f.ID] = &Fuente{ID: f.ID, Nombre: f.Nombre, Descripcion: f.Descripcion, Tipo: f.Tipo, Estado: f.Estado, Detalles: f.Detalles}
	}

	for i := range cat.Clientes {
		c := &cat.Clientes[i]
		cli := &Cliente{ID: c.ID, Nombre: c.Nombre, Emisor: c.Emisor, Habilitado: c.Habilitado}
		k := claveIdentidad{c.Emisor, c.ClaimIdentificador, c.ClaimValor}
		if _, dup := s.identidades[k]; dup {
			violar("identidad_unica", fila("cliente", c.ID), "identidad (emisor, claim, valor) repetida")
			continue
		}
		s.identidades[k] = cli
		if !contiene(s.claimsPorEmisor[c.Emisor], c.ClaimIdentificador) {
			s.claimsPorEmisor[c.Emisor] = append(s.claimsPorEmisor[c.Emisor], c.ClaimIdentificador)
		}
	}
	// Orden estable de búsqueda de claims: client_id primero (A37).
	for e, cs := range s.claimsPorEmisor {
		sort.Slice(cs, func(i, j int) bool {
			if (cs[i] == "client_id") != (cs[j] == "client_id") {
				return cs[i] == "client_id"
			}
			return cs[i] < cs[j]
		})
		s.claimsPorEmisor[e] = cs
	}

	for i := range cat.Servicios {
		sf := &cat.Servicios[i]
		id := fila("servicio", sf.ID)

		f := s.Fuentes[sf.FuenteID]
		switch {
		case f == nil:
			violar("fuente_publicada", id, "la fuente %d no está en el catálogo publicado (A36)", sf.FuenteID)
			continue
		case f.Estado != "PUBLICADO":
			violar("fuente_publicada", id+","+fila("fuente", f.ID), "servicio publicado sobre fuente en estado %s (A36)", f.Estado)
			continue
		}

		p, err := ruta.Normalizar(sf.Endpoint)
		if err != nil {
			violar("patron", id, "%v", err)
			continue
		}
		if p.Normalizado != sf.PatronNormalizado {
			violar("patron", id, "patron_normalizado %q no coincide con el derivado %q", sf.PatronNormalizado, p.Normalizado)
			continue
		}

		srv := &Servicio{
			ID: sf.ID, Nombre: sf.Nombre, Metodo: sf.Metodo, Endpoint: sf.Endpoint, Patron: p,
			Operacion: sf.Operacion, FormaRetorno: sf.FormaRetorno, Fuente: f, Passthrough: p.Wildcard,
			Plazo: PlazoMaximoPorSolicitud, Habilitados: map[int64]Grant{},
		}
		if sf.CuotaPorMinuto != nil {
			srv.CuotaPorMinuto = *sf.CuotaPorMinuto
		}
		if sf.CuerpoMaxBytes != nil {
			srv.CuerpoMaxBytes = *sf.CuerpoMaxBytes
		}
		if sf.PlazoMs != nil {
			d := time.Duration(*sf.PlazoMs) * time.Millisecond
			if d <= 0 || d > PlazoMaximoPorSolicitud {
				violar("plazo", id, "plazo_ms fuera de (0, 60000]")
				continue
			}
			srv.Plazo = d
		}

		if !validarParametros(sf, srv, id, violar) {
			continue
		}

		// R5: reglas propias del tipo de conector (A14, A41, §6).
		decl := contrato.ServicioDeclarado{Nombre: sf.Nombre, Operacion: sf.Operacion, FormaRetorno: sf.FormaRetorno, Wildcard: p.Wildcard}
		for _, pa := range srv.Parametros {
			decl.Parametros = append(decl.Parametros, contrato.ParametroDeclarado{
				Origen: pa.Origen, NombreDestino: pa.NombreDestino, Destino: pa.Destino, TipoDato: pa.TipoDato})
		}
		if _, err := contrato.ValidarServicio(f.Tipo, decl); err != nil {
			violar("regla_de_tipo:"+f.Tipo, id, "%v", err)
			continue
		}

		for _, g := range sf.Grants {
			gr := Grant{}
			if g.CuotaPorMinuto != nil {
				gr.CuotaPorMinuto = *g.CuotaPorMinuto
			}
			srv.Habilitados[g.ClienteID] = gr
		}

		if err := s.Rutas.Insertar(sf.Metodo, p, srv); err != nil {
			if errors.Is(err, ruta.ErrAmbiguo) {
				violar("ambiguedad", id, "%s %s ya existe con otro nombre de variable (Bloque A)", sf.Metodo, p.Normalizado)
			} else {
				violar("patron", id, "%v", err)
			}
			continue
		}
		s.Servicios = append(s.Servicios, srv)
		s.PlazoMaximo = max(s.PlazoMaximo, srv.Plazo)
	}

	if len(vs) > 0 {
		return nil, &ErrCatalogoInvalido{Violaciones: vs}
	}
	if s.PlazoMaximo == 0 {
		s.PlazoMaximo = PlazoMaximoPorSolicitud
	}
	return s, nil
}

// validarParametros revalida las reglas de parámetros de A14, A35, A40 y
// convierte los valores por defecto, la regla no expresable en la base.
func validarParametros(sf *ServicioFila, srv *Servicio, id string, violar func(regla, filas, causa string, a ...any)) bool {
	ps := append([]ParametroFila(nil), sf.Parametros...)
	sort.SliceStable(ps, func(i, j int) bool {
		if ps[i].Orden != ps[j].Orden {
			return ps[i].Orden < ps[j].Orden
		}
		return ps[i].ID < ps[j].ID
	})
	ok := true
	cuerpos := 0
	for _, pf := range ps {
		pid := id + "," + fila("parametro", pf.ID)
		switch pf.Origen {
		case OrigenPath, OrigenQuery, OrigenHeader, OrigenBody, OrigenContexto, OrigenConstante:
		default:
			violar("origen", pid, "origen_parametro %q fuera del vocabulario", pf.Origen)
			ok = false
			continue
		}
		if !parametros.TipoValido(pf.TipoDato) {
			violar("tipo_dato", pid, "tipo_dato %q fuera del catálogo (A40)", pf.TipoDato)
			ok = false
			continue
		}
		switch contrato.Destino(pf.Destino) {
		case contrato.DestinoQuery, contrato.DestinoHeader, contrato.DestinoBody, contrato.DestinoPath, contrato.DestinoParamDB:
		default:
			violar("destino", pid, "destino_parametro %q fuera del vocabulario (§6)", pf.Destino)
			ok = false
			continue
		}
		if srv.Passthrough && pf.Origen != OrigenConstante {
			violar("wildcard_constantes", pid, "un servicio wildcard solo admite parámetros CONSTANTE (A14)")
			ok = false
			continue
		}
		if pf.Origen == OrigenContexto && !VocabularioContexto[pf.NombreOrigen] {
			violar("vocabulario_contexto", pid, "%q no pertenece al vocabulario de CONTEXTO (A35)", pf.NombreOrigen)
			ok = false
			continue
		}
		if pf.Origen == OrigenBody {
			cuerpos++
			if pf.TipoDato != parametros.JSON || pf.NombreOrigen != "" {
				violar("parametro_cuerpo", pid, "el parámetro BODY exige tipo JSON y nombre_origen nulo (A40)")
				ok = false
				continue
			}
		}
		pa := Parametro{Origen: pf.Origen, NombreOrigen: pf.NombreOrigen, NombreDestino: pf.NombreDestino,
			Destino: contrato.Destino(pf.Destino), TipoDato: pf.TipoDato, Obligatorio: pf.Obligatorio}
		if pf.Origen == OrigenConstante && pf.ValorDefecto == nil {
			violar("constante_sin_valor", pid, "una constante declara su valor en valor_defecto (§6)")
			ok = false
			continue
		}
		if pf.ValorDefecto != nil {
			// A40: el defecto se convierte al construir el snapshot; si no
			// convierte, el candidato se rechaza.
			v, err := parametros.Convertir(pf.TipoDato, *pf.ValorDefecto)
			if err != nil {
				violar("valor_defecto", pid, "valor_defecto no convierte a %s (A40)", pf.TipoDato)
				ok = false
				continue
			}
			pa.Defecto = v
		}
		srv.Parametros = append(srv.Parametros, pa)
	}
	if cuerpos > 1 {
		violar("parametro_cuerpo", id, "a lo sumo un parámetro BODY por servicio (A40)")
		ok = false
	}
	return ok
}

func fila(tabla string, id int64) string { return fmt.Sprintf("%s:%d", tabla, id) }

func contiene(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
