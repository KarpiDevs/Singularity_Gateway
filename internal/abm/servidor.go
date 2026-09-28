package abm

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"singularity/internal/configuracion"
	"singularity/internal/nucleo/snapshot"
)

//go:embed plantillas/*.html
var plantillas embed.FS

// Vocabularios del catálogo (A35, A40, §6, A41, R8).
var (
	Metodos         = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}
	Origenes        = []string{"PATH", "QUERY", "HEADER", "BODY", "CONTEXTO", "CONSTANTE"}
	TiposDato       = []string{"CADENA", "ENTERO", "DECIMAL", "BOOLEANO", "FECHA", "FECHA_HORA", "JSON"}
	Contexto        = []string{"consumidor.id", "consumidor.nombre", "peticion.id", "peticion.ip", "peticion.instante", "token.sub"}
	DestinosPorTipo = map[string][]string{"oracle": {"PARAM_DB"}, "postgres": {"PARAM_DB"}, "http": {"QUERY", "HEADER", "BODY", "PATH"}}
	FormasPorTipo   = map[string][]string{"oracle": {"TERNA", "JSON_CLOB", "OBJETO"}, "postgres": {"TERNA", "JSON_CLOB"}}
)

// Defectos de un servicio (Bloque D, A42): se precargan en el alta.
var (
	DefectoPlazoMs        = int(snapshot.PlazoMaximoPorSolicitud.Milliseconds())
	DefectoCuerpoMaxBytes = int64(configuracion.DefectoCuerpoMaxBytes)
)

// Servidor es la aplicación del ABM.
type Servidor struct {
	repo    *Repo
	ses     *sesiones
	log     *slog.Logger
	paginas map[string]*template.Template
}

// Opciones del servidor.
type Opciones struct {
	Credencial   string // SING_ABM_CREDENCIAL
	CookieSegura bool   // detrás de TLS
	Log          *slog.Logger
}

// Nuevo crea el servidor.
func Nuevo(repo *Repo, op Opciones) (*Servidor, error) {
	s := &Servidor{repo: repo, ses: nuevasSesiones(op.Credencial, op.CookieSegura), log: op.Log, paginas: map[string]*template.Template{}}
	funcs := template.FuncMap{
		"campos":    func(tipo string) []Campo { return FormulariosPorTipo[tipo] },
		"destinos":  func(tipo string) []string { return DestinosPorTipo[tipo] },
		"formas":    func(tipo string) []string { return FormasPorTipo[tipo] },
		"defPlazo":  func() int { return DefectoPlazoMs },
		"defCuerpo": func() int64 { return DefectoCuerpoMaxBytes },
		"deref": func(p any) string {
			switch x := p.(type) {
			case *int:
				if x != nil {
					return strconv.Itoa(*x)
				}
			case *int64:
				if x != nil {
					return strconv.FormatInt(*x, 10)
				}
			case *string:
				if x != nil {
					return *x
				}
			}
			return ""
		},
	}
	nombres, err := fs.Glob(plantillas, "plantillas/*.html")
	if err != nil {
		return nil, err
	}
	for _, n := range nombres {
		if strings.HasSuffix(n, "base.html") {
			continue
		}
		t, err := template.New("base.html").Funcs(funcs).ParseFS(plantillas, "plantillas/base.html", n)
		if err != nil {
			return nil, fmt.Errorf("plantilla %s: %w", n, err)
		}
		s.paginas[strings.TrimSuffix(strings.TrimPrefix(n, "plantillas/"), ".html")] = t
	}
	return s, nil
}

