# Mission Control migrations

Goose SQL files, named `NNNNN_what_it_does.sql`, each with `-- +goose Up` and `-- +goose Down`. A Down must fully reverse its Up so `up`, `reset`, `up` works.

- **Ownership:** the `mc_migrator` role owns `catalog`, `catalog_public`, `content`, `content_public`, `admin`, `ops`, `finance` and `vault`, and runs these migrations. Never touch `commerce` or `analytics` (the store's). Roles, schemas and extensions come from `norave-workspace/08-strategy/tech/infra/neon-bootstrap.sql`.
- **Roles:** `mc_api` reads and writes rows (default privileges). `store_api` reads only the `_public` views and `vault.store_secrets`, and calls the stock functions. `backup_reader` reads everything. `stock_owner` owns the `catalog` stock functions (SECURITY DEFINER).
- **Version table:** `ops.mc_goose_db_version`. Its read grant for `backup_reader` is in migration 00001.
- **Connection:** `go run ./cmd/migrate up|down|status|version|reset` reads `MIGRATION_DATABASE_URL` only (the direct URL of `mc_migrator`).
- **Views are a contract:** never edit a `_v1` view. Add a `_v2` next to it, move the store over, then drop `_v1` later (expand then contract).
- **Store snapshot:** `db/contract/store_v1.sql` is generated with `go run ./cmd/contract` (as `mc_api`). Rerun it when the store changes a table.
- **sqlc:** `sqlc generate` from `backend/`. `db/sqlc/schemas.sql` only declares schemas for sqlc and is never run.
- **Database tests:** `NORAVE_DB_TESTS=1 go test ./db` (needs `DATABASE_URL`, `MIGRATION_DATABASE_URL`, `PEER_DATABASE_URL` in `backend/.env`, and the store's migrations run). Add `NORAVE_DB_MIGRATION_CYCLE=1` for the up, down, up check, which wipes this app's tables on dev: run `go run ./cmd/seed` afterwards.
- **QA test account:** `APP_ENV=development go run ./cmd/qa-accounts <file outside any repo>` makes or refreshes `qa-owner@qa.invalid` (new password and authenticator each run, written to the file with mode 0600). It works on development and staging, which share one database, and production refuses it. Run it again to rotate, or disable and delete it from the team screen.
