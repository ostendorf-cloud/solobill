-- Copyright 2026 Simon Ostendorf
-- SPDX-License-Identifier: Elastic-2.0

-- Table grants of the application role for
-- 20261204100000_create_mailbox_settings.sql (issue #46). See
-- 20261113160002_base.sql for how these files are applied.
--
-- mailbox_settings is created and replaced as a whole through an upsert
-- (INSERT, then UPDATE). DELETE is granted on purpose: a tenant that
-- disconnects its mailbox must be able to remove the stored credentials,
-- not only overwrite them.
GRANT SELECT, INSERT, UPDATE, DELETE ON mailbox_settings TO solobill_app;
