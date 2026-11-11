-- +goose Up
-- Foundation for Mission Control's schemas: who may use them, what new tables
-- grant by default, and the shared updated_at trigger function.
-- Roles, schemas and extensions come from infra/neon-bootstrap.sql.

GRANT USAGE ON SCHEMA catalog, catalog_public, content, content_public, admin, ops, finance, vault TO mc_api, backup_reader;
GRANT USAGE ON SCHEMA catalog_public, content_public TO store_api;
-- store_api and order_owner only call functions in catalog, they have no table rights.
GRANT USAGE ON SCHEMA catalog TO store_api, stock_owner, order_owner;
-- Needed so the stock functions can be owned by stock_owner.
GRANT CREATE ON SCHEMA catalog TO stock_owner;
-- Only vault.store_secrets is readable by the store.
GRANT USAGE ON SCHEMA vault TO store_api;

ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator IN SCHEMA catalog, content, admin, ops, finance, vault
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO mc_api;
ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator IN SCHEMA catalog, content, admin, ops, finance, vault
  GRANT USAGE, SELECT ON SEQUENCES TO mc_api;
ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator GRANT SELECT ON TABLES TO backup_reader;
ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator GRANT SELECT ON SEQUENCES TO backup_reader;
ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;

-- Goose creates its table before migration 1, so the defaults above do not cover it.
GRANT SELECT ON ops.mc_goose_db_version TO backup_reader;
-- pg_dump also reads the id sequence behind it.
-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format('GRANT SELECT ON SEQUENCE %s TO backup_reader',
                   pg_get_serial_sequence('ops.mc_goose_db_version', 'id'));
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION ops.touch_updated_at() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  NEW.updated_at = pg_catalog.now();
  RETURN NEW;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION ops.touch_updated_at() FROM PUBLIC;

-- +goose Down
DROP FUNCTION ops.touch_updated_at();
REVOKE SELECT ON ops.mc_goose_db_version FROM backup_reader;
-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format('REVOKE SELECT ON SEQUENCE %s FROM backup_reader',
                   pg_get_serial_sequence('ops.mc_goose_db_version', 'id'));
END
$$;
-- +goose StatementEnd

ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator GRANT EXECUTE ON FUNCTIONS TO PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator REVOKE SELECT ON SEQUENCES FROM backup_reader;
ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator REVOKE SELECT ON TABLES FROM backup_reader;
ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator IN SCHEMA catalog, content, admin, ops, finance, vault
  REVOKE USAGE, SELECT ON SEQUENCES FROM mc_api;
ALTER DEFAULT PRIVILEGES FOR ROLE mc_migrator IN SCHEMA catalog, content, admin, ops, finance, vault
  REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM mc_api;

REVOKE USAGE ON SCHEMA vault FROM store_api;
REVOKE CREATE ON SCHEMA catalog FROM stock_owner;
REVOKE USAGE ON SCHEMA catalog FROM store_api, stock_owner, order_owner;
REVOKE USAGE ON SCHEMA catalog_public, content_public FROM store_api;
REVOKE USAGE ON SCHEMA catalog, catalog_public, content, content_public, admin, ops, finance, vault FROM mc_api, backup_reader;
