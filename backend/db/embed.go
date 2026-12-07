// Package db holds the SQL migrations, embedded so the deployed binary
// can migrate the database without any files on disk.
package db

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS
