package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// VersionFormato identifica el formato del archivo. Un binario que no lo
// reconoce descarta el archivo en lugar de interpretarlo mal (A43 §1).
const VersionFormato = 1

// Encabezado del archivo persistido (A43 §1).
type Encabezado struct {
	VersionFormato  int       `json:"version_formato"`
	VersionCatalogo int64     `json:"version_catalogo"`
	VersionSnapshot int64     `json:"version_snapshot"`
	GeneradoEn      time.Time `json:"generado_en"` // reloj de pared: «cuándo»
	Hash            string    `json:"hash"`        // sha256 del cuerpo, hex
}

type archivo struct {
	Encabezado Encabezado      `json:"encabezado"`
	Cuerpo     json.RawMessage `json:"cuerpo"`
}

// Persistir escribe el catálogo del snapshot aceptado de forma atómica:
// archivo temporal en el mismo directorio y renombrado (A43 §2). El
// catálogo conserva las referencias a secretos sin resolver: el snapshot
// nunca contiene valores resueltos (A22, A43).
func Persistir(ruta string, s *Snapshot, ahora time.Time) error {
	cuerpo, err := json.Marshal(s.Catalogo)
	if err != nil {
		return fmt.Errorf("serializar snapshot: %w", err)
	}
	suma := sha256.Sum256(cuerpo)
	a := archivo{
		Encabezado: Encabezado{
			VersionFormato: VersionFormato, VersionCatalogo: s.VersionCatalogo, VersionSnapshot: s.Version,
			GeneradoEn: ahora.UTC(), Hash: hex.EncodeToString(suma[:]),
		},
		Cuerpo: cuerpo,
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	dir := filepath.Dir(ruta)
	tmp, err := os.CreateTemp(dir, ".snapshot-*.tmp")
	if err != nil {
		return fmt.Errorf("crear temporal: %w", err)
	}
	nombreTmp := tmp.Name()
	defer os.Remove(nombreTmp) // no-op si el renombrado tuvo éxito
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return fmt.Errorf("escribir temporal: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sincronizar temporal: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(nombreTmp, 0o600); err != nil {
		return err
	}
	if err := os.Rename(nombreTmp, ruta); err != nil {
		return fmt.Errorf("renombrar: %w", err)
	}
	// El renombrado es durable recién cuando se sincroniza el directorio.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

// Motivos de descarte del archivo (A43 §3).
var (
	ErrFormatoDesconocido = errors.New("formato de snapshot no reconocido")
	ErrResumenInvalido    = errors.New("el resumen del snapshot no coincide: archivo truncado o alterado")
	ErrAntiguo            = errors.New("el snapshot persistido supera la antigüedad máxima")
)

// Leido es un snapshot recuperado de disco.
type Leido struct {
	Encabezado Encabezado
	Catalogo   *Catalogo
	Antiguedad time.Duration
	// ExcedeAntiguedad indica que se aceptó por anulación operativa (A43 §3).
	ExcedeAntiguedad bool
}

// Leer recupera el archivo y lo verifica: formato, resumen y antigüedad.
// Con ignorarAntiguedad (anulación operativa explícita) un archivo antiguo
// se acepta y queda marcado. No construye el snapshot: eso lo hace
// Construir, que además revalida.
func Leer(ruta string, antiguedadMax time.Duration, ignorarAntiguedad bool, ahora time.Time) (*Leido, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	var a archivo
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		// Un archivo truncado no parsea: se descarta, no se interpreta en parte.
		return nil, fmt.Errorf("%w: %v", ErrResumenInvalido, err)
	}
	if a.Encabezado.VersionFormato != VersionFormato {
		return nil, fmt.Errorf("%w: %d", ErrFormatoDesconocido, a.Encabezado.VersionFormato)
	}
	suma := sha256.Sum256(a.Cuerpo)
	if hex.EncodeToString(suma[:]) != a.Encabezado.Hash {
		return nil, ErrResumenInvalido
	}
	var cat Catalogo
	if err := json.Unmarshal(a.Cuerpo, &cat); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrResumenInvalido, err)
	}
	l := &Leido{Encabezado: a.Encabezado, Catalogo: &cat, Antiguedad: ahora.Sub(a.Encabezado.GeneradoEn)}
	if l.Antiguedad > antiguedadMax {
		if !ignorarAntiguedad {
			return nil, fmt.Errorf("%w: %s > %s", ErrAntiguo, l.Antiguedad.Round(time.Second), antiguedadMax)
		}
		l.ExcedeAntiguedad = true
	}
	return l, nil
}
