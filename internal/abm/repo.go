package abm

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Fuente es una fila de sing_fuentes_servicios.
type Fuente struct {
	ID          int64
	Nombre      string
	Descripcion string
	Tipo        string
	Estado      string
	Detalles    json.RawMessage
	Servicios   int // cantidad (solo en listados)
	Publicados  int
}

// Servicio es una fila de sing_servicios.
type Servicio struct {
	ID             int64
	FuenteID       int64
	Nombre         string
	Descripcion    string
	Metodo         string
	Endpoint       string
	Operacion      string
	FormaRetorno   string
	Estado         string
	CuotaPorMinuto *int
	PlazoMs        *int
	CuerpoMaxBytes *int64
}

// Parametro es una fila de sing_servicios_parametros.
type Parametro struct {
	ID            int64
	ServicioID    int64
	Orden         int
	Origen        string
	NombreOrigen  string
	NombreDestino string
	Destino       string
	TipoDato      string
	Obligatorio   bool
	ValorDefecto  *string
}

// Repo escribe el catálogo. Toda escritura incrementa sing_catalogo_version
// en la misma transacción, para que las réplicas la tomen en el próximo
// sondeo (A43 §5) —o de inmediato con la recarga forzada del gateway—.
type Repo struct{ pool *pgxpool.Pool }

// NuevoRepo crea el repositorio sobre un pool abierto.
func NuevoRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

// ErrCatalogo es un rechazo de la base (restricción o trigger, A44 §2) con
// un mensaje presentable a quien administra.
type ErrCatalogo struct{ Mensaje string }

func (e *ErrCatalogo) Error() string { return e.Mensaje }

func traducir(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23505":
			return &ErrCatalogo{Mensaje: "Ya existe un registro con esos datos (" + pe.ConstraintName + "). " + pistaUnica(pe.ConstraintName)}
		case "23503":
			return &ErrCatalogo{Mensaje: "No se puede: hay registros que dependen de este."}
		case "23514", "22001", "23502":
			if m, ok := restricciones[pe.ConstraintName]; ok {
				return &ErrCatalogo{Mensaje: m}
			}
			return &ErrCatalogo{Mensaje: pe.Message}
		}
	}
	return err
}

// restricciones traduce los CHECK del esquema (0001_tablas.sql) a mensajes
// para quien administra. Los triggers ya devuelven texto legible.
var restricciones = map[string]string{
	"ck_param_contexto":                        "Un parámetro CONTEXTO debe usar un nombre del vocabulario: consumidor.id, consumidor.nombre, peticion.id, peticion.ip, peticion.instante o token.sub (A35).",
	"ck_param_nombre_origen":                   "Solo el parámetro BODY va sin nombre de origen; todos los demás lo necesitan.",
	"ck_param_constante":                       "Una CONSTANTE declara su valor en «valor por defecto».",
	"ck_param_cuerpo_json":                     "El parámetro BODY debe ser de tipo JSON (A40).",
	"sing_servicios_plazo_ms_check":            "El plazo debe estar entre 1 y 60 000 ms.",
	"sing_servicios_endpoint_check":            "La ruta pública debe empezar con /.",
	"sing_servicios_cuota_por_minuto_check":    "La cuota debe ser mayor que cero.",
	"sing_fuentes_servicios_tipo_fuente_check": "El tipo de fuente debe ser un identificador en minúsculas.",
}

func pistaUnica(restriccion string) string {
	switch restriccion {
	case "uq_servicio_ruta":
		return "Ya hay un servicio con el mismo método y la misma ruta (cambiar el nombre de una variable no cambia la ruta)."
	case "uq_param_destino":
		return "Dos parámetros no pueden ir al mismo destino."
	case "uq_param_origen":
		return "El servicio ya tiene un parámetro con ese origen y nombre."
	}
	return ""
}

