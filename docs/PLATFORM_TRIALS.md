# SaaS Trial Foundation — Phase 7 M6

Trial is an explicitly recorded SaaS period, independent of tenant lifecycle,
subscription, billing, Android grants and Finance/Inventory/Sales cutovers. It
does not grant operational permission. Expiry neither blocks usage nor revokes
credentials. Existing/new tenants have no trial until an authorized operator
explicitly starts one. UNSET remains UNSET.

## Pilot rules and immutable model

- One trial per business for its lifetime, including after expiry. No restart,
  extension, cancellation, scheduled start, backdating, bulk activation or automatic
  renewal in M6. Correcting an erroneous accepted start needs a separately reviewed
  append-only policy; do not edit/delete the original event.
- Operator explicitly supplies integer `duration_days` from 1 through 90. This is
  a bounded pilot input policy, not an approved commercial offer or a default
  duration. The form starts empty. There are no plans, prices or charges.
- Each day is exactly 24 hours (86,400 seconds), independent of business timezone
  and DST. PostgreSQL assigns the start and calculates the end. A client cannot
  supply either timestamp. The interval is `[started_at, ends_at)`.
- Status uses server observation time: NOT_STARTED without an event, ACTIVE
  inside the interval, EXPIRED at/after the end, UNKNOWN if server clock regression
  places observation before the recorded start. UNKNOWN is not a new trial or
  permission. No mutable status column, expiry job or fabricated expiry event.

Additive migration **000019_platform_trials** creates:

| Table | Invariant |
| --- | --- |
| `platform_trial_grants` | Separate fixed `platform.trials.start` scope, registered principal, unique SHA-256 bearer hash, explicit maximum 8-hour expiry, one-way revocation |
| `platform_trial_events` | Business PK permanently permits one STARTED event; globally unique operation UUID; composite principal/grant FK; integer duration 1–90; required reason/hash; server period |
| `platform_trial_audit` | Immutable enrollment/revocation, start, read and receipt-recovery audit with explicit source grant/business context |

Accepted event is also the immutable receipt source. Update/delete/truncate are
blocked; only grant revocation is permitted. The insert trigger independently
checks live trial authority, serializes on business and assigns server timestamps.
A deferred constraint requires matching start audit and live authority at commit.
The down migration works only before any grant/event/audit exists; after use, use
a reviewed forward fix. No earlier migration or lifecycle constraint is changed.

## Independent provisioning

Use the verified-person registry introduced by M4. Register a verified unique
person with `provision-platform-approval --action register` if necessary; that
registration alone grants no approval, directory or trial capability. Trial grant
issuance uses a **different** CLI, table, scope and `lame_trial_` bearer namespace.
An existing M1 directory token or M4 approval token cannot start a trial.

Run from `backend/` with an approved database URL and explicitly approved
`PLATFORM_PILOT_MAX_GRANT_HOURS` (1–8) in the process environment:

```text
go run ./cmd/provision-platform-trial --action issue --principal-id <verified-person-uuid> --scope platform.trials.start --expires-at <RFC3339> --output <new-private-file> --registered-by <custodian> --evidence <issuance-ticket>
go run ./cmd/provision-platform-trial --action revoke --grant-id <grant-uuid> --registered-by <custodian> --evidence <revocation-ticket>
```

Custodian/evidence are required and the combined reference must fit 500 bytes.
Identity verification and private delivery remain supervised pilot responsibilities.
The private output file is created before database commit and preserved if commit
outcome is uncertain. No bearer is printed or committed. Issuance never starts a
trial. Use HTTPS/private deployment; pilot bearer authentication is not MFA/IdP.

## API

| Method / route | Authority and behavior |
| --- | --- |
| `GET /v1/platform/tenants/{business_id}/trial` | Existing `platform.tenants.read`; server-derived status and complete immutable history |
| `POST /v1/platform/tenants/{business_id}/trial/start` | Explicit separate `platform.trials.start`; one accepted trial receipt |
| `GET /v1/platform/trial-operations/{operation_id}` | Current trial grant for original principal; receipt recovery only |

History is bounded at zero or one STARTED event, so no cursor is needed. It does
not invent EXPIRED events or historical status changes. M1 readers gain only this
trial metadata read, not the ability to start a trial. A trial writer gains no
directory/history read permission; its receipt recovery is restricted to its own
registered principal. Tenant OWNER/ADMIN/FIELD_WORKER credentials authorize none
of these platform routes. Platform-wide M1 readers can inspect trial metadata
across businesses, consistent with the directory's scope.

Start body (illustrative IDs only):

```json
{
  "operation_id": "00000000-0000-4000-8000-000000000001",
  "duration_days": 14,
  "reason": "Pilot period explicitly authorized"
}
```

Business UUID is taken from the path, never a separate untrusted identity claim.
UUIDs must be canonical nonzero lowercase. Reason is required, trimmed,
control-free UTF-8 up to 500 bytes. JSON is limited to 8 KiB; unknown/duplicate keys,
trailing JSON, fractional/overflow duration, query parameters, ambiguous bearers
and GET bodies are rejected. No client timestamps or activation fields are allowed.

Receipt fields: operation/business/principal/original-grant IDs, `kind: STARTED`,
duration, reason, canonical request digest, started_at, ends_at, and
`enforcement_enabled: false`. Receipt describes the accepted period; it has no
live status. GET receipt wraps it with `observed_at` and `access_expires_at`.
GET trial returns business, status, `history: []` or `[receipt]`, server observation,
reader expiry and `enforcement_enabled: false`. No credential hashes, enrollment
tickets, transaction data, balances, lifecycle/cutover or paid subscription data.

