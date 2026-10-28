# Tenant lifecycle — Phase 7 M2-M3

**Implemented (M2-M3):** explicit, immutable UNSET baseline, authorized directory
reads and per-tenant lifecycle history. M3 recommendations below are a policy gate,
not approval to change access or record transitions.
**Proposal only:** every transition, transition permission, enforcement and recovery
operation described below. None is approved or callable in M2-M3.

Lifecycle is administrative metadata about a business, independent of subscription,
trial, billing, membership roles and financial/inventory/receivable cutover. It is
not an operational authorization source in M2-M3. Existing Android and tenant APIs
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

## M3 read-only history contract

`GET /v1/platform/tenants/{business_id}/lifecycle-history?limit=25&cursor=...`

- Independent `platform.tenants.read`, identical M1 bearer validation and locked
  authorization. A platform operator may read any tenant identity/history; a tenant
  credential cannot read even its own business through this endpoint. No identity,
  role or scope supplied in query/body can override authorization.
- `business_id`: canonical lowercase, nonzero UUID. Only `limit` (1–100, default 25)
  and `cursor` are accepted once each. Non-GET, bodies and ambiguous credentials
  are rejected. Cursor encodes version, business UUID and last revision as a decimal
  string; canonical encoding and int64 bounds are validated. Directory or another
  tenant's cursor is invalid. A cursor is not signed authority or a frozen snapshot.
- Events are in ascending revision order, with `limit + 1` lookahead. `next_cursor`
  is omitted at the end. Each page has one SQL snapshot for business existence,
  baseline integrity, events and `observed_at`; different pages are independent.
- JSON fields: `business_id`, `events`, `observed_at`, `access_expires_at`, optional
  `next_cursor`. Each event contains only `revision`, `status`, `recorded_at`,
  `origin`, from `tenant_lifecycle_events`. No fabricated actor, reason, approval,
  old status or effective date: those fields do not exist in the baseline model.
- **M3 still permits exactly one real event per tenant: revision 1, UNSET.** Its
  time is the server baseline recording time, not a reconstructed creation or
  approval date. Initial history must contain that baseline. A terminal cursor may
  return an empty page; a business missing baseline evidence fails as 503, including
  when a cursor would otherwise hide the missing baseline. Unknown future event
  contracts fail closed until an approved migration and readers ship together.
- All responses use `no-store`. Safe errors: 400 `INVALID_REQUEST`, 401/403
  `PLATFORM_ACCESS_REQUIRED`, 404 `TENANT_NOT_FOUND` only after authorization,
  405 `METHOD_NOT_ALLOWED`, 503 `LIFECYCLE_HISTORY_UNAVAILABLE`. No partial history
  or private database errors. Grant expiry is checked again after reads/audit;
  revoked reads cannot publish a response ordered after the revoke commit.

Migration **000017_lifecycle_history_audit** only extends security read audit:
`lifecycle.read` requires a `business_id` FK; old actions must keep it NULL.
Every successful page (including an exhausted page) atomically appends grant,
operator, business and a fixed purpose. An audit failure/expired read rolls back
and exposes nothing. No search/cursor, credential or commercial data enters audit.
M1 grant and immutable audit triggers remain intact. Denied attempts retain M1's
safe HTTP errors; this milestone does not create a separate durable denial log.
Down refuses once any lifecycle read audit exists, preserving evidence; before
first use it can be rolled back/reapplied. Prefer a reviewed forward fix after use.
This migration does not weaken `tenant_lifecycle_baseline_only` or add a write path.

Web detail adds a real timeline with server time, system provenance, revision,
paging and retry. Loading/error clears prior history; denial clears the entire
operator directory/detail. Closing the panel aborts its request; late responses
cannot restore it. The shared memory-only read-session mechanism subtracts request
duration from server-reported TTL, and directory visibility/offline/refresh handling
also unmounts the panel. No timeline fallback is synthesized from directory details.

## M3 policy gate: final recommendation awaiting approval

These are concrete recommendations for the next milestone, **not approved runtime
rules**. M3 does not enforce lifecycle against any Android or tenant API. Existing
UNSET businesses continue under existing independent grants and cutovers today.

### Recommended enforcement after approval

| State | New server business operations | Authorized reads / already accepted receipt recovery |
| --- | --- | --- |
| UNSET | Hold until explicit onboarding decision; never infer ACTIVE. Enabling this gate requires a reviewed rollout for existing UNSET tenants first. | Permit only under current, tenant/actor/source-scoped module grants. |
| ACTIVE | Existing module grant, domain and cutover checks remain mandatory. | Same checks; receipt is not a balance. |
| SUSPENDED | Hold all new business mutations, including new payments, corrections and master-data changes. Resume only after a separately approved ACTIVE decision and recovery review. | Keep scoped historical reads and exact recovery of accepted operations available. |
| CLOSED | Block new operations; retain identity/evidence. Ordinary reopening remains prohibited. | Keep authorized retained-record reads and accepted-receipt recovery; never a blanket support bypass. |

Ordinary closure should require a reviewed inventory disposition and individually
reconciled supplier payable, available advances and customer receivables, including
signed credits. Do not net unrelated parties/modules to manufacture zero obligations.
Unknown receipt outcomes, unresolved pending operations, nonzero obligations or
unverified inactive-cutover history block ordinary closure. A separate wind-down
policy is required for exceptions; closure never settles, reverses or deletes data.
No purge/retention deadline is authorized here.

### Android and offline queues

- Preserve Room drafts, immutable intents, operation/source IDs, payloads and
  receipts across every status. Do not clear Keystore, wipe data, auto-revoke or
  silently rebuild operations with new IDs. Never treat cached status as authority.
