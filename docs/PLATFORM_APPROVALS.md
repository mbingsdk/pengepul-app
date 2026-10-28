# Platform Approval Foundation — Phase 7 M4

M4 records authenticated two-person lifecycle proposals and decisions. It **does
not apply a tenant status**. Migration `000018` leaves the revision-1 UNSET gate
from `000016` intact. Every response explicitly reports `execution_enabled: false`.
Android, tenant module grants, Finance/Inventory/Sales cutovers, billing and
subscription behavior remain unchanged.

## Identity and authority

The trusted pilot custodian enrolls each verified person once in
`platform_approval_principals`, using a stable UUID and unique canonical personnel
directory subject. Reissued grants must reference that existing principal. Names
and ticket strings are audit context, not proof of approval. The custodian must
verify the subject against the personnel directory and deliver credentials privately
to that person. Creating aliases for one person defeats separation and is forbidden.

Fresh random 256-bit bearer credentials use the `lame_approval_` namespace; only
SHA-256 hashes are stored. Each grant has exactly one capability:

| Capability | Allowed operations |
| --- | --- |
| `platform.approvals.propose` | Create proposals; list/detail only that principal's proposals; recover own proposal receipts |
| `platform.approvals.decide` | Read cross-tenant proposal evidence; approve/reject another principal's proposal; recover own decision receipts |

Both capabilities are platform-wide, not tenant device roles. Tenant credentials
and M1 `platform.tenants.read` grant no approval access. Approval grants do not
grant directory access or permission to apply lifecycle transitions. One person
may hold both capabilities, but every decision requires a different principal
from the proposer, even when different tokens are used.

Provisioning requires an explicitly approved `PLATFORM_PILOT_MAX_GRANT_HOURS`
between 1 and 8 plus an explicit deadline. No default grant duration is selected.
The CLI writes bearer material only to a new private file. Each API request checks
scope, current expiry and revocation; reads also require a committed audit row.
Failures return safe codes without credentials, enrollment references or SQL.
HTTPS/private deployment, trusted enrollment and secure bearer delivery remain
mandatory pilot controls. This is not federated identity, MFA or hardware-bound
authentication; a stolen bearer can impersonate its registered holder.

## API

All routes require one `Authorization: Bearer …` header, return `no-store`, reject
ambiguous input and expose only approval evidence and minimal business identity.
POST requires JSON (maximum 8 KiB), rejects unknown/duplicate keys and trailing
JSON. UUIDs must be canonical lowercase nonzero values; reasons are nonempty,
trimmed, control-free UTF-8 and at most 500 bytes. Integers are checked `int64`.

| Route | Contract |
| --- | --- |
| `GET /v1/platform/approvals` | `limit` 1–100 (default 25), optional `business_id` and opaque `cursor`; scoped list |
| `GET /v1/platform/approvals/{proposal_id}` | Same page envelope with one authorized proposal, or 404 |
| `POST /v1/platform/approvals` | Propose; returns immutable receipt |
| `POST /v1/platform/approvals/{proposal_id}/decisions` | Independently approve/reject; returns immutable receipt |
| `GET /v1/platform/approval-operations/{operation_id}` | Recover own receipt under current same-principal/same-scope authority |

Proposal body:

```json
{
  "operation_id": "00000000-0000-4000-8000-000000000001",
  "business_id": "00000000-0000-4000-8000-000000000002",
  "target_status": "ACTIVE",
  "expected_revision": 1,
  "reason": "Identity and operating readiness reviewed",
  "expires_at": "2030-01-01T10:00:00Z"
}
```

Example IDs/deadline are illustrative, not usable credentials or fixture grants.
Proposal ID equals its operation ID. Targets are ACTIVE/SUSPENDED/CLOSED, with no
claim that the eventual transition is authorized. Expected revision must match the
current lifecycle event. Proposal expiry must be future server time and no later
than the proposing grant's expiry; maximum timestamp precision is microseconds.

