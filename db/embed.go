// Package db carries the SQL that ships inside the binary.
//
// It exists as its own package because //go:embed cannot reach "../": the
// directives below must live beside the files they embed.
package db

import "embed"

// Migrations holds db/migrations/*.sql. The migration runner reads this
// directory, sorts by filename and applies each unapplied file once.
//
//go:embed migrations/*.sql
var Migrations embed.FS

// Seeds holds db/seed/*.sql: reference.sql, applied on every start, and
// demo.sql, applied only under --seed=demo.
//
//go:embed seed/*.sql
var Seeds embed.FS

// SchemaMigrationsDDL creates the migration ledger. The runner executes it
// before reading the ledger, so it is not itself a migration.
//
//go:embed schema_migrations.sql
var SchemaMigrationsDDL string

// MigrationsDir and SeedDir are the paths inside the embedded filesystems.
const (
	MigrationsDir = "migrations"
	SeedDir       = "seed"
)
