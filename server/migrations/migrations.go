// Package migrations holds the schema migrations of the server, applied in
// order by database.Migrate (ADR 0017).
package migrations

import "embed"

// FS holds every migration of this directory, built into the binary.
//
//go:embed *.sql
var FS embed.FS