Decision body contains `operation_id` (new decision UUID), `business_id`,
`decision` (`APPROVE` or `REJECT`), `proposal_digest` (from the fetched proposal)
and `reason`. The server derives the principal from the bearer, never from JSON.
The decision must bind the exact proposal, business, digest and current revision.
Both source grants and the proposal deadline must remain valid at acceptance.

List/detail include principal/grant/scope, `observed_at`, `access_expires_at`,
proposal evidence, optional immutable decision, `state`, `can_decide` and optional
next cursor. Receipts contain operation/proposal/business/principal/grant IDs,
kind, canonical request SHA-256 and server `recorded_at`. Recovery wraps the
receipt with observation/access expiry. Neither receipt nor APPROVED means applied.

Pagination orders by stable proposal UUID, not recency. Cursors bind principal,
scope and business filter; they do not bypass SQL visibility. Each page uses one
query snapshot, not a frozen multi-page export. Newly inserted lower UUIDs may
require a refresh from page one. No transaction balances or tenant credentials
are returned.

Errors: 401/403 `PLATFORM_APPROVAL_ACCESS_REQUIRED`; 403
`INDEPENDENT_APPROVER_REQUIRED`; 400 `INVALID_REQUEST`; 404
`APPROVAL_NOT_FOUND`; 409 `STALE_LIFECYCLE_REVISION`,
`APPROVAL_OPERATION_CONFLICT`, `APPROVAL_NOT_PENDING` or `APPROVAL_CONFLICT`;
503 `APPROVAL_UNAVAILABLE`. Unknown commit outcomes must be reconciled, never
replaced blindly with a new operation ID.

## Immutable evidence and concurrency

Migration 000018 adds principals, grants, operations, proposals, decisions and
audit. Composite foreign keys bind every proposal/decision to its business and
operation, and every operation to its principal/grant/scope. Tables reject update,
delete and truncate; grants permit only one-way revocation. There is one terminal
decision per proposal. Rejection cannot be edited into approval.

Canonical hashing serializes the typed request, normalizes proposal deadline to
UTC and includes the proposal path ID in a decision hash. Same operation, same
original grant and same payload replay the original receipt. Changed payload,
actor, grant or reused cross-business operation ID conflicts. A renewed grant for
the same principal/scope can recover the old receipt by GET, but cannot impersonate
the original grant in a replayed write.

Grant share locks, an operation advisory lock, business row lock and proposal row
lock serialize acceptance. The server rechecks expiry after waiting. Database
triggers independently enforce scope, proposer/approver separation, current
revision, digest, deadline and immutable identity. A deferred constraint requires
matching evidence and audit, with live grants/deadline at transaction completion.
Any failure rolls back operation, evidence, audit and receipt together. Existing
tenant transitions are still impossible through the baseline constraint.

`PENDING` can acquire one APPROVE or REJECT decision. Display state is derived:
APPROVED/REJECTED from immutable decisions, STALE from revision mismatch, EXPIRED
from proposal/source-grant deadlines, REVOKED from either source grant. Revocation
takes precedence over expiry, which takes precedence over stale revision and the
decision state. Historical decisions remain visible; expired/revoked evidence
never restores permission or reopens the proposal. Future execution must require
fresh authorization and policy checks, not merely a historical APPROVE receipt.

## Pilot provisioning and recovery

Run from `backend/` with the approved database URL in the environment. The CLI
requires database administrator access; it is not exposed over HTTP.

```text
go run ./cmd/provision-platform-approval --action register --principal-id <person-uuid> --subject <canonical-directory-subject> --name <verified-name> --registered-by <custodian> --evidence <identity-ticket>
go run ./cmd/provision-platform-approval --action issue --principal-id <existing-person-uuid> --scope platform.approvals.propose --expires-at <RFC3339> --output <new-private-file> --registered-by <custodian> --evidence <issuance-ticket>
go run ./cmd/provision-platform-approval --action revoke --grant-id <grant-uuid> --registered-by <custodian> --evidence <revocation-ticket>
```

