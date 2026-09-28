// Package oracle es el conector Oracle (A6, A20, A27, A28, A39, A41). Invoca
// los procedimientos existentes tal como están, sin objetos instalados en la
// fuente, sobre godror. Todo lo específico de Oracle vive acá; el núcleo lo
// incorpora por import en blanco (A8).
package oracle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/godror/godror"
	"github.com/godror/godror/dsn"

	"singularity/internal/conector/comun"
	"singularity/internal/contrato"
)

// Tipo es tipo_fuente del conector.
const Tipo = "oracle"

func init() {
	contrato.Registrar(Tipo, func() contrato.Conector { return &Conector{} })
}

// Conector es la instancia ligada a una fuente Oracle.
type Conector struct {
	cfg      *config
	politica contrato.PoliticaFuente
	db       *sql.DB

	cola *comun.Cola // A27

	cerrar sync.Once
}

// Inicializar construye el pool y verifica la fuente en dos niveles (A20):
// con método de prueba declarado lo ejecuta (DECLARADO); si no, abre una
// sesión (BASE). El precalentamiento se acota a una conexión verificada.
func (c *Conector) Inicializar(ctx context.Context, f contrato.DescriptorFuente) (contrato.NivelVerificacion, error) {
	cfg, err := leerConfig(f.Detalles)
	c.politica = f.Defectos
	if err != nil {
		return "", err
	}
	c.cfg = cfg
	c.politica = cfg.politica(f.Defectos) // R6: disponible aunque falle la conexión
	if cfg.ModoInvocacion == ModoLegacyDispatch {
		return "", errors.New("modo legacy_dispatch pendiente de la firma del paquete core de api-helios (A41, fase 7.2)")
	}
	if cfg.ModoInvocacion != ModoDirect {
		return "", fmt.Errorf("modo_invocacion %q no admitido (A6)", cfg.ModoInvocacion)
	}

	var p dsn.ConnectionParams
	p.Username, p.Password, p.ConnectString = cfg.Conexion.Usuario, dsn.NewPassword(cfg.Conexion.Clave), cfg.Conexion.Cadena
	// A39: el pool de database/sql gobierna la ocupación (db.Stats()); sin
	// pool de sesiones de ODPI-C por debajo.
	p.StandaloneConnection = sql.NullBool{Bool: true, Valid: true}
	// Zona fija: evita la consulta de zona al conectar y que una FECHA se
	// desplace según la zona del contenedor (A40).
	p.Timezone = time.UTC
	c.db = sql.OpenDB(godror.NewConnector(p))
	c.db.SetMaxOpenConns(cfg.Pool.MaxAbiertas)
	c.db.SetMaxIdleConns(cfg.Pool.MaxOciosas)
	vida := DefectoVidaMaxima
	if cfg.Pool.VidaMaximaS > 0 {
		vida = time.Duration(cfg.Pool.VidaMaximaS) * time.Second
	}
	c.db.SetConnMaxLifetime(vida)
	c.cola = comun.NuevaCola(cfg.Pool.MaxAbiertas, c.politica.FactorCola)

	// R6: el conector aplica su tiempo máximo de verificación.
	ctx, cancelar := context.WithTimeout(ctx, c.politica.TiempoMaxVerificacion)
	defer cancelar()
	// Sin operación declarada no hay método de prueba: queda el nivel base.
	if v := cfg.Verificacion; v != nil && v.Operacion != "" {
		// El envelope del método de prueba no atraviesa A18: la conformidad
		// la comprueba el propio conector (A20).
		env, err := c.invocar(ctx, v.Operacion, v.FormaRetorno, nil)
		if err != nil {
			return contrato.NivelBase, fmt.Errorf("método de prueba %s: %w", v.Operacion, err)
		}
		if env.CodigoHTTP < 100 || env.CodigoHTTP > 599 || env.CodigoHTTP == 500 {
			return contrato.NivelBase, fmt.Errorf("método de prueba %s: envelope no conforme (código %d)", v.Operacion, env.CodigoHTTP)
		}
		return contrato.NivelDeclarado, nil
	}
	if err := c.db.PingContext(ctx); err != nil {
		return "", fmt.Errorf("sesión: %w", err)
	}
	return contrato.NivelBase, nil
}

// Politica informa la política efectiva (R6).
func (c *Conector) Politica() contrato.PoliticaFuente { return c.politica }

// Ejecutar invoca la operación con enlace por nombre y devuelve la terna
// leída de la forma nativa del procedimiento (A41).
func (c *Conector) Ejecutar(ctx context.Context, s contrato.Solicitud) (contrato.Envelope, error) {
	g := contrato.GrabadorDe(ctx)
	g.InformarModo(ModoDirect) // R4
	g.InformarIntentos(1)
	env, err := c.invocar(ctx, s.Operacion, s.FormaRetorno, s.Parametros)
	if err != nil {
		return contrato.Envelope{}, c.TraducirError(err)
	}
	return env, nil
}