// escribir ejecuta f en una transacción e incrementa la versión (A44 §3).
func (r *Repo) escribir(ctx context.Context, f func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := f(tx); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE sing_catalogo_version SET version = version + 1`)
		return err
	})
	return traducir(err)
}

// Version devuelve la versión vigente del catálogo.
func (r *Repo) Version(ctx context.Context) (int64, error) {
	var v int64
	err := r.pool.QueryRow(ctx, `SELECT version FROM sing_catalogo_version WHERE id = 1`).Scan(&v)
	return v, err
}

// ---------- fuentes ----------

// Fuentes lista las fuentes con la cantidad de servicios.
func (r *Repo) Fuentes(ctx context.Context) ([]Fuente, error) {
	filas, err := r.pool.Query(ctx, `
		SELECT f.id_fuente, f.nombre, coalesce(f.descripcion, ''), f.tipo_fuente, f.estado,
		       count(s.id_servicio), count(s.id_servicio) FILTER (WHERE s.estado = 'PUBLICADO')
		FROM sing_fuentes_servicios f LEFT JOIN sing_servicios s USING (id_fuente)
		GROUP BY f.id_fuente ORDER BY f.nombre`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(f pgx.CollectableRow) (Fuente, error) {
		var x Fuente
		err := f.Scan(&x.ID, &x.Nombre, &x.Descripcion, &x.Tipo, &x.Estado, &x.Servicios, &x.Publicados)
		return x, err
	})
}

// Fuente devuelve una fuente.
func (r *Repo) Fuente(ctx context.Context, id int64) (Fuente, error) {
	var x Fuente
	var det string
	err := r.pool.QueryRow(ctx, `SELECT id_fuente, nombre, coalesce(descripcion, ''), tipo_fuente, estado, detalles_conexion::text
		FROM sing_fuentes_servicios WHERE id_fuente = $1`, id).Scan(&x.ID, &x.Nombre, &x.Descripcion, &x.Tipo, &x.Estado, &det)
	x.Detalles = json.RawMessage(det)
	return x, err
}

// GuardarFuente crea (ID 0) o actualiza una fuente. El estado no se toca acá.
func (r *Repo) GuardarFuente(ctx context.Context, f *Fuente) error {
	return r.escribir(ctx, func(tx pgx.Tx) error {
		if f.ID == 0 {
			return tx.QueryRow(ctx, `INSERT INTO sing_fuentes_servicios (nombre, descripcion, tipo_fuente, detalles_conexion)
				VALUES ($1, nullif($2, ''), $3, $4::json) RETURNING id_fuente`, f.Nombre, f.Descripcion, f.Tipo, string(f.Detalles)).Scan(&f.ID)
		}
		_, err := tx.Exec(ctx, `UPDATE sing_fuentes_servicios SET nombre = $2, descripcion = nullif($3, ''), detalles_conexion = $4::json
			WHERE id_fuente = $1`, f.ID, f.Nombre, f.Descripcion, string(f.Detalles))
		return err
	})
}

// PublicarFuente pone la fuente en PUBLICADO.
func (r *Repo) PublicarFuente(ctx context.Context, id int64) error {
	return r.escribir(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE sing_fuentes_servicios SET estado = 'PUBLICADO' WHERE id_fuente = $1`, id)
		return err
	})
}

// ErrConfirmacion: la lista confirmada no coincide con los servicios
// publicados vigentes (A36, condición 1).
var ErrConfirmacion = &ErrCatalogo{Mensaje: "La lista de servicios cambió desde que se mostró la confirmación. Revisala y confirmá de nuevo."}

