# Mission Control migrations

Goose SQL files, named `NNNNN_what_it_does.sql`, each with `-- +goose Up` and `-- +goose Down`.
Only the `catalog`, `content`, `admin`, `ops`, `finance` and `vault` schemas belong here, plus the versioned views the store reads (`catalog_public`, `content_public`). Run with `go run ./cmd/migrate up|down|status`.
The first migrations arrive in step S2 (database foundation).
