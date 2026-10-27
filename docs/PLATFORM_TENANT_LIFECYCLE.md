# Tenant lifecycle — Phase 7 M2

**Implemented:** explicit, immutable UNSET baseline and authorized directory reads.
**Proposal only:** every transition, transition permission, enforcement and recovery
operation described below. None is approved or callable in M2.

Lifecycle is administrative metadata about a business, independent of subscription,
trial, billing, membership roles and financial/inventory/receivable cutover. It is
not an operational authorization source in M2. Existing Android and tenant APIs
continue using their existing grants and domain rules. UNSET must not be interpreted
as ACTIVE, SUSPENDED, missing data or permission to bypass those rules.

## Proposed meanings and transitions — approval required

| Status | Administrative meaning | What it does **not** assert |
| --- | --- | --- |
| UNSET | No explicit lifecycle decision has been recorded. This is the migration/new-business baseline. | Approval, rejection, trial, subscription, financial readiness or incomplete weighing. |
| ACTIVE | A separately authorized platform decision approves the business's administrative operation. | Paid subscription, permission for any employee, or activation/backfill of Finance, Inventory or Sales. |
| SUSPENDED | A temporary administrative restriction requiring a documented review and recovery plan. | Revocation of credentials, loss of data, canceled transactions or settled balances. Enforcement policy remains unapproved. |
| CLOSED | Administrative closure with retained identity/history and a reviewed disposition of obligations. | Hard deletion, zero balances, irreversible financial effects or permission to purge records. |

Proposed transition matrix (all currently blocked):

| From → to | Proposed prerequisite |
| --- | --- |
| UNSET → ACTIVE | Verify tenant identity, accountable owner/delegation and onboarding review; independent platform approval. |
| UNSET → SUSPENDED | Verified risk/administrative hold with reason, approver and recovery requirements; not inferred from incomplete billing. |
| ACTIVE → SUSPENDED | Explicit reviewed hold; communicate the approved impact and preserve accepted records/offline intents. |
| SUSPENDED → ACTIVE | New independent approval, resolved hold evidence and reviewed offline/sync recovery. Never silently restore revoked grants. |
| UNSET / ACTIVE / SUSPENDED → CLOSED | Explicit closure review: authority, pending operations, retention/export and financial obligations. Conditions for outstanding obligations still require approval. No automatic settlement. |
| CLOSED → any | Blocked by default. Exceptional reopening/correction policy requires a separate decision; no ordinary reactivate button. |
| Any → same / any → UNSET | No transition. Exact retry returns its existing receipt; a new no-op or reset-to-UNSET request should be rejected. |

These definitions do not authorize enforcement. Before implementing writes, approve
exactly which online reads/writes are restricted by SUSPENDED/CLOSED, how accepted
receipt recovery remains available and how offline intents are handled. Do not
retroactively reject accepted effects, erase outboxes or use device timestamps to
bypass server decisions. Billing expiry must never silently choose a lifecycle.

## Proposed authorization, audit and recovery — approval required

- A **new** explicit platform write capability (proposed
  `platform.tenants.lifecycle.write`) must be separately provisioned and scoped.
  M1 `platform.tenants.read` and all tenant grants remain read-only/ineligible.
  M2's grant schema deliberately still permits only the M1 read scope.
- Verify the acting platform principal, grant expiry/revocation and an independently
  authenticated approver. Record owner/delegation evidence where required. Current
  pilot reference strings alone are not a production two-person approval system.
- Require business ID, stable operation ID, expected lifecycle revision, target
  state, reason and approval reference. Lock the business and validate current
  authorization/revision inside one transaction. Reject concurrent stale decisions.
- Append an event with business, revision, previous/next state, actor and approver,
  server acceptance time, reason/approval evidence and source operation identity.
  Atomically store immutable audit and receipt. Never mutate historical events.
  No credentials or unrelated transaction details belong in directory responses.
- Identical operation retry returns the original receipt after reauthorization;
  changed payload/reused operation identity conflicts. Response loss must not lead
  to a second transition or financial effect. No backdated/scheduled transitions
  until their semantics are separately approved.
- Recovery from SUSPENDED is a new reviewed event, not deletion of the suspension.
  Wrong decisions require an explicit corrective event referencing the original.
  CLOSED recovery remains blocked pending policy. Preserve the same business ID.
- Operator credential loss uses independently approved revoke/reissue, not tenant
  activation. Lifecycle recovery must not enable cutovers, renew subscriptions,
  reinstate revoked grants, reset balances or compensate transactions.

## Implemented PostgreSQL foundation

Additive migration **000016_tenant_lifecycle** adds `tenant_lifecycle_events`:

| Field | M2 contract |
| --- | --- |
| `business_id`, `revision` | Composite primary key; FK to the actual business. Revision is exactly 1 in M2. |
| `status` | Vocabulary UNSET/ACTIVE/SUSPENDED/CLOSED; the additional named `tenant_lifecycle_baseline_only` constraint permits **only UNSET** at revision 1. |
| `recorded_at` | Server time when the baseline was recorded, not historical creation time, approval time or a scheduled activation. |
| `origin` | `MIGRATION_000016` for existing tenants; `BUSINESS_CREATED` for later inserts. System provenance, not a human decision. |

