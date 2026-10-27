# Platform Admin Tenant Directory — Phase 7 M1

The first operational `admin-web` page is **Daftar Usaha** at `/tenants`.
React Router, existing Lame tokens/logo and the Go API are retained; no new
runtime dependency is introduced. This is an online, read-only identity directory,
not tenant impersonation or a transaction dashboard.

## Data and API

`GET /v1/platform/tenants?q=nama&status=UNSET&limit=25&cursor=...`

[M2 lifecycle foundation](PLATFORM_TENANT_LIFECYCLE.md) adds explicit UNSET baseline
evidence, optional validated status filtering and read-only lifecycle details.
M3 adds [per-tenant lifecycle history](PLATFORM_TENANT_LIFECYCLE.md#m3-read-only-history-contract)
under this same read grant, with business-scoped immutable read audit.

- Requires one `Authorization: Bearer <platform credential>` header. No cookies,
  tenant bearer, client role/actor override or query-string credential is accepted.
- `q`: trimmed, literal case-insensitive substring of business name, at most 120
  Unicode characters / 480 bytes, no controls. `%` and `_` are literal characters.
- `limit`: 1–100, default 25. UUID keyset order, `limit + 1` lookahead; no total count.
  `next_cursor` is omitted on the last page. Cursor is bound to the exact normalized
  search and status; changing either requires restarting pagination. Cursor is a position,
  not an authorization credential or a frozen cross-page snapshot.
- `tenants` contains `id`, `name`, `timezone`, `created_at` from `businesses`, plus
  M2 `lifecycle` (status, revision, recorded_at, origin) from its immutable baseline.
  No joins to memberships, contacts, devices, transactions, cutovers or grants.
  `observed_at` and `access_expires_at` describe the read and current access.
- Identity rows and their observation timestamp use one SELECT snapshot. Empty
  results use the final server observation time. Across pages, newly inserted UUIDs
  before the cursor or renamed businesses can require a refresh from page one.
- `businesses` still has no phone/address/subscription columns. Lifecycle is now
  explicit separate evidence; legacy and new tenants are UNSET, never inferred
  ACTIVE/trial/paid from existence, membership or financial activation.

Responses are `no-store`, `nosniff`, JSON. Errors contain only a safe `code`:
401/403 `PLATFORM_ACCESS_REQUIRED`, 400 `INVALID_REQUEST`, 405 `METHOD_NOT_ALLOWED`,
503 `DIRECTORY_UNAVAILABLE`. Non-GET (including HEAD), duplicate/unknown parameters,
ambiguous Authorization, request bodies and malformed cursors fail closed.
No partial tenant list is returned on database or authorization failure.

## Separate pilot authorization

Migration **000015** adds platform-owned `platform_operator_grants` and
`platform_directory_audit`. These are not tenant-owned tables: platform operators
have their own UUID/reference and no relationship granting tenant memberships or
devices access. `PLATFORM_ADMIN` and **`platform.tenants.read`** are the only allowed
role/scope. This permits cross-tenant identity reads only, not operational support
access. OWNER/ADMIN/FIELD_WORKER and Purchase/Finance/Inventory/Sales tokens confer
no platform access, even if a caller adds a platform token prefix.

Enrollment requires a controlled database operator to verify recipient identity,
independent approver and approval ticket/reason **out of band**. The CLI records
these references; it does not prove identity or replace a production identity
provider. Self-approval by the same reference is rejected. Database credentials
remain limited to trusted administrators, never web users.

- Issue generates a new 256-bit random bearer, prefixed `lame_platform_`. PostgreSQL
  stores only SHA-256. No hardcoded operator or seed credential exists.
- Explicit expiry and `PLATFORM_PILOT_MAX_GRANT_HOURS` (1–8) are required, with no
  default. Eight hours is a pilot safety ceiling, not automatic approval of a
  duration. Each issuance must fit the independently approved limit.
- Grant identity/role/scope/expiry/hash are immutable. Revocation is permanent;
  rotation means revoke + freshly approved issuance. No HTTP enrollment or renewal.
- Reads hold a grant SHARE lock against revocation and recheck database-clock
  expiry after selecting rows **and after audit storage**, before commit. A denied
  read rolls back its audit insertion and exposes no data. Already-returned bytes
  cannot be recalled. Reads ordered before revocation may finish; later reads fail.
- Issue, revoke and authorized directory reads append immutable audit events.
  Read audit contains the operator/grant and fixed purpose, not search text,
  returned identities, credentials or transaction information. This security audit
  is the only write performed by the read-only business API. Grant/audit updates,
  deletes and truncation are constrained; repeat CLI revocation is safe.

## Local operation

Use [development setup](DEVELOPMENT.md) to start PostgreSQL, load the local
environment and apply migrations (`npm run db:migrate`). Do not run these steps
against a real deployment without its migration/approval procedure. From `backend`,
with an explicitly selected `DATABASE_URL` and an independently verified approval:

```powershell
$env:PLATFORM_PILOT_MAX_GRANT_HOURS = '1' # example approved ceiling, not a default
$expires = (Get-Date).ToUniversalTime().AddMinutes(45).ToString('o')
go run ./cmd/provision-platform --action issue `
  --operator-id '<verified-platform-operator-uuid>' `
  --operator '<recipient-reference>' --approved-by '<independent-approver>' `
  --approval '<ticket-reference>' --reason 'Approved directory pilot' `
  --scope platform.tenants.read --expires-at $expires `
  --output ../.cache/credentials/platform-directory.json
```

The output must be a **new** private file. Existing `privatefile.Create` verifies
owner-only Windows ACLs / POSIX 0600 before writing. The file is flushed before
commit and the bearer is never printed. If commit outcome is uncertain, retain
the private file and inspect the matching grant ID before retrying; do not blindly
issue another credential. Transfer privately to the verified operator, never via
Git/chat/logs. Remove the delivery file when no longer needed under the agreed
credential handling procedure. No credential is included in `.env.example`.

From root, start `npm run dev:backend` and `npm run dev:web`. Open
`http://127.0.0.1:5173/tenants`; enter the private file's **token** value in the
password field. Vite proxies `/api` to loopback Go on port 8080. The browser holds
the bearer only in tab memory, never localStorage/sessionStorage, cookies, URL,
TanStack cache keys or persisted state. Reload/logout requires enrollment again.

Revocation from `backend` uses the grant UUID, not the bearer:

```powershell
go run ./cmd/provision-platform --action revoke --grant-id '<grant-uuid>' `
  --operator '<accountable-operator>' --approved-by '<independent-approver>' `
  --approval '<ticket-reference>' --reason 'Pilot access ended'
```

Local loopback HTTP is for development only. Remote pilot requires HTTPS on the
same origin, a reverse proxy for `/api`, restricted operator network access and
secure web headers (CSP restricting scripts/connect/frame ancestors, no-referrer,
nosniff and HSTS on HTTPS). Do not expose Vite or the provisioning command as a
public service. No CORS wildcard or ambient-cookie authentication is introduced.
Browser extensions/compromised workstations remain outside this pilot protection.

## Web behavior and verification

Loading, empty, sanitized error, denied access, search, next/previous pages,
refresh and expandable identity details use Bahasa Indonesia and Lame components.
No fake counts or optimistic data. A refresh removes the old result; errors never
fall back to cached identity. Background/offline transitions clear displayed data;
returning online/visible reauthorizes. Visible pages refresh every 30 seconds.
Server expiry also clears the tab's result, conservatively subtracting request
duration without trusting the workstation clock; revocation is learned at the next
request, not pushed instantly. Server checks remain authoritative.

Local results on 2026-10-27:

- Go formatting, affected vet and API/provisioning builds passed. Unit tests for
  platform HTTP/cursor, existing HTTP middleware and private credential files passed.
- [PostgreSQL tests](../backend/internal/platformadmin/directory_integration_test.go)
  passed on a unique disposable PostgreSQL project: authorization, tenant-token and
  foreign role/scope denial, expiry/revocation, audit immutability, sanitized fields,
  literal search/pagination, no transaction effects, migration up/down/reapply and
  expiry during delayed audit storage with complete rollback. No real cutover.
- `npm run check:web`: typecheck, ESLint, **14 Vitest tests** and production build
  passed. Eight new tests cover transport/projection, cancellation/late responses,
  expiry/error cleanup and React-rendered states/XSS escaping; six scaffold tests
  are preserved. Static React tests are not browser clicks.
- Separate headless Chrome smoke exercised real UI → Vite → Go → disposable
  PostgreSQL: private CLI issue/revoke, 28 tenants / 25+3 pagination and back,
  search, actual UUID detail, empty result, reload/logout, denied-access cleanup,
  no browser storage and no business effects. Desktop and 360px/font 160% screenshots
  were inspected; no horizontal overflow. It used the existing local Playwright
  tool, not a new shipped dependency. Owned API/browser/DB resources were removed.

Reproduce targeted backend tests with a **disposable** `TEST_DATABASE_URL`:
`go test -tags=integration -count=1 -v ./internal/platformadmin`. Tests require that
environment variable, create isolated schemas, apply all migrations and clean up;
they never fall back to the development database. Local evidence logs/screenshots
are ignored `.cache/platform-directory-*` artifacts, not committed credentials.

No Android or operational domain regression/emulator is required by this isolated
module. No production-scale search benchmark, SSO/MFA/session recovery or remote
deployment acceptance is claimed. Hosted CI remains **unverified** (reported quota
limit); it was not dispatched, retried, awaited or polled.

Subscription, SaaS payment, OTP, self-registration, tenant editing/status changes,
support impersonation, billing and feature flags remain deferred. The next platform
milestone needs separately reviewed tenant lifecycle and operator policy; M1 does
not authorize their implementation.
