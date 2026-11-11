-- Read by sqlc only, never run. Migrations cannot create schemas (the bootstrap
-- script does), so sqlc needs them declared before it reads the migrations.
CREATE SCHEMA catalog;
CREATE SCHEMA catalog_public;
CREATE SCHEMA content;
CREATE SCHEMA content_public;
CREATE SCHEMA admin;
CREATE SCHEMA ops;
CREATE SCHEMA finance;
CREATE SCHEMA vault;