// DespublicarFuente despublica la fuente y, en cascada, sus servicios
// publicados, en una única transacción (A36). confirmados es la lista que
// quien administra vio y confirmó; si no coincide con la vigente —por
// ejemplo, porque otro publicó un servicio entretanto— se rechaza.
func (r *Repo) DespublicarFuente(ctx context.Context, id int64, confirmados []int64) error {
	return r.escribir(ctx, func(tx pgx.Tx) error {
		filas, err := tx.Query(ctx, `SELECT id_servicio FROM sing_servicios WHERE id_fuente = $1 AND estado = 'PUBLICADO'
			ORDER BY id_servicio FOR UPDATE`, id)
		if err != nil {
			return err
		}
		vigentes, err := pgx.CollectRows(filas, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		c := slices.Clone(confirmados)
		slices.Sort(c)
		if !slices.Equal(vigentes, c) {
			return ErrConfirmacion
		}
		if _, err := tx.Exec(ctx, `UPDATE sing_servicios SET estado = 'BORRADOR' WHERE id_fuente = $1 AND estado = 'PUBLICADO'`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE sing_fuentes_servicios SET estado = 'BORRADOR' WHERE id_fuente = $1`, id)
		return err
	})
}

// EliminarFuente borra una fuente sin servicios.
func (r *Repo) EliminarFuente(ctx context.Context, id int64) error {
	return r.escribir(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM sing_fuentes_servicios WHERE id_fuente = $1`, id)
		return err
	})
}

// ---------- servicios ----------

const columnasServicio = `id_servicio, id_fuente, nombre, coalesce(descripcion, ''), metodo, endpoint, operacion,
	coalesce(forma_retorno, ''), estado, cuota_por_minuto, plazo_ms, cuerpo_max_bytes`

func escanearServicio(f pgx.CollectableRow) (Servicio, error) {
	var s Servicio
	err := f.Scan(&s.ID, &s.FuenteID, &s.Nombre, &s.Descripcion, &s.Metodo, &s.Endpoint, &s.Operacion,
		&s.FormaRetorno, &s.Estado, &s.CuotaPorMinuto, &s.PlazoMs, &s.CuerpoMaxBytes)
	return s, err
}

// Servicios lista los servicios de una fuente.
func (r *Repo) Servicios(ctx context.Context, fuenteID int64) ([]Servicio, error) {
	filas, err := r.pool.Query(ctx, `SELECT `+columnasServicio+` FROM sing_servicios WHERE id_fuente = $1 ORDER BY endpoint, metodo`, fuenteID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, escanearServicio)
}

// Servicio devuelve un servicio.
func (r *Repo) Servicio(ctx context.Context, id int64) (Servicio, error) {
	filas, err := r.pool.Query(ctx, `SELECT `+columnasServicio+` FROM sing_servicios WHERE id_servicio = $1`, id)
	if err != nil {
		return Servicio{}, err
	}
	return pgx.CollectExactlyOneRow(filas, escanearServicio)
}

// GuardarServicio crea (ID 0) o actualiza un servicio. El patrón
// normalizado lo deriva el trigger.
func (r *Repo) GuardarServicio(ctx context.Context, s *Servicio) error {
	return r.escribir(ctx, func(tx pgx.Tx) error {
		if s.ID == 0 {
			return tx.QueryRow(ctx, `INSERT INTO sing_servicios (id_fuente, nombre, descripcion, metodo, endpoint, patron_normalizado,
					operacion, forma_retorno, cuota_por_minuto, plazo_ms, cuerpo_max_bytes)
				VALUES ($1, $2, nullif($3, ''), $4, $5, '', $6, nullif($7, ''), $8, $9, $10) RETURNING id_servicio`,
				s.FuenteID, s.Nombre, s.Descripcion, s.Metodo, s.Endpoint, s.Operacion, s.FormaRetorno,
				s.CuotaPorMinuto, s.PlazoMs, s.CuerpoMaxBytes).Scan(&s.ID)
		}
		_, err := tx.Exec(ctx, `UPDATE sing_servicios SET nombre = $2, descripcion = nullif($3, ''), metodo = $4, endpoint = $5,
				operacion = $6, forma_retorno = nullif($7, ''), cuota_por_minuto = $8, plazo_ms = $9, cuerpo_max_bytes = $10
			WHERE id_servicio = $1`,
			s.ID, s.Nombre, s.Descripcion, s.Metodo, s.Endpoint, s.Operacion, s.FormaRetorno, s.CuotaPorMinuto, s.PlazoMs, s.CuerpoMaxBytes)
		return err
	})
}

// EstadoServicio publica o despublica un servicio. Publicar sobre una
// fuente no publicada lo rechaza el trigger (§6).
func (r *Repo) EstadoServicio(ctx context.Context, id int64, estado string) error {
	return r.escribir(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE sing_servicios SET estado = $2 WHERE id_servicio = $1`, id, estado)
		return err
	})
}

// EliminarServicio borra un servicio en BORRADOR (y sus parámetros y grants).
func (r *Repo) EliminarServicio(ctx context.Context, id int64) error {
	return r.escribir(ctx, func(tx pgx.Tx) error {
		t, err := tx.Exec(ctx, `DELETE FROM sing_servicios WHERE id_servicio = $1 AND estado = 'BORRADOR'`, id)
		if err == nil && t.RowsAffected() == 0 {
			return &ErrCatalogo{Mensaje: "Solo se elimina un servicio en BORRADOR: despublicalo primero."}
		}
		return err
	})
}

// ---------- parámetros ----------

// Parametros lista los parámetros de un servicio en orden declarado.
func (r *Repo) Parametros(ctx context.Context, servicioID int64) ([]Parametro, error) {
	filas, err := r.pool.Query(ctx, `SELECT id_parametro, id_servicio, orden, origen_parametro, coalesce(nombre_origen, ''),
		nombre_destino, destino_parametro, tipo_dato, obligatorio, valor_defecto
		FROM sing_servicios_parametros WHERE id_servicio = $1 ORDER BY orden, id_parametro`, servicioID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(f pgx.CollectableRow) (Parametro, error) {
		var p Parametro
		err := f.Scan(&p.ID, &p.ServicioID, &p.Orden, &p.Origen, &p.NombreOrigen, &p.NombreDestino, &p.Destino, &p.TipoDato, &p.Obligatorio, &p.ValorDefecto)
		return p, err
	})
}

// GuardarParametro crea (ID 0) o actualiza un parámetro.
func (r *Repo) GuardarParametro(ctx context.Context, p *Parametro) error {
	return r.escribir(ctx, func(tx pgx.Tx) error {
		if p.ID == 0 {
			return tx.QueryRow(ctx, `INSERT INTO sing_servicios_parametros (id_servicio, orden, origen_parametro, nombre_origen,
					nombre_destino, destino_parametro, tipo_dato, obligatorio, valor_defecto)
				VALUES ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8, $9) RETURNING id_parametro`,
				p.ServicioID, p.Orden, p.Origen, p.NombreOrigen, p.NombreDestino, p.Destino, p.TipoDato, p.Obligatorio, p.ValorDefecto).Scan(&p.ID)
		}
		_, err := tx.Exec(ctx, `UPDATE sing_servicios_parametros SET orden = $2, origen_parametro = $3, nombre_origen = nullif($4, ''),
				nombre_destino = $5, destino_parametro = $6, tipo_dato = $7, obligatorio = $8, valor_defecto = $9
			WHERE id_parametro = $1`,
			p.ID, p.Orden, p.Origen, p.NombreOrigen, p.NombreDestino, p.Destino, p.TipoDato, p.Obligatorio, p.ValorDefecto)
		return err
	})
}

// EliminarParametro borra un parámetro.
func (r *Repo) EliminarParametro(ctx context.Context, id int64) error {
	return r.escribir(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM sing_servicios_parametros WHERE id_parametro = $1`, id)
		return err
	})
}