func (c *Conector) invocar(ctx context.Context, op, forma string, params []contrato.Parametro) (contrato.Envelope, error) {
	if c.db == nil {
		return contrato.Envelope{}, fmt.Errorf("%w: conector sin inicializar", errConfig)
	}
	g := contrato.GrabadorDe(ctx)

	// Serialización de parámetros y armado del bloque: gateway propio (A28).
	st, err := construir(op, forma, params, c.cfg)
	if err != nil {
		if errors.Is(err, errTipoNoContemplado) {
			return contrato.Envelope{}, err
		}
		return contrato.Envelope{}, fmt.Errorf("%w: %v", errConfig, err)
	}

	// Adquisición, cola de A27 incluida.
	g.MarcarPreConexion()
	salir, err := c.cola.Entrar(g)
	if err != nil {
		g.MarcarRechazoConexion() // sin runtime (A28)
		return contrato.Envelope{}, err
	}
	defer salir()
	conn, err := c.db.Conn(ctx)
	if err != nil {
		g.MarcarRechazoConexion()
		if ctx.Err() != nil {
			return contrato.Envelope{}, ctx.Err()
		}
		return contrato.Envelope{}, fmt.Errorf("%w: %w", errAdquisicion, err)
	}
	defer conn.Close()
	g.MarcarPostConexion()

	// Preparación y enlace (gateway propio) y execute (runtime).
	stmt, err := conn.PrepareContext(ctx, st.texto)
	if err != nil {
		return contrato.Envelope{}, err
	}
	defer stmt.Close()
	g.MarcarPreRuntime()
	_, err = stmt.ExecContext(ctx, st.args...)
	g.MarcarPostRuntime()
	if err != nil {
		return contrato.Envelope{}, err
	}

	// Materialización de CLOB y lectura de la terna: gateway propio (A28).
	max := c.politica.RespuestaMaxBytes
	switch forma {
	case FormaTerna:
		if !st.codigo.Valid {
			return contrato.Envelope{}, fmt.Errorf("%w: código nulo", errEnvelopeInvalido)
		}
		crudas, _, err := leerLob(st.cabeceras, max)
		if err != nil {
			return contrato.Envelope{}, err
		}
		cab, err := comun.Cabeceras(crudas)
		if err != nil {
			return contrato.Envelope{}, err
		}
		cuerpo, _, err := leerLob(st.respuesta, max)
		if err != nil {
			return contrato.Envelope{}, err
		}
		return contrato.Envelope{CodigoHTTP: int(st.codigo.Int64), Cabeceras: cab, Respuesta: cuerpo}, nil
	default: // JSON_CLOB
		doc, hay, err := leerLob(st.documento, max)
		if err != nil {
			return contrato.Envelope{}, err
		}
		if !hay {
			return contrato.Envelope{}, fmt.Errorf("%w: documento nulo", errEnvelopeInvalido)
		}
		r := c.cfg.Retorno
		return comun.Documento(doc, comun.Claves{Codigo: r.ClaveCodigo, Cabeceras: r.ClaveCabeceras, Respuesta: r.ClaveRespuesta})
	}
}

// Liberar cierra el pool. Es idempotente (A24); el drenaje lo hizo el núcleo.
func (c *Conector) Liberar(context.Context) error {
	var err error
	c.cerrar.Do(func() {
		if c.db != nil {
			err = c.db.Close()
		}
	})
	return err
}

// Ocupacion expone db.Stats() y la cola de A27 para las métricas (A29).
func (c *Conector) Ocupacion() contrato.Ocupacion {
	if c.db == nil {
		return contrato.Ocupacion{}
	}
	st := c.db.Stats()
	cola := max(0, int(c.cola.EnCurso())-st.InUse)
	return contrato.Ocupacion{Abiertas: st.OpenConnections, EnUso: st.InUse, Ociosas: st.Idle, EnCola: cola}
}

// ValidarServicio aplica las reglas propias del tipo al construir el
// snapshot (R5): sin wildcard (A14), identificador de operación (A41), forma
// de retorno admitida, destinos PARAM_DB e identificadores de argumento.
func (c *Conector) ValidarServicio(s contrato.ServicioDeclarado) error {
	if s.Wildcard {
		return errors.New("el wildcard solo se admite en fuentes http (A14)")
	}
	if !reOperacion.MatchString(s.Operacion) {
		return fmt.Errorf("operacion %q no es un identificador PL/SQL válido (A41)", s.Operacion)
	}
	switch s.FormaRetorno {
	case FormaTerna, FormaJSONClob:
	case FormaObjeto:
		return errors.New("forma de retorno OBJETO pendiente del relevamiento de api-helios (fase 7.2)")
	default:
		return fmt.Errorf("forma_retorno %q no admitida (A41)", s.FormaRetorno)
	}
	for _, p := range s.Parametros {
		if p.Destino != contrato.DestinoParamDB {
			return fmt.Errorf("parámetro %s: destino %s; en fuentes oracle solo PARAM_DB (§6)", p.NombreDestino, p.Destino)
		}
		if !reArgumento.MatchString(p.NombreDestino) {
			return fmt.Errorf("nombre_destino %q no es un identificador PL/SQL válido", p.NombreDestino)
		}
	}
	return nil
}
