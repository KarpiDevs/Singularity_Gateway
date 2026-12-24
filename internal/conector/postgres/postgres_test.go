package postgres

import (
	"strconv"

	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"singularity/internal/abm"
	"syscall"
	"testing"

	"singularity/internal/contrato"
)

func TestTraducirSQLState(t *testing.T) {
	c := errors.New("x")
	if e := traducirSQLState("P0001", "  Saldo insuficiente ", c); e.Estado != 400 || e.Detalles != "Saldo insuficiente" {
		t.Errorf("P0001: %+v", e)
	}
	if e := traducirSQLState("23505", "duplicate key value violates unique constraint \"pk\"", c); e.Estado != 502 || e.Detalles != "" {
		t.Errorf("otro: %+v", e)
	}
	if e := traducirSQLState("57014", "canceling statement", c); e.Codigo != contrato.TiempoAgotado {
		t.Errorf("57014: %+v", e)
	}
	if e := traducirSQLState("23505", "x", c); e.ConexionPerdida {
		t.Errorf("23505 no es pérdida de conexión: %+v", e)
	}
	// R16: sesión terminada por el servidor o excepción de conexión.
	for _, cod := range []string{"57P01", "57P02", "57P03", "08006", "08003"} {
		e := traducirSQLState(cod, "terminating connection", c)
		if e.Estado != 502 || e.Codigo != contrato.FalloServicio || e.Detalles != "" || !e.ConexionPerdida {
			t.Errorf("%s: %+v", cod, e)
		}
	}
}

// R16 fuera de un PgError: el canal se cae con la conexión ya tomada.
func TestTraducirConexionPerdida(t *testing.T) {
	c := &Conector{}
	casos := map[error]bool{
		io.ErrUnexpectedEOF:                               true,
		fmt.Errorf("leer: %w", io.EOF):                    true,
		&net.OpError{Op: "read", Err: syscall.ECONNRESET}: true,
		errors.New("otra cosa"):                           false,
		context.DeadlineExceeded:                          false,
	}
	for err, perdida := range casos {
		e := c.TraducirError(err)
		if e.ConexionPerdida != perdida {
			t.Errorf("%v: %+v", err, e)
		}
		if perdida && (e.Estado != 502 || e.Codigo != contrato.FalloServicio) {
			t.Errorf("%v: debe seguir en 502 FALLO_SERVICIO: %+v", err, e)
		}
	}
}

func TestSentenciaSinConcatenarValores(t *testing.T) {
	c := &Conector{cfg: &config{}}
	c.cfg.Retorno.SalidaCodigo, c.cfg.Retorno.SalidaCabeceras, c.cfg.Retorno.SalidaRespuesta = "codigo_http", "cabeceras", "respuesta"
	sql, vals, err := c.sentencia("fuente.f", FormaTerna, []contrato.Parametro{
		{NombreDestino: "p_a", Destino: contrato.DestinoParamDB, Valor: contrato.Cadena("'); DROP TABLE x; --")},
		{NombreDestino: "p_b", Destino: contrato.DestinoParamDB, Valor: contrato.Decimal("1.50")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if sql != "SELECT codigo_http, cabeceras::text, respuesta::text FROM fuente.f(p_a => $1, p_b => $2)" || vals[1] != "1.50" {
		t.Errorf("%s %v", sql, vals)
	}
	for _, malo := range [][2]string{{"fuente.f; drop", "p"}, {"a.b.c", "p"}, {"fuente.f", "p => 1); --"}} {
		if _, _, err := c.sentencia(malo[0], FormaTerna, []contrato.Parametro{{NombreDestino: malo[1], Destino: contrato.DestinoParamDB, Valor: contrato.Cadena("v")}}); err == nil {
			t.Errorf("aceptado: %v", malo)
		}
	}
}

func TestValidarServicio(t *testing.T) {
	c := &Conector{}
	if err := c.ValidarServicio(contrato.ServicioDeclarado{Operacion: "fuente.f", FormaRetorno: FormaJSONClob}); err != nil {
		t.Error(err)
	}
	for _, s := range []contrato.ServicioDeclarado{
		{Operacion: "fuente.f", FormaRetorno: "OBJETO"},
		{Operacion: "fuente.f", FormaRetorno: FormaTerna, Wildcard: true},
		{Operacion: "fuente.f", FormaRetorno: FormaTerna, Parametros: []contrato.ParametroDeclarado{{NombreDestino: "a", Destino: contrato.DestinoHeader}}},
	} {
		if err := c.ValidarServicio(s); err == nil {
			t.Errorf("aceptado: %+v", s)
		}
	}
}

// Los defectos que muestra el ABM deben ser los que aplica este conector.
func TestDefectosCoincidenConABM(t *testing.T) {
	if d := abm.DefectosDe(Tipo); d["pool.max_abiertas"] != strconv.Itoa(DefectoMaxAbiertas) {
		t.Errorf("ABM muestra max_abiertas = %q; el conector aplica %d", d["pool.max_abiertas"], DefectoMaxAbiertas)
	}
}
