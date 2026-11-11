// Package db embeds this repo's migrations. Mission Control owns the catalog,
// content, admin, ops, finance and vault schemas and never migrates the
// store's commerce or analytics schemas.
package db

import "embed"

// Migrations holds migrations/*.sql, run by cmd/migrate.
//
//go:embed migrations
var Migrations embed.FS

// VersionTable is goose's bookkeeping table for this repo. Both apps share
// one database, so each keeps its own table, inside a schema its migrator owns.
const VersionTable = "ops.mc_goose_db_version"
