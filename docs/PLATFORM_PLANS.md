# SaaS Plan Catalog & Entitlement Model — Phase 7 M7

The platform catalog stores real, explicitly entered **drafts** and immutable
versions. Migration 000020 seeds no plans, commercial names, prices or quotas.
M7 itself adds no subscription attachment, billing, payment, renewal or usage enforcement.
Catalog metadata does not change tenant lifecycle, trial periods, Android grants
or Finance/Inventory/Sales cutovers. [M8 publication and subscription](PLATFORM_SUBSCRIPTIONS.md)
now extends this foundation through separate authenticated operations; the M7
draft-save and receipt contracts below remain unchanged.

## Model and publication boundary

- `platform_plans` is a global platform-owned identity: stable UUID, permanently
  unique lowercase code and server creation time. These are not tenant-owned rows.
- `platform_plan_versions` has `(plan_id, version)` as its immutable identity, plus
  globally unique operation UUID, predecessor revision, principal/grant, server
  timestamp, reason, request digest and commercial snapshot digest. Every save
  appends a full snapshot; editing a draft never overwrites a prior version.
- Snapshot includes code, name, description, optional period, optional integer
  Rupiah price and explicit entitlements. Current catalog view selects latest
  version; it is not a mutable commercial record or active entitlement assignment.
- Vocabulary is DRAFT/PUBLISHED/ARCHIVED. Stored catalog versions remain DRAFT
  through `platform_plan_publication_gate`. M8 derives PUBLISHED on reads only
  from a real immutable publication reference; it never updates the original row
  or save receipt. ARCHIVED has no implemented transition and remains empty.
- Publication needs approved commercial/pricing/period/entitlement policies and
  authenticated explicit approval of the exact immutable snapshot. M4 lifecycle
  approval receipts do not approve a plan. No operator grant in M7 can publish.

Draft price and period can be `null`: not yet specified. This is distinct from
explicit price `"0"` or any selected duration. There is no default free price,
monthly period, plan name or quota. Drafts can remain incomplete without inventing
commercial policy. Explicit zero is representable for review, not an approved
free tier. M8 requires explicit zero-price approval from both independent people.

Period is `{unit: DAYS | MONTHS, count: positive integer}` or null. Count is bounded
by PostgreSQL INTEGER (2,147,483,647), a storage/input bound rather than a usable
commercial duration. DAYS describes 24-hour days; MONTHS describes calendar months.
M7 performs no activation/date arithmetic, proration or month-to-day conversion.
Anchors, timezone, month-end/leap-year handling and acceptable commercial durations
are now defined by M8_V1: UTC days/months, bounded durations and target-month day
clamping, without changing which incomplete drafts M7 can save.

## Entitlements: availability is separate from limits

```json
{
  "features": [],
  "users": { "mode": "UNSPECIFIED", "value": null },
  "devices": { "mode": "UNSPECIFIED", "value": null },
  "usage": []
}
```

This empty draft model conveys no commercial permission or unlimited allowance.

| Field | Semantics |
| --- | --- |
| `features` | Unique configurable feature codes with explicit boolean `available`; missing feature is unspecified, not enabled |
| `users` / `devices` | Independent quantity limits; they never toggle feature availability |
| `usage` | Unique capacity codes, unit GRAM/BYTE/OPERATION, window PER_PERIOD/LIFETIME and an independent limit |
| `UNSPECIFIED` + null | Not configured; never silently interpreted as unlimited or zero |
| `CAPPED` + decimal string | Explicit nonnegative integer cap; `"0"` is a real zero cap, not feature-disabled shorthand |
| `UNLIMITED` + null | Explicit unlimited quantity; does not enable an unavailable feature or grant a tenant role |

User/device limits are counts. Usage LIFETIME means the future subscription's
lifetime; PER_PERIOD means its defined subscription period. The model alone does
not define which users/devices count, when counters reset or which operations
consume capacity. Feature codes are catalog identifiers, not new API scopes or
an executable policy engine. M8 records pinned entitlements without enforcement;
mapping/counter/unknown-state policy still requires review before effective access.

Features and usage each allow at most 64 rows as an input-size safeguard, not a
production quota. Codes are unique lowercase `[a-z][a-z0-9_]{0,63}` within their
respective list. API validation and PostgreSQL JSON constraints reject malformed
modes, null booleans, duplicate codes, unknown keys, invalid units/windows and
out-of-range quantities. Capped values cannot be attached to UNLIMITED/UNSPECIFIED.

## Exact amounts and hashing

