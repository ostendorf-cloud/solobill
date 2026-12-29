-- SPDX-License-Identifier: Elastic-2.0
--
-- What `solobill serve` may do with the shared accounts, from docs/serve.sql of accounts-go. It runs
-- after every migration, because a new version of the library can bring new tables.
GRANT USAGE ON SCHEMA accounts_go TO solobill_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON
    accounts_go.invitations, accounts_go.invitation_flows, accounts_go.invitation_acceptances,
    accounts_go.email_sign_ins, accounts_go.accounts, accounts_go.sessions, accounts_go.totp_enrollments,
    accounts_go.totp_recovery_codes, accounts_go.totp_challenges,
    accounts_go.passkey_credentials, accounts_go.account_mail_tokens,
    accounts_go.api_keys, accounts_go.deletion_challenges,
    accounts_go.credential_authorizations, accounts_go.oidc_returns
    TO solobill_app;
GRANT SELECT, INSERT, DELETE ON accounts_go.passkey_ceremonies,
    accounts_go.oidc_identities, accounts_go.oidc_attempts TO solobill_app;
GRANT SELECT, INSERT, UPDATE ON accounts_go.account_deletions,
    accounts_go.account_profiles TO solobill_app;
GRANT SELECT, INSERT ON accounts_go.oidc_identity_emails TO solobill_app;
GRANT SELECT, UPDATE, DELETE ON accounts_go.microsoft_identity_imports TO solobill_app;
GRANT SELECT, DELETE ON accounts_go.apple_refresh_tokens TO solobill_app;
