package contrato

import (
	"context"
	"errors"
	"fmt"
	"go/build"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// A8: el contrato depende solo de la biblioteca estándar. Una dependencia
// agregada por descuido invalidaría en silencio la prueba de extensibilidad.
func TestSoloBibliotecaEstandar(t *testing.T) {
	entradas, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, e := range entradas {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			ruta, _ := strconv.Unquote(imp.Path.Value)
			pkg, err := build.Default.Import(ruta, ".", build.FindOnly)
			if err != nil || !pkg.Goroot {
				t.Errorf("%s importa %q, que no es de la biblioteca estándar", e.Name(), ruta)
			}
		}
	}
}

type conectorNulo struct{}

func (conectorNulo) Inicializar(context.Context, DescriptorFuente) (NivelVerificacion, error) {
	return NivelBase, nil
}
func (conectorNulo) Ejecutar(context.Context, Solicitud) (Envelope, error) { return Envelope{}, nil }
func (conectorNulo) TraducirError(err error) *ErrorGateway                 { return ErrFalloInterno(err) }
func (conectorNulo) Liberar(context.Context) error                         { return nil }

func debeEntrarEnPanico(t *testing.T, nombre string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: se esperaba pánico", nombre)
		}
	}()
	f()
}

var corrida int

func TestRegistro(t *testing.T) {
	// El registro es global: nombres únicos por corrida para admitir -count.
	corrida++
	a, b := fmt.Sprintf("prueba_a%d", corrida), fmt.Sprintf("prueba_b%d", corrida)
	fab := func() Conector { return conectorNulo{} }
	Registrar(b, fab)
	Registrar(a, fab)

	debeEntrarEnPanico(t, "duplicado", func() { Registrar(a, fab) })
	debeEntrarEnPanico(t, "tipo vacío", func() { Registrar("", fab) })
	debeEntrarEnPanico(t, "fábrica nula", func() { Registrar("prueba_c", nil) })

	if _, err := Nuevo(a); err != nil {
		t.Errorf("tipo registrado: %v", err)
	}
	_, err := Nuevo("no_registrado")
	var noReg ErrTipoNoRegistrado
	if !errors.As(err, &noReg) || noReg.Tipo != "no_registrado" {
		t.Errorf("tipo no registrado: err = %v", err)
	}
	tipos := TiposRegistrados()
	if !slices.IsSorted(tipos) {
		t.Errorf("TiposRegistrados no está ordenado: %v", tipos)
	}
	if !slices.Contains(tipos, a) || !slices.Contains(tipos, b) {
		t.Errorf("faltan tipos: %v", tipos)
	}
}

func TestGrabadorDescomposicion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NuevoGrabador()
		inicio := time.Now()
		time.Sleep(1 * time.Millisecond) // gateway propio antes del conector
		g.MarcarPreConexion()
		time.Sleep(3 * time.Millisecond) // adquisición
		g.MarcarPostConexion()
		time.Sleep(1 * time.Millisecond) // enlace de parámetros: gateway propio
		g.MarcarPreRuntime()
		time.Sleep(20 * time.Millisecond) // runtime
		g.MarcarPostRuntime()
		time.Sleep(2 * time.Millisecond) // materialización: gateway propio
		g.InformarModo("direct")
		g.InformarIntentos(1)

		d := g.Descomponer(time.Since(inicio))
		if d.Total != 27*time.Millisecond {
			t.Errorf("total = %v", d.Total)
		}
		if !d.HuboAdquisicion || d.Adquisicion != 3*time.Millisecond {
			t.Errorf("adquisición = %v (%v)", d.Adquisicion, d.HuboAdquisicion)
		}
		if !d.HuboRuntime || d.Runtime != 20*time.Millisecond {
			t.Errorf("runtime = %v (%v)", d.Runtime, d.HuboRuntime)
		}
		if d.GatewayPropio != 4*time.Millisecond {
			t.Errorf("gateway propio = %v, quiero 4ms (1+1+2)", d.GatewayPropio)
		}
		if d.ModoInvocacion != "direct" || d.Intentos != 1 {
			t.Errorf("modo/intentos = %q/%d", d.ModoInvocacion, d.Intentos)
		}
	})
}

// A28: una solicitud rechazada por saturación cierra la adquisición y no
// genera runtime, aunque el conector hubiera marcado por error.
func TestGrabadorSaturacionSinRuntime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NuevoGrabador()
		g.MarcarPreConexion()
		time.Sleep(time.Millisecond)
		g.MarcarRechazoConexion()
		g.MarcarPreRuntime()
		g.MarcarPostRuntime()
		d := g.Descomponer(2 * time.Millisecond)
		if d.HuboRuntime {
			t.Error("un rechazo por saturación no debe registrar runtime")
		}
		if !d.HuboAdquisicion || !d.AdquisicionRechazada || d.Adquisicion != time.Millisecond {
			t.Errorf("adquisición = %+v", d)
		}
	})
}

func TestGrabadorNoNegativo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NuevoGrabador()
		g.MarcarPreRuntime()
		time.Sleep(10 * time.Millisecond)
		g.MarcarPostRuntime()
		// Un total menor que el runtime (medición inconsistente) no produce
		// un gateway propio negativo.
		d := g.Descomponer(5 * time.Millisecond)
		if d.GatewayPropio < 0 || d.Runtime < 0 || d.Adquisicion < 0 {
			t.Errorf("segmento negativo: %+v", d)
		}
		// Marcas fuera de orden anulan el segmento.
		g2 := NuevoGrabador()
		g2.MarcarPostConexion()
		time.Sleep(time.Millisecond)
		g2.MarcarPreConexion()
		if d2 := g2.Descomponer(time.Millisecond); d2.HuboAdquisicion || d2.Adquisicion != 0 {
			t.Errorf("marcas fuera de orden: %+v", d2)
		}
		if d3 := g.Descomponer(-time.Second); d3.Total != 0 || d3.GatewayPropio != 0 {
			t.Errorf("total negativo: %+v", d3)
		}
	})
}

