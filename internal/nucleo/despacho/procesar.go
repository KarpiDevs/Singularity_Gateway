package despacho

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"singularity/internal/contrato"
	"singularity/internal/nucleo/auth"
	"singularity/internal/nucleo/ciclo"
	"singularity/internal/nucleo/cuotas"
	"singularity/internal/nucleo/envelope"
	"singularity/internal/nucleo/errores"
	"singularity/internal/nucleo/extraccion"
	"singularity/internal/nucleo/fuentes"
	"singularity/internal/nucleo/peticion"
	obs "singularity/internal/observabilidad"
)

// Observador recibe los hechos que alimentan métricas (fase 8). Todos los
// métodos deben ser baratos: corren en el camino caliente.
type Observador interface {
	CuotaRechazada(serviceID int64, alcance string)
	ViolacionContrato(serviceID int64, tipo string)
	Reintentos(fuenteID int64, intentos int, exito bool)
}

type observadorNulo struct{}

func (observadorNulo) CuotaRechazada(int64, string)    {}
func (observadorNulo) ViolacionContrato(int64, string) {}
func (observadorNulo) Reintentos(int64, int, bool)     {}

// Pipeline es el procesamiento de una petición enrutada (§3.1, pasos 3–11).
type Pipeline struct {
	Validador    *auth.Validador
	Cuotas       *cuotas.Limitador
	Vigente      func() *ciclo.Generacion
	RespuestaMax int64 // A42 §4: 32 MB
	Log          *slog.Logger
	Observador   Observador
}

// Procesar implementa Etapa.
func (pl *Pipeline) Procesar(w http.ResponseWriter, r *http.Request, p *peticion.Contexto, res Resuelta) {
	obsv := pl.Observador
	if obsv == nil {
		obsv = observadorNulo{}
	}
	srv := res.Servicio

	// Paso 3: autenticación local (A10, A25) y autorización por grant (A11).
	id, e := pl.Validador.Autenticar(r)
	if e != nil {
		Fallar(w, p, e)
		return
	}
	cli, grant, e := auth.Autorizar(res.Gen.Snapshot, srv, id)
	if cli != nil {
		p.ConsumidorID, p.ConsumidorNombre = cli.ID, cli.Nombre
	}
	if e != nil {
		Fallar(w, p, e)
		return
	}
	p.TokenSub, p.TieneTokenSub = id.Sub, id.TieneSub

	// Paso 4: cuota después de autorizar y antes del conector (A34). La del
	// par reemplaza a la del servicio.
	cuota, alcance := srv.CuotaPorMinuto, "servicio"
	if grant.CuotaPorMinuto > 0 {
		cuota, alcance = grant.CuotaPorMinuto, "par"
	}
	if ok, tras := pl.Cuotas.Permitir(cli.ID, srv.ID, cuota); !ok {
		obsv.CuotaRechazada(srv.ID, alcance)
		FallarConReintento(w, p, contrato.ErrCuotaExcedida(), tras)
		return
	}

	// Paso 7: parámetros, antes de tomar conexión (A40). El límite de cuerpo
	// efectivo del servicio acota la lectura.
	ext, err := extraccion.Extraer(srv, extraccion.Entrada{Peticion: r, Variables: res.Variables, Contexto: p, CuerpoMax: srv.CuerpoMaxBytes})
	p.ParamsDescartados = ext.Descartados
	if err != nil {
		if errors.Is(err, extraccion.ErrCuerpoExcedido) {
			errores.Escribir413(w)
			return
		}
		Fallar(w, p, contrato.ComoErrorGateway(err))
		return
	}

	sol := contrato.Solicitud{
		Operacion:    srv.Operacion,
		FormaRetorno: srv.FormaRetorno,
		Parametros:   ext.Parametros,
		Original: contrato.PeticionOriginal{
			Metodo: r.Method, PathRemanente: res.Remanente, Consulta: r.URL.RawQuery, Cabeceras: r.Header,
		},
	}
	if !ext.CuerpoConsumido {
		sol.Original.Cuerpo = r.Body // A15: el flujo intacto para el passthrough
	}

	// Pasos 8–10: delegación con el plazo del servicio propagado hasta el
	// driver (Bloque D). El grabador recibe las marcas del conector (A28).
	ctx, cancelar := context.WithTimeout(r.Context(), srv.Plazo)
	defer cancelar()
	p.Deadline, _ = ctx.Deadline()
	p.Grabador = contrato.NuevoGrabador()
	p.Operacion = srv.Operacion
	ctx = contrato.ConGrabador(ctx, p.Grabador)

	inst, conj, e := pl.tomar(res.Gen, srv.Fuente.ID)
	if e != nil {
		Fallar(w, p, e)
		return
	}
	p.IntervinoConector = true
	env, err := inst.Conector.Ejecutar(ctx, sol)
	inst.Soltar()
	conj.RegistrarResultado(srv.Fuente.ID, err)
	if d := p.Grabador.Descomponer(0); d.Intentos > 0 {
		obsv.Reintentos(srv.Fuente.ID, d.Intentos, err == nil)
	}
	if err != nil {
		eg := contrato.ComoErrorGateway(err)
		pl.errorRuntime(r.Context(), p, srv.Operacion, eg)
		Fallar(w, p, eg)
		return
	}

	// Paso 11: validación del envelope en el núcleo (A18).
	v := envelope.Validar(env, srv.Passthrough, pl.RespuestaMax)
	com := obs.Comunes{RequestID: p.RequestID, TraceID: p.TraceID, SpanID: p.SpanID,
		ServiceID: obs.ID(p.ServiceID), FuenteID: obs.ID(p.FuenteID), VersionSnapshot: p.VersionSnapshot}
	if len(v.Descartadas) > 0 {
		obsv.ViolacionContrato(srv.ID, "cabecera_filtrada")
		// Un único evento por petición, solo nombres: un valor como el de
		// Set-Cookie puede ser una credencial (A32).
		obs.Evento(r.Context(), pl.Log, slog.LevelWarn, obs.EvCabecerasDescartadas, "cabeceras de la fuente descartadas", com,
			slog.String("operacion", srv.Operacion), slog.Any("nombres", v.Descartadas))
	}
	if v.Violacion != "" {
		obsv.ViolacionContrato(srv.ID, v.Violacion)
		obs.Evento(r.Context(), pl.Log, slog.LevelError, obs.EvViolacionContrato, "la fuente incumplió el contrato del envelope", com,
			slog.String("operacion", srv.Operacion), slog.String("tipo", v.Violacion),
			slog.Int("codigo_declarado", v.CodigoDeclarado), slog.Int("codigo_emitido", v.Error.Estado))
	}
	if v.Sustituida {
		obs.Evento(r.Context(), pl.Log, slog.LevelWarn, obs.EvRespuestaUpstreamSustituida, "cuerpo 5xx de passthrough sustituido", com,
			slog.Int("codigo_upstream", v.CodigoUpstream), slog.String("cuerpo_original", obs.Truncar(string(v.CuerpoOriginal))))
	}
	if v.Error != nil {
		if !v.Sustituida && v.Violacion == "" {
			pl.errorRuntime(r.Context(), p, srv.Operacion, v.Error)
		}
		Fallar(w, p, v.Error)
		return
	}

	h := w.Header()
	for k, vs := range v.Cabeceras {
		// A13: ante colisión prevalece la cabecera del gateway.
		if _, delGateway := h[k]; delGateway {
			continue
		}
		h[k] = vs
	}
	h.Set("Content-Length", strconv.Itoa(len(v.Cuerpo)))
	w.WriteHeader(v.Estado)
	_, _ = w.Write(v.Cuerpo) // cuerpo opaco, sin reserializar (A5)
}

