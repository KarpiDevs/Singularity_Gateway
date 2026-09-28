// Package migraciones embebe los scripts SQL versionados del esquema de
// configuración y de las semillas por entorno (A44 §3).
package migraciones

import "embed"

// Archivos contiene esquema/*.sql y semillas/<entorno>/*.sql.
//
//go:embed esquema/*.sql semillas
var Archivos embed.FS