- Field weighing must remain capturable locally without connectivity. If a hold is
  known, mark local capture as pending review/not accepted by server. Disable new
  commercial/financial/inventory posting intents in the known-held UI; preserve
  previously saved intents. A device that has not learned the hold can still have
  local intents; the server must not accept them merely because of device time.
- A future lifecycle hold response should be a distinct non-accepted state (proposed
  409 `TENANT_LIFECYCLE_HOLD`, with no transaction receipt/effect). Keep the outbox
  and dependencies, pause blind retries, and expose a review path. Access expiry
  and revocation remain separate access-required states; do not mislabel them as
  lifecycle holds. Closing/suspending cannot certify that all other phones synced.
- Resumption requires owner/admin review of pending work and current grants,
  revisions, stock/balances and predecessor receipts. Retry the same canonical
  operation only; no automatic compensation or blanket flush. Field-worker pending
  work needs a supervised device-specific path, not financial permission escalation.

### Receipt recovery and transition ordering

Authenticate the current principal/source and required module capability first.
Within the existing business transaction lock, check an existing operation ID and
canonical payload before applying a lifecycle gate to a **new** operation. An exact
already accepted retry may return its original receipt while SUSPENDED/CLOSED;
changed payload remains a conflict and never posts again. A read grant must not
implicitly gain write-receipt access beyond its existing contract. Revoked/expired
credentials cannot recover receipts: use separately authorized supervised recovery,
without changing the accepted operation identity or fabricating receipt content.

A future transition and business posting must share a documented lock order so one
commits before the other. An operation committed before the hold stays accepted;
one first accepted afterward is held regardless of device `occurred_at`. Response
loss, disconnected phones and unknown outcomes require receipt lookup/replay before
operator disposition. This ordering must be implemented/tested across all affected
modules before any enforcement rollout, not added to lifecycle endpoints alone.

### Cutover, authorization and recovery decisions

- Lifecycle is neither subscription/trial nor module activation. ACTIVE must never
  activate/backfill Finance, Inventory or Sales. SUSPENDED/CLOSED must not reset
  cutover anchors, remove exclusions, backfill, rewrite ledger/inventory or reopen
  grants. Cutover stays a separate supervised policy; held tenants must not get new
  cutover approvals until their hold is resolved.
- Keep the proposed transition matrix above; require a separate explicit
  `platform.tenants.lifecycle.write`, authenticated actor and independent approver,
  reason/evidence, expected revision, stable operation ID, immutable event/audit and
  receipt. Existing read-grant provisioning reference strings are insufficient to
  implement authenticated two-person approval. No write provisioning is added now.
- SUSPENDED → ACTIVE needs a fresh decision and supervised queue/receipt review.
  CLOSED reopening/correction, retention/export and unresolved-obligation wind-down
  require separate explicit approval. Neither support access nor renewal is implied.
- Before implementation, approve: the enforcement table including UNSET rollout;
  offline hold/retry/recovery UX and error contract; closure prerequisites/exceptions;
  independent approval identities/write grant issuance; transition/posting lock
  order and a rollout/rollback plan. Also approve notification channels/timing
  separately; a notification failure cannot roll back an accepted decision.

**Gate remains CLOSED:** no lifecycle write service/endpoint/CLI, auto-revoke,
automatic suspension, billing enforcement or Android access change in M3.

## M3 verification and limits

Go tests: `history_http_test.go` (strict transport, errors, cursor tenant/endpoint
binding/int64 limits); `history_integration_test.go` (real timestamps, first/terminal
pages, tenant isolation, sanitization, immutable read audit, migration up/down/reapply
and refusal after use, missing evidence, expiry during audit, audit failure and
concurrent revoke). The existing M1-M2 platform suite remains the regression set.
No transition constraint is disabled to fabricate multi-event history.

Web tests: `history.test.tsx` covers strict projection/identity, unauthorized/error,
empty first-page rejection versus terminal empty page, stale/aborted/expired results,
and real provenance rendering. Existing `directory.test.tsx` exercises the shared
memory-only session without changing its authorization contract.

Local verification: affected Go tests/vet/API build and eight PostgreSQL integration
cases plus five HTTP/cursor cases passed. Web typecheck/lint, 23 tests and production
build passed. Chrome → Go → disposable PostgreSQL smoke checks the actual baseline
instant, terminal paging, 1440/768/390 panels, error retry and real revocation while
history is open; HTTP 503 is controlled transport, not a real server failure.
An initial browser timestamp-string assertion was corrected to compare instants
across UTC and local offsets. Screenshots: `.cache/lifecycle-history/history-*.png`;
integration log: `.cache/platform-history-integration.log` (local/ignored).

Real multi-revision pagination awaits approved transitions; M3 validates cursor
boundaries/terminal pages with authentic baseline data. Pilot approval references,
physical devices/cross-browser behavior, production volume and tenant enforcement
rollout remain unverified. No hosted CI execution/polling or real cutover.

## M4 approval evidence gate

[PLATFORM_APPROVALS.md](PLATFORM_APPROVALS.md) now implements authenticated
independent propose/decide capabilities and immutable decision receipts. This
replaces reference-only approval evidence for the new workflow, without granting
`platform.tenants.lifecycle.write` or relaxing the M2 baseline constraint.
APPROVED means evidence recorded, never status applied. The M3 enforcement,
Android offline recovery, closure and rollout recommendations above remain pending
explicit approval; there is no transition executor or automatic action.

## M5 readiness observation

[Lifecycle Preflight](PLATFORM_LIFECYCLE_PREFLIGHT.md) implements read-only checks
for approved evidence and specifies module enforcement, lock ordering, exact
receipt recovery and rollout/rollback recommendations. These remain unapproved
runtime policies. UNSET continues unchanged, and valid approval evidence alone
cannot produce READY or alter tenant access.
