# Authentication and onboarding

## AUTH-1 contract

Migration `000024` adds identity, server sessions, independent onboarding permissions,
rate limits, hashed challenges and immutable security events. It does not migrate existing
pilot accounts, issue module credentials, or activate a business. PLATFORM_OWNER is a
permanent unique identity, separate from tenant OWNER and legacy PLATFORM_ADMIN.

From `backend/`, with `DATABASE_URL` supplied securely to a database operator:

```sh
go run ./cmd/bootstrap-platform-owner --email <email> --phone <E164> --interactive
go run ./cmd/bootstrap-platform-owner --verify
```

The first command requires a real terminal, reads and confirms a password without echo,
and refuses a second owner even if the first is disabled. The database role must own the
identity table (or inherit its owner role) or be a database superuser. Use a separate
least-privilege runtime role for the HTTP service; never expose migration/bootstrap credentials
to browsers. The command grants only four named onboarding permissions: tenants.read,
tenants.create, owners.invite and applications.review, each under `platform.`.

Passwords have a minimum of 15 characters and a maximum of 256 UTF-8 bytes. Argon2id
uses a random 16-byte salt, 19 MiB, two iterations, one lane and a 32-byte hash, following
[OWASP password storage guidance](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html).
Dependencies added for this purpose: official `x/crypto v0.58.0` and `x/term v0.47.0`.

## Deployment and API

Set `AUTH_PUBLIC_ORIGIN` to the exact HTTPS Web origin without a trailing slash, and
`AUTH_CHALLENGE_KEY` to a secret random 32-byte base64 key. Missing origin disables the
new auth surface. HTTPS termination and same-origin `/v1/auth/` reverse proxy are deployment
requirements. Forwarded-IP headers are intentionally not trusted: limits use the direct peer
until a trusted proxy policy is implemented. Shared proxy traffic therefore shares an IP limit.
Local HTTP requires `AUTH_DEV_LOOPBACK=true`, an explicit loopback HTTP_ADDR and a loopback
origin. This exception is never a production setting. Protect credentials and request bodies
from reverse-proxy/access tracing. Do not log password, OTP, Authorization, Cookie or Set-Cookie.

Endpoints under `/v1/auth/`:

| Endpoint | Meaning |
| --- | --- |
| POST login | Email/password; generic failure, database rate limit |
| GET session | Current account, explicit permissions, absolute deadline and CSRF |
| POST logout / sessions/revoke | Revoke current/all account sessions |
| POST session/rotate | Replace token, preserve original deadline and step-up age |
| GET providers | Delivery availability, no credentials |
| POST challenges / challenges/verify | Contact verification, login, reset, step-up or phone change |
| GET platform/tenants | Identity-only directory; explicit platform.tenants.read |

Web sessions use Secure HttpOnly SameSite=Strict `__Host-lame_session`, no Domain, Path=/,
8-hour absolute expiry. POST requires exact Origin and protected actions also require the
session-bound X-CSRF-Token. Tokens are random, hashed in PostgreSQL, never returned in Web
JSON or stored in browser storage. Android sessions use a separate client binding and explicit
`X-Lame-Client: ANDROID`; a Web cookie is not an Android bearer or a legacy module grant.
The runtime locks account/session/permission rows and checks expiry before transaction commit.
Rate limits: login 10/account and 40/peer per 10 minutes; challenge 6/contact and 30/peer;
verification 40/peer. Password work has a four-request process bound.

Eight-digit codes are HMAC-hashed with the challenge key, expire after five minutes, allow
five wrong attempts and have a 60-second resend cooldown. Wrong attempts commit independently
of rejection. Delivery occurs after challenge commit; failure never rolls back account data.
Known/unknown contacts receive generic responses. The production provider is currently
**BLOCKED**; the in-memory test provider exists only in integration tests. It is not real
WhatsApp/email delivery. No plaintext OTP is persisted or exposed by the production API.

## Verification and recovery

Bootstrap contacts start unverified. Initial platform password login allows profile/directory;
contact verification and fresh step-up gate later onboarding writes. Tenant email login requires
verified email. Phone changes require an OTP to the current verified phone, then a code to the
new number within five minutes of step-up; changing the phone revokes all sessions. Reset uses
an independently verified contact, does not auto-login, and revokes all sessions. Notification
or marketing consent is not inferred from authentication.

For compromise, a database operator can run:

