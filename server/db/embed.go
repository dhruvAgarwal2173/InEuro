// Package db holds the SQL migrations, embedded so the migrate binary is self-contained.
package db

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS
