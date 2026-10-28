# Lifecycle Preflight & Enforcement Readiness — Phase 7 M5

M5 adds a read-only observation of M4 approval evidence. **Every report is BLOCKED;
execution remains disabled.** Individual checks can PASS, BLOCKED or UNKNOWN.
Unknown readiness is never interpreted as approval. Existing tenants remain UNSET
and all Android/module access behavior is unchanged. There is no apply endpoint,
new grant, migration, cutover, subscription action or financial data access.

## API and scope

`GET /v1/platform/approvals/{proposal_id}/preflight`

Uses the existing `lame_approval_` bearer and M4 visibility: a proposer reads only
their own proposal; an explicit approver can inspect platform proposals. Directory
and tenant credentials do not gain access. Only GET, one Authorization header, a
canonical nonzero UUID, no body and no query parameters are accepted. All responses
are `no-store`. Current expiry/revocation is enforced even for receipt holders.

The response contains `proposal_id`, `business_id`, caller `principal_id` and
`grant_id`, `status: BLOCKED`, `execution_enabled: false`, server `observed_at`,
`access_expires_at` and `checks: [{code, status}]`. It contains no financial totals,
transaction counts, cutover state, credential material or other proposal IDs.

| Check | Meaning |
| --- | --- |
| APPROVED_DECISION | A persisted terminal APPROVE decision exists; pending/rejected is BLOCKED |
| CURRENT_REVISION | Current lifecycle revision matches the proposal; missing evidence is UNKNOWN |
| LIFECYCLE_BASELINE | Exactly the currently supported revision-1 UNSET baseline exists; unsupported/missing state is UNKNOWN |
| INDEPENDENT_IDENTITIES | Proposer and approver are different stable registered principals; no decision is UNKNOWN |
| PROPOSER_AUTHORITY / APPROVER_AUTHORITY | Source grants belong to those principals with the exact propose/decide scope, are unrevoked and unexpired; missing authority is UNKNOWN |
| PROPOSAL_DEADLINE | Deadline remains in the future at observation |
| EVIDENCE_INTEGRITY | Reconstructed canonical proposal/decision hashes, proposal digest, business binding and operation kinds match M4 evidence |
| CONFLICTING_PROPOSALS | For approvers, another live pending/approved candidate on the same business/revision blocks, even for the same target; proposers always receive UNKNOWN |
| ENFORCEMENT_POLICY | UNKNOWN: no approved runtime enforcement policy |
| OFFLINE_RECOVERY_READINESS | UNKNOWN: no verified device queue/recovery readiness |
| ROLLOUT_ROLLBACK_READINESS | UNKNOWN: rollout/recovery rehearsal is unverified |
| CLOSURE_OBLIGATIONS | CLOSED only; UNKNOWN without querying any balances or transactions |
| EXECUTION_GATE | Always BLOCKED |

Proposer conflict output deliberately cannot reveal the existence, count, target
or status of someone else's proposal. Even an approver's conflict PASS is only a
snapshot check: it reserves nothing and does not prohibit a later candidate.
Expired/revoked historical APPROVE evidence can still be inspected using current
authorized credentials. Non-approved proposals return a blocked assessment rather
than fabricated approval. The Web shows the panel only where an actual APPROVE
decision is recorded, including subsequently expired/revoked evidence.

Errors retain M4 safe codes: 400 INVALID_REQUEST, 401/403
PLATFORM_APPROVAL_ACCESS_REQUIRED, 404 APPROVAL_NOT_FOUND and 503
APPROVAL_UNAVAILABLE. Storage, serialization or audit failure returns no partial
report. A failed preflight is unknown readiness, never a fallback to READY.

## Snapshot, authorization and audit

`Store.Preflight` uses one PostgreSQL REPEATABLE READ transaction, with the snapshot
established by caller authorization. Proposal, decision, current revision and
conflict evidence come from that snapshot. Caller and source grants use share
locks; source grants are read in UUID order. A revocation committed before the
snapshot is observed as revoked; an update committed while a snapshot reader waits
causes serialization failure, returning no data. Revocation ordered after these
locks waits for the read transaction. The report is not valid indefinitely.

`observed_at` is server evaluation time after audit, not a new snapshot version.
Source deadlines are reevaluated at that time and caller expiry prevents any data
release. Snapshot conflicts may become obsolete immediately after observation.
Every successful read appends the existing immutable `proposal.read` security audit
with business context and fixed reference `lifecycle.preflight; observation only;
execution disabled`. Audit failure rolls back the read audit and suppresses the
report. This operational read changes no proposal, receipt or business record.