Migration locks business insertion while backfilling one UNSET event per existing
business and installing the new-business initializer. A business insert and its
baseline commit/rollback together. Existing identities, memberships, devices,
platform grants/audit and financial cutovers are preserved. No business is
automatically ACTIVE. Name/timezone edits do not constitute lifecycle decisions.

Events reject UPDATE, DELETE and TRUNCATE. Duplicate identity/revision and orphan
events are constrained. The baseline-only constraint also prevents direct SQL
transitions under the normal schema, not merely UI writes. A future approved
migration must replace this gate **together with** write authorization, audit,
idempotency, concurrency and enforcement contracts; no dormant transition CLI or
generic write service is included now. Database-owner DDL remains a trusted
administrative boundary, not an application permission.

Current status is derived from the one immutable baseline event; no mutable status
cache or tenant balance is added. Future multi-revision reads must select the
latest accepted event consistently; M2 does not prematurely implement that workflow.
No FK cascade or tenant deletion endpoint is added. The lifecycle FK preserves
evidence if a privileged caller attempts to delete a referenced business.

Down migration removes only this initializer/table/functions, preserving businesses
and M1 grants. It **discards lifecycle baseline evidence**; use it for disposable
verification, not routine live recovery. Live rollback requires a reviewed backup/
restore plan; prefer a forward fix. Reapply records a fresh migration baseline and
must not be represented as preserving the previous event time/origin. After future
transitions exist, this down migration is not an approved recovery procedure.

## Read API and web contract

The existing `GET /v1/platform/tenants` accepts optional `status` with exactly one
uppercase known value. Omit it for all statuses; empty, unknown, lowercase or
duplicate values return 400. `q`, limit and UUID ordering retain M1 behavior.
Cursors bind **both** normalized search and status; changing either starts at
page one. Unfiltered M1 cursors remain compatible (the new cursor field is omitted
when no status filter exists). Pagination is still not a frozen multi-page snapshot.

Each tenant keeps its four identity fields and adds only:

```json
{
  "lifecycle": {
    "status": "UNSET",
    "revision": 1,
    "recorded_at": "2026-10-27T00:00:00Z",
    "origin": "MIGRATION_000016"
  }
}
```

Identity + lifecycle use one SELECT snapshot. A missing lifecycle row in the
candidate page fails the entire response as sanitized 503, even under a filter
that would otherwise hide it; it is never coerced to UNSET or skipped as inactive.
Unknown/incomplete lifecycle data fails closed. `platform.tenants.read`, independent
operator checks, no-store, expiry/revocation locks and safe errors remain unchanged.
No contacts, financial status, approval references or credentials are exposed.

Daftar Usaha displays Indonesian labels, a status filter, recorded time, revision
and system origin in existing identity details. It explains that these statuses
do not yet change application access/subscription/module activation. No activate,
suspend, close, delete or grant-revoke controls exist. ACTIVE/SUSPENDED/CLOSED
filters correctly return empty on an intact M2 database. Prepared labels are not
evidence that those transitions were executed. Unknown/missing response fields
produce an error, never an invented status or stale-cache fallback.

## Verification and pilot boundaries

Targeted tests live in [lifecycle integration](../backend/internal/platformadmin/lifecycle_integration_test.go),
[HTTP regression](../backend/internal/platformadmin/http_test.go),
[M1 PostgreSQL regression](../backend/internal/platformadmin/directory_integration_test.go)
and [web tests](../admin-web/src/tenants/directory.test.tsx).
They cover legacy/new UNSET, immutable event integrity, rollback/reapply, unchanged
tenant credentials and identity, authorization/sanitization, filter-bound pagination,
missing evidence, read-only routes and all label/error states. Missing-row fault
injection temporarily disables only the initializer in a disposable schema; no
production constraint is relaxed and no non-UNSET status is seeded as accepted.

Run Go integration only with an explicitly disposable `TEST_DATABASE_URL`:
`go test -tags=integration -count=1 -v ./internal/platformadmin` from `backend`.
Use `npm run check:web` for typecheck/lint/tests/build and existing sqlc/source
checks. M1 regression is retained; no Android, operational-domain, hosted-CI or
real cutover execution belongs to this milestone.

Local verification on 2026-10-27 passed affected Go unit tests/vet/API build,
five PostgreSQL integration cases plus three HTTP/cursor cases (including M1),
and web typecheck/lint/17 tests/production build. A real headless Chrome → Vite →
Go → disposable PostgreSQL smoke passed status selection/reset-to-page-one,
UNSET detail, ACTIVE empty results, M1 search/pagination/back/reload behavior
and explicit grant revocation; 360px/font 160% screenshots had no horizontal
overflow. It does not prove execution of proposed transitions. The owned database,
API and browser were removed. CI remains unverified and was not requested/polled.

Pending decisions: transition matrix and CLOSED recovery; independent approver
identity/grant issuance; enforcement per module; pending offline intent and receipt
recovery; closure with unresolved obligations; retention/export and notification
policy. M2 does not imply production readiness or approval of any of those writes.