// Manejador devuelve las rutas del ABM.
func (s *Servidor) Manejador() http.Handler {
	pub := http.NewServeMux()
	pub.HandleFunc("GET /ingresar", func(w http.ResponseWriter, r *http.Request) { s.pintar(w, r, "ingresar", datos{}) })
	pub.HandleFunc("POST /ingresar", s.ingresar)

	m := http.NewServeMux()
	m.HandleFunc("POST /salir", func(w http.ResponseWriter, r *http.Request) {
		s.ses.salir(w, r)
		http.Redirect(w, r, "/ingresar", http.StatusSeeOther)
	})
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/fuentes", http.StatusSeeOther) })
	m.HandleFunc("GET /fuentes", s.listarFuentes)
	m.HandleFunc("GET /fuentes/nueva", s.formFuente)
	m.HandleFunc("POST /fuentes", s.guardarFuente)
	m.HandleFunc("GET /fuentes/{id}", s.verFuente)
	m.HandleFunc("POST /fuentes/{id}", s.guardarFuente)
	m.HandleFunc("POST /fuentes/{id}/publicar", s.publicarFuente)
	m.HandleFunc("GET /fuentes/{id}/despublicar", s.confirmarDespublicar)
	m.HandleFunc("POST /fuentes/{id}/despublicar", s.despublicarFuente)
	m.HandleFunc("POST /fuentes/{id}/eliminar", s.eliminarFuente)
	m.HandleFunc("GET /fuentes/{id}/servicios/nuevo", s.formServicio)
	m.HandleFunc("POST /fuentes/{id}/servicios", s.guardarServicio)
	m.HandleFunc("GET /servicios/{id}", s.verServicio)
	m.HandleFunc("POST /servicios/{id}", s.guardarServicio)
	m.HandleFunc("POST /servicios/{id}/estado", s.estadoServicio)
	m.HandleFunc("POST /servicios/{id}/eliminar", s.eliminarServicio)
	m.HandleFunc("POST /servicios/{id}/parametros", s.guardarParametro)
	m.HandleFunc("POST /parametros/{id}", s.guardarParametro)
	m.HandleFunc("POST /parametros/{id}/eliminar", s.eliminarParametro)
	pub.Handle("/", s.ses.proteger(m))
	return cabecerasSeguras(pub)
}

func cabecerasSeguras(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		h.ServeHTTP(w, r)
	})
}

// datos es lo que recibe toda plantilla.
type datos struct {
	Titulo, Error, Aviso string
	Version              int64
	Tipos                []string
	Metodos, Origenes    []string
	TiposDato, Contexto  []string

	Fuentes    []Fuente
	Fuente     Fuente
	Valores    map[string]string // detalles_conexion en campos
	Avanzado   string
	Servicios  []Servicio
	Publicados []Servicio
	Servicio   Servicio
	Parametros []Parametro
	Nuevo      bool
	// SiguienteOrden precarga el orden del parámetro nuevo (A40: orden declarado).
	SiguienteOrden int
}

func (s *Servidor) base(ctx context.Context, titulo string) datos {
	v, _ := s.repo.Version(ctx)
	return datos{Titulo: titulo, Version: v, Tipos: Tipos, Metodos: Metodos, Origenes: Origenes, TiposDato: TiposDato, Contexto: Contexto}
}

