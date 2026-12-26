-- SPDX-License-Identifier: Elastic-2.0
--
-- The figures of Anlage AVEÜR that a close stores beside those of Anlage EÜR.

-- +goose Up
-- Both are NULL for a close from before this migration. Its figures cannot be added later.
ALTER TABLE year_closings
    ADD COLUMN asset_schedule bytea,
    ADD COLUMN asset_schedule_sha256 bytea,
    ADD CONSTRAINT year_closings_asset_schedule CHECK (
        num_nulls(asset_schedule, asset_schedule_sha256) IN (0, 2)
        AND (asset_schedule IS NULL OR asset_schedule_sha256 = sha256(asset_schedule)));

-- +goose Down
-- The stored figures of a close are never deleted, so this refuses instead of losing them.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM year_closings WHERE asset_schedule IS NOT NULL) THEN
        RAISE EXCEPTION 'closes with an asset schedule exist, the schema cannot go back';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE year_closings
    DROP CONSTRAINT year_closings_asset_schedule,
    DROP COLUMN asset_schedule,
    DROP COLUMN asset_schedule_sha256;