No business FOR UPDATE, module grant, balance query, transaction query or inventory
lock is acquired by M5. The platform preflight cannot certify closure obligations,
device synchronization or cutover readiness. UI results stay only in memory, label
observation time, clear on refresh failure/offline/panel close, and cannot survive
caller expiry/revocation as authorized cached evidence. There is no Terapkan action.

## Proposed enforcement matrix — approval still required

The table below is a recommendation for a future jointly reviewed server/Android
release. **None of these holds are enabled by M5.** Existing UNSET tenants continue
using their current grants and cutovers until an approved rollout.

| Module / operation | ACTIVE after rollout | UNSET / SUSPENDED / CLOSED after rollout |
| --- | --- | --- |
| Timbang catalog/session/entry/finalization/correction sync | Existing tenant/device/role rules | Hold new server mutations; preserve offline local field capture as not server-accepted |
| Pembelian drafts, pricing, review, finalization, commercial adjustment | Existing purchase authority and domain invariants | Hold all new mutations; no automatic finalization or price rewrite |
| Supplier payments, advances, advance application | Independent finance write scope and finance cutover | Hold new financial posting; never net signed positions or delete obligations |
| Inventory sorting/shrinkage; purchase-in / sale-out | Existing inventory policy; derived movement in its parent atomic transaction | Hold new operations and their parent transaction as a whole; no partial movement |
| Customer master, sales draft/review/finalization, customer payment | Exact existing scope and applicable cutovers | Hold new mutations, including payments and customer revisions; SALE_OUT and receivable remain atomic |
| Module reads, Owner Overview/daily report, document read/render | Current independent source credentials and retention policy | Preserve currently authorized historical reads; no platform bypass, no new scopes, no certified cash/close claim |
| Accepted operation receipt/replay | Current receipt-specific authority and exact identity/hash | Preserve exact recovery of accepted operations; never create a fresh effect |
| Cutover / backfill / support enrollment | Separate reviewed authorization, never implied by ACTIVE | No new cutover approvals while held; no deletion/reset of prior anchors or exclusions |

UNSET rollout is a separate decision: do not infer ACTIVE from usage, an approval
receipt, subscription or prior cutover. SUSPENDED → ACTIVE needs a fresh approved
decision and supervised recovery. CLOSED stays terminal unless a separately
reviewed correction policy is approved. Ordinary closure requires individually
reconciled supplier payable, advances, signed credits, customer receivables and
inventory disposition; unrelated balances cannot be netted to manufacture zero.
M5 verifies none of these balances. Unknown outcomes, offline queues and unverified
cutover history block ordinary closure; wind-down exceptions remain unapproved.

## Lock order and future atomicity boundary

Observed current code:

- Timbang `Service.Apply` takes `LockWeighingBusiness` before operation replay;
  its device authentication is currently separate from that transaction. A future
  lifecycle change must review in-transaction authorization/revocation fencing;
  M5 does not certify this integration as complete.
- Purchase `authorize`, Finance `authorize`, Inventory/Sales `authorize` take
  business → membership → device → module grant before domain work.
- M4 proposal/decision writes take caller approval grant → operation advisory
  lock → business → proposal/source grant. These are evidence writes only.

Future executor recommendation: pre-resolve identity without trusting it as final
authorization; then lock business first, lock required platform grants in stable
order, lock proposal/evidence, check existing lifecycle operation receipt and
expected revision, verify fresh independent evidence/policy, append lifecycle
event + receipt + audit atomically. Never upgrade a preflight observation to a
write token. Every participating mutation must check lifecycle within the same
business serialization boundary, after exact accepted-receipt detection and before
new effects. Revalidate current actor/grant authority under the transaction.

Before shipping, reconcile M4's grant-first order with the executor's proposed
business-first order (including provisioning/revocation), and prove no inversion
or split posting across all modules. Do not simply add an apply route. New domain
effects and a transition must have one commit order: accepted before a hold stays
accepted; first acceptance after a hold is blocked regardless of device time.
Acquiring locks or checking readiness outside the posting transaction is insufficient.

## Offline and exact receipt recovery

Preserve Room intents/outbox/dependencies, source IDs, operation IDs, canonical
payloads and immutable receipts. Never auto-revoke, clear Keystore, delete outbox,
generate replacement IDs or compensate to resolve an unknown response. Field
weighing remains capturable locally; known-held commercial actions need an explicit
pending/review state in a future Android release, not optimistic acceptance.

