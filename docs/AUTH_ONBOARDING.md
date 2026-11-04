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

AUTH-2 business creation/invitations and AUTH-3 Android onboarding are subsequent checkpoints.
No AUTH V1 completion is implied by AUTH-1.
