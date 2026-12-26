-- SPDX-License-Identifier: Elastic-2.0
--
-- Web push: the devices on which a person switched notifications on, and the marks that keep a
-- message about a bank connection from being sent twice.

-- +goose Up
-- A device belongs to a person, who can own several businesses, so the table has no business_id and
-- no policy, like users and web_sessions. Every query of the API names the person.
CREATE TABLE push_subscriptions (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    endpoint   text NOT NULL CHECK (endpoint ~ '^https://' AND char_length(endpoint) <= 2000),
    p256dh     text NOT NULL,
    auth       text NOT NULL,
    locale     text NOT NULL CHECK (locale IN ('de-DE', 'en-US')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, endpoint)
);
GRANT SELECT, INSERT, UPDATE, DELETE ON push_subscriptions TO solobill_app;

ALTER TABLE bank_connections
    ADD COLUMN consent_ending_notified_at timestamptz,
    ADD COLUMN consent_ended_notified_at  timestamptz,
    ADD COLUMN sync_failing_notified_at   timestamptz;

-- The sender knows no business before it looks, and row-level security shows the rows of one
-- business at a time. This function returns the ids and nothing else.
-- +goose StatementBegin
CREATE FUNCTION solobill_businesses_to_notify(p_after uuid, p_limit integer)
    RETURNS TABLE (business_id uuid)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$
    SELECT DISTINCT m.business_id
    FROM public.memberships m
    JOIN public.push_subscriptions s ON s.user_id = m.user_id
    WHERE m.role = 'owner' AND m.removed_at IS NULL AND m.business_id > p_after
        AND EXISTS (SELECT FROM public.bank_connections c
            WHERE c.business_id = m.business_id AND c.deleted_at IS NULL AND c.state <> 'pending')
    ORDER BY m.business_id
    LIMIT p_limit
    $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION solobill_businesses_to_notify(uuid, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION solobill_businesses_to_notify(uuid, integer) TO solobill_app;

-- +goose Down
-- A subscription is not a record: people switch the device on again.
DROP FUNCTION solobill_businesses_to_notify(uuid, integer);
ALTER TABLE bank_connections
    DROP COLUMN consent_ending_notified_at,
    DROP COLUMN consent_ended_notified_at,
    DROP COLUMN sync_failing_notified_at;
DROP TABLE push_subscriptions;