```sh
go run ./cmd/bootstrap-platform-owner --disable-account <UUID> --reason <incident-reason>
```

Disable is audited and revokes sessions; it does not delete data or bootstrap a replacement.
When all verified contacts are lost or the account is disabled, recovery stays blocked pending
human identity verification and a reviewed database-operator procedure. There is deliberately
no unauthenticated contact replacement, password-printing command, or automatic re-enable.
Legacy pilot grants remain governed by their own existing procedures.

## AUTH-2: business and owner onboarding

Migration `000025` adds immutable invitations, activation records, applications, decisions and
operation receipts. An invitation is the pending association; no active membership exists until
activation. Accounts are global identities; invitation/activation and committed tenant receipts
carry business_id. An application has no tenant until approved. Existing businesses remain UNSET.

`POST platform/tenants` requires both `platform.tenants.create` and `platform.owners.invite`,
verified platform email/phone and a phone step-up less than five minutes old, checked again at
commit. Body: operation_id, name, timezone, owner_name, phone, optional email,
activation_method (WHATSAPP_OTP or EMAIL_PASSWORD), and reason (8..500 characters). Business,
pending TENANT account, seven-day invitation, audit and receipt commit together. A duplicate
phone/email is a conflict, not implicit linking or takeover of an existing identity. Use an exact
same-operation retry after response loss. New operation IDs do not bypass identity uniqueness.

`GET platform/invitations?business_id=...` uses the explicit directory permission; it shows owner
identity, INVITED/EXPIRED/ACTIVATED, actual delivery status and deadline. Creating the record
alone does not claim successful delivery. `POST platform/invitations/resend` requires a new
operation_id, invitation_id and reason, invite permission and fresh step-up. It records delivery
intent, then requests an OTP outside the transaction. A committed request can be retried; the
60-second cooldown prevents duplicate code sends. Expired invitations cannot be extended or
revived. A provider failure leaves the business/invitation intact, visibly FAILED/BLOCKED.

`POST register` starts an unverified tenant identity and WhatsApp proof; it creates no business,
membership or permission. Existing phone identities are never renamed or assigned a different
email by this public request. Initial registration accepts name, phone and optional email.
Verification through `challenges/verify` creates a restricted account session. Registration/contact
conflicts require recovery; no anonymous email replacement or abandoned-identity recycling is
provided. Invitations also support an INVITATION challenge bound to their exact ID/account.

`POST invitations/activate` binds the verified account to its invitation. WhatsApp proof is
mandatory; EMAIL_PASSWORD additionally requires email proof and an initial password established
by VERIFY_EMAIL. Activation is idempotent by immutable invitation ID, checks expiry and account
identity server-side, inserts OWNER membership plus immutable activation/audit, and issues no
module devices. Email and phone methods retain the same account ID. `GET memberships` returns
only that verified account's memberships, never an arbitrary tenant selector.

`POST applications` requires verified phone and any supplied email. Body: operation_id, name,
timezone. It creates one immutable PENDING application per account. `GET applications` returns
only the caller's result; `GET platform/applications` requires applications.review and uses UUID
cursor pagination (25 rows, not a frozen snapshot). `POST platform/applications/decide` requires
operation_id, application_id, APPROVED/REJECTED, reason and fresh platform step-up. Approval
also needs both create/invite permissions; it creates the business and verified OWNER membership
atomically. A decision cannot be overwritten. Resubmission after rejection and linking an
existing business require a separately reviewed workflow; there is no automatic duplicate merge.

`GET operations?operation_id=...` recovers only the original actor's receipt with the relevant
current permissions. Same actor/operation/payload returns the original UTC receipt; changed
payload or operation reuse conflicts. Writes serialize on actor account rows; approval also locks
the application. Revocation/expiry fail closed, including replay. No credentials are stored in
receipts. Web retains only a non-secret actor-scoped operation UUID in sessionStorage, never
form contacts/password/session tokens; while a result is unknown it freezes and retries the
original in-memory payload. Reload first recovers the receipt; if none exists the operator must
re-enter the same request, still using that UUID. It never silently creates a replacement operation.

Web provides real create, invitation status/resend and application approval/rejection. Android
presentation and device authorization are AUTH-3; HTTP-client acceptance is not an APK claim.
No business creation/approval activates Finance, Inventory, Sales, trial, subscription or entitlement.