All responses are `no-store`. Errors are safe codes only: 400 INVALID_REQUEST,
401/403 PLATFORM_TRIAL_ACCESS_REQUIRED, 404 TRIAL_NOT_FOUND,
409 TRIAL_OPERATION_CONFLICT / TRIAL_ALREADY_STARTED / TRIAL_CONFLICT,
503 TRIAL_UNAVAILABLE. Error responses never imply operational permission or disclose
another receipt's content. A transport/503 or operation conflict requires receipt
reconciliation; never guess the outcome with a new operation ID.

## Idempotency, concurrency and time

Canonical SHA-256 binds business path, operation UUID, integer duration and exact
reason. A retry under the same original grant, principal and content returns the
original receipt/period, even after the trial has ended. Changed content, different
grant/person or operation reused for another business conflicts. A new operation
for a business with any prior trial is rejected permanently.

Start holds a shared trial grant lock, an operation advisory lock (namespace 706)
and business FOR UPDATE. Duplicate deliveries serialize on operation; competing
commands serialize on business plus database lifetime uniqueness. Event, audit
and receipt commit atomically; expiry is rechecked after storage waits and by the
deferred constraint. Revocation ordered before acceptance denies the write;
revocation ordered after acceptance cannot erase or shorten the trial.

Reads use a repeatable-read snapshot of business/event with separately locked M1
authority, immutable trial-read audit and final server-clock expiry check. Audit
or authorization failure suppresses the whole response. Status is evaluated after
audit using server time; event facts come from the transaction snapshot. A concurrent
new start may require refresh. The trial never locks or posts module ledger/stock
effects and cannot be used as a lifecycle apply permission.

Renewed same-person trial grants may GET the old receipt. They cannot replay the
old write under a substituted grant. A revoked/expired grant cannot retrieve it;
obtain separately authorized same-person recovery or inspect actual history with
an existing M1 reader. Issuer grant expiry/revocation does not change status of an
accepted trial. Receipts are historical facts, never current entitlement.

## Web Admin and recovery limits

Tenant detail contains real trial status, period, reason, actor and immutable
operation reference. Start requires a separately entered trial credential, duration,
reason, review and explicit confirmation. Tokens remain memory-only. There is no
optimistic server status: receipt acceptance is shown separately until status refresh.
Known prior trial, unknown status or missing/failed read disables start.

The captured operation/body is retained above the detail panel; double taps,
panel close/reopen, retry and response loss cannot replace it. Directory polling
pauses while detail is open. The trial reader refreshes observations (including
period expiry) using server-reported intervals; failure clears prior history.
Unknown results offer receipt lookup or identical retry and block a new start.
Renewed same-person credentials can be supplied for GET recovery. Error messages
do not expose raw server errors. The existing Lame theme/tokens are preserved.

This pilot has no durable browser outbox. Navigation/reload/logout or tab loss can
discard in-memory intent; retain the displayed operation ID and reconcile through
receipt/history before another action. Database lifetime uniqueness still prevents
a second accepted trial. M1 expiry/revocation clears protected detail; trial write
denial does not revoke independent directory access. Offline capture is not offered
for administrative trial starts, and Android behavior is unchanged.

## Verification and scope limits

New tests: `trial_test.go` (duration/overflow/hash and exact interval boundaries),
`trial_http_test.go` (strict transport/scope/sanitization),
`trial_integration_test.go` (PostgreSQL grants, replay/recovery, tenant binding,
duplicate and competing starts, permanent uniqueness after simulated expiry,
revocation, expiry/audit rollback, immutable history, constraints and migration
up/down/reapply). Elapsed-period fault injection is disposable only; production
cannot backdate or edit a trial. No real tenant is started by test fixtures.

Web `trials.test.tsx` covers strict projection, server status, separate grants,
error/late-response clearing, double tap, same-body retry, renewed receipt recovery,
mismatched receipt and immutable presentation. Browser smoke uses real Go and
disposable PostgreSQL for explicit UI start, committed response loss, recovery
across panel close, genuine history, 1440/768/390 layouts, controlled 503 clearing,
issuer revoke preserving trial and reader revoke clearing detail. It verifies no
lifecycle, cutover, finance, inventory or sales effects. Screenshots are local at
`.cache/platform-trials/trial-*.png`; fixtures are removed afterward.

Local evidence: targeted Trial tests passed; the combined platform M1–M6 run
passed all cases except the legacy M1 rollback fixture, which incorrectly left
the new trial FK dependent on migration 000015 while dropping it. Bounding that
fixture before 000019 preserved every assertion; its targeted rerun passed.
No final full-suite rerun is claimed. The other combined cases are reused as
passing evidence. Web typecheck/lint, 42 tests and production build passed, as did
Go vet/API/provisioning builds, sqlc reproducibility, source audit and browser
smoke. No Android checks or hosted CI were executed for this platform-only change.

Pilot boundaries: one immutable start only; technical 90-day cap requires review
before commercial rollout; no correction/extension workflow, pricing, usage limits,
payments, automatic activation/expiry blocking or production identity assurance.
Next milestone should define subscription/entitlement policies and independently
authorized changes before any usage enforcement. Hosted CI is not run or polled.