Issue `platform.approvals.decide` separately to the second verified person. Set the
approved maximum duration in the process environment before issuance. Keep the
combined custodian/evidence reference within 500 characters. Do not put bearers in
commands, screenshots, repositories, URLs or shared logs. Failed/uncertain commits
require reconciliation; preserve the private credential file if commit was attempted.

Web `/approvals` uses separate memory-only login, server-backed list/detail,
proposal review, and explicit approve/reject confirmation. It preserves the Lame
theme and links from tenant detail. One captured immutable intent blocks double
submission; response loss offers receipt recovery or identical retry. No optimistic
approval, browser persistent credential, automatic retry or background execution.
Expiry/revocation clears protected views; offline events clear displayed evidence.

This pilot has **no durable browser outbox**. Do not reload, navigate away or log
out while an outcome is unknown. Record the displayed operation ID for supervised
recovery. After a lost tab/token, obtain current same-person/same-scope authority
and recover the receipt via API (or inspect the proposal/decision listing) before
creating anything new. The UI does not provide cross-session automatic resumption.
Unsent forms are not durable. Production identity recovery and apply policy need
separate review.

## Verification and limits

- `approval_test.go`: canonical request/ID/reason/deadline validation and JSON key
  ambiguity. `approval_http_test.go`: strict transport, foreign token, body/query
  limits, error sanitization and no-store.
- `approval_integration_test.go`: real PostgreSQL authenticated separation (including
  same person with a second token), replay/conflict, own-only visibility, cursor
  binding, receipt recovery, expiry/revocation, competing decisions, audit rollback,
  immutable evidence, deferred database guards and migration up/down/reapply. The
  full affected platform integration suite retains M1–M3 regression coverage.
- `approvals.test.tsx`: strict projection, authority clearing, same-ID double tap,
  response loss/retry/recovery, mismatched receipts, terminal rejection and rendered
  evidence. Web typecheck/lint, 31 tests and production build pass locally.
- Chrome → real Go → disposable PostgreSQL: two separately enrolled operators,
  actual proposal/approval, double-click, committed POST with deliberately dropped
  response followed by GET recovery, real grant revocation, UNSET unchanged and no
  financial/inventory effects. Layout checked at 1440/768/390 with screenshots in
  `.cache/platform-approvals/`. The error-screen 503 is controlled transport, not a
  production outage. An initial smoke assertion used a nonexistent lifecycle table;
  correcting it to the actual immutable events table made the smoke pass.

Go affected tests/vet/build and sqlc reproducibility are the local backend checks.
One initial new web parser test exposed missing decision/state consistency; the
parser was fixed and the final 31-test web suite passed. No old assertion was
weakened. Disposable test resources were removed. Hosted CI was not run or polled.

Not validated: production identity administration, physical/cross-browser devices,
large datasets, browser crash recovery and tenant enforcement. M4 does not approve
the M3 enforcement table, UNSET rollout, offline hold/recovery, closure requirements,
transition/posting ordering or rollback plan. These remain the next policy gate in
[PLATFORM_TENANT_LIFECYCLE.md](PLATFORM_TENANT_LIFECYCLE.md).

## M5 read-only preflight

`GET /v1/platform/approvals/{proposal_id}/preflight` now checks immutable approval
evidence under the same scoped visibility. It always reports overall BLOCKED and
execution disabled; module obligations, offline recovery and rollout remain UNKNOWN.
The detail panel shows observed readiness without an apply action. No M4 receipt or
write semantics change. Contract, proposed module matrix, lock-order readiness and
rollback gate: [PLATFORM_LIFECYCLE_PREFLIGHT.md](PLATFORM_LIFECYCLE_PREFLIGHT.md).