// tomar obtiene la instancia de la fuente. Si la instancia fue retirada entre
// la lectura de la generación y la toma (recarga u operación por fuente), se
// intenta una vez contra la generación vigente.
func (pl *Pipeline) tomar(g *ciclo.Generacion, fuenteID int64) (*fuentes.Instancia, *fuentes.Conjunto, *contrato.ErrorGateway) {
	for intento := 0; intento < 2; intento++ {
		inst, err := g.Fuentes.Tomar(fuenteID)
		if err == nil {
			return inst, g.Fuentes, nil
		}
		if !errors.Is(err, fuentes.ErrRetirada) {
			return nil, nil, contrato.ComoErrorGateway(err)
		}
		if pl.Vigente != nil {
			g = pl.Vigente()
		}
	}
	return nil, nil, contrato.ErrFuenteNoDisponible(errors.New("instancia retirada durante la recarga"))
}

// errorRuntime registra el detalle nativo en el log y solo en el log (A5,
// A26). Un FALLO_INTERNO es defecto del gateway: ERROR.
func (pl *Pipeline) errorRuntime(ctx context.Context, p *peticion.Contexto, operacion string, e *contrato.ErrorGateway) {
	nivel := slog.LevelWarn
	if e.Codigo == contrato.FalloInterno {
		nivel = slog.LevelError
	}
	mensaje := ""
	if e.Causa != nil {
		mensaje = obs.Truncar(e.Causa.Error())
	}
	obs.Evento(ctx, pl.Log, nivel, obs.EvErrorRuntime, "error del runtime",
		obs.Comunes{RequestID: p.RequestID, TraceID: p.TraceID, SpanID: p.SpanID, ServiceID: obs.ID(p.ServiceID),
			FuenteID: obs.ID(p.FuenteID), VersionSnapshot: p.VersionSnapshot},
		slog.String("operacion", operacion), slog.String("codigo", string(e.Codigo)),
		slog.String("codigo_nativo", e.CodigoNativo), slog.String("mensaje_nativo", mensaje))
}