PostgreSQL price is nullable BIGINT Rupiah. All non-null prices and entitlement
quantities cross the browser API as **canonical decimal strings**, including zero.
No signs, leading zeroes (except `"0"`), fractions or exponent notation are accepted.
The domain checks int64 range; the Web uses strings/BigInt for validation and
formatting. Examples `9007199254740993` and `9223372036854775807` remain exact.
Period count remains an INTEGER-sized JSON number; version/revision is a decimal
string, with checked int64 increment. Max-int64 expected revision is rejected.

Canonical snapshots sort feature/capacity rows by code without mutating the caller.
Snapshot SHA-256 binds all commercial/entitlement fields. Request SHA-256 additionally
binds plan UUID, operation UUID, expected revision and reason. Equivalent row order
replays safely; changed content conflicts. Nested duplicate JSON keys are rejected.
Reads reconstruct and verify the snapshot digest rather than trusting corrupt data.

## Separate operator authorization

New `platform_plan_grants` has one capability per grant:

| Capability | Permission |
| --- | --- |
| `platform.plans.read` | Catalog, latest detail, version history and exact-version reads |
| `platform.plans.write` | Save a draft version; recover that principal's own operation receipts |

The `lame_plan_` bearer namespace/table is separate from directory, lifecycle
approval, trial and tenant credentials. No inherited scopes or Android role bypass.
Write-only grants cannot list/read the catalog; read grants cannot save drafts or
use the private operation-recovery route. Both are platform-wide catalog capabilities.
Read responses contain commercial draft snapshots and actor/reason references,
not bearer hashes, grant enrollment evidence or write request digests.

Reuse the verified-person registry from M4. Trusted custodians register each
verified person once, then issue separate explicit grants from `backend/`:

```text
go run ./cmd/provision-platform-plan --action issue --principal-id <registered-person-uuid> --scope platform.plans.read --expires-at <RFC3339> --output <new-private-file> --registered-by <custodian> --evidence <ticket>
go run ./cmd/provision-platform-plan --action issue --principal-id <registered-person-uuid> --scope platform.plans.write --expires-at <RFC3339> --output <new-private-file> --registered-by <custodian> --evidence <ticket>
go run ./cmd/provision-platform-plan --action revoke --grant-id <grant-uuid> --registered-by <custodian> --evidence <ticket>
```

Issuance requires approved `PLATFORM_PILOT_MAX_GRANT_HOURS` (1–8), explicit deadline
and private output. Only SHA-256 bearer hashes persist server-side. Issuance creates
no plan, subscription or publication. Credential uncertainty retains the private
file for supervised reconciliation. Current role/scoped authority, expiry and
revocation are checked on every request under grant locks. Pilot enrollment and
private bearer delivery are supervised, not production IdP/MFA.

## API

| Route | Contract |
| --- | --- |
| `GET /v1/platform/plans` | Read scope; `q`, `status`, `limit` (1–100, default 25), `cursor` |
| `GET /v1/platform/plans/{plan_id}` | Latest immutable version, one-item page envelope |
| `GET /v1/platform/plans/{plan_id}/versions` | Ascending version history, limit/cursor |
| `GET /v1/platform/plans/{plan_id}/versions/{version}` | Exact immutable version |
| `POST /v1/platform/plans/{plan_id}/drafts` | Write scope; create/edit by expected version |
| `GET /v1/platform/plan-operations/{operation_id}` | Current write grant, original principal; receipt recovery |

Save body: `operation_id`, `expected_version` (`"0"` for create), required reason
and full `draft` snapshot. Code is immutable after creation; draft edits retain
plan ID and must match current revision. Missing fields are not partial updates.
Input is capped at 64 KiB. All routes require one unambiguous bearer; GET bodies,
unknown query/body keys, noncanonical IDs/integers and duplicate keys at every
nested level are rejected. Requests cannot supply status, actor or server time.

Read page contains `plans`, optional `next_cursor`, `observed_at`, reader expiry
and `publication_enabled: false` (M7 credentials cannot publish). Each snapshot identifies plan/version/operation,
status, draft, snapshot digest, actor, reason and server time. Receipt adds original
grant and request digest, and also reports publication disabled. Recovery wraps
the original receipt with current observation/access expiry. Receipt means draft
saved, not offer published or subscription activated.

Catalog orders by plan UUID; history orders by version ascending. Cursors bind
resource, plan and filters, without granting authority. Read transactions use a
repeatable-read snapshot and immutable audit, then recheck expiry before commit.
Different pages are not a frozen export; refresh from page one for new catalog
identities that sort before a cursor. History retains every accepted snapshot.

