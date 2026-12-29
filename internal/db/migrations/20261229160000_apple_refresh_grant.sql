-- SPDX-License-Identifier: Elastic-2.0

-- On a fresh install accounts-go creates the table after these migrations.
-- accounts_grants.sql runs after the library on every install.
-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('accounts_go.apple_refresh_tokens') IS NOT NULL THEN
        GRANT SELECT, DELETE ON accounts_go.apple_refresh_tokens TO solobill_app;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('accounts_go.apple_refresh_tokens') IS NOT NULL THEN
        REVOKE SELECT, DELETE ON accounts_go.apple_refresh_tokens FROM solobill_app;
    END IF;
END $$;
-- +goose StatementEnd
