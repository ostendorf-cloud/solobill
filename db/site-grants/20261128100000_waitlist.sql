-- Copyright 2026 Simon Ostendorf
-- SPDX-License-Identifier: Elastic-2.0

-- Table grants of the waitlist role of cmd/site-api, on the site's own
-- database only. The role is created by the deployment, NOSUPERUSER
-- NOBYPASSRLS, and gets nothing on the app database: the app's tables
-- carry no grant for it, which
-- internal/siteapi/pgstore's integration test proves.
--
-- One file per migration, named after its version, applied in file name
-- order. internal/siteapi/pgstore's integration test replaces the role name
-- solobill_site with its own test role.
--
-- The optin store reads, inserts, updates and deletes rows of
-- waitlist_entries and does nothing else.

GRANT USAGE ON SCHEMA public TO solobill_site;
GRANT SELECT, INSERT, UPDATE, DELETE ON waitlist_entries TO solobill_site;