Authenticate under the original module contract; GET the existing receipt (where
supported) or replay the exact same accepted envelope. Match tenant, device/actor,
operation kind/ID, source/entity, canonical content and persisted receipt. Accepted
receipts remain their historical results, not current balances. Changed payload or
wrong ownership stays conflict/denied. Missing receipt is not permission to invent
a new ID. Unknown outcomes retain their original intent until reconciliation.

Keep current recovery boundaries from [Purchase](PURCHASE_API.md),
[Finance](SUPPLIER_FINANCE_API.md), [Inventory](INVENTORY_OPERATIONS.md),
[Sales](SALES_API.md) and [Timbang](PHASE1_WEIGHING.md). Matching read scopes may
support supervised lookup only where that module already allows it; they never
inherit another device's write ownership. Expired/revoked credentials need separately
authorized recovery. M4 platform receipt lookup likewise retains same-person/scope
checks and does not grant any tenant-module access.

A future distinct `TENANT_LIFECYCLE_HOLD` response should mean no new effect or
receipt. Pause automatic mutation retries while keeping dependencies intact;
authorization errors remain separate. After an approved resume, review pending
work, predecessor receipts, current source revisions and grants before retrying
the same identities. Never blanket-flush unknown queues. No server report proves
that disconnected phones have synchronized.

## Rollout, rollback and activation gate

1. Approve module matrix, UNSET onboarding, CLOSED prerequisites/exceptions,
   independent executor capability, offline hold/recovery UX, retention and notices.
2. Inventory existing clients and authorize supervised pilot recovery. Rehearse
   backup/restore, lost response, duplicate delivery, revoke/expiry and concurrent
   transition-versus-posting on disposable fixtures across every mutation module.
3. Ship compatible observation/hold-aware clients and server guards together behind
   a default-disabled, explicitly reviewed rollout mechanism. M5 adds no such flag.
4. Replace the baseline-only constraint only with the reviewed executor, immutable
   event/receipt/audit, unified lock order and proven recovery. Enable only named,
   explicitly approved pilots; never backfill ACTIVE or automatically cut over.
5. Stop rollout if old clients cannot preserve queues, accepted receipts become
   unavailable, scopes leak, or posting/transition order cannot be proved.

Rollback before enforcement means stop deploying the new reader/UI; leave immutable
audit intact. After any future real transition, rolling back to a version that
ignores lifecycle would reopen held tenants and is **not safe**. Keep the enforcing
server version and authorized read/recovery path, stop further transitions, and
use a reviewed forward fix. Do not reset statuses to UNSET/ACTIVE, restore obsolete
grants, down-migrate evidence or delete queues. Recovery of a mistaken suspension
requires a new authorized event; CLOSED reopening remains a separate decision.
Deployment failure must not silently weaken authorization or posting atomicity.

## Verification evidence

`preflight_test.go` covers missing/unknown evidence, stale revisions, self-approval,
scope/deadline/hash checks and conservative policy gates. PostgreSQL
`preflight_integration_test.go` covers HTTP scope/visibility, same-revision conflicts,
sanitized responses, real source revocation, concurrent lock waits/readers, expiry
during audit, audit rollback and unchanged operation/UNSET/business-effect counts.
Stale/missing evidence uses explicit fault injection only in disposable schemas;
it does not fabricate a valid lifecycle transition or relax production constraints.

Targeted preflight tests passed, then one M1–M5 platform regression passed. Go vet
and API build passed. Web `preflight.test.tsx` tests projection/identity binding,
missing checks, rejection of READY, scope isolation, late/expired reads, error
clearing and presentation; full web typecheck/lint, 35 tests and build passed.
Initial SQL alias/fixture errors were corrected without reducing assertions.
No Android/domain regression or hosted CI was executed for this read-only milestone.

Focused Chrome → real Go → disposable PostgreSQL smoke passed: approved evidence
remains BLOCKED, expandable checks, 1440/768/390 layout without overflow or apply
action, source revocation blocks its check, caller revocation clears the protected
panel, and unchanged UNSET/operation/effect counts. A controlled 503 clears the
prior result; this is transport simulation, not a real database outage. The smoke
locator's Unicode separator was corrected before its passing rerun. Screenshots:
`.cache/platform-preflight/preflight-*.png` (local/ignored). Disposable resources
were removed. Source audit found no secrets or machine-specific paths.

Pilot limits: supervised bearer enrollment without MFA, no durable platform web
outbox, unverified physical/cross-browser/production-volume behavior, unknown device
queues/closure balances, no approved enforcement rollout. A passing M5 is not
activation approval or production readiness.
