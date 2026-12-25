-- SPDX-License-Identifier: Elastic-2.0
--
-- For local use only: the role of the server, with a password that every checkout knows. Compose
-- runs it when it creates the volume of PostgreSQL, and the tests run it on the server they use.
-- An operator creates the role with a password of their own, see the documentation.

-- The role of `solobill serve`. It owns nothing and the row-level policies bind it.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'solobill_app') THEN
        CREATE ROLE solobill_app LOGIN PASSWORD 'solobill_app' NOSUPERUSER NOBYPASSRLS;
    END IF;
END
$$;
