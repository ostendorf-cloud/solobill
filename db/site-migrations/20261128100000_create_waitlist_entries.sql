-- Copyright 2026 Simon Ostendorf
-- SPDX-License-Identifier: Elastic-2.0

-- migrate:up

-- The waitlist of the marketing site (issue #158), kept by cmd/site-api in
-- its own database. This directory is not db/migrations: the app's schema
-- never lands here and the waitlist never lands there, so the waitlist role
-- has no grant on an app table and the app role none on this one
-- (docker/postgres/grants and db/site-grants).
--
-- govue's optin package keeps three kinds of record in one keyed table:
--   - state 1, pending: an address that asked and has not confirmed. It
--     holds the SHA-256 hash of the newest confirmation token, never the
--     token. The purge deletes it 48 hours after created_at.
--   - state 2, confirmed: an address that confirmed. It holds the consent
--     text version and the confirmation time and nothing else. An
--     unsubscribe deletes the row at once.
--   - state 3, counter: the send counter of one mailbox, keyed by a keyed
--     hash. It holds no address, only how many confirmation mails went to
--     the mailbox in the counting period and when the last one left.
--
-- key is a keyed hash (HMAC-SHA-256) of the address or of the mailbox, so
-- it is no address either. The shape check below makes each state carry
-- exactly its own columns, so a bug cannot leave an address in a counter
-- or a token hash on a confirmed row.
CREATE TABLE waitlist_entries (
    key bytea PRIMARY KEY,
    state smallint NOT NULL,
    address text NOT NULL DEFAULT '',
    language text NOT NULL DEFAULT '',
    consent_version text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    confirmed_at timestamptz,
    confirm_hash bytea,
    sends integer NOT NULL DEFAULT 0,
    last_sent_at timestamptz,
    CONSTRAINT waitlist_entries_key_length CHECK (octet_length(key) = 32),
    CONSTRAINT waitlist_entries_confirm_hash_length CHECK (confirm_hash IS NULL OR octet_length(confirm_hash) = 32),
    CONSTRAINT waitlist_entries_state_known CHECK (state IN (1, 2, 3)),
    CONSTRAINT waitlist_entries_shape CHECK (
        CASE state
            WHEN 1 THEN address <> '' AND consent_version <> '' AND confirm_hash IS NOT NULL
                AND confirmed_at IS NULL AND sends = 0 AND last_sent_at IS NULL
            WHEN 2 THEN address <> '' AND consent_version <> '' AND confirm_hash IS NULL
                AND confirmed_at IS NOT NULL AND sends = 0 AND last_sent_at IS NULL
            WHEN 3 THEN address = '' AND language = '' AND consent_version = '' AND confirm_hash IS NULL
                AND confirmed_at IS NULL AND sends >= 0
        END
    )
);

-- A confirmation link finds its row by the hash of the token. Only a
-- pending row has a hash, and two rows never share one.
CREATE UNIQUE INDEX waitlist_entries_confirm_hash_key ON waitlist_entries (confirm_hash) WHERE confirm_hash IS NOT NULL;

-- The purge reads by state and age.
CREATE INDEX waitlist_entries_purge ON waitlist_entries (state, created_at);

-- migrate:down

DROP TABLE waitlist_entries;
