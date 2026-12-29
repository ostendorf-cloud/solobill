-- SPDX-License-Identifier: Elastic-2.0
--
-- What the shared accounts need of the schema of solobill. The accounts themselves are in the schema
-- accounts_go, which the library accounts-go migrates. public.users stays the person every record
-- names.

-- +goose Up
-- Locks every business of a person in the order of the ids and returns those that would lose their
-- last owner with this person. A change of who owns a business locks the same rows, so the answer
-- holds until the transaction ends. An owner whose account is deleted does not count.
-- +goose StatementBegin
CREATE FUNCTION solobill_lock_sole_ownerships(p_user uuid)
    RETURNS TABLE (business_id uuid)
    LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$
BEGIN
    PERFORM b.id FROM public.businesses b
    WHERE b.id IN (SELECT m.business_id FROM public.memberships m WHERE m.user_id = p_user AND m.removed_at IS NULL)
    ORDER BY b.id
    FOR NO KEY UPDATE;
    -- A new statement sees what others committed while this one waited.
    RETURN QUERY
    SELECT m.business_id FROM public.memberships m
    WHERE m.user_id = p_user AND m.role = 'owner' AND m.removed_at IS NULL
        AND NOT EXISTS (
            SELECT FROM public.memberships o
            WHERE o.business_id = m.business_id AND o.user_id <> p_user AND o.role = 'owner' AND o.removed_at IS NULL
                AND NOT EXISTS (SELECT FROM accounts_go.account_deletions d WHERE d.account_id = o.user_id))
    ORDER BY m.business_id;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION solobill_lock_sole_ownerships(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION solobill_lock_sole_ownerships(uuid) TO solobill_app;

-- The cleanup of a deleted account removes the identities of the sign-in before accounts-go.
GRANT DELETE ON user_identities TO solobill_app;

-- +goose Down
REVOKE DELETE ON user_identities FROM solobill_app;
DROP FUNCTION solobill_lock_sole_ownerships(uuid);
