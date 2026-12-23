\set ON_ERROR_STOP on
BEGIN;
SET LOCAL ROLE workshop_owner;
SELECT pg_advisory_xact_lock(55432001);
CREATE TABLE IF NOT EXISTS schema_migrations(version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
SELECT NOT EXISTS(SELECT FROM schema_migrations WHERE version=1) AS pending \gset
\if :pending
\ir migrations/001_initial.sql
INSERT INTO schema_migrations(version) VALUES(1);
\endif
SELECT NOT EXISTS(SELECT FROM schema_migrations WHERE version=2) AS pending \gset
\if :pending
\ir migrations/002_indexes.sql
INSERT INTO schema_migrations(version) VALUES(2);
\endif
COMMIT;