Errors: 400 INVALID_REQUEST, 401/403 PLATFORM_PLAN_ACCESS_REQUIRED,
404 PLAN_NOT_FOUND, 409 PLAN_OPERATION_CONFLICT / PLAN_VERSION_STALE / PLAN_CONFLICT,
503 PLAN_UNAVAILABLE. All responses are no-store; errors expose no SQL or credential
details. M8 exposes publication only through its separate commercial API; an
unregistered alternative publish route remains ordinary HTTP 404, not approval.

## Atomic save and recovery

Shared grant lock → operation advisory lock (namespace 707) → plan identity row
lock → expected-version check → append full version + immutable save audit → final
expiry check/commit. Concurrent identical delivery returns one original receipt;
competing edits at the same expected revision accept one and reject the stale edit.
Code uniqueness and `(plan_id, version)` uniqueness also hold at the database.
Deferred constraints prevent an identity without version 1 or an accepted version
without matching audit/live authority. Failure rolls back the whole save.

Replay requires original operation, plan, principal, grant and canonical payload.
Renewed same-principal write authority can GET the original receipt, but cannot
substitute its new grant in an old write. Issuer expiry/revocation never removes
accepted catalog versions. There is no mutable balance or usage counter. All
identities, versions and audits reject update/delete/truncate; grants allow only
one-way revoke. Migration down is permitted before use only; otherwise forward fix.

The Web `/plans` uses memory-only read access and separately entered write access.
It provides search/filter/pagination, latest detail, real version history, typed
feature/limit/capacity forms and review before save. M8 adds a separate authenticated
publication panel; catalog read/write grants alone cannot use its write operations.
One captured intent blocks double tap/new replacement until result is resolved;
lost responses offer same-ID retry/GET recovery. Stale edits require refreshing and
reviewing latest data, not overwrite. Failed/expired reads clear prior evidence.
Tokens/intents are not durable across tab loss/reload/navigation: retain the shown
operation ID and reconcile before creating a replacement. This remains a pilot
limit; no new offline repository or background sync engine is introduced.

## M8 extension and remaining approvals

Subscription must reference an explicitly published immutable `(plan_id, version)`,
not a mutable latest draft. M8 supplies independent authenticated approval,
M8_V1 zero-price/period validation and one initial tenant assignment. Later
price/limit edits cannot rewrite accepted subscriptions or historical snapshots.
Archiving/withdrawal, counters and entitlement enforcement still require separate
review. Trial/lifecycle/module access remain independent. No payment, automatic
renewal or Android enforcement. See [PLATFORM_SUBSCRIPTIONS.md](PLATFORM_SUBSCRIPTIONS.md).

## Verification

Go `plan_test.go` covers exact decimal strings/int64 limits, version overflow,
feature/limit distinctions, canonical row order and nested ambiguity.
`plan_http_test.go` covers strict transport, scope namespace and sanitization.
PostgreSQL `plan_integration_test.go` covers reader/writer denial, exact BIGINT
round trips, replay/recovery, immutable historic versions, cursor binding,
publication constraints, malformed entitlement JSON, atomic audit/expiry rollback,
concurrent duplicate/stale writes, real revoke and migration up/down/reapply.
The affected platform M1–M7 regression passed on disposable PostgreSQL.

Web `plans.test.tsx` covers BigInt/string precision, null versus zero/unlimited,
scope/read clearing, duplicate writes, lost response/recovery, mismatched snapshot
and absence of invented defaults. Typecheck/lint, 49 web tests and build passed.
The initial test expectation for an unregistered publication route was corrected
to test the router's 404 directly, preserving all registered-route assertions.
Go vet/API/provisioning builds and generated models are part of local checks.
No Android or hosted CI execution/polling belongs to M7.

Chrome → real Go → disposable PostgreSQL smoke passed independent read/write
grants, an initially empty catalog, explicit null-price draft creation, committed
POST with dropped response and GET recovery, subsequent version edit, exact large
price/limit values, structured entitlement inputs and unchanged old versions.
It also checks controlled 503 clearing, real reader revocation, no publication,
and no trial/lifecycle/cutover/transaction effects. Screenshots of loaded list,
detail and editor at 1440/768/390 are local in `.cache/platform-plans/`; fixtures
are removed afterward. A native-select label locator and an initial loading-state
screenshot were corrected in the smoke harness, without weakening app assertions.
The 503 is controlled transport, not a production database failure. Physical
devices, other browsers, production-scale datasets and durable tab-loss recovery
remain unvalidated. Source audit and sqlc reproducibility passed locally.