func (s *Servidor) pintar(w http.ResponseWriter, r *http.Request, pagina string, d datos) {
	if d.Aviso == "" {
		d.Aviso = r.URL.Query().Get("ok")
	}
	if d.Error == "" {
		d.Error = r.URL.Query().Get("error")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.paginas[pagina].Execute(w, d); err != nil {
		s.log.Error("plantilla", "pagina", pagina, "error", err)
	}
}

// fallar muestra un rechazo de la base de forma legible; cualquier otro
// error es un fallo del ABM y su detalle solo va al log.
func (s *Servidor) mensaje(err error) string {
	var ec *ErrCatalogo
	if errors.As(err, &ec) {
		return ec.Mensaje
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "No existe."
	}
	s.log.Error("abm", "error", err)
	return "Error interno. El detalle quedó en el log."
}

func id(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return n
}

func volver(w http.ResponseWriter, r *http.Request, ruta, aviso string) {
	http.Redirect(w, r, ruta+"?ok="+url.QueryEscape(aviso), http.StatusSeeOther)
}

func fallar(w http.ResponseWriter, r *http.Request, ruta, mensaje string) {
	http.Redirect(w, r, ruta+"?error="+url.QueryEscape(mensaje), http.StatusSeeOther)
}

// ---------- sesión ----------

func (s *Servidor) ingresar(w http.ResponseWriter, r *http.Request) {
	if !mismoOrigen(r) || !s.ses.ingresar(w, r.PostFormValue("credencial")) {
		s.log.Warn("ingreso rechazado al ABM", "evento", "abm_ingreso", "ip", r.RemoteAddr)
		w.WriteHeader(http.StatusUnauthorized)
		s.pintar(w, r, "ingresar", datos{Error: "Credencial incorrecta."})
		return
	}
	http.Redirect(w, r, "/fuentes", http.StatusSeeOther)
}

// ---------- fuentes ----------

func (s *Servidor) listarFuentes(w http.ResponseWriter, r *http.Request) {
	d := s.base(r.Context(), "Fuentes")
	var err error
	if d.Fuentes, err = s.repo.Fuentes(r.Context()); err != nil {
		d.Error = s.mensaje(err)
	}
	s.pintar(w, r, "fuentes", d)
}

func (s *Servidor) formFuente(w http.ResponseWriter, r *http.Request) {
	d := s.base(r.Context(), "Nueva fuente")
	tipo := r.URL.Query().Get("tipo")
	if _, ok := FormulariosPorTipo[tipo]; !ok {
		tipo = "oracle"
	}
	// Alta: se precargan los valores por defecto (quedan escritos si no se cambian).
	d.Nuevo, d.Fuente, d.Valores = true, Fuente{Tipo: tipo, Estado: "BORRADOR"}, DefectosDe(tipo)
	s.pintar(w, r, "fuente", d)
}

func (s *Servidor) verFuente(w http.ResponseWriter, r *http.Request) {
	d := s.base(r.Context(), "Fuente")
	f, err := s.repo.Fuente(r.Context(), id(r))
	if err != nil {
		d.Error = s.mensaje(err)
		s.pintar(w, r, "fuentes", d)
		return
	}
	d.Fuente, d.Titulo = f, "Fuente "+f.Nombre
	if d.Valores, d.Avanzado, err = ValoresDeFormulario(f.Tipo, f.Detalles); err != nil {
		d.Error = err.Error()
	}
	if d.Servicios, err = s.repo.Servicios(r.Context(), f.ID); err != nil {
		d.Error = s.mensaje(err)
	}
	s.pintar(w, r, "fuente", d)
}

func (s *Servidor) guardarFuente(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f := Fuente{ID: id(r), Nombre: strings.TrimSpace(r.PostForm.Get("nombre")), Descripcion: strings.TrimSpace(r.PostForm.Get("descripcion"))}
	var anterior []byte
	if f.ID != 0 {
		act, err := s.repo.Fuente(r.Context(), f.ID)
		if err != nil {
			fallar(w, r, "/fuentes", s.mensaje(err))
			return
		}
		f.Tipo, f.Estado, anterior = act.Tipo, act.Estado, act.Detalles
	} else {
		f.Tipo, f.Estado = r.PostForm.Get("tipo"), "BORRADOR"
	}
	det, err := DetallesDeFormulario(f.Tipo, r.PostForm, anterior)
	if err == nil && f.Nombre == "" {
		err = &ErrCatalogo{Mensaje: "El nombre es obligatorio."}
	}
	if err == nil {
		f.Detalles = det
		err = s.repo.GuardarFuente(r.Context(), &f)
	}
	if err != nil {
		d := s.base(r.Context(), "Fuente")
		d.Nuevo, d.Fuente, d.Error = f.ID == 0, f, s.mensaje(conMensaje(err))
		d.Valores = map[string]string{}
		for k, v := range r.PostForm {
			if strings.HasPrefix(k, "d.") && len(v) > 0 {
				d.Valores[strings.TrimPrefix(k, "d.")] = v[0]
			}
		}
		d.Avanzado = r.PostForm.Get("avanzado")
		if f.ID != 0 {
			d.Servicios, _ = s.repo.Servicios(r.Context(), f.ID)
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.pintar(w, r, "fuente", d)
		return
	}
	volver(w, r, fmt.Sprintf("/fuentes/%d", f.ID), "Fuente guardada.")
}

// conMensaje convierte errores de validación del formulario en mensajes
// presentables.
func conMensaje(err error) error {
	var ec *ErrCatalogo
	if errors.As(err, &ec) {
		return err
	}
	if strings.Contains(err.Error(), "obligatorio") || strings.Contains(err.Error(), "JSON") ||
		strings.Contains(err.Error(), "entero") || strings.Contains(err.Error(), "variable") {
		return &ErrCatalogo{Mensaje: err.Error()}
	}
	return err
}

func (s *Servidor) publicarFuente(w http.ResponseWriter, r *http.Request) {
	ruta := fmt.Sprintf("/fuentes/%d", id(r))
	if err := s.repo.PublicarFuente(r.Context(), id(r)); err != nil {
		fallar(w, r, ruta, s.mensaje(err))
		return
	}
	volver(w, r, ruta, "Fuente publicada.")
}

// confirmarDespublicar muestra los servicios que caerán en cascada (A36):
// la doble verificación de la interfaz.
func (s *Servidor) confirmarDespublicar(w http.ResponseWriter, r *http.Request) {
	d := s.base(r.Context(), "Despublicar fuente")
	f, err := s.repo.Fuente(r.Context(), id(r))
	if err != nil {
		fallar(w, r, "/fuentes", s.mensaje(err))
		return
	}
	d.Fuente = f
	todos, _ := s.repo.Servicios(r.Context(), f.ID)
	for _, sv := range todos {
		if sv.Estado == "PUBLICADO" {
			d.Publicados = append(d.Publicados, sv)
		}
	}
	s.pintar(w, r, "despublicar", d)
}

func (s *Servidor) despublicarFuente(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	var confirmados []int64
	for _, v := range r.PostForm["servicio"] {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			confirmados = append(confirmados, n)
		}
	}
	ruta := fmt.Sprintf("/fuentes/%d", id(r))
	if r.PostForm.Get("confirmo") != "si" {
		fallar(w, r, ruta+"/despublicar", "Marcá la confirmación para continuar.")
		return
	}
	// A36: la confirmación se valida también en el servidor.
	if err := s.repo.DespublicarFuente(r.Context(), id(r), confirmados); err != nil {
		fallar(w, r, ruta+"/despublicar", s.mensaje(err))
		return
	}
	volver(w, r, ruta, fmt.Sprintf("Fuente despublicada junto con %d servicio(s).", len(confirmados)))
}

func (s *Servidor) eliminarFuente(w http.ResponseWriter, r *http.Request) {
	if err := s.repo.EliminarFuente(r.Context(), id(r)); err != nil {
		fallar(w, r, fmt.Sprintf("/fuentes/%d", id(r)), "No se pudo eliminar: "+s.mensaje(err)+" Eliminá antes sus servicios.")
		return
	}
	volver(w, r, "/fuentes", "Fuente eliminada.")
}

// ---------- servicios ----------

func (s *Servidor) formServicio(w http.ResponseWriter, r *http.Request) {
	d := s.base(r.Context(), "Nuevo servicio")
	f, err := s.repo.Fuente(r.Context(), id(r))
	if err != nil {
		fallar(w, r, "/fuentes", s.mensaje(err))
		return
	}
	plazo, cuerpo := DefectoPlazoMs, DefectoCuerpoMaxBytes
	d.Nuevo, d.Fuente = true, f
	d.Servicio = Servicio{FuenteID: f.ID, Metodo: "GET", Estado: "BORRADOR", PlazoMs: &plazo, CuerpoMaxBytes: &cuerpo}
	if formas := FormasPorTipo[f.Tipo]; len(formas) > 0 {
		d.Servicio.FormaRetorno = formas[0]
	}
	s.pintar(w, r, "servicio", d)
}

func (s *Servidor) verServicio(w http.ResponseWriter, r *http.Request) {
	d := s.base(r.Context(), "Servicio")
	sv, err := s.repo.Servicio(r.Context(), id(r))
	if err != nil {
		fallar(w, r, "/fuentes", s.mensaje(err))
		return
	}
	d.Servicio, d.Titulo = sv, "Servicio "+sv.Nombre
	d.Fuente, _ = s.repo.Fuente(r.Context(), sv.FuenteID)
	if d.Parametros, err = s.repo.Parametros(r.Context(), sv.ID); err != nil {
		d.Error = s.mensaje(err)
	}
	d.SiguienteOrden = 1
	for _, p := range d.Parametros {
		d.SiguienteOrden = max(d.SiguienteOrden, p.Orden+1)
	}
	s.pintar(w, r, "servicio", d)
}

func entero(v string) (*int, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return nil, &ErrCatalogo{Mensaje: fmt.Sprintf("%q no es un entero.", v)}
	}
	return &n, nil
}