func TestGrabadorInerteSinContexto(t *testing.T) {
	g := GrabadorDe(context.Background())
	if g != nil {
		t.Fatal("sin grabador en el contexto debe devolver nil")
	}
	// Ninguno de estos debe entrar en pánico.
	g.MarcarPreConexion()
	g.MarcarPostConexion()
	g.MarcarRechazoConexion()
	g.MarcarPreRuntime()
	g.MarcarPostRuntime()
	g.InformarModo("x")
	g.InformarIntentos(2)
	g.InformarProfundidadCola(3)
	d := g.Descomponer(time.Second)
	if d.HuboRuntime || d.HuboAdquisicion || d.GatewayPropio != time.Second {
		t.Errorf("grabador inerte: %+v", d)
	}

	g2 := NuevoGrabador()
	if GrabadorDe(ConGrabador(context.Background(), g2)) != g2 {
		t.Error("ConGrabador/GrabadorDe no transportan el grabador")
	}
}

func TestErroresVocabularioYEstados(t *testing.T) {
	casos := []struct {
		e      *ErrorGateway
		codigo CodigoError
		estado int
	}{
		{ErrRutaInexistente(), RutaInexistente, http.StatusNotFound},
		{ErrNoAutenticado(nil), NoAutenticado, http.StatusUnauthorized},
		{ErrSinPermiso(nil), SinPermiso, http.StatusForbidden},
		{ErrCuotaExcedida(), CuotaExcedida, http.StatusTooManyRequests},
		{ErrParametroInvalido("cedula", nil), ParametroInvalido, http.StatusBadRequest},
		{ErrFalloServicioAplicacion("saldo insuficiente", "ORA-20001", nil), FalloServicio, http.StatusBadRequest},
		{ErrFalloServicio("ORA-00942", nil), FalloServicio, http.StatusBadGateway},
		{ErrEnvelopeNoConforme(nil), EnvelopeNoConforme, http.StatusBadGateway},
		{ErrFuenteNoDisponible(nil), FuenteNoDisponible, http.StatusServiceUnavailable},
		{ErrSaturacion(nil), Saturacion, http.StatusServiceUnavailable},
		{ErrTiempoAgotado(nil), TiempoAgotado, http.StatusGatewayTimeout},
		{ErrFalloInterno(nil), FalloInterno, http.StatusInternalServerError},
	}
	vistos := map[CodigoError]bool{}
	for _, c := range casos {
		if c.e.Codigo != c.codigo || c.e.Estado != c.estado {
			t.Errorf("%s: codigo/estado = %s/%d", c.codigo, c.e.Codigo, c.e.Estado)
		}
		if c.e.Codigo.Mensaje() == "" {
			t.Errorf("%s sin mensaje genérico", c.codigo)
		}
		vistos[c.codigo] = true
	}
	for _, c := range Vocabulario() {
		if !vistos[c] {
			t.Errorf("%s no tiene constructor probado", c)
		}
	}
	if len(Vocabulario()) != 11 {
		t.Errorf("el vocabulario cerrado tiene %d códigos; A26 + A34 + A40 definen 11", len(Vocabulario()))
	}
	// Solo FALLO_INTERNO produce 500 (A16).
	for _, c := range casos {
		if c.e.Estado == 500 && c.codigo != FalloInterno {
			t.Errorf("%s produce 500", c.codigo)
		}
	}
}

func TestErrorGatewayCausa(t *testing.T) {
	nativo := errors.New("ORA-00942: table or view does not exist")
	e := ErrFalloServicio("ORA-00942", nativo)
	if !errors.Is(e, nativo) {
		t.Error("Unwrap debe exponer la causa para el log")
	}
	if e.Detalles != "" {
		t.Error("un 502 no lleva detalles al consumidor (A26)")
	}
	if got := ComoErrorGateway(e); got != e {
		t.Error("ComoErrorGateway debe devolver el mismo error")
	}
	if got := ComoErrorGateway(errors.New("sin traducir")); got.Codigo != FalloInterno {
		t.Errorf("un error sin traducir es FALLO_INTERNO, obtuve %s", got.Codigo)
	}
	if ComoErrorGateway(nil) != nil {
		t.Error("nil debe seguir siendo nil")
	}
}

func TestValorTexto(t *testing.T) {
	zona := time.FixedZone("PY", -3*3600)
	casos := []struct {
		v    Valor
		want string
	}{
		{Cadena("ñandú"), "ñandú"},
		{Entero(-9223372036854775808), "-9223372036854775808"},
		{Decimal("12345678901234567890123456789012345678"), "12345678901234567890123456789012345678"},
		{Booleano(true), "true"},
		{Fecha{Anio: 2026, Mes: time.September, Dia: 5}, "2026-09-05"},
		{FechaHora{time.Date(2026, 9, 5, 10, 30, 0, 0, zona)}, "2026-09-05T10:30:00-03:00"},
		{DocumentoJSON(`{"a":[1,2]}`), `{"a":[1,2]}`},
	}
	for _, c := range casos {
		if got := c.v.Texto(); got != c.want {
			t.Errorf("%T.Texto() = %q, quiero %q", c.v, got, c.want)
		}
	}
}
