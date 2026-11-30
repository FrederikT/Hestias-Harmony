package migrations

import "embed"

// Files embeds versioned SQL migration files for PostgreSQL 18.
//
//go:embed *.sql
var Files embed.FS
