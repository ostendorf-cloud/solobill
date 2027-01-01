// Generated from api/openapi.yaml by `task generate:web-client`. Do not edit.

export interface paths {
    "/v1/accounts/current/api-keys": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List your API keys
         * @description Return unrevoked keys in UUID order, including expired keys. Omit cursor for the first page.
         */
        get: operations["ListAPIKeys"];
        put?: never;
        /**
         * Create an API key
         * @description Supply a nonblank name and scope without control characters and an optional future expiry.
         *     Only a current owner can grant a scope of business-read, business-draft, business-full or quote-handover (legacy), followed by a colon and the canonical business UUID. Other scopes return 403.
         *     Supply the trusted Origin and session CSRF proof. Copy the secret once.
         */
        post: operations["CreateAPIKey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/api-keys/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Revoke an API key
         * @description Supply the trusted Origin and session CSRF proof. Only the creating account while still an owner can revoke. Ignore absent, revoked and foreign IDs.
         */
        delete: operations["RevokeAPIKey"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/profile": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read your profile
         * @description Use the full email when unnamed and render initials locally when there is no picture.
         */
        get: operations["getProfile"];
        /**
         * Set or clear your name
         * @description Supply display_name. Null clears it. Reject controls and trim outer whitespace before counting 1 to 100 code points.
         */
        put: operations["setDisplayName"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/profile/picture": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Replace your picture
         * @description Send raw JPEG, PNG or static WebP up to 5 MiB, 8192 per side and 16 million pixels. JPEG files may contain up to 32 scans. Store a centered 256 by 256 JPEG up to 256 KiB.
         */
        put: operations["putPicture"];
        post?: never;
        /**
         * Remove your picture
         * @description Clear the picture and retire its URL.
         */
        delete: operations["deletePicture"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{account_id}/pictures/{picture_version}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read a profile picture
         * @description Use this mount-relative URL with the current version. Check permission even for cached pictures. Return 404 for denied, absent or stale pictures.
         */
        get: operations["getPicture"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/sign-in-methods": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Show available sign-in methods
         * @description Ignore credentials. List usable providers by ID. Password signup requires both password and signup.
         */
        get: operations["listSignInMethods"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/sign-in-methods": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Inspect your sign-in methods
         * @description Page through linked identities in attachment order. Removal still requires fresh authentication.
         */
        get: operations["listAccountSignInMethods"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/deletion": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the deletion state
         * @description Tells before a request whether deletion needs an email link and whether a live link is waiting.
         */
        get: operations["getDeletion"];
        put?: never;
        /**
         * Request account deletion
         * @description Supply the current password or a deletion challenge and any required second factor. With mail and a confirmed address the account stays usable until the person opens the emailed link and confirms within 30 minutes. A new request replaces the link. Without mail the account is disabled at once. With mail an unconfirmed address is refused. Supply the IDs of all businesses to delete. A refusal returns deletion_refused and a reason. A 429 can also mean that the mail queue is full. Nothing is disabled then and the person can try again.
         */
        post: operations["deleteAccount"];
        /**
         * Withdraw a deletion request
         * @description Invalidate the emailed link. Repeating the call or calling it without a live link also returns 204. An accepted deletion cannot be withdrawn.
         */
        delete: operations["withdrawDeletion"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/account-deletions/preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Check a deletion link
         * @description Name the account behind the link without spending it. Needs no session. Wrong, expired, withdrawn, replaced and spent links all return 400.
         */
        post: operations["previewDeletion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/account-deletions/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Confirm account deletion
         * @description Post after an explicit click and never on page load. Disables the account behind the link, whatever session the browser holds. Unusable links return 400. After 409 the link stays valid until it expires.
         */
        post: operations["confirmDeletion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/email-confirmation": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Request address confirmation
         * @description Use only the current session address. Send an empty body.
         */
        post: operations["requestEmailConfirmation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/email-confirmations/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Confirm a mailbox
         * @description Consume a confirmation link without a session. Invalid links return 400.
         */
        post: operations["confirmEmail"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/deletion/passkeys/begin": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start a passkey assertion for deletion
         * @description Pass publicKey to navigator.credentials.get.
         */
        post: operations["beginDeletionPasskey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/deletion/passkeys/finish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Verify a passkey for deletion
         * @description Send the browser assertion JSON. Enrolled accounts need verified enrollment and current verification to skip the second factor.
         */
        post: operations["finishDeletionPasskey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/deletion/oidc/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reauthenticate for deletion
         * @description Choose a linked provider and navigate to the returned authorization URL.
         *     In direct mode the callback returns 202 with a challenge for DeleteAccount.
         *     In redirect mode the callback returns 303. POST /v1/oidc/results returns 202 with the challenge.
         */
        post: operations["startDeletionOidc"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/credential-changes/passkeys/begin": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start a passkey assertion for a credential change
         * @description Pass publicKey to navigator.credentials.get.
         */
        post: operations["beginCredentialPasskey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/credential-changes/passkeys/finish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Verify a passkey for a credential change
         * @description Send the browser assertion JSON. Enrolled accounts need verified enrollment and current verification to skip the second factor.
         */
        post: operations["finishCredentialPasskey"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/credential-changes/oidc/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reauthenticate for a credential change
         * @description Choose a linked provider and navigate to the returned authorization URL.
         *     In direct mode the callback returns 202 with a challenge for the chosen operation.
         *     In redirect mode the callback returns 303. POST /v1/oidc/results returns 202 with the challenge.
         */
        post: operations["startCredentialOidc"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/totp/recovery-codes": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Replace recovery codes
         * @description Replace all codes for an active enrollment.
         */
        post: operations["regenerateRecoveryCodes"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/oidc/unlink": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Unlink a provider identity
         * @description Keep at least one usable sign-in method. Missing or invalid tenant selectors return 400.
         */
        post: operations["unlinkOidc"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/sessions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Sign in
         * @description Enrolled accounts must complete a challenge before receiving cookies. Return 403 if password login is disabled.
         */
        post: operations["signInWithPassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/sessions/current": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the current account
         * @description Return only ID and email.
         */
        get: operations["getCurrentAccount"];
        put?: never;
        post?: never;
        /**
         * Sign out
         * @description Revoke this session and clear both cookies. A successful response is empty.
         */
        delete: operations["signOut"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Replace the password
         * @description Set or change the password and revoke every session. Success has no body.
         */
        post: operations["changePassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/sessions/complete": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Complete sign-in
         * @description Spend one proof and the challenge together. A disabled password login returns 403 even for a pending challenge.
         */
        post: operations["completeLogin"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/totp-enrollments": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start TOTP setup
         * @description Replace pending setup. Keep any active factor until confirmation.
         */
        post: operations["beginTotp"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/totp-enrollments/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Confirm TOTP setup
         * @description Spend the first step and revoke other sessions.
         */
        post: operations["confirmTotp"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/totp/disable": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Turn off TOTP
         * @description Retire the current factor.
         */
        post: operations["disableTotp"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/passkeys/registration/begin": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start passkey registration
         * @description Require a resident key and user verification. Pass publicKey to navigator.credentials.create.
         */
        post: operations["beginRegistration"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/passkeys/registration/finish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Register a passkey
         * @description Send the browser credential JSON in the same session. Duplicate IDs return 409.
         */
        post: operations["finishRegistration"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/sessions/passkeys/begin": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start discoverable sign-in
         * @description Pass publicKey to navigator.credentials.get without choosing an account.
         */
        post: operations["beginPasskeyLogin"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/sessions/passkeys/finish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Sign in with a passkey
         * @description Send the browser assertion JSON. Enrolled accounts need verified enrollment and current verification to skip the second factor.
         */
        post: operations["finishPasskeyLogin"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/passkeys": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List your passkeys
         * @description Return IDs and creation times in raw credential ID order. Omit cursor for the first page.
         */
        get: operations["listPasskeys"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/passkeys/{credentialId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Remove a passkey
         * @description Keep at least one sign-in method. Removing the last returns 409.
         */
        delete: operations["removePasskey"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/sessions/oidc/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start provider sign-in
         * @description Choose a configured provider. Navigate to the returned authorization URL.
         */
        post: operations["startOidcSignIn"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/oidc/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Link a provider to this session
         * @description Choose a configured provider. Navigate to the returned authorization URL.
         */
        post: operations["startOidcLink"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/oidc/results": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Redeem a provider result once
         * @description Send the attempt ID with the browser that started the trip. Linking and a confirmation also need the session of the start. A sign-in needs a verified email address of the provider and somebody who let the person in, else the answer is 403 or 502.
         */
        post: operations["takeOidcResult"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/oidc/{provider}/callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Receive a provider redirect
         * @description The redirect address at the provider. It answers with a redirect to `/account/return` of the web app, where `POST /v1/oidc/results` spends the result. The answers with a body are for plain HTTP on a loopback address only.
         */
        get: operations["finishOidc"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/export": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Download the own account
         * @description A ZIP file with `account.json`, which holds the id, the email address and the display name, and with `picture.jpg` when there is a profile picture. Only the signed-in person gets it, and no cache may keep it.
         */
        get: operations["exportAccount"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/me": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The signed-in person
         * @description The person of the session.
         */
        get: operations["getMe"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/current/deletion-impact": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the consequences of deletion
         * @description The businesses of the signed-in person in order of ID.
         */
        get: operations["getDeletionImpact"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List the businesses
         * @description The businesses the signed-in person belongs to.
         */
        get: operations["listBusinesses"];
        put?: never;
        /**
         * Create a business
         * @description The person becomes its owner. Only an address of SOLOBILL_ALLOWED_EMAILS may create one.
         */
        post: operations["createBusiness"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * Read a business
         * @description With the role of the person and the VAT regime of today.
         */
        get: operations["getBusiness"];
        /**
         * Change a business
         * @description Only an owner. The number format can change only in its prefix once an invoice is issued.
         */
        put: operations["updateBusiness"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/members": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the members
         * @description The people of the business.
         */
        get: operations["listMembers"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/members/{user_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The person.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                user_id: components["parameters"]["user_id"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Change a role
         * @description Only an owner. A business keeps at least one owner.
         */
        put: operations["updateMember"];
        post?: never;
        /**
         * Remove a member
         * @description Only an owner. A business keeps at least one owner.
         */
        delete: operations["removeMember"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invitations": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the open invitations
         * @description Invitations nobody has claimed or revoked.
         */
        get: operations["listInvitations"];
        put?: never;
        /**
         * Invite a person
         * @description Only an owner. No mail is sent. The person becomes a member only when they sign in at the provider with this verified email address.
         */
        post: operations["createInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invitations/{invitation_id}/revoke": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invitation.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invitation_id: components["parameters"]["invitation_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Revoke an invitation
         * @description Only an owner.
         */
        post: operations["revokeInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/vat-regime-periods": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the VAT periods
         * @description The newest entry first.
         */
        get: operations["listVatRegimePeriods"];
        put?: never;
        /**
         * Add a VAT period
         * @description Only an owner. The entry cannot be changed. Name the period it replaces to correct one.
         */
        post: operations["createVatRegimePeriod"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/number-series": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the invoice counters
         * @description One per year with a number.
         */
        get: operations["listNumberSeries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/number-series/{year}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The year of the numbers.
                 * @example 2026
                 */
                year: components["parameters"]["year"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Enter the last number used elsewhere
         * @description Only an owner, only before Solobill issued an invoice in that year, and only upward.
         */
        put: operations["setNumberSeries"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/customers": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the customers
         * @description Newest first, archived ones included.
         */
        get: operations["listCustomers"];
        put?: never;
        /**
         * Add a customer
         * @description Owners and members.
         */
        post: operations["createCustomer"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/customers/{customer_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The customer.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                customer_id: components["parameters"]["customer_id"];
            };
            cookie?: never;
        };
        /**
         * Read a customer
         * @description One customer.
         */
        get: operations["getCustomer"];
        /**
         * Change a customer
         * @description Owners and members. Issued invoices keep the old data.
         */
        put: operations["updateCustomer"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/customers/{customer_id}/archive": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The customer.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                customer_id: components["parameters"]["customer_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Archive a customer
         * @description An archived customer gets no new invoice.
         */
        post: operations["archiveCustomer"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/customers/{customer_id}/unarchive": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The customer.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                customer_id: components["parameters"]["customer_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Restore a customer
         * @description Undoes the archive.
         */
        post: operations["unarchiveCustomer"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/overview": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * Read the overview of a business
         * @description Every member, also one who may only read. What customers owe, what was paid in the calendar year of today, whether the year before is closed, and the tasks that wait for a person. Sums and counts cover everything and do not depend on the page of tasks.
         */
        get: operations["getOverview"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the invoices
         * @description Drafts and issued ones, newest first.
         */
        get: operations["listInvoices"];
        put?: never;
        /**
         * Create a draft
         * @description Owners and members. The draft takes the VAT regime of today.
         */
        post: operations["createInvoice"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/preview": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Preview the PDF of unsaved input
         * @description Owners and members. It renders the input as a draft with a watermark and saves nothing: no
         *     draft, no number, no file. The two headers hold the amounts of the same calculation.
         *     Name the saved draft in `draft_id`, so that a correction or a cancellation stays one.
         *     A person gets four previews per second, with two at once from a standstill and one running
         *     at a time. Above that the answer is 429 `rate_limited` with `Retry-After`. Input that
         *     cannot be printed yet gets 400 with the fields. A renderer that is busy or missing gets 503.
         */
        post: operations["previewInvoicePdf"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /**
         * Read an invoice
         * @description With lines and totals.
         */
        get: operations["getInvoice"];
        /**
         * Save a draft
         * @description Owners and members. It replaces the lines and takes the VAT regime of today.
         */
        put: operations["updateInvoice"];
        post?: never;
        /**
         * Delete a draft
         * @description Owners and members. An issued invoice cannot be deleted.
         */
        delete: operations["deleteInvoice"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}/issue": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Issue an invoice
         * @description Gives the draft its number and freezes it. It cannot be changed afterwards.
         */
        post: operations["issueInvoice"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}/correct": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start a correction
         * @description Owners and members. It adds a draft with everything of the newest issued document of the invoice. Issued, it replaces that one.
         */
        post: operations["correctInvoice"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}/cancel": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start a cancellation
         * @description Owners and members. It adds a draft of a correction without lines. Issued, it cancels the invoice in full, and nothing can follow it.
         */
        post: operations["cancelInvoice"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}/pdf": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /**
         * Download the PDF
         * @description An imported invoice keeps its original PDF. Solobill stores the PDF of an issued invoice when it first needs it for download or email. Later requests return the same bytes. A draft has a watermark and is not stored.
         */
        get: operations["getInvoicePdf"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}/xrechnung": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /**
         * Download the XRechnung
         * @description An invoice that was issued as XRechnung has one XML, made at the first download and returned unchanged ever after.
         */
        get: operations["getInvoiceXrechnung"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/quotes": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the quotes
         * @description Drafts and issued ones, newest first.
         */
        get: operations["listQuotes"];
        put?: never;
        /**
         * Create a draft
         * @description Owners and members can save drafts with a session. The draft takes today's VAT regime.
         *     A bearer token requires a UUID and a reason on every discount. Repeat the same key and input
         *     to get the same receipt, even after issue. Changed input returns 409 idempotency_conflict.
         *     An identical retry after deletion returns 410 quote_gone. Review requires sign-in.
         */
        post: operations["createQuote"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/quotes/preview": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Preview the PDF of unsaved input
         * @description Owners and members. It renders the input as a draft with a watermark and saves nothing: no
         *     draft, no number, no file. The two headers hold the amounts of the same calculation.
         *     Name the saved draft in `draft_id`, so that a correction or a cancellation stays one.
         *     A person gets four previews per second, with two at once from a standstill and one running
         *     at a time. Above that the answer is 429 `rate_limited` with `Retry-After`. Input that
         *     cannot be printed yet gets 400 with the fields. A renderer that is busy or missing gets 503.
         */
        post: operations["previewQuotePdf"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/quotes/{quote_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        /**
         * Read a quote
         * @description With lines, totals and the invoices made from it.
         */
        get: operations["getQuote"];
        /**
         * Save a draft
         * @description Owners and members. It replaces the lines and takes the VAT regime of today.
         */
        put: operations["updateQuote"];
        post?: never;
        /**
         * Delete a draft
         * @description Owners and members. An issued quote cannot be deleted.
         */
        delete: operations["deleteQuote"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/quotes/{quote_id}/issue": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Issue a quote
         * @description Gives the draft its number and freezes it. It cannot be changed afterwards.
         */
        post: operations["issueQuote"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/quotes/{quote_id}/pdf": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        /**
         * Download the PDF
         * @description Solobill stores the PDF of an issued quote when it first needs it for download or email. Later requests return the same bytes. A draft has a watermark and is not stored.
         */
        get: operations["getQuotePdf"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/quotes/{quote_id}/convert": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Create an invoice from a quote
         * @description Owners and members. It adds an invoice draft with the customer, lines and discounts of an issued quote. A quote can be used more than once.
         */
        post: operations["convertQuote"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/money-accounts": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the money accounts
         * @description Newest first, archived ones included.
         */
        get: operations["listMoneyAccounts"];
        put?: never;
        /**
         * Add a money account
         * @description Only an owner.
         */
        post: operations["createMoneyAccount"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/money-accounts/{money_account_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The money account.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                money_account_id: components["parameters"]["money_account_id"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Change a money account
         * @description Only an owner.
         */
        put: operations["updateMoneyAccount"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/money-accounts/{money_account_id}/archive": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The money account.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                money_account_id: components["parameters"]["money_account_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Archive a money account
         * @description Only an owner. An archived account takes no new booking, only a reversal.
         */
        post: operations["archiveMoneyAccount"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/money-accounts/{money_account_id}/unarchive": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The money account.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                money_account_id: components["parameters"]["money_account_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Restore a money account
         * @description Only an owner. Undoes the archive.
         */
        post: operations["unarchiveMoneyAccount"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}/payments": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /**
         * List the payments of an invoice
         * @description Payments, refunds and reversals of the invoice, newest first. invoice_id is any issued document of the invoice.
         */
        get: operations["listPayments"];
        put?: never;
        /**
         * Record a payment or a refund
         * @description Owners and members. It counts for the original invoice. invoice_id is any issued document of the invoice.
         */
        post: operations["recordPayment"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}/write-offs": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /**
         * List the write-offs of an invoice
         * @description Write-offs and their reversals, newest first. invoice_id is any issued document of the invoice.
         */
        get: operations["listWriteOffs"];
        put?: never;
        /**
         * Write off the rest of an invoice
         * @description Owners and members. It closes the whole open amount. No money moves, and the invoice stays unchanged.
         */
        post: operations["writeOffInvoice"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/write-offs/{write_off_id}/reverse": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The write-off.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                write_off_id: components["parameters"]["write_off_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reverse a write-off
         * @description Owners and members. A write-off can be reversed once.
         */
        post: operations["reverseWriteOff"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/other-income": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the other income
         * @description Income without an invoice and its reversals, newest first.
         */
        get: operations["listOtherIncome"];
        put?: never;
        /**
         * Record other income
         * @description Owners and members. The server computes the tax from the gross amount.
         */
        post: operations["recordOtherIncome"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bookings/{booking_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        /**
         * Read a booking
         * @description All business roles with a session can read the booking with its current receipt.
         */
        get: operations["getBooking"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bookings/{booking_id}/receipt": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Change the receipt of a booking
         * @description Owners and members with a session and a valid origin. Only active expenses and other income in open years accept changes. Null removes an income link. Files and booked figures stay unchanged.
         */
        put: operations["setBookingReceipt"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bookings/{booking_id}/reverse": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reverse a booking
         * @description Owners and members. A new booking negates a payment, a refund, other income or an expense, with the same date. A booking can be reversed once.
         */
        post: operations["reverseBooking"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/file-store": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Say whether files can be stored
         * @description Signed in people. The state of the file store, its lock and until when a file that is stored today is kept.
         */
        get: operations["getFileStore"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/money-accounts/{money_account_id}/bank-imports": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The money account.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                money_account_id: components["parameters"]["money_account_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Import a file of the bank
         * @description Owners and members. A CAMT.053 file in version 02 or 08, or the CSV export of N26, at most 5 MiB and 10,000 transactions, in euro. A transaction that is stored already is not added again. The file is kept as it came. The account must be a bank account or another account that is not cash.
         */
        post: operations["importBankFile"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-imports": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the imports
         * @description The imported files and the reads of the bank connection, the newest first, with their counts and the check of the balance.
         */
        get: operations["listBankImports"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-transactions": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the transactions of the bank
         * @description The newest imported first, which is not the order of their days. A transaction is settled when its bookings add up to its amount or when it has a mark.
         */
        get: operations["listBankTransactions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-transactions/{bank_transaction_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The transaction of the bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_transaction_id: components["parameters"]["bank_transaction_id"];
            };
            cookie?: never;
        };
        /**
         * Read a transaction
         * @description With the bookings it is matched with, reversed ones included, and at most 10 suggestions for its rest, the best first. A suggestion is computed at each call and never booked by itself.
         */
        get: operations["getBankTransaction"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-transactions/{bank_transaction_id}/mark": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The transaction of the bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_transaction_id: components["parameters"]["bank_transaction_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Mark the rest of a transaction
         * @description Owners and members. A mark says that the part without a booking is a transfer or private, or with none takes that back. It creates no booking. A transaction whose bookings cover it takes no mark but none.
         */
        post: operations["markBankTransaction"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bookings/{booking_id}/match": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Match a booking with a transaction
         * @description Owners and members. The transaction must be of the money account of the booking. A reversal, a reversed booking and a booking with a transaction are refused. It works in a closed year too, because no figure changes.
         */
        post: operations["matchBooking"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bookings/{booking_id}/unmatch": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Take the match of a booking back
         * @description Owners and members. The booking stays.
         */
        post: operations["unmatchBooking"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/receipts": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the receipts
         * @description The uploaded receipts, newest first. A receipt is booked while an active expense or other income links to it.
         */
        get: operations["listReceipts"];
        put?: never;
        /**
         * Upload a receipt
         * @description Owners and members. The file is stored as it is, locked in an object store, and can never be removed or changed. PDF, JPEG, PNG or XML, told by the content.
         */
        post: operations["uploadReceipt"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/receipts/{receipt_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The receipt.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                receipt_id: components["parameters"]["receipt_id"];
            };
            cookie?: never;
        };
        /**
         * Read a receipt
         * @description What is recorded about one receipt.
         */
        get: operations["getReceipt"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/receipts/{receipt_id}/content": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The receipt.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                receipt_id: components["parameters"]["receipt_id"];
            };
            cookie?: never;
        };
        /**
         * Download a receipt
         * @description The bytes as they were uploaded, sent only when size and hash still match, as an attachment with the detected type.
         */
        get: operations["getReceiptContent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/receipts/{receipt_id}/e-invoice": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The receipt.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                receipt_id: components["parameters"]["receipt_id"];
            };
            cookie?: never;
        };
        /**
         * Read the e-invoice of a receipt
         * @description Reads the XML of a receipt, or the one attached to its PDF, with the expense it proposes.
         */
        get: operations["getReceiptEInvoice"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/expenses": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the expenses
         * @description Expenses and their reversals, newest first.
         */
        get: operations["listExpenses"];
        put?: never;
        /**
         * Book an expense
         * @description Owners and members. The amounts are entered positive and booked negative. A reversal of the booking corrects it.
         */
        post: operations["recordExpense"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/assets": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the register of assets
         * @description Every entry, reversed ones included, newest first.
         */
        get: operations["listAssets"];
        put?: never;
        /**
         * Add an asset to the register
         * @description Owners and members. Either from the line of a purchase or with what is left of an older asset.
         */
        post: operations["createAsset"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/assets/{asset_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The entry of the register.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                asset_id: components["parameters"]["asset_id"];
            };
            cookie?: never;
        };
        /**
         * An entry with its schedule
         * @description A pool entry has the schedule of its pool. A reversed entry has none.
         */
        get: operations["getAsset"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/assets/{asset_id}/reverse": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The entry of the register.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                asset_id: components["parameters"]["asset_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reverse an entry
         * @description Owners and members. An entry with a disposal is reversed after its disposal is.
         */
        post: operations["reverseAsset"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/assets/{asset_id}/dispose": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The entry of the register.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                asset_id: components["parameters"]["asset_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Record a disposal
         * @description Owners and members. A sale, a loss or a private withdrawal. The money of a sale is booked as other income.
         */
        post: operations["disposeAsset"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/assets/{asset_id}/reverse-disposal": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The entry of the register.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                asset_id: components["parameters"]["asset_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reverse a disposal
         * @description Owners and members. A new row repeats the disposal and takes it back.
         */
        post: operations["reverseAssetDisposal"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/asset-purchases": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * Purchases without an entry
         * @description Lines of expenses with the category asset_purchase that entries do not cover, newest first.
         */
        get: operations["listAssetPurchases"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/depreciation/{year}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /**
         * The figures of a year
         * @description What the register adds to a year, per category, with the assets behind each sum.
         */
        get: operations["getDepreciation"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/payment-terms": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * Read payment terms
         * @description Members can read the choices in display order.
         */
        get: operations["getPaymentTerms"];
        /**
         * Replace payment terms
         * @description Owners submit all choices in display order with exactly one default. Omit IDs for new entries. Missing entries retire and their customer preferences clear. Invalid IDs, duplicates or invalid templates reject the whole change with invalid_request. Send expected_revision and removed_ids to protect changes that others made. If either does not match the saved choices, the answer is 409 conflict and nothing changes.
         */
        put: operations["putPaymentTerms"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/logo": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * Download the logo
         * @description The image that new documents print.
         */
        get: operations["getLogo"];
        /**
         * Set the logo
         * @description Owners. PNG or JPEG, at most 8192 pixels a side and 16000000 in total. Images larger than 2400 pixels on either side are scaled proportionally before storage. The image is stored like a receipt and never removed. Issued documents keep the logo they have.
         */
        put: operations["setLogo"];
        post?: never;
        /**
         * Take the logo off the documents
         * @description Owners. New documents have no logo. The file stays in the store.
         */
        delete: operations["deleteLogo"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/income-surplus-statement": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /**
         * The income surplus statement of a year
         * @description The amounts of the lines of the form Anlage EÜR. A closed year returns the figures stored at its close. A year without a checked form has no line numbers.
         */
        get: operations["getIncomeSurplusStatement"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/asset-schedule": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /**
         * The asset schedule of a year
         * @description The figures of the form Anlage AVEÜR by line and Kennzahl, for assets and pools. A closed year returns the figures stored at its close. A year closed before they were stored returns figures computed from the register. A year without a form has the lines with an amount, without line numbers.
         */
        get: operations["getAssetSchedule"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/entries": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /**
         * The bookings behind an amount
         * @description The booking lines behind a key of the statement, newest first. The amounts of the register come from getDepreciation, those entered by hand from listManualAmounts.
         */
        get: operations["listTaxYearEntries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/turn-of-year-entries": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /**
         * The bookings near the turn of the year
         * @description The bookings from 22 December to 10 January on both sides of the year that are neither a reversal nor reversed, newest first.
         */
        get: operations["listTurnOfYearEntries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bookings/{booking_id}/assign-tax-year": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Set the year a booking counts in
         * @description Owners and members. The year of the payment date, which marks the booking as reviewed, or the neighbor year when the booking is near the turn of the year. Both years must be open.
         */
        post: operations["assignTaxYear"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/manual-amounts": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /**
         * The amounts entered by hand
         * @description Every revision of every key, newest first. The newest revision of a key counts.
         */
        get: operations["listManualAmounts"];
        put?: never;
        /**
         * Enter an amount by hand
         * @description Owners and members. A new revision for a line that no booking holds. An amount of 0 withdraws the entry. The year must be open.
         */
        post: operations["recordManualAmount"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/closing-check": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /**
         * Check whether a year can be closed
         * @description What blocks a close, what a person should look at, and the hash of the figures a close would store.
         */
        get: operations["checkTaxYear"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/closings": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /**
         * The closes of a year
         * @description Every close with its figures and, when it was reopened, who did it, when and why. Newest first.
         */
        get: operations["listTaxYearClosings"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/close": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Close a year
         * @description Owners. Stores the figures and locks the year. The request carries the hash of the figures the person saw.
         */
        post: operations["closeTaxYear"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/reopen": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Open a closed year again
         * @description Owners, with a reason. The figures of the close stay.
         */
        post: operations["reopenTaxYear"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/export": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * Export the data for a tax audit
         * @description A ZIP with every table as CSV, an index.xml after the description standard for data handover, every stored file, document and closing, and their SHA-256 sums. One export at a time per business. A file that is missing or changed ends the connection, so the ZIP is incomplete and visibly broken.
         */
        get: operations["exportBusiness"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/data-import-template": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Download the empty tables of an import
         * @description Signed in people. A ZIP with the eight CSV tables, each with its header only.
         */
        get: operations["getDataImportTemplate"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/data-imports/pdfs/preview": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Read suggestions from original PDFs
         * @description Owners only. Submit up to 40 PDFs in order, 10 MiB each and 90 MiB total. Preview is transient. Check and commit require the same files with confirmed review JSON and matching SHA-256.
         */
        post: operations["previewPdfImport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/data-imports/pdfs/check": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Check reviewed PDFs without saving
         * @description Owners only. Submit up to 40 PDFs in order, 10 MiB each and 90 MiB total. Preview is transient. Check and commit require the same files with confirmed review JSON and matching SHA-256.
         */
        post: operations["checkPdfImport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/data-imports/pdfs/commit": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Import confirmed original PDFs
         * @description Owners only. Submit up to 40 PDFs in order, 10 MiB each and 90 MiB total. Preview is transient. Check and commit require the same files with confirmed review JSON and matching SHA-256.
         */
        post: operations["commitPdfImport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/data-imports/check": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Check a ZIP of earlier years
         * @description Owners. Applies every row and returns all problems. It stores nothing. At most 90 MiB, 2,000 entries including directories and 400 MiB unpacked, and 400 MiB of PDFs over the new invoices, counted once for each invoice. After upload, the server processes one ZIP check or import at a time.
         */
        post: operations["checkDataImport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/data-imports": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the imports
         * @description The imports that were carried out, the newest first.
         */
        get: operations["listDataImports"];
        put?: never;
        /**
         * Import a ZIP of earlier years
         * @description Owners. Checks the ZIP again and then writes everything or nothing. Imported invoices never change.
         */
        post: operations["importData"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/tax-years/{year}/filed-figures": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /**
         * The filed figures of a year beside those of Solobill
         * @description Every Kennzahl of the form and every one that was entered, with the amount of Solobill, the filed amount and the difference.
         */
        get: operations["getFiledFigures"];
        put?: never;
        /**
         * Enter the filed figures of a year
         * @description Owners and members. The figures of the income surplus statement that was filed, as a new revision. An empty list withdraws them. The year must be open.
         */
        post: operations["recordFiledFigures"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-application": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * Read the setup of the bank connection
         * @description Every role. Whether the connection is on, the redirect address to register and the application of the business. The private key is never returned.
         */
        get: operations["getBankApplication"];
        put?: never;
        /**
         * Add the application of the business
         * @description Owners. The application ID and the private key are checked with a request for a bank list, then the key is stored encrypted. A business has one application.
         */
        post: operations["addBankApplication"];
        /**
         * Remove the application
         * @description Owners. It cannot be removed while a connection uses it.
         */
        delete: operations["removeBankApplication"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/banks": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the banks of a country
         * @description Owners. The banks Enable Banking offers in the country, by name, with the kinds of account holder of each.
         */
        get: operations["listBanks"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-connections": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * List the connections
         * @description Every role. Each connection with the state and the end of its consent, its accounts and its last sync.
         */
        get: operations["listBankConnections"];
        put?: never;
        /**
         * Add a connection to a bank
         * @description Owners. The connection is pending until the bank gives its consent. A business has at most 20.
         */
        post: operations["addBankConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-connections/{bank_connection_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The connection to a bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_connection_id: components["parameters"]["bank_connection_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Remove a connection
         * @description Owners. Ends the consent at Enable Banking as far as it answers and removes the session and the accounts. Imports and transactions stay.
         */
        delete: operations["removeBankConnection"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-connections/{bank_connection_id}/authorize": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The connection to a bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_connection_id: components["parameters"]["bank_connection_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Ask the bank for consent
         * @description Owners. Starts or renews the consent and returns the address of the bank, which the browser opens. The bank sends the browser back to the redirect address.
         */
        post: operations["authorizeBankConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-connections/{bank_connection_id}/accounts": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The connection to a bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_connection_id: components["parameters"]["bank_connection_id"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Assign the accounts of a consent
         * @description Owners. Sets the money account or none for each account that is named. A money account takes one account of a bank, it is a bank account or another account that is not cash, and only accounts in euro are read. Another money account is read from the start. A sync is queued when an account gets a money account.
         */
        put: operations["assignBankAccounts"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/bank-connections/{bank_connection_id}/sync": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The connection to a bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_connection_id: components["parameters"]["bank_connection_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Read the bank now
         * @description Owners and members. Queues a sync. One that already waits or runs stays the only one. A connection is read at most 4 times in 24 hours.
         */
        post: operations["syncBankConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Return from the bank
         * @description The redirect address of the application at Enable Banking. It needs the session of the person who started the consent and redirects to the page of the business with result connected, refused or failed. With connected, the query also holds connection, the ID of the connection the consent was given for.
         */
        get: operations["finishBankConsent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/config": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Read the settings of web push
         * @description The key a browser subscribes with, or null while push is off.
         */
        get: operations["getPushConfig"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/subscriptions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Switch notifications on for a device
         * @description Stores the subscription of a browser for the signed-in person. The same endpoint of the same person updates the stored one. A person keeps the 20 newest devices.
         */
        post: operations["createPushSubscription"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/subscriptions/{subscription_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The device that takes notifications.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                subscription_id: components["parameters"]["subscription_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Switch notifications off for a device
         * @description Removes a device of the signed-in person. It also works while push is off.
         */
        delete: operations["deletePushSubscription"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/mail-settings": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /**
         * Read relay settings
         * @description Owners only. Times are UTC. History expires after 90 days.
         */
        get: operations["getMailSettings"];
        /**
         * Save relay settings
         * @description Owners only. Omit password to keep it on an unchanged relay. Use empty strings for optional reply and blind copy addresses. TLS means implicit TLS.
         */
        put: operations["putMailSettings"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/mail-settings/test": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Send a test to the saved sender
         * @description Owners only. Times are UTC. History expires after 90 days.
         */
        post: operations["testMailSettings"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/mail-templates/{kind}/{locale}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                kind: "invoice" | "quote";
                locale: "de-DE" | "en-US";
            };
            cookie?: never;
        };
        /**
         * Read a mail template
         * @description Owners only. Times are UTC. History expires after 90 days.
         */
        get: operations["getMailTemplate"];
        /**
         * Save a mail template
         * @description Owners only. Use {customer}, {number}, {amount}, {due_date} for invoices or {valid_until} for quotes.
         */
        put: operations["putMailTemplate"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/mail-templates/{kind}/{locale}/preview": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                kind: "invoice" | "quote";
                locale: "de-DE" | "en-US";
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Preview unsaved text
         * @description Owners only. Use {customer}, {number}, {amount}, {due_date} for invoices or {valid_until} for quotes.
         */
        post: operations["previewMailTemplate"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}/mail-preview": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /**
         * Compose a message
         * @description Owners and members with an issued document only. Times are UTC. History expires after 90 days.
         */
        get: operations["previewInvoiceMail"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/invoices/{invoice_id}/mail-attempts": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /**
         * Read sending history
         * @description Owners and members with an issued document only. Times are UTC. History expires after 90 days.
         */
        get: operations["listInvoiceMail"];
        put?: never;
        /**
         * Submit a message
         * @description Owners and members with an issued document only. Use a fresh UUIDv7 per send and repeat it only with identical input. Pass the latest attempt ID or null for the first send. Confirm another copy after acceptance or uncertainty. Check the relay first for unknown results. Acceptance does not prove delivery.
         */
        post: operations["sendInvoiceMail"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/quotes/{quote_id}/mail-preview": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        /**
         * Compose a message
         * @description Owners and members with an issued document only. Times are UTC. History expires after 90 days.
         */
        get: operations["previewQuoteMail"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/businesses/{business_id}/quotes/{quote_id}/mail-attempts": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        /**
         * Read sending history
         * @description Owners and members with an issued document only. Times are UTC. History expires after 90 days.
         */
        get: operations["listQuoteMail"];
        put?: never;
        /**
         * Submit a message
         * @description Owners and members with an issued document only. Use a fresh UUIDv7 per send and repeat it only with identical input. Pass the latest attempt ID or null for the first send. Confirm another copy after acceptance or uncertainty. Check the relay first for unknown results. Acceptance does not prove delivery.
         */
        post: operations["sendQuoteMail"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        MailSettings: {
            host: string;
            /** Format: int32 */
            port: number;
            /** @enum {string} */
            encryption: "starttls" | "tls";
            username: string;
            sender_name: string;
            sender: string;
            reply_to: string;
            bcc: string;
            enabled: boolean;
            configured: boolean;
        };
        MailSetup: {
            host: string;
            /** Format: int32 */
            port: number;
            /** @enum {string} */
            encryption: "starttls" | "tls";
            username: string;
            sender_name: string;
            sender: string;
            reply_to: string;
            bcc: string;
            password?: string;
        };
        MailTemplate: {
            subject: string;
            body: string;
        };
        MailPreview: {
            subject: string;
            body: string;
            recipient: string;
            bcc: string;
            attachment: string;
            configured: boolean;
        };
        MailSubmission: {
            subject: string;
            body: string;
            recipient: string;
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            expected_latest_id: string | null;
            confirm_copy: boolean;
        };
        MailResult: {
            /** @enum {string} */
            state: "sending" | "accepted" | "failed" | "unknown";
            /** @enum {string} */
            failure: "" | "dns" | "connection" | "tls" | "authentication" | "refused" | "attachment";
        };
        MailAttempt: {
            subject: string;
            body: string;
            recipient: string;
            /** @enum {string} */
            state: "sending" | "accepted" | "failed" | "unknown";
            /** @enum {string} */
            failure: "" | "dns" | "connection" | "tls" | "authentication" | "refused" | "attachment";
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            actor_id: string;
            bcc: string;
            /** Format: date-time */
            created_at: string;
            /** Format: date-time */
            expires_at: string;
            /** Format: date-time */
            completed_at: string | null;
        };
        MailHistory: {
            items: components["schemas"]["MailAttempt"][];
            next_cursor: string;
        };
        PushConfig: {
            /**
             * @description The VAPID public key in base64url. Null while push is off.
             * @example BBl2
             */
            public_key: string | null;
        };
        /** @description What the push manager of a browser hands over. */
        PushSubscriptionCreate: {
            /**
             * @description The https address of the push service.
             * @example https://push.example.com/send/abc
             */
            endpoint: string;
            keys: {
                /**
                 * @description The public key of the browser.
                 * @example BNcR
                 */
                p256dh: string;
                /**
                 * @description The authentication secret of the browser.
                 * @example tBHI
                 */
                auth: string;
            };
            /**
             * @description The language of the messages.
             * @example de-DE
             * @enum {string}
             */
            locale: "en-US" | "de-DE";
        };
        PushSubscription: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
        };
        Profile: {
            /** Format: uuid */
            account_id: string;
            email: string;
            display_name: string | null;
            /** Format: uuid */
            picture_version: string | null;
        };
        OfferedMethods: {
            /** @example true */
            password: boolean;
            /** @example true */
            passkey: boolean;
            /**
             * @example open
             * @enum {string}
             */
            signup_mode: "open" | "invitation_only" | "closed";
            /** @example false */
            signup: boolean;
            /** @example false */
            email_sign_in: boolean;
            /** @example false */
            password_reset: boolean;
            providers: components["schemas"]["SignInProvider"][];
        };
        AccountMethods: {
            /** @example true */
            password_set: boolean;
            /** @example false */
            totp_enabled: boolean;
            /**
             * Format: int64
             * @example 0
             */
            recovery_codes_remaining: number;
            identities: {
                items: components["schemas"]["LinkedIdentity"][];
                /** @example  */
                next_cursor: string;
            };
        };
        DeletionStatus: {
            /**
             * @description False when mail is off or the address is unconfirmed. Check deletion_needs_confirmed_email in Me before requesting deletion.
             * @example true
             */
            email_confirmation_required: boolean;
            /**
             * @description True while an emailed link can still confirm.
             * @example false
             */
            pending: boolean;
        };
        DeletionResult: {
            /**
             * @description The account stays usable while confirmation_pending. It is disabled once accepted.
             * @example confirmation_pending
             * @enum {string}
             */
            status: "confirmation_pending" | "accepted";
        };
        DeletionPreview: {
            /** @example reader@example.org */
            email: string;
            /**
             * Format: date-time
             * @example 2030-01-01T00:30:00Z
             */
            expires_at: string;
        };
        ConfirmEmailInput: {
            /** @example AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA */
            token: string;
        };
        DeletionImpact: {
            businesses: components["schemas"]["DeletionBusiness"][];
        };
        DeletionBusiness: {
            /** Format: uuid */
            id: string;
            name: string;
            /** @enum {string} */
            effect: "delete" | "blocked" | "leave";
        };
        /**
         * @description Use one first factor and at most one code.
         * @example {
         *       "current_password": "synthetic example"
         *     }
         */
        DeletionProof: {
            business_ids?: string[];
            challenge?: components["schemas"]["ChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        /**
         * @description Discoverable sign-in has no allowCredentials list.
         * @example {
         *       "publicKey": {
         *         "challenge": "AQID",
         *         "rpId": "example.com",
         *         "userVerification": "preferred"
         *       }
         *     }
         */
        RequestOptions: {
            /** @description WebAuthn options with binary fields encoded as unpadded base64url. */
            publicKey: {
                challenge: string;
                rpId: string;
                userVerification: string;
            };
        };
        /**
         * @description Browser assertion with a 16-byte account UUID handle.
         * @example {
         *       "id": "AQID",
         *       "rawId": "AQID",
         *       "type": "public-key",
         *       "response": {
         *         "clientDataJSON": "e30",
         *         "authenticatorData": "AQID",
         *         "signature": "AQID",
         *         "userHandle": "AAAAAAAAAAAAAAAAAAAAAA"
         *       }
         *     }
         */
        Assertion: {
            id: components["schemas"]["CredentialID"];
            rawId: components["schemas"]["CredentialID"];
            /** @enum {string} */
            type: "public-key";
            /** @description Authenticator response with unpadded base64url binary fields. */
            response: {
                clientDataJSON: string;
                authenticatorData: string;
                signature: string;
                userHandle: string;
            };
        };
        /** @description First factor accepted. Complete sign-in or submit the credential or deletion proof for the initiating session. */
        AccountChallenge: {
            challenge: components["schemas"]["ChallengeValue"];
            /**
             * Format: date-time
             * @example 2027-01-01T10:05:00Z
             */
            expires_at: string;
        };
        ProviderChoice: {
            /**
             * @description Request a fixed application landing page and redeem the result within one minute of verification.
             * @default false
             * @example true
             */
            redirect: boolean;
            /** @example google */
            provider: string;
        };
        Authorization: {
            /**
             * Format: uuid
             * @description Nonsecret UUIDv7 returned only for redirect mode. Keep in this tab until redemption.
             * @example 01942ae0-65ad-7111-8111-123456789abc
             */
            attempt_id?: string;
            /**
             * Format: uri
             * @example https://accounts.google.com/o/oauth2/v2/auth
             */
            authorization_url: string;
        };
        CredentialIntent: {
            operation: components["schemas"]["CredentialOperation"];
        };
        CredentialProvider: {
            /**
             * @description Request a fixed application landing page and redeem the result within one minute of verification.
             * @default false
             * @example true
             */
            redirect: boolean;
            operation: components["schemas"]["CredentialOperation"];
            /** @example google */
            provider: string;
        };
        CredentialProof: {
            challenge?: components["schemas"]["ChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        /** @description Single-use codes shown once on confirmation. */
        RecoveryCodes: {
            /**
             * @example [
             *       "abcde-23456-789ab-cdef0",
             *       "abcde-23456-789ab-cdef1",
             *       "abcde-23456-789ab-cdef2",
             *       "abcde-23456-789ab-cdef3",
             *       "abcde-23456-789ab-cdef4",
             *       "abcde-23456-789ab-cdef5",
             *       "abcde-23456-789ab-cdef6",
             *       "abcde-23456-789ab-cdef7",
             *       "abcde-23456-789ab-cdef8",
             *       "abcde-23456-789ab-cdef9"
             *     ]
             */
            recovery_codes: string[];
        };
        UnlinkInput: {
            /** @example google */
            provider: string;
            /**
             * @description Concrete issuer for Microsoft aliases. Required with the exact subject when unlinking an alias.
             * @example https://login.microsoftonline.com/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/v2.0
             */
            issuer?: string;
            /** @example member */
            subject: string;
            challenge?: components["schemas"]["ChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        /** @description Password login input. */
        PasswordSignIn: {
            email: components["schemas"]["Email"];
            /** @example synthetic example */
            password: string;
        };
        /** @description Public account fields. The email may be unverified. */
        Account: {
            /**
             * Format: uuid
             * @example 01942af0-2450-7011-8802-818191919191
             */
            id: string;
            /** @example reader@example.com */
            email: string;
        };
        PasswordChange: {
            challenge?: components["schemas"]["ChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
            /** @example different example */
            new_password: string;
        };
        /** @description Supply exactly one authenticator or recovery code. */
        SignInCompletion: {
            challenge: components["schemas"]["ChallengeValue"];
            totp_code?: components["schemas"]["AuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        /** @description Private setup material for the authenticator. */
        TotpProvisioning: {
            /**
             * Format: uri
             * @example otpauth://totp/Example:reader?secret=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
             */
            provisioning_uri: string;
            /**
             * Format: date-time
             * @example 2027-01-01T10:05:00Z
             */
            expires_at: string;
        };
        /** @description First proof for the pending secret. */
        TotpConfirmation: {
            totp_code: components["schemas"]["AuthenticatorCode"];
        };
        /**
         * @description Pass the decoded options to navigator.credentials.create.
         * @example {
         *       "publicKey": {
         *         "challenge": "AQID",
         *         "rp": {
         *           "id": "example.com",
         *           "name": "Example"
         *         },
         *         "user": {
         *           "id": "AAAAAAAAAAAAAAAAAAAAAA",
         *           "name": "reader@example.com",
         *           "displayName": "Reader"
         *         },
         *         "pubKeyCredParams": [
         *           {
         *             "type": "public-key",
         *             "alg": -7
         *           }
         *         ],
         *         "authenticatorSelection": {
         *           "residentKey": "required",
         *           "userVerification": "required"
         *         },
         *         "attestation": "none"
         *       }
         *     }
         */
        CreationOptions: {
            /** @description WebAuthn options with binary fields encoded as unpadded base64url. */
            publicKey: {
                challenge: string;
                rp: Record<string, never>;
                user: Record<string, never>;
                pubKeyCredParams: Record<string, never>[];
                authenticatorSelection: Record<string, never>;
                attestation: string;
            };
        };
        /**
         * @description Browser response to credential creation.
         * @example {
         *       "id": "AQID",
         *       "rawId": "AQID",
         *       "type": "public-key",
         *       "response": {
         *         "clientDataJSON": "e30",
         *         "attestationObject": "AQID",
         *         "transports": [
         *           "internal"
         *         ]
         *       }
         *     }
         */
        Attestation: {
            id: components["schemas"]["CredentialID"];
            rawId: components["schemas"]["CredentialID"];
            /** @enum {string} */
            type: "public-key";
            /** @description Authenticator response with unpadded base64url binary fields. */
            response: {
                clientDataJSON: string;
                transports?: string[];
                attestationObject: string;
            };
        };
        /** @description Public credential metadata for the current account. */
        Passkey: {
            id: components["schemas"]["CredentialID"];
            /**
             * Format: date-time
             * @example 2030-01-01T00:00:00Z
             */
            created_at: string;
        };
        /**
         * @description Unpadded base64url credential ID.
         * @example AQID
         */
        CredentialID: string;
        /** @description One page of credentials for the current account. */
        Passkeys: {
            /**
             * @description The last returned credential ID if more items remain. Empty on the final page.
             * @example AQID
             */
            next_cursor: string;
            items: components["schemas"]["Passkey"][];
        };
        ProviderLogin: {
            /**
             * @description Request a fixed application landing page and redeem the result within one minute of verification.
             * @default false
             * @example true
             */
            redirect: boolean;
            /** @example google */
            provider: string;
        };
        LinkInput: {
            /**
             * @description Request a fixed application landing page and redeem the result within one minute of verification.
             * @default false
             * @example true
             */
            redirect: boolean;
            /** @example google */
            provider: string;
            challenge?: components["schemas"]["ChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
        };
        ReturnChallenge: {
            /**
             * @example credential
             * @enum {string}
             */
            kind: "login" | "credential" | "deletion";
            operation?: components["schemas"]["CredentialOperation"];
            challenge: components["schemas"]["ChallengeValue"];
            /**
             * Format: date-time
             * @example 2026-01-01T12:05:00Z
             */
            expires_at: string;
        };
        SignInProvider: {
            /** @example work */
            id: string;
            /** @example Work */
            display_name: string;
            /**
             * @description The provider icon can be google, microsoft, apple, keycloak or oidc. Treat unknown or missing values like oidc.
             * @example keycloak
             */
            kind?: string;
        };
        LinkedIdentity: {
            provider: components["schemas"]["SignInProvider"] | null;
            /**
             * @description Concrete issuer for Microsoft aliases. Required with the exact subject when unlinking an alias.
             * @example https://login.microsoftonline.com/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/v2.0
             */
            issuer?: string;
            /**
             * @description Supply this exact value and the configured provider ID to unlink.
             * @example person
             */
            subject: string;
            /** @example person@example.com */
            email: string | null;
            /**
             * Format: date-time
             * @example 2026-01-01T00:00:00Z
             */
            linked_at: string;
            /** @example true */
            removable: boolean;
        };
        /**
         * @description Opaque proof bound to the first credential and operation.
         * @example AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
         */
        ChallengeValue: string;
        /**
         * @description Six decimal digits from an authenticator.
         * @example 123456
         */
        AuthenticatorCode: string;
        APIKeyInput: {
            challenge?: components["schemas"]["ChallengeValue"];
            /** @example synthetic example */
            current_password?: string;
            totp_code?: components["schemas"]["AuthenticatorCode"];
            /**
             * @description Ten or twenty Crockford characters after removing ASCII spaces and hyphens.
             * @example abcde-23456
             */
            recovery_code?: string;
            /** @example Reports */
            name: string;
            /**
             * @description Use business-read, business-draft, business-full or quote-handover (legacy), followed by a colon and the canonical business UUID.
             * @example business-read:0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            scope: string;
            /**
             * Format: date-time
             * @example 2031-01-01T00:00:00Z
             */
            expires_at?: string;
        };
        APIKey: {
            /** @example Reports */
            name: string;
            /**
             * @description Use business-read, business-draft, business-full or quote-handover (legacy), followed by a colon and the canonical business UUID.
             * @example business-read:0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            scope: string;
            /**
             * Format: date-time
             * @example 2031-01-01T00:00:00Z
             */
            expires_at?: string;
            /**
             * Format: uuid
             * @example 54e54171-64ac-4739-a5b1-bb88ee9a78a3
             */
            id: string;
            /**
             * Format: date-time
             * @example 2030-01-01T00:00:00Z
             */
            created_at: string;
            /**
             * Format: date-time
             * @example 2030-01-01T00:00:00Z
             */
            updated_at: string;
            /**
             * Format: date-time
             * @example 2030-01-01T00:00:00Z
             */
            last_used_at?: string;
        };
        APIKeys: {
            items: components["schemas"]["APIKey"][];
            /**
             * @description Empty on the final page.
             * @example
             */
            next_cursor: string;
        };
        APIKeyGrant: {
            key: components["schemas"]["APIKey"];
            /**
             * @description Copy once. Never log this value.
             * @example redacted
             */
            secret: string;
        };
        /**
         * @example register_passkey
         * @enum {string}
         */
        CredentialOperation: "register_passkey" | "remove_passkey" | "link_oidc" | "unlink_oidc" | "change_password" | "setup_totp" | "disable_totp" | "regenerate_codes" | "create_api_key";
        /**
         * @description At most 254 UTF-8 bytes before trimming whitespace.
         * @example reader@example.com
         */
        Email: string;
        /** @description Clients branch on code. Detail is for display. */
        AccountProblem: {
            /** @example 401 */
            status: number;
            /**
             * @example unauthorized
             * @enum {string}
             */
            code: "invalid" | "unauthorized" | "forbidden" | "fresh_authentication_required" | "missing" | "method" | "conflict" | "large" | "media" | "limited" | "internal" | "oidc_stale" | "oidc_failed" | "oidc_refused" | "deletion_refused";
            /**
             * @description Present for deletion_refused.
             * @enum {string}
             */
            reason?: "last_owner" | "email_unconfirmed" | "businesses_unconfirmed" | "businesses_changed";
            /** @example Authentication required. */
            detail: string;
        };
        /** @description An error as in RFC 9457. */
        Problem: {
            /** @example The draft has another VAT regime. */
            title: string;
            /**
             * Format: int32
             * @example 409
             */
            status: number;
            /**
             * @description The stable name of the error.
             * @example vat_regime_mismatch
             * @enum {string}
             */
            code: "invalid_request" | "unauthenticated" | "forbidden" | "not_found" | "method_not_allowed" | "conflict" | "too_large" | "rate_limited" | "unavailable" | "internal" | "vat_regime_missing" | "vat_regime_mismatch" | "draft_changed" | "idempotency_conflict" | "quote_gone" | "not_draft" | "validation_failed" | "last_owner" | "already_member" | "already_invited" | "number_series_locked" | "number_series_lower" | "number_format_locked" | "number_taken" | "archived" | "not_issued" | "not_an_e_invoice" | "invoice_canceled" | "correction_base_changed" | "already_reversed" | "refund_too_high" | "open_amount_changed" | "file_store_unavailable" | "logo_unreadable" | "logo_not_printable" | "logo_too_many_pixels" | "file_type_not_allowed" | "pool_mixed" | "asset_exists" | "asset_disposed" | "asset_limit_reached" | "year_closed" | "year_not_closable" | "figures_changed" | "bank_file_unreadable" | "bank_file_columns" | "bank_file_account" | "bank_file_currency" | "already_imported" | "already_matched" | "import_refused" | "import_unreadable" | "filed_figures_differ" | "bank_connection_off" | "bank_application_missing" | "bank_application_exists" | "bank_application_in_use" | "bank_application_rejected" | "bank_application_unreadable" | "bank_unknown" | "bank_unavailable" | "bank_rate_limited" | "bank_connection_not_active" | "bank_account_mismatch" | "bank_sync_limit" | "push_off";
            /** @example Save the draft again. */
            detail?: string;
            errors?: components["schemas"]["FieldError"][];
        };
        /** @description One field that is missing or wrong. */
        FieldError: {
            /**
             * @description The JSON path of the field.
             * @example seller.tax_number
             */
            field: string;
            /**
             * @description The stable name of the problem.
             * @example required
             * @enum {string}
             */
            code: "required" | "invalid" | "not_printable";
            /** @example required */
            detail?: string;
        };
        /** @description The signed-in person. */
        Me: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example erika@example.com */
            email: string;
            /** @example Erika Muster */
            name: string;
            /**
             * @description True for an address of SOLOBILL_ALLOWED_EMAILS.
             * @example true
             */
            can_create_businesses: boolean;
            /** @description Mail is enabled and the address still needs confirmation. */
            deletion_needs_confirmed_email: boolean;
        };
        /** @description A file that was imported, or what the bank connection fetched in one read. */
        BankImport: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            money_account_id: string;
            /**
             * @example camt053
             * @enum {string}
             */
            source: "n26_csv" | "camt053" | "enable_banking";
            /**
             * @description The name of the file. The name of the bank for what the connection fetched.
             * @example statement-2026-03.xml
             */
            file_name: string;
            /**
             * @description The account the source names. Empty when it names none.
             * @example DE89370400440532013000
             */
            account_identifier: string;
            /**
             * Format: int32
             * @example 12
             */
            added_count: number;
            /**
             * Format: int32
             * @description Transactions that were stored already.
             * @example 3
             */
            known_count: number;
            /**
             * Format: int32
             * @description Entries that are not booked or of 0.00.
             * @example 0
             */
            skipped_count: number;
            /**
             * Format: int64
             * @description The closing balance of the file. Null when it has none
             * @example 125000
             */
            closing_balance_cents: number | null;
            /**
             * Format: date
             * @example 2026-03-31
             */
            closing_date: string | null;
            /**
             * Format: int64
             * @description The opening balance of the earliest file of the account with every transaction up to the closing date. Null without a closing balance, or while no file gives an opening balance.
             * @example 125000
             */
            computed_balance_cents: number | null;
            /**
             * Format: int64
             * @description The closing balance minus the computed one. Not 0 means that transactions are missing or double.
             * @example 0
             */
            difference_cents: number | null;
            /**
             * Format: date-time
             * @example 2026-04-01T08:00:00Z
             */
            created_at: string;
        };
        /** @description One page of imports. */
        BankImportList: {
            items: components["schemas"]["BankImport"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description One line of the bank from a file or the bank connection, stored as received and never changed. */
        BankTransaction: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            import_id: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            money_account_id: string;
            /**
             * @example camt053
             * @enum {string}
             */
            source: "n26_csv" | "camt053" | "enable_banking";
            /**
             * Format: date
             * @example 2026-03-04
             */
            booking_date: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            value_date: string | null;
            /**
             * Format: int64
             * @description Below 0 for money that went out.
             * @example 11900
             */
            amount_cents: number;
            /** @example Beispiel GmbH */
            counterparty_name: string;
            /** @example DE02120300000000202051 */
            counterparty_identifier: string;
            /** @example RE-20260001 */
            purpose: string;
            /** @example  */
            bank_reference: string;
            /** @example PMNT-RCDT-ESCT */
            bank_code: string;
            /**
             * Format: int64
             * @description The amount minus the matched bookings that are not reversed.
             * @example 11900
             */
            rest_cents: number;
            /**
             * @example none
             * @enum {string}
             */
            mark: "none" | "transfer" | "private";
            /**
             * @example open
             * @enum {string}
             */
            state: "open" | "settled";
        };
        /** @description One page of transactions. */
        BankTransactionList: {
            items: components["schemas"]["BankTransaction"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description An invoice to record a payment or refund for, or a booking to match. */
        BankSuggestion: {
            /**
             * @example invoice
             * @enum {string}
             */
            kind: "invoice" | "booking";
            /**
             * @example [
             *       "number",
             *       "amount"
             *     ]
             */
            reasons: ("number" | "amount" | "name")[];
            /**
             * Format: int64
             * @description For an invoice the amount to book, above 0: the smaller of the open amount and the rest. For a booking its amount.
             * @example 11900
             */
            amount_cents: number;
            invoice?: components["schemas"]["BankSuggestedInvoice"];
            booking?: components["schemas"]["Booking"];
        };
        /** @description An issued invoice with an open amount. */
        BankSuggestedInvoice: {
            /**
             * Format: uuid
             * @description The document that counts.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example RE-20260001 */
            number: string;
            /** @example Beispiel GmbH */
            customer_name: string;
            /**
             * Format: int64
             * @description Below 0 for a refund that is due.
             * @example 11900
             */
            open_cents: number;
        };
        /** @description A transaction with its bookings and suggestions. */
        BankTransactionDetail: {
            transaction: components["schemas"]["BankTransaction"];
            bookings: components["schemas"]["Booking"][];
            suggestions: components["schemas"]["BankSuggestion"][];
        };
        /** @description What the part of a transaction without a booking is. */
        BankMarkInput: {
            /**
             * @example private
             * @enum {string}
             */
            mark: "none" | "transfer" | "private";
        };
        /** @description The transaction a booking belongs to. */
        BankMatchInput: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            bank_transaction_id: string;
        };
        /** @description Whether the connection is on and what the business has set up. */
        BankApplicationSetup: {
            /**
             * @description False while the operator has set no encryption key.
             * @example true
             */
            enabled: boolean;
            /**
             * @description The redirect address to register for the application.
             * @example https://app.example.com/v1/bank-callback
             */
            redirect_url: string;
            application?: components["schemas"]["BankApplication"];
        };
        /** @description The application of a business at Enable Banking, without its key. */
        BankApplication: {
            /**
             * @description The ID Enable Banking gave the application.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            application_id: string;
            /**
             * Format: date-time
             * @example 2026-04-01T08:00:00Z
             */
            created_at: string;
        };
        /** @description The application to add. */
        BankApplicationInput: {
            /** @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e */
            application_id: string;
            /**
             * @description The private key of the application in PEM.
             * @example -----BEGIN PRIVATE KEY-----
             */
            private_key: string;
        };
        /** @description A bank that can be connected. */
        Bank: {
            /** @example N26 */
            name: string;
            /** @example DE */
            country: string;
            /**
             * @description The kinds of account holder the bank offers.
             * @example [
             *       "business",
             *       "personal"
             *     ]
             */
            psu_types: ("business" | "personal")[];
        };
        /** @description One page of banks. */
        BankList: {
            items: components["schemas"]["Bank"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description A connection to a bank. */
        BankConnection: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example N26 */
            bank_name: string;
            /** @example DE */
            country: string;
            /**
             * @example business
             * @enum {string}
             */
            psu_type: "business" | "personal";
            /**
             * @example active
             * @enum {string}
             */
            state: "pending" | "active" | "expired" | "revoked";
            /**
             * Format: date-time
             * @example 2026-04-01T08:00:00Z
             */
            consent_expires_at: string | null;
            /**
             * @description False when the person who gave the consent is no longer a member. Then nothing is read until an owner renews it.
             * @example true
             */
            consent_by_member: boolean;
            /**
             * Format: date-time
             * @example 2026-04-01T08:00:00Z
             */
            last_synced_at: string | null;
            accounts: components["schemas"]["BankConnectionAccount"][];
            last_sync?: components["schemas"]["BankSync"];
            /**
             * Format: date-time
             * @description From when a sync can start. Null when one can start now.
             * @example null
             */
            next_sync_at: string | null;
            /**
             * Format: date-time
             * @description When the next scheduled sync is due. Null while the schedule reads nothing
             * @example 2026-04-01T16:00:00Z
             */
            next_scheduled_at: string | null;
        };
        /** @description An account of a consent. */
        BankConnectionAccount: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @description Empty when the bank gives none.
             * @example DE89370400440532013000
             */
            iban: string;
            /** @example Business account */
            name: string;
            /** @example EUR */
            currency: string;
            /**
             * Format: uuid
             * @description Where its transactions go. Null is not read.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            money_account_id: string | null;
            /**
             * Format: date
             * @example 2026-03-31
             */
            synced_until: string | null;
        };
        /** @description One read of the bank. */
        BankSync: {
            /**
             * @example succeeded
             * @enum {string}
             */
            state: "queued" | "running" | "succeeded" | "failed";
            /**
             * @description Why a sync failed: consent_expired, consent_revoked, consent_renewed, bank_rate_limited, bank_unavailable, bank_data_unreadable, application_unreadable or internal.
             * @example null
             */
            error_code: string | null;
            /**
             * Format: int32
             * @example 3
             */
            added_count: number;
            /**
             * Format: date-time
             * @example 2026-04-01T08:00:00Z
             */
            created_at: string;
            /**
             * Format: date-time
             * @example 2026-04-01T08:00:00Z
             */
            finished_at: string | null;
        };
        /** @description One page of connections. */
        BankConnectionList: {
            items: components["schemas"]["BankConnection"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description The bank to connect. */
        BankConnectionInput: {
            /** @example N26 */
            bank_name: string;
            /** @example DE */
            country: string;
            /**
             * @description Whose account it is.
             * @example business
             * @enum {string}
             */
            psu_type: "business" | "personal";
        };
        /** @description The language to return to. */
        BankAuthorizeInput: {
            /**
             * @example en-US
             * @enum {string}
             */
            locale: "en-US" | "de-DE";
        };
        /** @description Where to give the consent. */
        BankAuthorization: {
            /** @example https://bank.example.com/consent */
            url: string;
        };
        /** @description The money account of accounts of a consent. */
        BankAccountsInput: {
            accounts: components["schemas"]["BankAccountAssignment"][];
        };
        /** @description Where one account goes. */
        BankAccountAssignment: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * Format: uuid
             * @description Null reads the account no more.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            money_account_id: string | null;
        };
        /** @description The fields of a business. A field that is left out is empty; default_language is then de-DE, invoice_number_format RE-{year}{seq:4} and quote_number_format AN-{year}{seq:4}, or Q-{year}{seq:4} when the invoice format starts with A. */
        BusinessInput: {
            /** @example Erika Muster IT */
            legal_name: string;
            /** @example Hauptstr. 1 */
            street?: string;
            /** @example  */
            line2?: string;
            /** @example 10115 */
            postal_code?: string;
            /** @example Berlin */
            city?: string;
            /**
             * @description ISO 3166-1 alpha-2 code.
             * @example DE
             */
            country_code?: string;
            /** @example 12/345/67890 */
            tax_number?: string;
            /** @example  */
            vat_id?: string;
            /** @example  */
            kleinunternehmer_id?: string;
            /** @example Example Bank */
            bank_name?: string;
            /** @example DE02120300000000202051 */
            iban?: string;
            /** @example BYLADEM1001 */
            bic?: string;
            /** @example rechnung@example.com */
            email?: string;
            /** @example  */
            phone?: string;
            /** @example  */
            website?: string;
            /** @example  */
            footer_text?: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            default_language?: "de-DE" | "en-US";
            /** @example RE-{year}{seq:4} */
            invoice_number_format?: string;
            /**
             * @description Its prefix differs from the one of the invoices.
             * @example AN-{year}{seq:4}
             */
            quote_number_format?: string;
            /** @example  */
            owner?: string;
            /**
             * @description The contact person of an e-invoice. Empty for the legal name.
             * @example
             */
            contact_name?: string;
        };
        /** @description A new business. */
        BusinessCreate: {
            /** @example Erika Muster IT */
            legal_name: string;
            /** @example Hauptstr. 1 */
            street?: string;
            /** @example  */
            line2?: string;
            /** @example 10115 */
            postal_code?: string;
            /** @example Berlin */
            city?: string;
            /**
             * @description ISO 3166-1 alpha-2 code.
             * @example DE
             */
            country_code?: string;
            /** @example 12/345/67890 */
            tax_number?: string;
            /** @example  */
            vat_id?: string;
            /** @example  */
            kleinunternehmer_id?: string;
            /** @example Example Bank */
            bank_name?: string;
            /** @example DE02120300000000202051 */
            iban?: string;
            /** @example BYLADEM1001 */
            bic?: string;
            /** @example rechnung@example.com */
            email?: string;
            /** @example  */
            phone?: string;
            /** @example  */
            website?: string;
            /** @example  */
            footer_text?: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            default_language?: "de-DE" | "en-US";
            /** @example RE-{year}{seq:4} */
            invoice_number_format?: string;
            /**
             * @description Its prefix differs from the one of the invoices.
             * @example AN-{year}{seq:4}
             */
            quote_number_format?: string;
            /** @example  */
            owner?: string;
            /**
             * @description The contact person of an e-invoice. Empty for the legal name.
             * @example
             */
            contact_name?: string;
            vat_regime_period?: components["schemas"]["VatRegimePeriodInput"];
        };
        /** @description A business with the role of the signed-in person. */
        Business: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example Erika Muster IT */
            legal_name: string;
            /** @example Hauptstr. 1 */
            street: string;
            /** @example  */
            line2: string;
            /** @example 10115 */
            postal_code: string;
            /** @example Berlin */
            city: string;
            /**
             * @description ISO 3166-1 alpha-2 code.
             * @example DE
             */
            country_code: string;
            /** @example 12/345/67890 */
            tax_number: string;
            /** @example  */
            vat_id: string;
            /** @example  */
            kleinunternehmer_id: string;
            /** @example Example Bank */
            bank_name: string;
            /** @example DE02120300000000202051 */
            iban: string;
            /** @example BYLADEM1001 */
            bic: string;
            /** @example rechnung@example.com */
            email: string;
            /** @example  */
            phone: string;
            /** @example  */
            website: string;
            /** @example  */
            footer_text: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            default_language: "de-DE" | "en-US";
            /** @example RE-{year}{seq:4} */
            invoice_number_format: string;
            /**
             * @description Its prefix differs from the one of the invoices.
             * @example AN-{year}{seq:4}
             */
            quote_number_format: string;
            /** @example  */
            owner?: string;
            /**
             * @description The contact person of an e-invoice. Empty for the legal name.
             * @example
             */
            contact_name: string;
            /**
             * @example member
             * @enum {string}
             */
            role: "owner" | "member" | "read_only";
            /**
             * @description The SHA-256 of the logo that new documents print. Empty without a logo.
             * @example
             */
            logo_sha256: string;
            /**
             * @description The regime of today. Empty without a VAT period.
             * @example kleinunternehmer
             * @enum {string}
             */
            current_vat_regime: "" | "standard" | "kleinunternehmer";
        };
        /** @description One page of businesses. */
        BusinessList: {
            items: components["schemas"]["Business"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description A member of a business. */
        Member: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            user_id: string;
            /** @example max@example.com */
            email: string;
            /** @example Max Muster */
            name: string;
            /**
             * @example member
             * @enum {string}
             */
            role: "owner" | "member" | "read_only";
        };
        /** @description One page of members. */
        MemberList: {
            items: components["schemas"]["Member"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description The new role. */
        MemberUpdate: {
            /**
             * @example member
             * @enum {string}
             */
            role: "owner" | "member" | "read_only";
        };
        /** @description An open invitation. */
        Invitation: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example max@example.com */
            email: string;
            /**
             * @example member
             * @enum {string}
             */
            role: "owner" | "member" | "read_only";
            /**
             * Format: date-time
             * @example 2026-03-04T09:15:00Z
             */
            created_at: string;
        };
        /** @description One page of open invitations. */
        InvitationList: {
            items: components["schemas"]["Invitation"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description Who may join and with which role. */
        InvitationInput: {
            /**
             * Format: email
             * @example max@example.com
             */
            email: string;
            /**
             * @example member
             * @enum {string}
             */
            role: "owner" | "member" | "read_only";
        };
        /** @description From this day on the regime applies. */
        VatRegimePeriodInput: {
            /**
             * Format: date
             * @example 2026-01-01
             */
            valid_from: string;
            /**
             * @example kleinunternehmer
             * @enum {string}
             */
            regime: "standard" | "kleinunternehmer";
            /**
             * Format: uuid
             * @description The period this one replaces.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            supersedes_id?: string;
            /** @example  */
            note?: string;
        };
        /** @description A VAT period. It is never changed; a later entry can replace it. */
        VatRegimePeriod: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * Format: date
             * @example 2026-01-01
             */
            valid_from: string;
            /**
             * @example kleinunternehmer
             * @enum {string}
             */
            regime: "standard" | "kleinunternehmer";
            /**
             * Format: uuid
             * @description The period this one replaces.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            supersedes_id?: string;
            /** @example false */
            superseded: boolean;
            /** @example  */
            note: string;
            /**
             * Format: date-time
             * @example 2026-03-04T09:15:00Z
             */
            created_at: string;
        };
        /** @description One page of VAT periods. */
        VatRegimePeriodList: {
            items: components["schemas"]["VatRegimePeriod"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description The invoice counter of one year. */
        NumberSeries: {
            /**
             * Format: int32
             * @example 2026
             */
            year: number;
            /**
             * Format: int64
             * @example 9
             */
            last_number: number;
            /**
             * Format: int64
             * @description Invoices Solobill issued in this year.
             * @example 0
             */
            issued_count: number;
            /** @example RE-20260010 */
            next_number: string;
        };
        /** @description One page of counters, the newest year first. A year without a counter is not listed. */
        NumberSeriesList: {
            items: components["schemas"]["NumberSeries"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description The last number used elsewhere. */
        NumberSeriesInput: {
            /**
             * Format: int64
             * @example 9
             */
            last_number: number;
        };
        PaymentTerms: {
            items: components["schemas"]["PaymentTerm"][];
            /**
             * @description Identifies the saved choices. It changes with every change to them. Send it as expected_revision.
             * @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
             */
            revision: string;
        };
        PaymentTermsInput: {
            items: components["schemas"]["PaymentTerm"][];
            /**
             * @description The revision you read. The change is refused with 409 when the saved choices have another one. Omit it to skip this check.
             * @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
             */
            expected_revision?: string;
            /**
             * @description The saved terms that this change removes. The change is refused with 409 unless these are exactly the saved terms missing from items. Omit it to skip this check.
             * @example [
             *       "0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5f"
             *     ]
             */
            removed_ids?: string[];
        };
        PaymentTerm: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id?: string;
            /** @example Net 14 */
            name: string;
            /**
             * @example days
             * @enum {string}
             */
            kind: "days" | "paid";
            /**
             * Format: int32
             * @description Required only for days. Zero means immediately.
             * @example 14
             */
            days?: number;
            /** @example Zahlbar bis {due_date}. */
            text_de: string;
            /** @example Pay within {days} days by {due_date}. */
            text_en: string;
            /** @example true */
            is_default: boolean;
        };
        /** @description The fields of a customer. A field that is left out is empty; the language is then the one of the business and the country DE. */
        CustomerInput: {
            /** @example Beispiel GmbH */
            name: string;
            /** @example  */
            name_line2?: string;
            /** @example Ring 2 */
            street?: string;
            /** @example 20095 */
            postal_code?: string;
            /** @example Hamburg */
            city?: string;
            /**
             * @description ISO 3166-1 alpha-2 code.
             * @example DE
             */
            country_code?: string;
            /** @example  */
            email?: string;
            /** @example  */
            vat_id?: string;
            /**
             * Format: uuid
             * @description Omit to use the business default.
             */
            payment_term_id?: string;
            /**
             * @description The reference of the buyer, for an authority its Leitweg-ID. The default of the documents of this customer.
             * @example
             */
            buyer_reference?: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            language?: "de-DE" | "en-US";
        };
        /** @description A customer. */
        Customer: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example Beispiel GmbH */
            name: string;
            /** @example  */
            name_line2: string;
            /** @example Ring 2 */
            street: string;
            /** @example 20095 */
            postal_code: string;
            /** @example Hamburg */
            city: string;
            /**
             * @description ISO 3166-1 alpha-2 code.
             * @example DE
             */
            country_code: string;
            /** @example  */
            email: string;
            /** @example  */
            vat_id: string;
            /**
             * Format: uuid
             * @description Omit to use the business default.
             */
            payment_term_id?: string;
            /**
             * @description The reference of the buyer, for an authority its Leitweg-ID. The default of the documents of this customer.
             * @example
             */
            buyer_reference: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            language: "de-DE" | "en-US";
            /** @example false */
            archived: boolean;
        };
        /** @description One page of customers, the newest first. */
        CustomerList: {
            items: components["schemas"]["Customer"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description One line of a draft. */
        LineInput: {
            /** @example Consulting */
            description: string;
            /**
             * Format: int64
             * @description 2500 is 2.5.
             * @example 2500
             */
            quantity_thousandths: number;
            /**
             * @description The unit. The e-invoice codes are piece C62, hour HUR, day DAY, month MON, kilometer KMT and flat_rate LS.
             * @example hour
             * @enum {string}
             */
            unit: "piece" | "hour" | "day" | "month" | "kilometer" | "flat_rate";
            /**
             * Format: int64
             * @example 9000
             */
            unit_price_cents: number;
            /**
             * Format: int32
             * @description 1900 is 19 %. kleinunternehmer allows 0, standard allows 1900 and 700.
             * @example 1900
             */
            vat_rate_permyriad: number;
            discount?: components["schemas"]["Discount"];
        };
        /** @description One line with its net amount. */
        Line: {
            /** @example Consulting */
            description: string;
            /**
             * Format: int64
             * @description 2500 is 2.5.
             * @example 2500
             */
            quantity_thousandths: number;
            /**
             * @description The unit. The e-invoice codes are piece C62, hour HUR, day DAY, month MON, kilometer KMT and flat_rate LS.
             * @example hour
             * @enum {string}
             */
            unit: "piece" | "hour" | "day" | "month" | "kilometer" | "flat_rate";
            /**
             * Format: int64
             * @example 9000
             */
            unit_price_cents: number;
            /**
             * Format: int32
             * @description 1900 is 19 %. kleinunternehmer allows 0, standard allows 1900 and 700.
             * @example 1900
             */
            vat_rate_permyriad: number;
            /**
             * Format: int32
             * @example 1
             */
            position: number;
            /**
             * Format: int64
             * @description After the discount of the line.
             * @example 22500
             */
            net_cents: number;
            discount?: components["schemas"]["Discount"];
        };
        /** @description A draft. The language is the one of the customer when it is left out. */
        InvoiceInput: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            customer_id: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            language?: "de-DE" | "en-US";
            /**
             * Format: date
             * @example 2026-03-01
             */
            service_date_from?: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            service_date_to?: string;
            /**
             * Format: date
             * @example 2026-03-18
             */
            due_date?: string;
            /** @description Refresh the saved template even if the ID is unchanged. */
            reselect_term?: boolean;
            /**
             * Format: uuid
             * @description Omit for manual terms. Select a saved ID to copy its template.
             */
            payment_term_id?: string;
            /**
             * Format: date
             * @description Cash only. Defaults to the issue date.
             */
            payment_date?: string;
            /**
             * Format: uuid
             * @description Active cash account for a paid term.
             */
            cash_account_id?: string;
            /** @description Use payment_terms literally instead of the selected template. */
            payment_text_override?: boolean;
            /** @description Use the supplied due date or cash date instead of computing it. */
            payment_date_override?: boolean;
            /** @example Zahlbar innerhalb von 14 Tagen. */
            payment_terms?: string;
            /**
             * @description The closing text. Printed below the lines.
             * @example
             */
            notes?: string;
            /**
             * @description Printed above the lines. Left out it is empty.
             * @example Thank you for your order.
             */
            introduction?: string;
            /** @example Project Alpen */
            subject?: string;
            /** @example  */
            customer_reference?: string;
            /**
             * @description Left out it is domestic. Every other case has the rate 0 on every line.
             * @example domestic
             * @enum {string}
             */
            tax_case?: "domestic" | "reverse_charge" | "eu_service" | "third_country_service" | "exempt";
            /**
             * @description The printed reason of the case exempt.
             * @example
             */
            tax_exemption_reason?: string;
            /**
             * @description The reference of the buyer (BT-10).
             * @example
             */
            buyer_reference?: string;
            lines: components["schemas"]["LineInput"][];
            discount?: components["schemas"]["Discount"];
        };
        /** @description Unsaved input to print. Nothing of it is stored. */
        InvoicePreviewInput: {
            input: components["schemas"]["InvoiceInput"];
            /**
             * Format: uuid
             * @description The saved draft that the input changes. Leave it out for a new one.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5f
             */
            draft_id?: string;
        };
        /** @description A draft and the revision the person saw. */
        InvoiceUpdate: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            customer_id: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            language?: "de-DE" | "en-US";
            /**
             * Format: date
             * @example 2026-03-01
             */
            service_date_from?: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            service_date_to?: string;
            /**
             * Format: date
             * @example 2026-03-18
             */
            due_date?: string;
            /** @description Refresh the saved template even if the ID is unchanged. */
            reselect_term?: boolean;
            /**
             * Format: uuid
             * @description Omit for manual terms. Select a saved ID to copy its template.
             */
            payment_term_id?: string;
            /**
             * Format: date
             * @description Cash only. Defaults to the issue date.
             */
            payment_date?: string;
            /**
             * Format: uuid
             * @description Active cash account for a paid term.
             */
            cash_account_id?: string;
            /** @description Use payment_terms literally instead of the selected template. */
            payment_text_override?: boolean;
            /** @description Use the supplied due date or cash date instead of computing it. */
            payment_date_override?: boolean;
            /** @example Zahlbar innerhalb von 14 Tagen. */
            payment_terms?: string;
            /**
             * @description The closing text. Printed below the lines.
             * @example
             */
            notes?: string;
            /**
             * @description Printed above the lines. Left out it stays as it is, and an empty one removes it.
             * @example Thank you for your order.
             */
            introduction?: string;
            /** @example Project Alpen */
            subject?: string;
            /** @example  */
            customer_reference?: string;
            /**
             * @description Left out it is domestic. Every other case has the rate 0 on every line.
             * @example domestic
             * @enum {string}
             */
            tax_case?: "domestic" | "reverse_charge" | "eu_service" | "third_country_service" | "exempt";
            /**
             * @description The printed reason of the case exempt.
             * @example
             */
            tax_exemption_reason?: string;
            /**
             * @description The reference of the buyer (BT-10).
             * @example
             */
            buyer_reference?: string;
            lines: components["schemas"]["LineInput"][];
            /**
             * Format: int64
             * @example 1
             */
            revision: number;
            discount?: components["schemas"]["Discount"];
        };
        /** @description A percentage or an amount, never both. */
        Discount: {
            /**
             * Format: int32
             * @description 1000 is 10 %.
             * @example 1000
             */
            percent_permyriad?: number;
            /**
             * Format: int64
             * @example 2500
             */
            amount_cents?: number;
        };
        /** @description Another document of the business. */
        DocumentReference: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @description Empty for a draft.
             * @example RE-20260010
             */
            number: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            issue_date?: string;
        };
        /** @description The VAT of one rate. */
        VatTotal: {
            /**
             * Format: int32
             * @example 1900
             */
            rate_permyriad: number;
            /**
             * Format: int64
             * @example 22500
             */
            net_cents: number;
            /**
             * Format: int64
             * @example 4275
             */
            vat_cents: number;
        };
        /** @description The amounts the server computed. */
        Totals: {
            /**
             * Format: int64
             * @description The sum of the lines.
             * @example 22500
             */
            net_cents: number;
            /**
             * Format: int64
             * @description The discount of the document.
             * @example 0
             */
            discount_cents: number;
            /**
             * Format: int64
             * @example 22500
             */
            net_after_discount_cents: number;
            vat: components["schemas"]["VatTotal"][];
            /**
             * Format: int64
             * @example 4275
             */
            vat_cents: number;
            /**
             * Format: int64
             * @example 26775
             */
            gross_cents: number;
        };
        /** @description The fields of a money account. */
        MoneyAccountInput: {
            /**
             * @example bank
             * @enum {string}
             */
            type: "bank" | "cash" | "other";
            /** @example Business account */
            name: string;
        };
        /** @description Where money is. */
        MoneyAccount: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @example bank
             * @enum {string}
             */
            type: "bank" | "cash" | "other";
            /** @example Business account */
            name: string;
            /** @example false */
            archived: boolean;
        };
        /** @description One page of money accounts, the newest first. */
        MoneyAccountList: {
            items: components["schemas"]["MoneyAccount"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description A payment of an invoice, or a refund of one. */
        PaymentInput: {
            /**
             * @description The money went back to the customer.
             * @default false
             * @example false
             */
            refund: boolean;
            /**
             * Format: int64
             * @example 11900
             */
            amount_cents: number;
            /**
             * Format: date
             * @description Not after today in Germany.
             * @example 2026-03-04
             */
            payment_date: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            money_account_id: string;
            /** @example  */
            note?: string;
            /**
             * Format: uuid
             * @description The transaction of the bank that the booking is matched with. It must be of the money account.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            bank_transaction_id?: string;
        };
        /** @description Income without an invoice. */
        OtherIncomeInput: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            receipt_id?: string;
            /** @example VAT refund of 2025 */
            description: string;
            /**
             * @example vat_refund
             * @enum {string}
             */
            category: "small_business_income" | "taxable_income" | "tax_free_income" | "vat_refund" | "asset_sale";
            /**
             * Format: int32
             * @description 1900 is 19 %. It depends on the category and the VAT regime.
             * @example 0
             */
            vat_rate_permyriad: number;
            /**
             * Format: int64
             * @example 11900
             */
            gross_cents: number;
            /**
             * Format: date
             * @description Not after today in Germany.
             * @example 2026-03-04
             */
            payment_date: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            money_account_id: string;
            /**
             * Format: date
             * @description With service_date_to or not at all.
             * @example 2026-03-01
             */
            service_date_from?: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            service_date_to?: string;
            /**
             * Format: uuid
             * @description The transaction of the bank that the booking is matched with. It must be of the money account.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            bank_transaction_id?: string;
        };
        /** @description The part of a booking in one category at one VAT rate. */
        BookingLine: {
            /**
             * @description The purpose of this expense line. If omitted on the first line the booking description is shown.
             * @example Paper
             */
            description?: string;
            /**
             * @example taxable_income
             * @enum {string}
             */
            category: "small_business_income" | "taxable_income" | "tax_free_income" | "vat_refund" | "asset_sale" | "goods" | "external_services" | "staff" | "rent" | "double_household" | "other_property_costs" | "telecommunication" | "travel" | "training" | "legal_and_tax_advice" | "equipment_leasing" | "maintenance" | "fees_and_insurance" | "it_costs" | "work_equipment" | "waste_disposal" | "packaging_and_transport" | "advertising" | "interest_on_assets" | "other_interest" | "vat_payment" | "other_expenses" | "gifts_non_deductible" | "gifts_deductible" | "meals_non_deductible" | "meals_deductible" | "home_office_non_deductible" | "home_office_deductible" | "other_limited_non_deductible" | "other_limited_deductible" | "car_leasing" | "car_taxes_and_insurance" | "other_travel_costs" | "asset_purchase";
            /**
             * Format: int32
             * @example 1900
             */
            vat_rate_permyriad: number;
            /**
             * Format: int64
             * @example 10000
             */
            net_cents: number;
            /**
             * Format: int64
             * @example 1900
             */
            vat_cents: number;
            /**
             * Format: int64
             * @example 11900
             */
            gross_cents: number;
            /**
             * Format: int32
             * @description The place of the line in its booking.
             * @example 1
             */
            position: number;
        };
        /** @description One movement of money. It is never changed; a reversal undoes it. */
        Booking: {
            /**
             * @description The recipient of the payment. Absent for older expenses.
             * @example Paper Shop
             */
            payee?: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @example payment
             * @enum {string}
             */
            kind: "payment" | "other_income" | "expense";
            /**
             * Format: uuid
             * @description The current receipt of an expense or other income.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            receipt_id?: string;
            /**
             * Format: uuid
             * @description The original invoice of a payment.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            document_id?: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            money_account_id: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            payment_date: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            service_date_from?: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            service_date_to?: string;
            /**
             * Format: int64
             * @description Negative for money that goes out
             * @example 11900
             */
            gross_cents: number;
            /**
             * @description The note of a payment
             * @example
             */
            description: string;
            lines: components["schemas"]["BookingLine"][];
            /**
             * Format: uuid
             * @description The booking this one reverses.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            reverses_id?: string;
            /** @example false */
            reversed: boolean;
            /**
             * Format: date-time
             * @example 2026-03-04T09:15:00Z
             */
            created_at: string;
        };
        /** @description One page of bookings, the newest first. */
        BookingList: {
            items: components["schemas"]["Booking"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description The part of an expense in one category at one VAT rate. There is one line for each category and rate. */
        ExpenseLineInput: {
            /**
             * @description The purpose of this expense line. If omitted on the first line the booking description is shown.
             * @example Paper
             */
            description?: string;
            /**
             * @example goods
             * @enum {string}
             */
            category: "goods" | "external_services" | "staff" | "rent" | "double_household" | "other_property_costs" | "telecommunication" | "travel" | "training" | "legal_and_tax_advice" | "equipment_leasing" | "maintenance" | "fees_and_insurance" | "it_costs" | "work_equipment" | "waste_disposal" | "packaging_and_transport" | "advertising" | "interest_on_assets" | "other_interest" | "vat_payment" | "other_expenses" | "gifts_non_deductible" | "gifts_deductible" | "meals_non_deductible" | "meals_deductible" | "home_office_non_deductible" | "home_office_deductible" | "other_limited_non_deductible" | "other_limited_deductible" | "car_leasing" | "car_taxes_and_insurance" | "other_travel_costs" | "asset_purchase";
            /**
             * Format: int32
             * @description 1900 is 19 %. It depends on the category and the VAT regime.
             * @example 1900
             */
            vat_rate_permyriad: number;
            /**
             * Format: int64
             * @example 11900
             */
            gross_cents: number;
            /**
             * Format: int64
             * @description The tax as the receipt shows it, at most 5 cents from the computed one. Absent for the computed one.
             * @example 1900
             */
            vat_cents?: number;
        };
        /** @description Money paid out, with its receipt. */
        ExpenseInput: {
            /**
             * @description The recipient of the payment. Absent for older expenses.
             * @example Paper Shop
             */
            payee?: string;
            /** @example Paper */
            description: string;
            /**
             * Format: date
             * @description Not after today in Germany.
             * @example 2026-03-04
             */
            payment_date: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            money_account_id: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            receipt_id: string;
            /**
             * Format: date
             * @description With service_date_to or not at all.
             * @example 2026-03-01
             */
            service_date_from?: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            service_date_to?: string;
            lines: components["schemas"]["ExpenseLineInput"][];
            /**
             * Format: uuid
             * @description The transaction of the bank that the booking is matched with. It must be of the money account.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            bank_transaction_id?: string;
        };
        /** @description Whether files can be stored. */
        FileStore: {
            /**
             * @example ready
             * @enum {string}
             */
            state: "ready" | "not_configured" | "unreachable" | "no_versioning" | "no_object_lock";
            /**
             * @description What keeps a stored file from being removed.
             * @example governance
             * @enum {string}
             */
            lock: "none" | "governance" | "compliance";
            /**
             * Format: date-time
             * @description Until when a file that is stored today is kept.
             * @example 2034-12-31T23:00:00Z
             */
            retain_until: string;
        };
        /** @description A stored receipt for expenses or other income. */
        Receipt: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @description The name it was uploaded with. It can be empty.
             * @example invoice.pdf
             */
            name: string;
            /**
             * @example application/pdf
             * @enum {string}
             */
            content_type: "application/pdf" | "image/jpeg" | "image/png" | "application/xml";
            /**
             * Format: int64
             * @example 48213
             */
            size_bytes: number;
            /** @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08 */
            sha256: string;
            /**
             * @example governance
             * @enum {string}
             */
            lock: "none" | "governance" | "compliance";
            /**
             * Format: date-time
             * @example 2034-12-31T23:00:00Z
             */
            retain_until: string;
            /** @example false */
            booked: boolean;
            /**
             * Format: date-time
             * @example 2026-03-04T09:15:00Z
             */
            created_at: string;
        };
        /** @description One page of receipts, the newest first. */
        ReceiptList: {
            items: components["schemas"]["Receipt"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description Closes the whole open amount. */
        WriteOffInput: {
            /**
             * Format: int64
             * @description The open amount the person saw.
             * @example 250
             */
            amount_cents: number;
            /** @example Bank fee */
            reason: string;
        };
        /** @description A write-off, or the reversal of one. */
        WriteOff: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * Format: uuid
             * @description The original invoice.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            document_id: string;
            /**
             * Format: int64
             * @description Negative for a reversal.
             * @example 250
             */
            amount_cents: number;
            /**
             * @description Empty for a reversal.
             * @example Bank fee
             */
            reason: string;
            /**
             * Format: uuid
             * @description The write-off this one reverses.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            reverses_id?: string;
            /** @example false */
            reversed: boolean;
            /**
             * Format: date-time
             * @example 2026-03-04T09:15:00Z
             */
            created_at: string;
        };
        /** @description One page of write-offs, the newest first. */
        WriteOffList: {
            items: components["schemas"]["WriteOff"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description What of an invoice is paid and open. Only the issued document that counts has it. */
        Settlement: {
            /**
             * @description Absent for a canceled invoice with nothing paid.
             * @example partly_paid
             * @enum {string}
             */
            status?: "open" | "partly_paid" | "paid" | "overdue" | "written_off" | "refund_due";
            /**
             * Format: int64
             * @example 10000
             */
            paid_cents: number;
            /**
             * Format: int64
             * @example 0
             */
            written_off_cents: number;
            /**
             * Format: int64
             * @description Negative when a refund is due.
             * @example 12600
             */
            open_cents: number;
        };
        /** @description How a business stands today. */
        Overview: {
            /**
             * Format: date
             * @description The calendar day in Germany that due dates and the year are measured with.
             * @example 2026-12-31
             */
            today: string;
            open: components["schemas"]["OverviewBalance"];
            overdue: components["schemas"]["OverviewBalance"];
            /**
             * Format: int32
             * @description For how many days the longest overdue invoice is overdue, 0 without one.
             * @example 17
             */
            oldest_overdue_days: number;
            /**
             * Format: int32
             * @description The calendar year of today.
             * @example 2026
             */
            year: number;
            /**
             * Format: int64
             * @description What was received in the year, gross, by the payment date. A refund to a customer lowers it.
             * @example 4831000
             */
            income_cents: number;
            /**
             * Format: int64
             * @description What was spent in the year, gross, by the payment date, with the full price of an asset.
             * @example 984217
             */
            expense_cents: number;
            /** @description The four calendar quarters. They add up to the amounts of the year. */
            quarters: components["schemas"]["OverviewQuarter"][];
            previous_year: components["schemas"]["OverviewYear"];
            /**
             * Format: int32
             * @description Every bank transaction that is not settled.
             * @example 2
             */
            open_bank_transaction_count: number;
            /**
             * Format: int32
             * @description Every task
             * @example 4
             */
            task_count: number;
            /** @description One page of tasks: payments to match, expenses to record, overdue invoices and the drafts. */
            items: components["schemas"]["OverviewTask"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description Invoices that count, with a positive open amount, of every year. A refund that is due is not among them. */
        OverviewBalance: {
            /**
             * Format: int32
             * @example 3
             */
            count: number;
            /**
             * Format: int64
             * @example 700018
             */
            open_cents: number;
        };
        /** @description What was paid in a calendar quarter, gross. A side is below 0 when more was paid back than paid. */
        OverviewQuarter: {
            /**
             * Format: int32
             * @example 1
             */
            quarter: number;
            /**
             * Format: int64
             * @example 966200
             */
            income_cents: number;
            /**
             * Format: int64
             * @example 196843
             */
            expense_cents: number;
        };
        /** @description The tax year before the one of today. */
        OverviewYear: {
            /**
             * Format: int32
             * @example 2025
             */
            year: number;
            /**
             * @description False for a reopened year too.
             * @example false
             */
            closed: boolean;
            /**
             * Format: date-time
             * @description Left out while the year is open.
             * @example 2026-02-01T09:15:00Z
             */
            closed_at?: string;
        };
        /** @description One thing that waits for a person. A task never books anything: it names the record where the person decides. */
        OverviewTask: {
            /**
             * @example match_payment
             * @enum {string}
             */
            kind: "match_payment" | "record_expense" | "overdue_invoice" | "drafts";
            transaction?: components["schemas"]["OverviewTransaction"];
            invoice?: components["schemas"]["OverviewInvoice"];
            drafts?: components["schemas"]["OverviewDrafts"];
        };
        /** @description The open bank transaction of the kinds match_payment and record_expense. */
        OverviewTransaction: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * Format: date
             * @example 2026-12-28
             */
            booking_date: string;
            /**
             * Format: int64
             * @description The part without a booking, below 0 for money that went out.
             * @example 428400
             */
            rest_cents: number;
            /**
             * @description Empty when the bank names none.
             * @example Beispiel GmbH
             */
            counterparty_name: string;
        };
        /** @description The invoice that is first among the suggestions for a payment, or an overdue one. An overdue invoice with such a payment has only the task to match it. */
        OverviewInvoice: {
            /**
             * Format: uuid
             * @description The document that counts
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example RE-20260003 */
            number: string;
            /** @example Muster & Partner */
            customer_name: string;
            /**
             * Format: int64
             * @example 243058
             */
            open_cents: number;
            /**
             * Format: date
             * @description Left out for an invoice without one.
             * @example 2026-12-14
             */
            due_date?: string;
            /**
             * Format: int32
             * @description 0 until the day after the due date.
             * @example 17
             */
            overdue_days: number;
        };
        /** @description All drafts of invoices and corrections, as one task. */
        OverviewDrafts: {
            /**
             * Format: int32
             * @example 2
             */
            count: number;
            /**
             * Format: int32
             * @example 2
             */
            customer_count: number;
            /**
             * @description At most 3 customers, the one of the newest edit first.
             * @example [
             *       "Testbäckerei Mustermann",
             *       "Beispiel GmbH"
             *     ]
             */
            customer_names: string[];
        };
        /** @description An invoice in a list. */
        InvoiceSummary: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @example draft
             * @enum {string}
             */
            state: "draft" | "issued";
            /**
             * @description Empty for a draft.
             * @example RE-20260010
             */
            number: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            customer_id: string;
            /** @example Beispiel GmbH */
            customer_name: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            issue_date?: string;
            /**
             * Format: int64
             * @example 26775
             */
            gross_cents: number;
            /**
             * Format: date-time
             * @example 2026-03-04T09:15:00Z
             */
            created_at: string;
            /**
             * @example invoice
             * @enum {string}
             */
            type: "invoice" | "correction";
            /**
             * @description A correction that cancels the invoice.
             * @example false
             */
            cancellation: boolean;
            /**
             * @description A newer correction of the invoice is issued.
             * @example false
             */
            superseded: boolean;
            /**
             * @description Imported from an earlier year. Its PDF is the original.
             * @example false
             */
            imported: boolean;
            settlement?: components["schemas"]["Settlement"];
            /**
             * @description Empty without one. An issued document has the one it was issued with.
             * @example Website
             */
            subject: string;
            /**
             * Format: date
             * @description Left out without one. For a draft, the date it would have if it were issued today.
             * @example 2026-03-18
             */
            due_date?: string;
            /**
             * Format: date-time
             * @description The last edit of a draft, the time of issue of an issued document.
             * @example 2026-03-04T09:15:00Z
             */
            updated_at: string;
            /**
             * Format: uuid
             * @description The open bank transaction that has this invoice as its first suggestion. Left out without one. It changes neither the settlement nor what is overdue: a person confirms the payment.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            suggested_transaction_id?: string;
        };
        /** @description One page of invoices, the newest first. */
        InvoiceList: {
            items: components["schemas"]["InvoiceSummary"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description The e-invoice that a receipt holds, read from the file at each call. */
        ReceivedEInvoice: {
            /**
             * @example read
             * @enum {string}
             */
            state: "none" | "unreadable" | "read";
            invoice?: components["schemas"]["ReceivedContent"];
            /**
             * @description False when the rules were not run
             * @example true
             */
            rules_checked: boolean;
            /**
             * @description A hint. A broken rule never rejects an invoice.
             * @example [
             *       "BR-CO-25"
             *     ]
             */
            violated_rules: string[];
            proposal?: components["schemas"]["ExpenseProposal"];
            /**
             * @example currency
             * @enum {string}
             */
            no_proposal_reason?: "reverse_charge" | "intra_community" | "foreign_vat" | "currency" | "vat_rate" | "credit_note" | "self_billed";
        };
        /** @description The seller or the buyer of a received invoice. */
        ReceivedParty: {
            /** @example Muster GmbH */
            name: string;
            /** @example Weg 2 */
            street: string;
            /** @example 20095 */
            postal_code: string;
            /** @example Hamburg */
            city: string;
            /** @example DE */
            country_code: string;
            /** @example DE987654321 */
            vat_id: string;
            /** @example  */
            tax_number: string;
        };
        /** @description A received invoice as it is shown. Every text is what the sender wrote. */
        ReceivedContent: {
            /** @example RE-20260001 */
            number: string;
            /** @example 380 */
            type_code: string;
            /** @example EUR */
            currency: string;
            /**
             * Format: date
             * @example 2026-03-02
             */
            issue_date?: string;
            /**
             * Format: date
             * @example 2026-03-16
             */
            due_date?: string;
            /**
             * Format: date
             * @example 2026-03-01
             */
            service_date_from?: string;
            /**
             * Format: date
             * @example 2026-03-01
             */
            service_date_to?: string;
            seller: components["schemas"]["ReceivedParty"];
            buyer: components["schemas"]["ReceivedParty"];
            lines: components["schemas"]["ReceivedLine"][];
            /**
             * Format: int32
             * @description The number of lines of the invoice, of which at most 500 are listed.
             * @example 1
             */
            line_count: number;
            taxes: components["schemas"]["ReceivedTax"][];
            /**
             * Format: int64
             * @example 10000
             */
            net_cents: number;
            /**
             * Format: int64
             * @example 1900
             */
            tax_cents: number;
            /**
             * Format: int64
             * @example 11900
             */
            gross_cents: number;
            /** @example [] */
            notes: string[];
            /** @example  */
            payment_terms: string;
            /** @example DE02120300000000202051 */
            iban: string;
        };
        /** @description One line of a received invoice. */
        ReceivedLine: {
            /** @example Consulting */
            name: string;
            /** @example  */
            description: string;
            /**
             * @description A decimal number.
             * @example 2.5
             */
            quantity: string;
            /**
             * @description The UN/ECE code.
             * @example HUR
             */
            unit: string;
            /**
             * Format: int64
             * @example 10000
             */
            net_cents: number;
        };
        /** @description The VAT of one category and rate of a received invoice. */
        ReceivedTax: {
            /** @example S */
            category: string;
            /**
             * Format: int32
             * @example 1900
             */
            vat_rate_permyriad: number;
            /**
             * Format: int64
             * @example 10000
             */
            basis_cents: number;
            /**
             * Format: int64
             * @example 1900
             */
            tax_cents: number;
            /** @example  */
            reason: string;
        };
        /** @description What a received invoice fills in of an expense. The person chooses the category, the account and the day of the payment. */
        ExpenseProposal: {
            /** @example Muster GmbH RE-20260001 */
            description: string;
            /**
             * Format: date
             * @example 2026-03-01
             */
            service_date_from?: string;
            /**
             * Format: date
             * @example 2026-03-01
             */
            service_date_to?: string;
            lines: components["schemas"]["ExpenseProposalLine"][];
        };
        /** @description The part of a proposed expense at one VAT rate. */
        ExpenseProposalLine: {
            /**
             * Format: int32
             * @example 1900
             */
            vat_rate_permyriad: number;
            /**
             * Format: int64
             * @example 11900
             */
            gross_cents: number;
            /**
             * Format: int64
             * @example 1900
             */
            vat_cents: number;
        };
        /** @description An invoice. An issued one shows what it was frozen with. */
        Invoice: {
            historical_payments?: components["schemas"]["HistoricalPayment"][];
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @example draft
             * @enum {string}
             */
            state: "draft" | "issued";
            /**
             * @description Imported from an earlier year. Its PDF is the original.
             * @example false
             */
            imported: boolean;
            /**
             * Format: int64
             * @example 1
             */
            revision: number;
            /**
             * @example kleinunternehmer
             * @enum {string}
             */
            vat_regime: "standard" | "kleinunternehmer";
            /**
             * @description Empty for a draft.
             * @example RE-20260010
             */
            number: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            issue_date?: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            customer_id: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            language: "de-DE" | "en-US";
            /**
             * Format: date
             * @example 2026-03-01
             */
            service_date_from?: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            service_date_to?: string;
            /**
             * Format: date
             * @example 2026-03-18
             */
            due_date?: string;
            /**
             * Format: int32
             * @description Saved calendar days. Absent for cash or manual terms.
             */
            payment_days?: number;
            /** @description Saved template before expansion. */
            payment_template?: string;
            /**
             * Format: uuid
             * @description Omit for manual terms. Select a saved ID to copy its template.
             */
            payment_term_id?: string;
            /**
             * Format: date
             * @description Cash only. Defaults to the issue date.
             */
            payment_date?: string;
            /**
             * Format: uuid
             * @description Active cash account for a paid term.
             */
            cash_account_id?: string;
            /** @description Use payment_terms literally instead of the selected template. */
            payment_text_override?: boolean;
            /** @description Use the supplied due date or cash date instead of computing it. */
            payment_date_override?: boolean;
            /** @example Zahlbar innerhalb von 14 Tagen. */
            payment_terms: string;
            /**
             * @description The closing text. Printed below the lines.
             * @example
             */
            notes: string;
            /**
             * @description Printed above the lines.
             * @example Thank you for your order.
             */
            introduction?: string;
            /** @example Project Alpen */
            subject?: string;
            /** @example  */
            customer_reference: string;
            /**
             * @description Left out it is domestic. Every other case has the rate 0 on every line.
             * @example domestic
             * @enum {string}
             */
            tax_case: "domestic" | "reverse_charge" | "eu_service" | "third_country_service" | "exempt";
            /**
             * @description The printed reason of the case exempt.
             * @example
             */
            tax_exemption_reason: string;
            /**
             * @description The reference of the buyer (BT-10).
             * @example
             */
            buyer_reference: string;
            /** @example Beispiel GmbH */
            customer_name: string;
            lines: components["schemas"]["Line"][];
            totals: components["schemas"]["Totals"];
            discount?: components["schemas"]["Discount"];
            /**
             * @example invoice
             * @enum {string}
             */
            type: "invoice" | "correction";
            /** @example false */
            cancellation: boolean;
            corrects?: components["schemas"]["DocumentReference"];
            superseded_by?: components["schemas"]["DocumentReference"];
            source_quote?: components["schemas"]["DocumentReference"];
            settlement?: components["schemas"]["Settlement"];
            e_invoice?: components["schemas"]["EInvoiceFormats"];
            /**
             * @description Drafts only. The regime the next save applies.
             * @example kleinunternehmer
             * @enum {string}
             */
            save_vat_regime?: "standard" | "kleinunternehmer";
        };
        /** @description For an issued document the formats it was issued in. For a draft the formats it would be issued in today. A document that was issued in a format stays in it, and no other one gets it later. */
        EInvoiceFormats: {
            zugferd: components["schemas"]["EInvoiceFormat"];
            xrechnung: components["schemas"]["EInvoiceFormat"];
        };
        /** @description One format of an e-invoice. */
        EInvoiceFormat: {
            /** @example false */
            available: boolean;
            /**
             * @description Drafts only. The paths of the missing fields, or the codes of the rules that are broken.
             * @example [
             *       "seller.phone"
             *     ]
             */
            missing: string[];
        };
        /** @description The revision the person saw. */
        IssueInput: {
            /**
             * Format: int64
             * @example 1
             */
            revision: number;
        };
        QuoteReceipt: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            quote_id: string;
            /**
             * Format: uri
             * @example https://app.example.com/de-DE/businesses/0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e/quotes/0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5f
             */
            review_url: string;
        };
        /** @description Supply exactly one percentage or amount. A bearer token also requires a reason. */
        QuoteDiscount: {
            /**
             * @description Nonblank after trimming.
             * @example Volume discount
             */
            reason?: string;
            /**
             * Format: int32
             * @description 1000 is 10 %.
             * @example 1000
             */
            percent_permyriad?: number;
            /**
             * Format: int64
             * @example 2500
             */
            amount_cents?: number;
        };
        /** @description One line of a draft. */
        QuoteLineInput: {
            /** @example Consulting */
            description: string;
            /**
             * Format: int64
             * @description 2500 is 2.5.
             * @example 2500
             */
            quantity_thousandths: number;
            /**
             * @description The unit. The e-invoice codes are piece C62, hour HUR, day DAY, month MON, kilometer KMT and flat_rate LS.
             * @example hour
             * @enum {string}
             */
            unit: "piece" | "hour" | "day" | "month" | "kilometer" | "flat_rate";
            /**
             * Format: int64
             * @example 9000
             */
            unit_price_cents: number;
            /**
             * Format: int32
             * @description 1900 is 19 %. kleinunternehmer allows 0, standard allows 1900 and 700.
             * @example 1900
             */
            vat_rate_permyriad: number;
            discount?: components["schemas"]["QuoteDiscount"];
        };
        /** @description One line with its net amount. */
        QuoteLine: {
            /** @example Consulting */
            description: string;
            /**
             * Format: int64
             * @description 2500 is 2.5.
             * @example 2500
             */
            quantity_thousandths: number;
            /**
             * @description The unit. The e-invoice codes are piece C62, hour HUR, day DAY, month MON, kilometer KMT and flat_rate LS.
             * @example hour
             * @enum {string}
             */
            unit: "piece" | "hour" | "day" | "month" | "kilometer" | "flat_rate";
            /**
             * Format: int64
             * @example 9000
             */
            unit_price_cents: number;
            /**
             * Format: int32
             * @description 1900 is 19 %. kleinunternehmer allows 0, standard allows 1900 and 700.
             * @example 1900
             */
            vat_rate_permyriad: number;
            /**
             * Format: int32
             * @example 1
             */
            position: number;
            /**
             * Format: int64
             * @description After the discount of the line.
             * @example 22500
             */
            net_cents: number;
            discount?: components["schemas"]["QuoteDiscount"];
        };
        /** @description A draft of a quote. The language is the one of the customer when it is left out. */
        QuoteInput: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            customer_id: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            language?: "de-DE" | "en-US";
            /**
             * Format: date
             * @description Needed to issue the quote.
             * @example 2026-04-04
             */
            valid_until?: string;
            /**
             * @description The closing text. Printed below the lines.
             * @example
             */
            notes?: string;
            /**
             * @description Printed above the lines. Left out it is empty.
             * @example Thank you for your order.
             */
            introduction?: string;
            /** @example Project Alpen */
            subject?: string;
            /** @example  */
            customer_reference?: string;
            /**
             * @description Left out it is domestic. Every other case has the rate 0 on every line.
             * @example domestic
             * @enum {string}
             */
            tax_case?: "domestic" | "reverse_charge" | "eu_service" | "third_country_service" | "exempt";
            /**
             * @description The printed reason of the case exempt.
             * @example
             */
            tax_exemption_reason?: string;
            lines: components["schemas"]["QuoteLineInput"][];
            discount?: components["schemas"]["QuoteDiscount"];
        };
        /** @description Unsaved input to print. Nothing of it is stored. */
        QuotePreviewInput: {
            input: components["schemas"]["QuoteInput"];
            /**
             * Format: uuid
             * @description The saved draft that the input changes. Leave it out for a new one.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5f
             */
            draft_id?: string;
        };
        /** @description A draft of a quote and the revision the person saw. */
        QuoteUpdate: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            customer_id: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            language?: "de-DE" | "en-US";
            /**
             * Format: date
             * @description Needed to issue the quote.
             * @example 2026-04-04
             */
            valid_until?: string;
            /**
             * @description The closing text. Printed below the lines.
             * @example
             */
            notes?: string;
            /**
             * @description Printed above the lines. Left out it stays as it is, and an empty one removes it.
             * @example Thank you for your order.
             */
            introduction?: string;
            /** @example Project Alpen */
            subject?: string;
            /** @example  */
            customer_reference?: string;
            /**
             * @description Left out it is domestic. Every other case has the rate 0 on every line.
             * @example domestic
             * @enum {string}
             */
            tax_case?: "domestic" | "reverse_charge" | "eu_service" | "third_country_service" | "exempt";
            /**
             * @description The printed reason of the case exempt.
             * @example
             */
            tax_exemption_reason?: string;
            lines: components["schemas"]["QuoteLineInput"][];
            discount?: components["schemas"]["QuoteDiscount"];
            /**
             * Format: int64
             * @example 1
             */
            revision: number;
        };
        /** @description A quote. An issued one shows what it was frozen with. */
        Quote: {
            /** @example false */
            imported?: boolean;
            /**
             * @description Open, accepted or declined at import.
             * @example accepted
             */
            imported_quote_status?: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @example draft
             * @enum {string}
             */
            state: "draft" | "issued";
            /**
             * Format: int64
             * @example 1
             */
            revision: number;
            /**
             * @example kleinunternehmer
             * @enum {string}
             */
            vat_regime: "standard" | "kleinunternehmer";
            /**
             * @description Empty for a draft.
             * @example AN-20260001
             */
            number: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            issue_date?: string;
            /**
             * Format: date
             * @example 2026-04-04
             */
            valid_until?: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            customer_id: string;
            /** @example Beispiel GmbH */
            customer_name: string;
            /**
             * @example de-DE
             * @enum {string}
             */
            language: "de-DE" | "en-US";
            /**
             * @description The closing text. Printed below the lines.
             * @example
             */
            notes: string;
            /**
             * @description Printed above the lines.
             * @example Thank you for your order.
             */
            introduction?: string;
            /** @example Project Alpen */
            subject?: string;
            /** @example  */
            customer_reference: string;
            /**
             * @description Left out it is domestic. Every other case has the rate 0 on every line.
             * @example domestic
             * @enum {string}
             */
            tax_case: "domestic" | "reverse_charge" | "eu_service" | "third_country_service" | "exempt";
            /**
             * @description The printed reason of the case exempt.
             * @example
             */
            tax_exemption_reason: string;
            lines: components["schemas"]["QuoteLine"][];
            discount?: components["schemas"]["QuoteDiscount"];
            totals: components["schemas"]["Totals"];
            /** @description The invoices made from the quote, the newest first. */
            invoices: components["schemas"]["DocumentReference"][];
            /**
             * @description Drafts only. The regime the next save applies.
             * @example kleinunternehmer
             * @enum {string}
             */
            save_vat_regime?: "standard" | "kleinunternehmer";
        };
        /** @description A quote in a list. */
        QuoteSummary: {
            /** @example false */
            imported?: boolean;
            /**
             * @description Open, accepted or declined at import.
             * @example accepted
             */
            imported_quote_status?: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @example draft
             * @enum {string}
             */
            state: "draft" | "issued";
            /**
             * @description Empty for a draft.
             * @example AN-20260001
             */
            number: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            customer_id: string;
            /** @example Beispiel GmbH */
            customer_name: string;
            /**
             * Format: date
             * @example 2026-03-04
             */
            issue_date?: string;
            /**
             * Format: date
             * @example 2026-04-04
             */
            valid_until?: string;
            /**
             * Format: int64
             * @example 26775
             */
            gross_cents: number;
            /**
             * Format: date-time
             * @example 2026-03-04T09:15:00Z
             */
            created_at: string;
        };
        /** @description One page of quotes, the newest first. */
        QuoteList: {
            items: components["schemas"]["QuoteSummary"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description The line of an expense an entry comes from. */
        AssetPurchaseInput: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            booking_id: string;
            /**
             * Format: int32
             * @example 1
             */
            position: number;
            /**
             * Format: int64
             * @description The price with VAT.
             * @example 119000
             */
            gross_cents: number;
            /**
             * Format: int64
             * @description For a line at 0 % only: the VAT printed on the receipt. It decides the limits.
             * @example 19000
             */
            vat_cents?: number;
        };
        /** @description What is left of an asset that was bought before the books. */
        AssetOpeningInput: {
            /**
             * Format: int64
             * @description The base of the depreciation.
             * @example 1000000
             */
            cost_cents: number;
            /**
             * Format: int32
             * @example 2026
             */
            opening_year: number;
            /**
             * Format: int64
             * @description What is left on January 1 of the opening year.
             * @example 680000
             */
            opening_value_cents: number;
        };
        /** @description A new entry, with either purchase or opening. */
        AssetInput: {
            /** @example Laptop */
            name: string;
            /**
             * @example other_movable
             * @enum {string}
             */
            asset_group: "intangible" | "vehicle" | "office_equipment" | "other_movable";
            /**
             * @example linear
             * @enum {string}
             */
            method: "linear" | "degressive" | "low_value" | "pool" | "one_year";
            /**
             * Format: date
             * @example 2026-03-04
             */
            acquired_on: string;
            /**
             * Format: int32
             * @description For linear and degressive only.
             * @example 36
             */
            useful_life_months?: number;
            purchase?: components["schemas"]["AssetPurchaseInput"];
            opening?: components["schemas"]["AssetOpeningInput"];
        };
        /** @description How an asset left the business. */
        AssetDisposal: {
            /**
             * @example sale
             * @enum {string}
             */
            kind: "sale" | "loss" | "withdrawal";
            /**
             * Format: date
             * @example 2026-03-04
             */
            disposed_on: string;
            /**
             * Format: int64
             * @description The value of a withdrawal.
             * @example 20000
             */
            value_cents?: number;
        };
        /** @description A disposal to record. */
        AssetDisposalInput: {
            /**
             * @example sale
             * @enum {string}
             */
            kind: "sale" | "loss" | "withdrawal";
            /**
             * Format: date
             * @example 2026-03-04
             */
            disposed_on: string;
            /**
             * Format: int64
             * @description The value of a withdrawal and only of it.
             * @example 20000
             */
            value_cents?: number;
        };
        /** @description An entry of the register. It is never changed; a reversal undoes it. */
        Asset: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example Laptop */
            name: string;
            /**
             * @example other_movable
             * @enum {string}
             */
            asset_group: "intangible" | "vehicle" | "office_equipment" | "other_movable";
            /**
             * @example linear
             * @enum {string}
             */
            method: "linear" | "degressive" | "low_value" | "pool" | "one_year";
            /**
             * Format: date
             * @example 2026-03-04
             */
            acquired_on: string;
            /**
             * Format: int32
             * @description For linear and degressive only.
             * @example 36
             */
            useful_life_months?: number;
            /**
             * Format: int64
             * @example 119000
             */
            gross_cents: number;
            /**
             * Format: int64
             * @example 19000
             */
            vat_cents: number;
            /**
             * Format: int64
             * @description The base of the depreciation.
             * @example 100000
             */
            cost_cents: number;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            booking_id?: string;
            /**
             * Format: int32
             * @example 1
             */
            booking_position?: number;
            /**
             * Format: int32
             * @example 2026
             */
            opening_year?: number;
            /**
             * Format: int64
             * @example 680000
             */
            opening_value_cents?: number;
            /** @example false */
            reversed: boolean;
            disposal?: components["schemas"]["AssetDisposal"];
            /**
             * Format: date-time
             * @example 2026-03-04T09:15:00Z
             */
            created_at: string;
        };
        /** @description One page, the newest first. */
        AssetList: {
            items: components["schemas"]["Asset"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description An asset a figure comes from. */
        AssetName: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example Laptop */
            name: string;
        };
        /** @description One year of a schedule. */
        ScheduleYear: {
            /**
             * Format: int32
             * @example 2026
             */
            year: number;
            /**
             * @example depreciation_movable
             * @enum {string}
             */
            category: "depreciation_intangible" | "depreciation_movable" | "low_value_assets" | "pool_release";
            /**
             * Format: int64
             * @example 100000
             */
            opening_cents: number;
            /**
             * Format: int64
             * @example 33333
             */
            depreciation_cents: number;
            /**
             * Format: int64
             * @description What a disposal leaves. It is an expense of the year.
             * @example 0
             */
            remaining_value_cents: number;
            /**
             * Format: int64
             * @example 66667
             */
            closing_cents: number;
        };
        /** @description The pool of an entry. */
        AssetPool: {
            /**
             * Format: int32
             * @example 2026
             */
            acquired_year: number;
            /**
             * Format: int64
             * @description What the schedule of the pool releases.
             * @example 73334
             */
            sum_cents: number;
            assets: components["schemas"]["AssetName"][];
        };
        /** @description An entry with its schedule. */
        AssetDetail: {
            asset: components["schemas"]["Asset"];
            schedule: components["schemas"]["ScheduleYear"][];
            pool?: components["schemas"]["AssetPool"];
        };
        /** @description A line of an expense that entries do not cover. */
        AssetPurchase: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            booking_id: string;
            /**
             * Format: int32
             * @example 1
             */
            position: number;
            /**
             * Format: date
             * @example 2026-03-04
             */
            payment_date: string;
            /** @example Laptop */
            description: string;
            /**
             * Format: int32
             * @example 1900
             */
            vat_rate_permyriad: number;
            /**
             * Format: int64
             * @example 119000
             */
            gross_cents: number;
            /**
             * Format: int64
             * @example 19000
             */
            vat_cents: number;
            /**
             * Format: int64
             * @description What has no entry yet.
             * @example 119000
             */
            remaining_cents: number;
            /**
             * Format: int64
             * @example 19000
             */
            remaining_vat_cents: number;
        };
        /** @description One page, the newest first. */
        AssetPurchaseList: {
            items: components["schemas"]["AssetPurchase"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description An amount of one asset, or of a pool and its assets. */
        DepreciationItem: {
            /**
             * Format: int64
             * @example 33333
             */
            amount_cents: number;
            assets: components["schemas"]["AssetName"][];
        };
        /** @description What a category gets from the register in a year. */
        DepreciationSum: {
            /**
             * @example depreciation_movable
             * @enum {string}
             */
            category: "asset_sale" | "depreciation_intangible" | "depreciation_movable" | "low_value_assets" | "pool_release" | "asset_remaining_value";
            /**
             * Format: int64
             * @example 33333
             */
            amount_cents: number;
            items: components["schemas"]["DepreciationItem"][];
        };
        /** @description What the register adds to a year. */
        DepreciationYear: {
            /**
             * Format: int32
             * @example 2026
             */
            year: number;
            categories: components["schemas"]["DepreciationSum"][];
        };
        /** @description The amount of one key. A year without a checked form has no line, code or label. */
        TaxYearRow: {
            /** @example taxable_income */
            key: string;
            /**
             * Format: int32
             * @example 15
             */
            line: number;
            /**
             * @description The Kennzahl of the form.
             * @example 112
             */
            code: string;
            /**
             * @description The German wording of the form.
             * @example Umsatzsteuerpflichtige Betriebseinnahmen
             */
            label: string;
            /**
             * @example income
             * @enum {string}
             */
            side: "income" | "expense";
            /**
             * Format: int32
             * @description 1 or -1 in the sum of the side, 0 for the column that is shown and not summed.
             * @example 1
             */
            sign: number;
            /**
             * Format: int64
             * @example 11900
             */
            amount_cents: number;
        };
        /** @description The line of the form that sums a side. */
        TaxYearTotal: {
            /**
             * Format: int32
             * @example 23
             */
            line: number;
            /** @example 159 */
            code: string;
        };
        /** @description The figures of a year, as a close stores them. */
        TaxYearFigures: {
            /**
             * Format: int32
             * @example 1
             */
            version: number;
            /**
             * Format: int32
             * @example 2026
             */
            year: number;
            /**
             * @description The form the lines are from.
             * @example BMF, Anlage EÜR 2025
             */
            source: string;
            /** @example false */
            checked: boolean;
            income_total: components["schemas"]["TaxYearTotal"];
            expense_total: components["schemas"]["TaxYearTotal"];
            rows: components["schemas"]["TaxYearRow"][];
            /**
             * Format: int64
             * @example 11900
             */
            income_cents: number;
            /**
             * Format: int64
             * @example 11900
             */
            expense_cents: number;
        };
        /** @description The statement of a year. */
        IncomeSurplusStatement: {
            figures: components["schemas"]["TaxYearFigures"];
            /** @example false */
            closed: boolean;
            /**
             * Format: date-time
             * @example 2026-02-01T09:15:00Z
             */
            closed_at?: string;
        };
        /** @description One line of the form Anlage AVEÜR. A year without a form has no line, code or label. */
        AssetScheduleRow: {
            /**
             * @example vehicle
             * @enum {string}
             */
            section: "intangible" | "vehicle" | "office_equipment" | "other_movable" | "movable_total" | "pool" | "pool_total";
            /**
             * Format: int32
             * @description The year of purchase of the assets of a pool, 0 outside a pool.
             * @example 0
             */
            pool_year: number;
            /**
             * @example depreciation
             * @enum {string}
             */
            item: "cost" | "opening" | "additions" | "depreciation" | "disposals" | "closing";
            /**
             * Format: int32
             * @example 44
             */
            line: number;
            /**
             * @description The Kennzahl of the form.
             * @example 404
             */
            code: string;
            /**
             * @description The German wording of the form.
             * @example Summe AfA
             */
            label: string;
            /**
             * Format: int64
             * @description Positive, as the form prints the signs itself.
             * @example 250000
             */
            amount_cents: number;
        };
        /** @description The figures of the asset schedule of a year, as a close stores them. */
        AssetScheduleFigures: {
            /**
             * Format: int32
             * @example 1
             */
            version: number;
            /**
             * Format: int32
             * @example 2025
             */
            year: number;
            /**
             * @description The form the lines are from.
             * @example BMF, Anlage EÜR 2025
             */
            source: string;
            /**
             * @description The lines were compared with the official form.
             * @example true
             */
            checked: boolean;
            rows: components["schemas"]["AssetScheduleRow"][];
        };
        /** @description The asset schedule of a year. */
        AssetSchedule: {
            figures: components["schemas"]["AssetScheduleFigures"];
            /** @example false */
            closed: boolean;
            /**
             * @description The figures are the ones the close stored.
             * @example false
             */
            stored: boolean;
        };
        /** @description A booking line behind an amount. */
        TaxYearEntry: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            booking_id: string;
            /**
             * @example payment
             * @enum {string}
             */
            kind: "payment" | "other_income" | "expense";
            /**
             * Format: date
             * @example 2025-12-29
             */
            payment_date: string;
            /** @example Paper */
            description: string;
            /**
             * Format: uuid
             * @description The invoice of a payment.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            document_id?: string;
            /** @example RE-20260001 */
            document_number?: string;
            /** @example false */
            reversal: boolean;
            /** @example goods */
            category: string;
            /**
             * Format: int32
             * @example 1900
             */
            vat_rate_permyriad: number;
            /**
             * Format: int64
             * @description What the line adds to the amount.
             * @example 10000
             */
            amount_cents: number;
        };
        /** @description One page of booking lines, the newest first. */
        TaxYearEntryList: {
            items: components["schemas"]["TaxYearEntry"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description A booking near the turn of the year. */
        TurnOfYearEntry: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            booking_id: string;
            /**
             * @example payment
             * @enum {string}
             */
            kind: "payment" | "other_income" | "expense";
            /**
             * Format: date
             * @example 2025-12-29
             */
            payment_date: string;
            /** @example Paper */
            description: string;
            /**
             * Format: int64
             * @example 11900
             */
            gross_cents: number;
            /**
             * Format: uuid
             * @description The invoice of a payment.
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            document_id?: string;
            /** @example RE-20260001 */
            document_number?: string;
            /**
             * Format: int32
             * @description The year the booking counts in.
             * @example 2025
             */
            tax_year: number;
            /**
             * @description A person assigned it to a year.
             * @example false
             */
            reviewed: boolean;
        };
        /** @description One page of bookings, the newest first. */
        TurnOfYearEntryList: {
            items: components["schemas"]["TurnOfYearEntry"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description The year a booking counts in. */
        TaxYearAssignmentInput: {
            /**
             * Format: int32
             * @example 2025
             */
            tax_year: number;
        };
        /** @description One revision of an amount entered by hand. */
        ManualAmount: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * @example private_car_use
             * @enum {string}
             */
            key: "private_car_use" | "other_withdrawals" | "withdrawal_vat" | "meal_allowances" | "home_office_day_rate" | "home_office_lump_sum" | "private_vehicle_trips" | "commute_costs" | "commute_allowance";
            /**
             * Format: int32
             * @example 1
             */
            revision: number;
            /**
             * Format: int64
             * @example 11900
             */
            amount_cents: number;
            /** @example 1 percent of the list price */
            note: string;
            /**
             * Format: date-time
             * @example 2026-02-01T09:15:00Z
             */
            created_at: string;
            /**
             * @description Name or email address of the person. Empty when the account was deleted.
             * @example Erika Muster
             */
            created_by: string;
        };
        /** @description One page of revisions, the newest first. */
        ManualAmountList: {
            items: components["schemas"]["ManualAmount"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description A new amount for a key. */
        ManualAmountInput: {
            /**
             * @example private_car_use
             * @enum {string}
             */
            key: "private_car_use" | "other_withdrawals" | "withdrawal_vat" | "meal_allowances" | "home_office_day_rate" | "home_office_lump_sum" | "private_vehicle_trips" | "commute_costs" | "commute_allowance";
            /**
             * Format: int64
             * @description 0 withdraws the entry.
             * @example 120000
             */
            amount_cents: number;
            /** @example 1 percent of the list price */
            note: string;
        };
        /**
         * @description Named columns of quotes.csv or invoices.csv, with decimal amounts in EUR. The file is taken from the upload.
         * @example {
         *       "number": "RE-20230001",
         *       "issue_date": "2023-12-01",
         *       "gross": "100.00"
         *     }
         */
        PdfFields: {
            [key: string]: string;
        };
        PdfReview: {
            /**
             * @description SHA-256 of the original in lowercase hexadecimal.
             * @example 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
             */
            id: string;
            /**
             * @description invoice or quote
             * @example invoice
             */
            kind: string;
            fields: components["schemas"]["PdfFields"];
            /** @description Customer columns for creation or matching by address. Otherwise fields.customer names an existing import reference or customer UUID. A UUID that also names an import reference is ambiguous and refused. */
            customer: {
                [key: string]: string;
            };
            /** @description payments.csv columns including reference, date, amount, account, tax_year and replace_income (booking UUID or distinct). */
            payments: {
                [key: string]: string;
            }[];
            /** @example false */
            confirmed: boolean;
            /** @description Origin of each suggestion, xml, pdf or csv. */
            sources: {
                [key: string]: string;
            };
            /**
             * @description manual requires entry by hand, unsupported indicates unsupported content, unmatched means no unique list match, conflict:<field> indicates differing suggestions including conflict:kind.
             * @example [
             *       "manual"
             *     ]
             */
            warnings: string[];
        };
        PdfPreview: {
            documents: components["schemas"]["PdfReview"][];
        };
        IncomeMatch: {
            /** @example P1 */
            payment: string;
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            booking_id: string;
            /** @example true */
            eligible: boolean;
            /** @example Workshop */
            description: string;
        };
        HistoricalPayment: {
            /**
             * Format: date
             * @example 2023-12-28
             */
            date: string;
            /**
             * Format: int64
             * @example 4000
             */
            amount_cents: number;
        };
        /** @description What a check found in one table. */
        DataImportTable: {
            /**
             * @example invoices
             * @enum {string}
             */
            table: "customers" | "quotes" | "invoices" | "payments" | "other_income" | "expenses" | "assets" | "disposals";
            /**
             * Format: int32
             * @example 12
             */
            rows: number;
            /**
             * Format: int32
             * @description Rows an import would add.
             * @example 10
             */
            new: number;
            /**
             * Format: int32
             * @description Rows an earlier import brought in.
             * @example 2
             */
            known: number;
            /**
             * Format: int64
             * @description The sum of the amounts of all rows.
             * @example 1190000
             */
            sum_cents: number;
        };
        /** @description One thing that is wrong with a row, or worth a look. */
        DataImportProblem: {
            /**
             * @example error
             * @enum {string}
             */
            severity: "error" | "warning";
            /**
             * @description The table, empty for a file that no table names.
             * @example invoices
             */
            table: string;
            /**
             * Format: int32
             * @description The line in the file, 0 for the whole table.
             * @example 3
             */
            row: number;
            /**
             * @description Empty for the whole row.
             * @example gross
             */
            column: string;
            /**
             * @example totals_differ
             * @enum {string}
             */
            code: "column_missing" | "column_unknown" | "table_unknown" | "value_missing" | "value_invalid" | "reference_duplicate" | "reference_unknown" | "depends_on_error" | "content_changed" | "number_taken" | "sequence_missing" | "totals_differ" | "vat_period_missing" | "account_unknown" | "year_too_early" | "year_closed" | "file_missing" | "file_type" | "file_too_large" | "rule_refused" | "vat_deviates" | "file_unused";
            /**
             * @description What the code is about: a reference, a name or the text of a rule.
             * @example
             */
            detail: string;
        };
        /** @description The result of a check. */
        DataImportReport: {
            income_matches?: components["schemas"]["IncomeMatch"][];
            tables: components["schemas"]["DataImportTable"][];
            /** @description Errors first, at most 500. */
            problems: components["schemas"]["DataImportProblem"][];
            /**
             * Format: int32
             * @description All problems.
             * @example 0
             */
            problem_count: number;
            /**
             * Format: int32
             * @description An import needs 0.
             * @example 0
             */
            error_count: number;
        };
        /** @description One import that was carried out. */
        DataImport: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /** @example books-2024.zip */
            name: string;
            /**
             * Format: int32
             * @example 120
             */
            added: number;
            /**
             * Format: int32
             * @example 0
             */
            known: number;
            /**
             * Format: date-time
             * @example 2026-12-01T09:15:00Z
             */
            created_at: string;
            /**
             * @description Name or email address of the person. Empty when the account was deleted.
             * @example Erika Muster
             */
            created_by: string;
        };
        /** @description One page of imports, the newest first. */
        DataImportList: {
            items: components["schemas"]["DataImport"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description One Kennzahl of the filed statement beside Solobill. */
        FiledComparisonRow: {
            /**
             * @description The Kennzahl.
             * @example 112
             */
            code: string;
            /**
             * Format: int32
             * @description The line of the form, 0 for a Kennzahl that Solobill does not fill.
             * @example 15
             */
            line: number;
            /**
             * @description The label of the form, empty for a total and for a Kennzahl that Solobill does not fill.
             * @example Umsatzsteuerpflichtige Betriebseinnahmen
             */
            label: string;
            /**
             * @description Set for the line that sums a side.
             * @example income
             * @enum {string}
             */
            total?: "income" | "expense";
            /**
             * Format: int64
             * @description The amount of Solobill.
             * @example 100000
             */
            amount_cents: number;
            /**
             * Format: int64
             * @description Absent for a Kennzahl that was not entered.
             * @example 100000
             */
            filed_cents?: number;
            /**
             * Format: int64
             * @description The filed amount less that of Solobill.
             * @example 0
             */
            difference_cents: number;
        };
        /** @description The filed figures of a year beside those of Solobill. */
        FiledFigures: {
            /**
             * @example equal
             * @enum {string}
             */
            state: "none" | "equal" | "different";
            /**
             * Format: date-time
             * @example 2026-12-01T09:15:00Z
             */
            recorded_at?: string;
            rows: components["schemas"]["FiledComparisonRow"][];
        };
        /** @description The figures of a filed statement. */
        FiledFiguresInput: {
            amounts: {
                /** @example 112 */
                code: string;
                /**
                 * Format: int64
                 * @example 100000
                 */
                amount_cents: number;
            }[];
        };
        /** @description Whether a year can be closed. */
        ClosingCheck: {
            /** @example false */
            closed: boolean;
            /** @example [] */
            blockers: ("too_early" | "no_checked_mapping" | "asset_entry_missing")[];
            /** @example [] */
            warnings: ("turn_of_year_unreviewed" | "earlier_year_open" | "receipts_without_expense" | "filed_figures_missing")[];
            /**
             * @description How the filed figures of an open year stand to those of Solobill. A difference needs a note to close.
             * @example none
             * @enum {string}
             */
            filed_figures: "none" | "equal" | "different";
            /**
             * @description Covers the figures of Anlage EÜR and of the asset schedule of an open year. Send it back as received to close the year.
             * @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
             */
            figures_sha256: string;
        };
        /** @description Who opened a closed year again, when and why. */
        TaxYearReopening: {
            /** @example A receipt was missing */
            reason: string;
            /**
             * Format: date-time
             * @example 2026-02-01T09:15:00Z
             */
            reopened_at: string;
            /**
             * @description Name or email address of the person. Empty when the account was deleted.
             * @example Erika Muster
             */
            reopened_by: string;
        };
        /** @description One close of a year. */
        TaxYearClosing: {
            /**
             * Format: uuid
             * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
             */
            id: string;
            /**
             * Format: int32
             * @example 1
             */
            revision: number;
            /**
             * Format: date-time
             * @example 2026-02-01T09:15:00Z
             */
            closed_at: string;
            /**
             * @description Name or email address of the person. Empty when the account was deleted.
             * @example Erika Muster
             */
            closed_by: string;
            /** @example  */
            note: string;
            figures: components["schemas"]["TaxYearFigures"];
            /** @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08 */
            figures_sha256: string;
            asset_schedule?: components["schemas"]["AssetScheduleFigures"];
            /**
             * @description Absent for a close from before the asset schedule was stored.
             * @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
             */
            asset_schedule_sha256?: string;
            /** @description The comparison with the filed figures. Absent for a close without them. */
            filed_figures?: components["schemas"]["FiledComparisonRow"][];
            reopening?: components["schemas"]["TaxYearReopening"];
        };
        /** @description One page of closes, the newest first. */
        TaxYearClosingList: {
            items: components["schemas"]["TaxYearClosing"][];
            /**
             * @description Empty on the last page.
             * @example
             */
            next_cursor: string;
        };
        /** @description A close of a year. */
        CloseTaxYearInput: {
            /**
             * @description The hash of the closing check, as received. It covers both sets of figures.
             * @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
             */
            figures_sha256: string;
            /** @example  */
            note?: string;
        };
        /** @description Why a year is opened again. */
        ReopenTaxYearInput: {
            /** @example A receipt was missing */
            reason: string;
        };
    };
    responses: {
        /** @description An error of the account. */
        AccountProblem: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["AccountProblem"];
            };
        };
        /** @description An error. */
        Problem: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
    };
    parameters: {
        /**
         * @description The address of the web app, which the browser sends.
         * @example https://app.example.com
         */
        origin: string;
        /**
         * @description The business.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        business_id: string;
        /**
         * @description The person.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        user_id: string;
        /**
         * @description The invitation.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        invitation_id: string;
        /**
         * @description The customer.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        customer_id: string;
        /**
         * @description The invoice.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        invoice_id: string;
        /**
         * @description The quote.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        quote_id: string;
        /**
         * @description The money account.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        money_account_id: string;
        /**
         * @description The transaction of the bank.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        bank_transaction_id: string;
        /**
         * @description The connection to a bank.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        bank_connection_id: string;
        /**
         * @description The booking.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        booking_id: string;
        /**
         * @description The entry of the register.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        asset_id: string;
        /**
         * @description The device that takes notifications.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        subscription_id: string;
        /**
         * @description The write-off.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        write_off_id: string;
        /**
         * @description The receipt.
         * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
         */
        receipt_id: string;
        /**
         * @description The year of the numbers.
         * @example 2026
         */
        year: number;
        /**
         * @description How many items a page holds.
         * @example 50
         */
        limit: number;
        /**
         * @description next_cursor of the page before.
         * @example
         */
        cursor: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    ListAPIKeys: {
        parameters: {
            query?: {
                /**
                 * @description Maximum number of keys to return.
                 * @example 10
                 */
                limit?: number;
                /**
                 * @description The nonempty next_cursor from the previous page.
                 * @example 54e54171-64ac-4739-a5b1-bb88ee9a78a3
                 */
                cursor?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page of public metadata. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["APIKeys"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    CreateAPIKey: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["APIKeyInput"];
            };
        };
        responses: {
            /** @description Public metadata and the one-time bearer. */
            201: {
                headers: {
                    /** @description Prevent storage of the secret. */
                    "Cache-Control"?: "no-store";
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["APIKeyGrant"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    RevokeAPIKey: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path: {
                /**
                 * @description Key UUID.
                 * @example 54e54171-64ac-4739-a5b1-bb88ee9a78a3
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No matching active key remains for this account. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    getProfile: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Current profile. Do not cache. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "account_id": "01945000-1234-7000-8000-012345678901",
                     *       "email": "ada@example.com",
                     *       "display_name": "Ada",
                     *       "picture_version": null
                     *     }
                     */
                    "application/json": components["schemas"]["Profile"];
                };
            };
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    setDisplayName: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Send the new display name or null to clear it. */
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "display_name": "Ada"
                 *     }
                 */
                "application/json": {
                    /** @example Ada */
                    display_name: string | null;
                };
            };
        };
        responses: {
            /** @description Current profile. Do not cache. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "account_id": "01945000-1234-7000-8000-012345678901",
                     *       "email": "ada@example.com",
                     *       "display_name": "Ada",
                     *       "picture_version": null
                     *     }
                     */
                    "application/json": components["schemas"]["Profile"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    putPicture: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Send the image bytes directly without a multipart wrapper. */
        requestBody: {
            content: {
                "image/jpeg": string;
                "image/png": string;
                "image/webp": string;
            };
        };
        responses: {
            /** @description Current profile. Do not cache. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "account_id": "01945000-1234-7000-8000-012345678901",
                     *       "email": "ada@example.com",
                     *       "display_name": "Ada",
                     *       "picture_version": "01945000-1234-7001-8000-012345678902"
                     *     }
                     */
                    "application/json": components["schemas"]["Profile"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    deletePicture: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Current profile. Do not cache. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "account_id": "01945000-1234-7000-8000-012345678901",
                     *       "email": "ada@example.com",
                     *       "display_name": "Ada",
                     *       "picture_version": null
                     *     }
                     */
                    "application/json": components["schemas"]["Profile"];
                };
            };
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    getPicture: {
        parameters: {
            query?: never;
            header?: {
                /**
                 * @description Revalidate a cached version.
                 * @example "01945000-1234-7000-8000-012345678901"
                 */
                "If-None-Match"?: string;
            };
            path: {
                /**
                 * @description Value returned by the profile.
                 * @example 01945000-1234-7000-8000-012345678901
                 */
                account_id: string;
                /**
                 * @description Value returned by the profile.
                 * @example 01945000-1234-7000-8000-012345678901
                 */
                picture_version: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Current JPEG with nosniff. */
            200: {
                headers: {
                    "X-Content-Type-Options"?: string;
                    /** @description Quoted picture version */
                    ETag?: string;
                    "Cache-Control"?: string;
                    Vary?: string;
                    [name: string]: unknown;
                };
                content: {
                    "image/jpeg": string;
                };
            };
            /** @description Authorized cached version still current. */
            304: {
                headers: {
                    "X-Content-Type-Options"?: string;
                    /** @description Quoted picture version */
                    ETag?: string;
                    "Cache-Control"?: string;
                    Vary?: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    listSignInMethods: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Show available sign-in methods. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "password": false,
                     *       "passkey": false,
                     *       "signup": false,
                     *       "signup_mode": "closed",
                     *       "password_reset": false,
                     *       "email_sign_in": false,
                     *       "providers": [
                     *         {
                     *           "id": "work",
                     *           "display_name": "Work"
                     *         }
                     *       ]
                     *     }
                     */
                    "application/json": components["schemas"]["OfferedMethods"];
                };
            };
            500: components["responses"]["AccountProblem"];
        };
    };
    listAccountSignInMethods: {
        parameters: {
            query?: {
                /**
                 * @description Maximum number of identities to return.
                 * @example 10
                 */
                limit?: number;
                /**
                 * @description Use the nonempty next_cursor from the previous page.
                 * @example aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
                 */
                cursor?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Inspect your sign-in methods. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "password_set": false,
                     *       "totp_enabled": true,
                     *       "recovery_codes_remaining": 8,
                     *       "identities": {
                     *         "items": [
                     *           {
                     *             "provider": {
                     *               "id": "work",
                     *               "display_name": "Work"
                     *             },
                     *             "subject": "person",
                     *             "email": "person@example.com",
                     *             "linked_at": "2026-01-01T00:00:00Z",
                     *             "removable": false
                     *           }
                     *         ],
                     *         "next_cursor": ""
                     *       }
                     *     }
                     */
                    "application/json": components["schemas"]["AccountMethods"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    getDeletion: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Current deletion state. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeletionStatus"];
                };
            };
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    deleteAccount: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Supply the current password or a deletion challenge and any required second factor. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["DeletionProof"];
            };
        };
        responses: {
            /** @description Read status. The link is queued or the account is disabled and cleanup is pending. */
            202: {
                headers: {
                    /** @description Only for accepted. Clear both Lax cookies with Max-Age=0 and past Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeletionResult"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    withdrawDeletion: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No link is live. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    previewDeletion: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "token": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
                 *     }
                 */
                "application/json": components["schemas"]["ConfirmEmailInput"];
            };
        };
        responses: {
            /** @description The link is live. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeletionPreview"];
                };
            };
            400: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    confirmDeletion: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "token": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
                 *     }
                 */
                "application/json": components["schemas"]["ConfirmEmailInput"];
            };
        };
        responses: {
            /** @description Account disabled and cleanup pending. No cookies change. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeletionResult"];
                };
            };
            400: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    requestEmailConfirmation: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Request accepted. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    confirmEmail: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ConfirmEmailInput"];
            };
        };
        responses: {
            /** @description Link consumed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    beginDeletionPasskey: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Start a passkey assertion for deletion. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly SameSite=Strict path / ceremony cookie. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RequestOptions"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    finishDeletionPasskey: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description PublicKeyCredential.toJSON() up to 65536 bytes. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["Assertion"];
            };
        };
        responses: {
            /** @description Submit the challenge to DeleteAccount before expiry. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountChallenge"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    startDeletionOidc: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Trusted provider ID. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProviderChoice"];
            };
        };
        responses: {
            /** @description Authorization URL and a five-minute browser proof. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly host proof at / with Max-Age and Expires, SameSite=Lax or None for Apple. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Authorization"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    beginCredentialPasskey: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Supply proof for this operation. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["CredentialIntent"];
            };
        };
        responses: {
            /** @description Start a passkey assertion for a credential change. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly SameSite=Strict path / ceremony cookie. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RequestOptions"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    finishCredentialPasskey: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description PublicKeyCredential.toJSON() up to 65536 bytes. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["Assertion"];
            };
        };
        responses: {
            /** @description Submit the challenge with the intended change before expiry. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountChallenge"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    startCredentialOidc: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Trusted provider ID. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["CredentialProvider"];
            };
        };
        responses: {
            /** @description Authorization URL and a five-minute browser proof. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly host proof at / with Max-Age and Expires, SameSite=Lax or None for Apple. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Authorization"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    regenerateRecoveryCodes: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Replace all codes for an active enrollment. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["CredentialProof"];
            };
        };
        responses: {
            /** @description Save these codes now. They appear once. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecoveryCodes"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    unlinkOidc: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Keep at least one usable sign-in method. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["UnlinkInput"];
            };
        };
        responses: {
            /** @description Identity removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    signInWithPassword: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Registered email and password. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["PasswordSignIn"];
            };
        };
        responses: {
            /** @description Signed in with fresh cookies. */
            200: {
                headers: {
                    /** @description Fresh Lax session and CSRF cookies with Max-Age and Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            /** @description Complete within five minutes. No cookies are set. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountChallenge"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    getCurrentAccount: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Current public identity. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    signOut: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Session revoked. */
            204: {
                headers: {
                    /** @description Clear both Lax cookies with Max-Age=0 and past Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    changePassword: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description New password and optional proof. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["PasswordChange"];
            };
        };
        responses: {
            /** @description Password replaced and sessions revoked. */
            204: {
                headers: {
                    /** @description Clear both Lax cookies with Max-Age=0 and past Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    completeLogin: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Spend one proof and the challenge together. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["SignInCompletion"];
            };
        };
        responses: {
            /** @description Signed in with fresh cookies. */
            200: {
                headers: {
                    /** @description Fresh Lax session and CSRF cookies with Max-Age and Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    beginTotp: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Supply proof for this operation. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["CredentialProof"];
            };
        };
        responses: {
            /** @description Confirm in this session within ten minutes. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TotpProvisioning"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    confirmTotp: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Spend the first step and revoke other sessions. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["TotpConfirmation"];
            };
        };
        responses: {
            /** @description Save these codes now. They appear once. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecoveryCodes"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    disableTotp: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Retire the current factor. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["CredentialProof"];
            };
        };
        responses: {
            /** @description Enrollment retired. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    beginRegistration: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Supply proof for this operation. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["CredentialProof"];
            };
        };
        responses: {
            /** @description Start passkey registration. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly SameSite=Strict path / ceremony cookie. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreationOptions"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    finishRegistration: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description PublicKeyCredential.toJSON() up to 65536 bytes. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["Attestation"];
            };
        };
        responses: {
            /** @description Register a passkey. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Passkey"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    beginPasskeyLogin: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Start discoverable sign-in. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly SameSite=Strict path / ceremony cookie. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RequestOptions"];
                };
            };
            400: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    finishPasskeyLogin: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description PublicKeyCredential.toJSON() up to 65536 bytes. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["Assertion"];
            };
        };
        responses: {
            /** @description Sign in with a passkey. */
            200: {
                headers: {
                    /** @description Fresh Lax session and CSRF cookies with Max-Age and Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            /** @description Complete the challenge within five minutes. No session cookies. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountChallenge"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    listPasskeys: {
        parameters: {
            query?: {
                /**
                 * @description Maximum number of passkeys to return.
                 * @example 10
                 */
                limit?: number;
                /**
                 * @description Use the nonempty next_cursor from the previous page.
                 * @example AQID
                 */
                cursor?: components["schemas"]["CredentialID"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description List your passkeys. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Passkeys"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    removePasskey: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path: {
                /** @description Unpadded base64url credential ID. */
                credentialId: components["schemas"]["CredentialID"];
            };
            cookie?: never;
        };
        /** @description Supply proof for this operation. */
        requestBody?: {
            content: {
                "application/json": components["schemas"]["CredentialProof"];
            };
        };
        responses: {
            /** @description Remove a passkey. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            404: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    startOidcSignIn: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Trusted provider ID. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProviderLogin"];
            };
        };
        responses: {
            /** @description Authorization URL and a five-minute browser proof. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly host proof at / with Max-Age and Expires, SameSite=Lax or None for Apple. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Authorization"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            410: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    startOidcLink: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description Trusted provider ID. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["LinkInput"];
            };
        };
        responses: {
            /** @description Authorization URL and a five-minute browser proof. */
            200: {
                headers: {
                    /** @description Five-minute Secure HttpOnly host proof at / with Max-Age and Expires, SameSite=Lax or None for Apple. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Authorization"];
                };
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    takeOidcResult: {
        parameters: {
            query?: never;
            header: {
                /**
                 * @description The address of the web app, which the browser sends.
                 * @example https://app.example.com
                 */
                Origin: components["parameters"]["origin"];
            };
            path?: never;
            cookie?: never;
        };
        /** @description ID from this tab's start. */
        requestBody: {
            content: {
                "application/json": {
                    /**
                     * Format: uuid
                     * @example 01942ae0-65ad-7111-8111-123456789abc
                     */
                    attempt_id: string;
                };
            };
        };
        responses: {
            /** @description Signed in or signed up. */
            200: {
                headers: {
                    /** @description Fresh Lax session and CSRF cookies with Max-Age and Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            /** @description Second factor required for login or proof for a pending action. Only credential includes operation. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReturnChallenge"];
                };
            };
            /** @description Linked identity. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            409: components["responses"]["AccountProblem"];
            410: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
            502: components["responses"]["AccountProblem"];
        };
    };
    finishOidc: {
        parameters: {
            query: {
                /** @description Authorization response state. */
                state: string;
                /** @description Authorization response code of at most 4096 bytes. */
                code?: string;
                /** @description Authorization response error. */
                error?: string;
            };
            header?: never;
            path: {
                /** @description Provider selected at start. */
                provider: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Browser proof cleared and session started. */
            200: {
                headers: {
                    /** @description Clear the OIDC proof. Fresh Lax session and CSRF cookies with Max-Age and Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            /** @description Use CompleteLogin for login or DeleteAccount for deletion or submit the challenge for the chosen credential change before expiry. Only the browser proof is cleared. */
            202: {
                headers: {
                    /** @description Clear the OIDC proof with Max-Age=0 and past Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountChallenge"];
                };
            };
            /** @description Linked to the original live session. Only the browser proof is cleared. */
            204: {
                headers: {
                    /** @description Clear the OIDC proof with Max-Age=0 and past Expires. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description Redirect mode only. Follow with GET and redeem from the landing page. */
            303: {
                headers: {
                    /** @description Fixed application path without query or fragment. */
                    Location?: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["AccountProblem"];
            401: components["responses"]["AccountProblem"];
            403: components["responses"]["AccountProblem"];
            410: components["responses"]["AccountProblem"];
            413: components["responses"]["AccountProblem"];
            415: components["responses"]["AccountProblem"];
            429: components["responses"]["AccountProblem"];
            500: components["responses"]["AccountProblem"];
        };
    };
    exportAccount: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The ZIP file. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/zip": string;
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
        };
    };
    getMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The person. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Me"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    getDeletionImpact: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The effect on each business. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeletionImpact"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    listBusinesses: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BusinessList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createBusiness: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Supply the legal name and any business details you already know. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["BusinessCreate"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Business"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
        };
    };
    getBusiness: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The business. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Business"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateBusiness: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Send the full business details, including the number formats you want to keep. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["BusinessInput"];
            };
        };
        responses: {
            /** @description Changed. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Business"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listMembers: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MemberList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateMember: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The person.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                user_id: components["parameters"]["user_id"];
            };
            cookie?: never;
        };
        /** @description Choose the new role for this member. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["MemberUpdate"];
            };
        };
        responses: {
            /** @description Changed. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Member"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    removeMember: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The person.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                user_id: components["parameters"]["user_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listInvitations: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InvitationList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Supply the email address the provider will verify and the role to grant. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["InvitationInput"];
            };
        };
        responses: {
            /** @description Invited. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invitation"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    revokeInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invitation.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invitation_id: components["parameters"]["invitation_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Revoked. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listVatRegimePeriods: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["VatRegimePeriodList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createVatRegimePeriod: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Specify the start date and VAT regime. For a correction, identify the period to replace. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["VatRegimePeriodInput"];
            };
        };
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["VatRegimePeriod"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listNumberSeries: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NumberSeriesList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    setNumberSeries: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The year of the numbers.
                 * @example 2026
                 */
                year: components["parameters"]["year"];
            };
            cookie?: never;
        };
        /** @description Send the last number used elsewhere. For example, send 9 to start at 10. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["NumberSeriesInput"];
            };
        };
        responses: {
            /** @description Set. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NumberSeries"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listCustomers: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CustomerList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createCustomer: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Supply the customer details to use on new documents. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["CustomerInput"];
            };
        };
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Customer"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getCustomer: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The customer.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                customer_id: components["parameters"]["customer_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The customer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Customer"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateCustomer: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The customer.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                customer_id: components["parameters"]["customer_id"];
            };
            cookie?: never;
        };
        /** @description Send the updated customer details. Issued documents keep their original data. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["CustomerInput"];
            };
        };
        responses: {
            /** @description Changed. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Customer"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    archiveCustomer: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The customer.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                customer_id: components["parameters"]["customer_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Archived. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Customer"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    unarchiveCustomer: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The customer.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                customer_id: components["parameters"]["customer_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Restored. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Customer"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getOverview: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The overview with one page of tasks. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Overview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    listInvoices: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InvoiceList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    createInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Choose a customer and supply the draft lines. Amounts in cents use integers. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["InvoiceInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invoice"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    previewInvoicePdf: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description The input of the form and the saved draft it belongs to, if any. */
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "input": {
                 *         "customer_id": "0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e",
                 *         "service_date_from": "2026-03-01",
                 *         "service_date_to": "2026-03-04",
                 *         "due_date": "2026-03-18",
                 *         "subject": "Project Alpen",
                 *         "introduction": "Thank you for your order.",
                 *         "lines": [
                 *           {
                 *             "description": "Consulting",
                 *             "quantity_thousandths": 2500,
                 *             "unit": "hour",
                 *             "unit_price_cents": 9000,
                 *             "vat_rate_permyriad": 1900
                 *           }
                 *         ]
                 *       },
                 *       "draft_id": "0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5f"
                 *     }
                 */
                "application/json": components["schemas"]["InvoicePreviewInput"];
            };
        };
        responses: {
            /** @description The PDF of the draft. */
            200: {
                headers: {
                    /**
                     * @description Always no-store.
                     * @example no-store
                     */
                    "Cache-Control"?: string;
                    /**
                     * @description The net amount of every line after its discount, in cents, in the order of the lines and separated by commas. Empty without lines.
                     * @example 22500
                     */
                    "Solobill-Line-Net-Cents"?: string;
                    /**
                     * @description The amounts of the document as the JSON of the schema Totals.
                     * @example {"net_cents":22500,"discount_cents":0,"net_after_discount_cents":22500,"vat":[{"rate_permyriad":1900,"net_cents":22500,"vat_cents":4275}],"vat_cents":4275,"gross_cents":26775}
                     */
                    "Solobill-Totals"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/pdf": string;
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The invoice. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invoice"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /** @description Send the complete list of invoice lines, including unchanged lines. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["InvoiceUpdate"];
            };
        };
        responses: {
            /** @description Saved. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invoice"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    issueInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /** @description Send the revision of the invoice draft you reviewed. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["IssueInput"];
            };
        };
        responses: {
            /** @description Issued. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invoice"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    correctInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The draft. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invoice"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    cancelInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The draft. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invoice"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getInvoicePdf: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The PDF. */
            200: {
                headers: {
                    /** @description The file name. */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/pdf": string;
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getInvoiceXrechnung: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The XML. */
            200: {
                headers: {
                    /** @description The file name. */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/xml": string;
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listQuotes: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["QuoteList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createQuote: {
        parameters: {
            query?: never;
            header?: {
                /**
                 * @description One UUID per handover. Required only for bearer requests.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                "Idempotency-Key"?: string;
            };
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Choose a customer and supply the draft lines and any validity date. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["QuoteInput"];
            };
        };
        responses: {
            /** @description Handover receipt for a new or repeated request. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["QuoteReceipt"];
                };
            };
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Quote"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            410: components["responses"]["Problem"];
        };
    };
    previewQuotePdf: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description The input of the form and the saved draft it belongs to, if any. */
        requestBody: {
            content: {
                /**
                 * @example {
                 *       "input": {
                 *         "customer_id": "0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e",
                 *         "valid_until": "2026-04-04",
                 *         "subject": "Project Alpen",
                 *         "introduction": "Thank you for your order.",
                 *         "lines": [
                 *           {
                 *             "description": "Consulting",
                 *             "quantity_thousandths": 2500,
                 *             "unit": "hour",
                 *             "unit_price_cents": 9000,
                 *             "vat_rate_permyriad": 1900
                 *           }
                 *         ]
                 *       },
                 *       "draft_id": "0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5f"
                 *     }
                 */
                "application/json": components["schemas"]["QuotePreviewInput"];
            };
        };
        responses: {
            /** @description The PDF of the draft. */
            200: {
                headers: {
                    /**
                     * @description Always no-store.
                     * @example no-store
                     */
                    "Cache-Control"?: string;
                    /**
                     * @description The net amount of every line after its discount, in cents, in the order of the lines and separated by commas. Empty without lines.
                     * @example 22500
                     */
                    "Solobill-Line-Net-Cents"?: string;
                    /**
                     * @description The amounts of the document as the JSON of the schema Totals.
                     * @example {"net_cents":22500,"discount_cents":0,"net_after_discount_cents":22500,"vat":[{"rate_permyriad":1900,"net_cents":22500,"vat_cents":4275}],"vat_cents":4275,"gross_cents":26775}
                     */
                    "Solobill-Totals"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/pdf": string;
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getQuote: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The quote. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Quote"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateQuote: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        /** @description Send the complete list of quote lines, including unchanged lines. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["QuoteUpdate"];
            };
        };
        responses: {
            /** @description Saved. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Quote"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteQuote: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    issueQuote: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        /** @description Send the revision of the quote draft you reviewed. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["IssueInput"];
            };
        };
        responses: {
            /** @description Issued. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Quote"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getQuotePdf: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The PDF. */
            200: {
                headers: {
                    /** @description The file name. */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/pdf": string;
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    convertQuote: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The invoice draft. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invoice"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listMoneyAccounts: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MoneyAccountList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createMoneyAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Give the account a name and choose bank, cash or other. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["MoneyAccountInput"];
            };
        };
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MoneyAccount"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateMoneyAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The money account.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                money_account_id: components["parameters"]["money_account_id"];
            };
            cookie?: never;
        };
        /** @description Send both the account name and type, even if only one changed. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["MoneyAccountInput"];
            };
        };
        responses: {
            /** @description Done. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MoneyAccount"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    archiveMoneyAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The money account.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                money_account_id: components["parameters"]["money_account_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MoneyAccount"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    unarchiveMoneyAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The money account.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                money_account_id: components["parameters"]["money_account_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MoneyAccount"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listPayments: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BookingList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    recordPayment: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /** @description Supply the money account, payment date and positive amount in cents. Set refund to true for money returned to the customer. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["PaymentInput"];
            };
        };
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Booking"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listWriteOffs: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WriteOffList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    writeOffInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /** @description Supply the entire outstanding amount in cents and the reason for the write-off. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["WriteOffInput"];
            };
        };
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WriteOff"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    reverseWriteOff: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The write-off.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                write_off_id: components["parameters"]["write_off_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WriteOff"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listOtherIncome: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BookingList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    recordOtherIncome: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Enter the gross amount in cents and the applicable VAT rate. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["OtherIncomeInput"];
            };
        };
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Booking"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getBooking: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The saved booking. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Booking"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    setBookingReceipt: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    /**
                     * Format: uuid
                     * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                     */
                    receipt_id: string | null;
                };
            };
        };
        responses: {
            /** @description The saved booking. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Booking"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    reverseBooking: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Booking"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getFileStore: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The store. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FileStore"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    importBankFile: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The money account.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                money_account_id: components["parameters"]["money_account_id"];
            };
            cookie?: never;
        };
        /** @description Attach one N26 CSV or CAMT.053 XML file in the file field. */
        requestBody: {
            content: {
                "multipart/form-data": {
                    /**
                     * Format: binary
                     * @description The file, at most 5 MiB.
                     */
                    file: string;
                };
            };
        };
        responses: {
            /** @description Imported. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankImport"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
        };
    };
    listBankImports: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankImportList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listBankTransactions: {
        parameters: {
            query?: {
                /**
                 * @description Only the open transactions, or only the settled ones.
                 * @example open
                 */
                state?: "open" | "settled";
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankTransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getBankTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The transaction of the bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_transaction_id: components["parameters"]["bank_transaction_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The transaction. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankTransactionDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    markBankTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The transaction of the bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_transaction_id: components["parameters"]["bank_transaction_id"];
            };
            cookie?: never;
        };
        /** @description Choose a mark for the unmatched amount or send none to clear it. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankMarkInput"];
            };
        };
        responses: {
            /** @description The transaction with the mark. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankTransaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    matchBooking: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        /** @description Supply the transaction ID from the same money account as the booking. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankMatchInput"];
            };
        };
        responses: {
            /** @description The transaction after the match. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankTransaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    unmatchBooking: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The transaction the booking was matched with. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankTransaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listReceipts: {
        parameters: {
            query?: {
                /**
                 * @description Only the booked receipts, or only the others.
                 * @example false
                 */
                booked?: boolean;
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReceiptList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    uploadReceipt: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Attach one original receipt in the file field. */
        requestBody: {
            content: {
                "multipart/form-data": {
                    /**
                     * Format: binary
                     * @description The receipt
                     */
                    file: string;
                };
            };
        };
        responses: {
            /** @description Stored. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Receipt"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            415: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getReceipt: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The receipt.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                receipt_id: components["parameters"]["receipt_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The receipt. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Receipt"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getReceiptContent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The receipt.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                receipt_id: components["parameters"]["receipt_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The file. */
            200: {
                headers: {
                    /** @description The file name. */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "*/*": string;
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getReceiptEInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The receipt.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                receipt_id: components["parameters"]["receipt_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description What the file holds. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReceivedEInvoice"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    listExpenses: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BookingList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    recordExpense: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Enter positive amounts for the expense lines. Solobill books them as outflows. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["ExpenseInput"];
            };
        };
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Booking"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listAssets: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Found. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AssetList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createAsset: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Identify the purchase line or supply the opening values for an older asset. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AssetInput"];
            };
        };
        responses: {
            /** @description Done. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AssetDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getAsset: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The entry of the register.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                asset_id: components["parameters"]["asset_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Found. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AssetDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    reverseAsset: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The entry of the register.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                asset_id: components["parameters"]["asset_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AssetDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    disposeAsset: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The entry of the register.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                asset_id: components["parameters"]["asset_id"];
            };
            cookie?: never;
        };
        /** @description Give the date and specify a sale, loss or private withdrawal. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["AssetDisposalInput"];
            };
        };
        responses: {
            /** @description Done. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AssetDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    reverseAssetDisposal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The entry of the register.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                asset_id: components["parameters"]["asset_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AssetDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listAssetPurchases: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
                /**
                 * @description Only the lines of this expense.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id?: string;
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Found. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AssetPurchaseList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getDepreciation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Found. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DepreciationYear"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getPaymentTerms: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The saved choices with stable IDs. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PaymentTerms"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    putPaymentTerms: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Send all active terms in display order. Mark exactly one as the default. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["PaymentTermsInput"];
            };
        };
        responses: {
            /** @description The saved choices with stable IDs. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PaymentTerms"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getLogo: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The image. */
            200: {
                headers: {
                    /** @description The file name. */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "*/*": string;
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    setLogo: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Attach one PNG or JPEG file of at most 5 MiB. */
        requestBody: {
            content: {
                "multipart/form-data": {
                    /**
                     * Format: binary
                     * @description The image
                     */
                    file: string;
                };
            };
        };
        responses: {
            /** @description The business with the new logo. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Business"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            415: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    deleteLogo: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getIncomeSurplusStatement: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Found. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["IncomeSurplusStatement"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getAssetSchedule: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Found. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AssetSchedule"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listTaxYearEntries: {
        parameters: {
            query: {
                /**
                 * @description A key that bookings hold, or vat_received or input_vat.
                 * @example taxable_income
                 */
                category: string;
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxYearEntryList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listTurnOfYearEntries: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TurnOfYearEntryList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    assignTaxYear: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The booking.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                booking_id: components["parameters"]["booking_id"];
            };
            cookie?: never;
        };
        /** @description Supply the year to which the payment belongs. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["TaxYearAssignmentInput"];
            };
        };
        responses: {
            /** @description Assigned. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TurnOfYearEntry"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listManualAmounts: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ManualAmountList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    recordManualAmount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /** @description Supply the line and amount in cents. Use zero to withdraw an entry. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["ManualAmountInput"];
            };
        };
        responses: {
            /** @description Recorded. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ManualAmount"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    checkTaxYear: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Found. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ClosingCheck"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listTaxYearClosings: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxYearClosingList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    closeTaxYear: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /** @description Copy figures_sha256 from the statement you reviewed. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["CloseTaxYearInput"];
            };
        };
        responses: {
            /** @description Closed. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxYearClosing"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    reopenTaxYear: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /** @description Explain why the business needs to change the closed year. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReopenTaxYearInput"];
            };
        };
        responses: {
            /** @description Reopened. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaxYearClosing"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    exportBusiness: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The archive. */
            200: {
                headers: {
                    /** @description The file name. */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/zip": string;
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            500: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getDataImportTemplate: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The template. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/zip": string;
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    previewPdfImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": {
                    files: string[];
                    /** @description Optional UTF-8 invoice or quote CSVs up to 1 MiB each. */
                    lists?: string[];
                    /**
                     * @example lexoffice
                     * @enum {string}
                     */
                    source: "lexoffice" | "papierkram";
                };
            };
        };
        responses: {
            /** @description The report. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PdfPreview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    checkPdfImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": {
                    files: string[];
                    /**
                     * @example lexoffice
                     * @enum {string}
                     */
                    source: "lexoffice" | "papierkram";
                    /**
                     * @description JSON array of confirmed PdfReview objects in file order, up to 1 MiB. Replace the sample id with the preview hash.
                     * @example [{"id":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","kind":"invoice","fields":{"number":"OLD-1","customer":"C1","issue_date":"2023-12-01","gross":"100","net_0":"100","sequence":"22","sequence_year":"2023"},"customer":{"name":"Example GmbH"},"payments":[{"reference":"H","date":"2023-12-05","amount":"40"}],"confirmed":true,"sources":{},"warnings":[]}]
                     */
                    review: string;
                };
            };
        };
        responses: {
            /** @description The report. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DataImportReport"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    commitPdfImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": {
                    files: string[];
                    /**
                     * @example lexoffice
                     * @enum {string}
                     */
                    source: "lexoffice" | "papierkram";
                    /**
                     * @description JSON array of confirmed PdfReview objects in file order, up to 1 MiB. Replace the sample id with the preview hash.
                     * @example [{"id":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","kind":"invoice","fields":{"number":"OLD-1","customer":"C1","issue_date":"2023-12-01","gross":"100","net_0":"100","sequence":"22","sequence_year":"2023"},"customer":{"name":"Example GmbH"},"payments":[{"reference":"H","date":"2023-12-05","amount":"40"}],"confirmed":true,"sources":{},"warnings":[]}]
                     */
                    review: string;
                };
            };
        };
        responses: {
            /** @description The report. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DataImport"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    checkDataImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Attach one ZIP file with the CSV tables and their original files. */
        requestBody: {
            content: {
                "multipart/form-data": {
                    /**
                     * Format: binary
                     * @description The entire ZIP file must fit within 90 MiB.
                     */
                    file: string;
                };
            };
        };
        responses: {
            /** @description The report. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DataImportReport"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    listDataImports: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DataImportList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    importData: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Upload the ZIP file again, including all files referenced by its tables. */
        requestBody: {
            content: {
                "multipart/form-data": {
                    /**
                     * Format: binary
                     * @description The entire ZIP file must fit within 90 MiB.
                     */
                    file: string;
                };
            };
        };
        responses: {
            /** @description Imported. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DataImport"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getFiledFigures: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Found. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FiledFigures"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    recordFiledFigures: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The tax year.
                 * @example 2026
                 */
                year: number;
            };
            cookie?: never;
        };
        /** @description Send the lines of the filed statement together as one revision. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["FiledFiguresInput"];
            };
        };
        responses: {
            /** @description Recorded. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FiledFigures"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getBankApplication: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The setup. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankApplicationSetup"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    addBankApplication: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Supply the application ID and its RSA private key. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankApplicationInput"];
            };
        };
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankApplication"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    removeBankApplication: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listBanks: {
        parameters: {
            query: {
                /**
                 * @description Two capital letters.
                 * @example DE
                 */
                country: string;
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: string;
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    listBankConnections: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description One page. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankConnectionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    addBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Specify the bank name, country code and whether the account is personal or business. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankConnectionInput"];
            };
        };
        responses: {
            /** @description Added. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankConnection"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    removeBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The connection to a bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_connection_id: components["parameters"]["bank_connection_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    authorizeBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The connection to a bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_connection_id: components["parameters"]["bank_connection_id"];
            };
            cookie?: never;
        };
        /** @description Choose en-US or de-DE for the page that opens after consent. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankAuthorizeInput"];
            };
        };
        responses: {
            /** @description The address of the bank. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankAuthorization"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    assignBankAccounts: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The connection to a bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_connection_id: components["parameters"]["bank_connection_id"];
            };
            cookie?: never;
        };
        /** @description List the bank accounts to change and their money account assignments. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankAccountsInput"];
            };
        };
        responses: {
            /** @description The connection. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankConnection"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    syncBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The connection to a bank.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                bank_connection_id: components["parameters"]["bank_connection_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Queued. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankConnection"];
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    finishBankConsent: {
        parameters: {
            query?: {
                /**
                 * @description The value the start of the consent sent.
                 * @example en-US.0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e.k3n9
                 */
                state?: string;
                /**
                 * @description The one-time code of the bank. It is missing when the consent was refused.
                 * @example q7w2
                 */
                code?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description To the web app. */
            302: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            429: components["responses"]["Problem"];
        };
    };
    getPushConfig: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The settings. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushConfig"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    createPushSubscription: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Send the endpoint and keys from the browser subscription. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["PushSubscriptionCreate"];
            };
        };
        responses: {
            /** @description Stored. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushSubscription"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deletePushSubscription: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The device that takes notifications.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                subscription_id: components["parameters"]["subscription_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getMailSettings: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Read relay settings. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "enabled": true,
                     *       "configured": false,
                     *       "host": "",
                     *       "port": 587,
                     *       "encryption": "starttls",
                     *       "username": "",
                     *       "sender_name": "",
                     *       "sender": "",
                     *       "reply_to": "",
                     *       "bcc": ""
                     *     }
                     */
                    "application/json": components["schemas"]["MailSettings"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    putMailSettings: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        /** @description Send the relay and sender settings. Omit the password to keep it on an unchanged relay. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["MailSetup"];
            };
        };
        responses: {
            /** @description Save relay settings. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "enabled": true,
                     *       "configured": false,
                     *       "host": "",
                     *       "port": 587,
                     *       "encryption": "starttls",
                     *       "username": "",
                     *       "sender_name": "",
                     *       "sender": "",
                     *       "reply_to": "",
                     *       "bcc": ""
                     *     }
                     */
                    "application/json": components["schemas"]["MailSettings"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    testMailSettings: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Send a test to the saved sender. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "state": "accepted",
                     *       "failure": ""
                     *     }
                     */
                    "application/json": components["schemas"]["MailResult"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getMailTemplate: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                kind: "invoice" | "quote";
                locale: "de-DE" | "en-US";
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Read a mail template. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "subject": "Invoice {number}",
                     *       "body": "Hello {customer}"
                     *     }
                     */
                    "application/json": components["schemas"]["MailTemplate"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    putMailTemplate: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                kind: "invoice" | "quote";
                locale: "de-DE" | "en-US";
            };
            cookie?: never;
        };
        /** @description Supply the subject and body with the placeholders for this document type. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["MailTemplate"];
            };
        };
        responses: {
            /** @description Save a mail template. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "subject": "Invoice {number}",
                     *       "body": "Hello {customer}"
                     *     }
                     */
                    "application/json": components["schemas"]["MailTemplate"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    previewMailTemplate: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                kind: "invoice" | "quote";
                locale: "de-DE" | "en-US";
            };
            cookie?: never;
        };
        /** @description Send the subject and body to preview without saving them. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["MailTemplate"];
            };
        };
        responses: {
            /** @description Preview unsaved text. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "subject": "Invoice {number}",
                     *       "body": "Hello {customer}"
                     *     }
                     */
                    "application/json": components["schemas"]["MailTemplate"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    previewInvoiceMail: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Compose a message. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "subject": "Invoice",
                     *       "body": "Hello",
                     *       "recipient": "",
                     *       "attachment": "invoice.pdf",
                     *       "bcc": "",
                     *       "configured": true
                     *     }
                     */
                    "application/json": components["schemas"]["MailPreview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    listInvoiceMail: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Read sending history. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "items": [],
                     *       "next_cursor": ""
                     *     }
                     */
                    "application/json": components["schemas"]["MailHistory"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    sendInvoiceMail: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The invoice.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                invoice_id: components["parameters"]["invoice_id"];
            };
            cookie?: never;
        };
        /** @description Include the recipient, subject and message. Use the same attempt ID for a retry of the identical request. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["MailSubmission"];
            };
        };
        responses: {
            /** @description Submit a message. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "subject": "Invoice",
                     *       "body": "Hello",
                     *       "recipient": "a@example.org",
                     *       "bcc": "",
                     *       "state": "accepted",
                     *       "failure": "",
                     *       "id": "01990000-0000-7000-8000-000000000001",
                     *       "actor_id": "01990000-0000-7000-8000-000000000002",
                     *       "created_at": "2026-01-01T00:00:00Z",
                     *       "completed_at": "2026-01-01T00:00:01Z",
                     *       "expires_at": "2026-04-01T00:00:00Z"
                     *     }
                     */
                    "application/json": components["schemas"]["MailAttempt"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    previewQuoteMail: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Compose a message. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "subject": "Invoice",
                     *       "body": "Hello",
                     *       "recipient": "",
                     *       "attachment": "invoice.pdf",
                     *       "bcc": "",
                     *       "configured": true
                     *     }
                     */
                    "application/json": components["schemas"]["MailPreview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    listQuoteMail: {
        parameters: {
            query?: {
                /**
                 * @description How many items a page holds.
                 * @example 50
                 */
                limit?: components["parameters"]["limit"];
                /**
                 * @description next_cursor of the page before.
                 * @example
                 */
                cursor?: components["parameters"]["cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Read sending history. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "items": [],
                     *       "next_cursor": ""
                     *     }
                     */
                    "application/json": components["schemas"]["MailHistory"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    sendQuoteMail: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The business.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                business_id: components["parameters"]["business_id"];
                /**
                 * @description The quote.
                 * @example 0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e
                 */
                quote_id: components["parameters"]["quote_id"];
            };
            cookie?: never;
        };
        /** @description Include the recipient, subject and message. Reuse the attempt ID only to retry the identical request. */
        requestBody: {
            content: {
                "application/json": components["schemas"]["MailSubmission"];
            };
        };
        responses: {
            /** @description Submit a message. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example {
                     *       "subject": "Invoice",
                     *       "body": "Hello",
                     *       "recipient": "a@example.org",
                     *       "bcc": "",
                     *       "state": "accepted",
                     *       "failure": "",
                     *       "id": "01990000-0000-7000-8000-000000000001",
                     *       "actor_id": "01990000-0000-7000-8000-000000000002",
                     *       "created_at": "2026-01-01T00:00:00Z",
                     *       "completed_at": "2026-01-01T00:00:01Z",
                     *       "expires_at": "2026-04-01T00:00:00Z"
                     *     }
                     */
                    "application/json": components["schemas"]["MailAttempt"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
}