func (s *Servidor) guardarServicio(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	sv := Servicio{
		Nombre: strings.TrimSpace(r.PostForm.Get("nombre")), Descripcion: strings.TrimSpace(r.PostForm.Get("descripcion")),
		Metodo: r.PostForm.Get("metodo"), Endpoint: strings.TrimSpace(r.PostForm.Get("endpoint")),
		Operacion: strings.TrimSpace(r.PostForm.Get("operacion")), FormaRetorno: r.PostForm.Get("forma_retorno"),
	}
	if strings.HasPrefix(r.URL.Path, "/servicios/") {
		act, err := s.repo.Servicio(r.Context(), id(r))
		if err != nil {
			fallar(w, r, "/fuentes", s.mensaje(err))
			return
		}
		sv.ID, sv.FuenteID, sv.Estado = act.ID, act.FuenteID, act.Estado
	} else {
		sv.FuenteID, sv.Estado = id(r), "BORRADOR"
	}
	var err error
	if sv.CuotaPorMinuto, err = entero(r.PostForm.Get("cuota_por_minuto")); err == nil {
		if sv.PlazoMs, err = entero(r.PostForm.Get("plazo_ms")); err == nil {
			var c *int
			if c, err = entero(r.PostForm.Get("cuerpo_max_bytes")); err == nil && c != nil {
				v := int64(*c)
				sv.CuerpoMaxBytes = &v
			}
		}
	}
	if err == nil && (sv.Nombre == "" || sv.Endpoint == "" || sv.Operacion == "") {
		err = &ErrCatalogo{Mensaje: "Nombre, ruta y operación son obligatorios."}
	}
	if err == nil {
		err = s.repo.GuardarServicio(r.Context(), &sv)
	}
	if err != nil {
		d := s.base(r.Context(), "Servicio")
		d.Nuevo, d.Servicio, d.Error = sv.ID == 0, sv, s.mensaje(err)
		d.Fuente, _ = s.repo.Fuente(r.Context(), sv.FuenteID)
		if sv.ID != 0 {
			d.Parametros, _ = s.repo.Parametros(r.Context(), sv.ID)
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.pintar(w, r, "servicio", d)
		return
	}
	volver(w, r, fmt.Sprintf("/servicios/%d", sv.ID), "Servicio guardado.")
}

func (s *Servidor) estadoServicio(w http.ResponseWriter, r *http.Request) {
	estado := r.PostFormValue("estado")
	ruta := fmt.Sprintf("/servicios/%d", id(r))
	if estado != "PUBLICADO" && estado != "BORRADOR" {
		fallar(w, r, ruta, "Estado inválido.")
		return
	}
	if err := s.repo.EstadoServicio(r.Context(), id(r), estado); err != nil {
		fallar(w, r, ruta, s.mensaje(err))
		return
	}
	volver(w, r, ruta, "Estado: "+estado+".")
}

func (s *Servidor) eliminarServicio(w http.ResponseWriter, r *http.Request) {
	sv, err := s.repo.Servicio(r.Context(), id(r))
	if err != nil {
		fallar(w, r, "/fuentes", s.mensaje(err))
		return
	}
	if err := s.repo.EliminarServicio(r.Context(), sv.ID); err != nil {
		volver(w, r, fmt.Sprintf("/servicios/%d", sv.ID), s.mensaje(err))
		return
	}
	volver(w, r, fmt.Sprintf("/fuentes/%d", sv.FuenteID), "Servicio eliminado.")
}

// ---------- parámetros ----------

func (s *Servidor) guardarParametro(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f := r.PostForm
	p := Parametro{Origen: f.Get("origen"), NombreOrigen: strings.TrimSpace(f.Get("nombre_origen")),
		NombreDestino: strings.TrimSpace(f.Get("nombre_destino")), Destino: f.Get("destino"), TipoDato: f.Get("tipo_dato"),
		Obligatorio: f.Get("obligatorio") == "on"}
	if o, err := strconv.Atoi(f.Get("orden")); err == nil {
		p.Orden = o
	}
	if v := f.Get("valor_defecto"); v != "" {
		p.ValorDefecto = &v
	}
	if p.Origen == "BODY" {
		p.NombreOrigen = "" // A44: el parámetro de cuerpo no tiene nombre de origen
	}
	if p.Origen == "CONSTANTE" && p.NombreOrigen == "" {
		p.NombreOrigen = p.NombreDestino // §6: convención para constantes
	}
	if strings.HasPrefix(r.URL.Path, "/parametros/") {
		p.ID = id(r)
		p.ServicioID, _ = strconv.ParseInt(f.Get("servicio"), 10, 64)
	} else {
		p.ServicioID = id(r)
	}
	ruta := fmt.Sprintf("/servicios/%d", p.ServicioID)
	if p.NombreDestino == "" {
		fallar(w, r, ruta, "El nombre de destino es obligatorio.")
		return
	}
	if err := s.repo.GuardarParametro(r.Context(), &p); err != nil {
		fallar(w, r, ruta, s.mensaje(err))
		return
	}
	volver(w, r, ruta, "Parámetro guardado.")
}

func (s *Servidor) eliminarParametro(w http.ResponseWriter, r *http.Request) {
	ruta := "/servicios/" + r.PostFormValue("servicio")
	if err := s.repo.EliminarParametro(r.Context(), id(r)); err != nil {
		fallar(w, r, ruta, s.mensaje(err))
		return
	}
	volver(w, r, ruta, "Parámetro eliminado.")
}
