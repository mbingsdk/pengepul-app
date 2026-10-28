# Decision Log

Use this file for concise product/architecture decisions with explicit status.
Accepted entries remain binding; proposed entries record reviewable defaults, not
implementation authorization. Larger decisions may move into dedicated ADR files
under `docs/adr/`.

## D-001 — Android-first field product
**Status:** Accepted

Primary operational client is native Android because field work requires reliable offline storage, device integration, Bluetooth/printer potential, and simple focused UX.

## D-002 — Go modular monolith
**Status:** Accepted

Backend starts as one deployable modular monolith. Microservices are deferred until a measured operational/team boundary requires them.

## D-003 — PostgreSQL system of record
**Status:** Accepted

Server financial, inventory, audit, and tenant data use PostgreSQL with explicit SQL.

## D-004 — Integer money and weight
**Status:** Accepted

Persist money as integer Rupiah and weight as integer grams. Floating point is not a source of truth.

## D-005 — Ledger-derived balances
**Status:** Accepted

Supplier/customer balances come from immutable ledger entries, not mutable balance columns.

## D-006 — Append-only inventory movements
**Status:** Accepted

Stock is explainable from movements. Corrections create movements rather than overwriting historical stock.

## D-007 — Finalized transactions are immutable
**Status:** Accepted

Final records use correction/reversal flows with audit history.

## D-008 — Offline-first weighing
**Status:** Accepted

Field weighing writes locally first and synchronizes idempotently.

## D-009 — Communication providers are optional side effects
**Status:** Accepted

WhatsApp/email/SMS/PDF delivery cannot determine transaction success. Use outbox/adapters.

## D-010 — Migration by opening position
**Status:** Accepted

Do not require users to recreate years of paper history. Capture opening balances/inventory at cutover, with optional import for cleaner historical data.

## D-011 — Simplicity over feature density
**Status:** Accepted

Field worker workflows optimize for minimum taps and cognitive load. Owner/admin workflows prioritize exceptions and decisions rather than decorative dashboards.

## Phase 1B.1 pilot proposals — 2026-10-08

The user's subsequent implementation instruction authorizes M1 using this contract.
D-012 through D-017 are accepted for the database/domain foundation. Pilot enrollment
duration and M2–M5 remain outside M1; no elevated credentials are issued. D-001
through D-011 and all Phase 1A contracts/migrations remain unchanged. Details and
milestone gates: [PHASE1_PURCHASE.md](PHASE1_PURCHASE.md).

## D-012 — One permanent purchase per finalized weighing session

**Status:** Accepted for M1 database/domain implementation; no M2?M5 authorization

Explicit create only, from one complete finalized session in the same business.
Enforce permanent uniqueness of `(business_id, weighing_session_id)`, including
canceled drafts; reopen the same ID. No automatic purchase on weighing finalization,
partial/combined-session purchases, or duplicate purchase as recovery. Initial
source must have positive net weight; later all-canceled corrections remain auditable.

## D-013 — Integer Rupiah per kilogram

**Status:** Accepted for M1 database/domain implementation; no M2?M5 authorization

Enter unit price as nonnegative whole Rupiah/kg and persist money/weight as BIGINT
Rupiah/grams, extending D-004. Use exact wide integer intermediates; reject an
unrepresentable persisted sum/result without wrapping, clamping or floating point.
Null means unpriced, not zero. Go/Kotlin must pass the same
[money and overflow vectors](PHASE1_PURCHASE_VECTORS.md).

## D-014 — Half-up once per price segment

**Status:** Accepted for M1 database/domain implementation; no M2?M5 authorization

Policy `IDR_PER_SEGMENT_HALF_UP_V1`: sum effective grams within each commodity/grade/
segment, multiply by integer Rupiah/kg, divide by 1000, round remainder >= 500 up.
Sum rounded line subtotals without another round; no package-level rounding.
Subtotal equals grand total in 1B.1. Segment splits are explicit audited decisions
because they can change rounding. An adjustment delta is new rounded total minus
previous rounded total, never a separately rounded weight difference.

## D-015 — Provisional prices cannot finalize a purchase

**Status:** Accepted for M1 database/domain implementation; no M2?M5 authorization

Provisional prices may be reviewed and displayed as estimates. Finalization/apply
requires complete source/assignments, all selected prices FINAL, and a matching
current review digest. Null prices block review; provisional prices block financial
finalization. Freeze immutable price/commercial versions; no later catalog repricing.

## D-016 — Zero price requires explicit confirmation

**Status:** Accepted for M1 database/domain implementation; no M2?M5 authorization

Zero is permitted only as an explicitly entered price with nonblank reason and
affirmative confirmation identifying the affected segment. Never default an empty
input to zero or preselect the confirmation. Persist the confirmation with its
price-version/actor audit reference; replay does not confirm a different price
version. Review shows zero-price lines. A fresh zero-price revision requires its
own confirmation; reusing the same immutable confirmed version does not.

## D-017 — Append-only commercial adjustments

**Status:** Accepted for M1 database/domain implementation; no M2?M5 authorization

Preserve original weighing entries, agreed price versions and BASE_FINAL purchase.
Late weighing/price corrections require an explicit reviewed replacement commercial
version and signed delta against the latest applied version. Zero delta still has
an audit/version; no duplicate application or future duplicate financial effect.
No automatic correction of balances, payments or prices. Payments/ledger/inventory
remain outside 1B.1; unrelated commercial reversal needs a later policy review.

## D-018 — Explicit elevated device enrollment for the pilot

**Status:** M1 storage and M2 operator enrollment implemented; pilot duration still requires explicit operator policy

Require verified operator enrollment/owner approval, current OWNER/ADMIN membership
and a separately issued, expiring, revocable purchase grant for a fresh device.
No grant backfill and no in-place FIELD_WORKER promotion. Existing weighing tokens
remain without financial capabilities even if their membership role later changes.
Role and device grant must both authorize the call; client claims never do. Use
existing bearer hashing/Keystore and additive grant/audit storage; no public grant
route or new identity infrastructure. Proposed grant maximum: 30 days, supervised
renewal. Identity evidence, operators and interval remain pilot sign-off items.

M2 therefore has no issuance default: `PURCHASE_PILOT_MAX_GRANT_HOURS` must be
explicitly configured (1–720), and every issue/renew command supplies `--expires-at`.
720 hours is a hard safety ceiling, not an automatically selected 30-day grant.
First grants require fresh devices; existing FIELD_WORKER memberships are rejected,
not promoted. All reads/replays/writes verify current membership, bearer revocation,
grant role/revocation and server-time expiry. Role changes revoke grants persistently.
No public role/grant endpoint or permanent admin token is introduced.

## D-019 — Complete cached source before local purchase operations

**Status:** Accepted M1 completeness invariant; Android cache workflow implemented in M3

A list summary or partial/mixed-revision cache never authorizes purchase creation,
review, finalization or adjustment apply. Publish complete validated snapshots
atomically; otherwise explain **Rincian timbangan belum tersimpan lengkap di HP ini**
and offer online download/retry. No empty draft, fabricated total or queued write
from incomplete source. A complete offline snapshot can still be stale: final
server acceptance revalidates revision/hash and authorization.

M3 uses a read-only complete-source manifest because existing purchase-version
membership cannot supply canceled entries or a source before purchase creation.
See [PURCHASE_API.md](PURCHASE_API.md) and [PURCHASE_ANDROID.md](PURCHASE_ANDROID.md).

## D-020 — Single purchase writer and supervised recovery limit

**Status:** Accepted M1 ownership invariant; supervised recovery implementation remains deferred

One writer device per purchase; other authorized devices read only. Keep weighing
ownership separate. Lost/compromised-device response verifies owner identity,
revokes access and reconciles receipts/pending data under operator supervision.
Do not clone credentials, rewrite operation identity, transfer ownership with SQL
or create another purchase for the same session. Existing purchases stay blocked
for writes when their writer is unavailable. Write-transfer/backup recovery needs
a separately reviewed protocol with old-writer fencing and audit, outside the
initial five milestones; communicate this limitation before enrollment.

## D-021 — Default-disabled supplier financial foundation

**Status:** Implemented for Phase 1B.2 M1; real activation remains unapproved.

Supplier payable and separately tracked available advance derive from immutable
BIGINT ledger entries. Stable source effects are unique independently of transport
retries. Zero commercial deltas retain effect receipts without zero ledger legs;
negative positions remain signed. Advance application consumes one identified
advance and reduces payable atomically, bounded by available advance and positive
payable; there is no automatic offset. No payment command/UI is exposed.

M2 now exposes separately authorized payment/advance records as defined by D-022;
M1 ledger invariants and disabled-by-default cutover are unchanged.

Applying migration 000007 leaves posting disabled. A business must explicitly
approve either complete historical purchase/version BACKFILL or audited OPENING
positions excluding that same history. A read-only reconciliation digest binds
the reviewed history/openings; activation and postings commit together under the
business lock. No policy mixing, automatic opening, timestamp-only cutover, or
historical posting on receipt replay. Real operator authorization, reconciliation,
backup and cutover execution require separate approval. Details and executable
boundaries: [SUPPLIER_LEDGER.md](SUPPLIER_LEDGER.md).

## D-022 — Explicit supplier finance grants and atomic record receipts

**Status:** Implemented for Phase 1B.2 M2; real cutover and pilot duration remain unapproved.

Purchase grants confer no supplier finance capabilities. Operator-only provisioning
issues a fresh bearer for an existing OWNER/ADMIN with independently selected
`finance.read`, `payment.record`, `advance.record`, `advance.apply` scopes. Explicit
expiry and an approved configured maximum are required; scope/expiry are immutable,
revocation is permanent, and role changes revoke grants. Reissue uses a new bearer.

Payment/advance/application commands require positive integer amounts and stable
source plus transport operation IDs. Business locking serializes purchase and
finance posting. Effects, ledger legs and immutable receipts commit atomically;
retries return the original receipt after fresh authorization. Signed credits remain
valid; advance application is bounded by one source's remainder and positive payable.
No `pay_all`, implicit netting, cutover activation, bank execution or Android finance
flow is introduced. Independent read grants permit supervised receipt reconciliation
after credential loss. Details: [SUPPLIER_FINANCE_API.md](SUPPLIER_FINANCE_API.md).

## D-023 — Default-disabled movement-derived inventory foundation

**Status:** Implemented for Phase 3 M1; real activation and unresolved stock policies remain disabled.

Inventory derives integer grams per tenant/commodity/grade from immutable movements.
Accepted purchase version IDs are stable sources: BASE_FINAL posts effective package
quantity once; WEIGHING posts replacement-minus-prior quantities; PRICE records an
audit source without stock. Original package snapshot categories, not price segment
totals, determine stock. Business locking and deferred posting keep purchase,
inventory and active supplier-ledger effects atomic, including overflow failure.

Explicit reviewed OPENING excludes all historical purchase versions. Backfill,
WEIGHING adjustments to excluded purchases and negative stock are blocked until their
physical reconciliation policies are approved. Opening and historical backfill cannot
double count. SORT_IN/SORT_OUT/SHRINKAGE are domain types only; no workflow or device
authority is granted. See [INVENTORY_FOUNDATION.md](INVENTORY_FOUNDATION.md).

## D-024 — Explicit mass-balanced inventory consumption

**Status:** Implemented for Phase 3 M3; real cutover and compensation remain unapproved.

Extending D-023, SORT consumes one commodity/grade into distinct same-commodity
outputs plus explicit nonnegative loss; input must equal outputs plus loss.
SHRINKAGE records positive standalone loss with actor/reason. Gross input must
exist before counting any same-grade return. Movements store net grade deltas while
immutable operations/receipts retain gross input, outputs and process loss, avoiding
double subtraction. Zero-net transformations still retain audit/receipt identity.

Fresh explicit `inventory.sort`/`inventory.shrinkage` grants authorize OWNER/ADMIN
writes; `inventory.read` and other module tokens gain no write authority. Business
locking, SQL invariants and unique tenant/source/operation keys make consumption,
audit and receipt atomic and replay-safe. Insufficient stock/overflow aborts all
effects. No financial ledger effects, automatic cutover or historical backfill.
Compensating corrections require a later reviewed policy; history cannot be edited.
Contract: [INVENTORY_OPERATIONS.md](INVENTORY_OPERATIONS.md).

## D-025 — Sales commercial preparation without business effects

**Status:** Implemented for Phase 4 M1; the finalization boundary is extended by D-026.

Customer UUIDs and append-only master revisions are separate from supplier identity.
Sale draft revisions bind one customer and explicit commodity/grade/price segments.
Reuse integer Rupiah/kg, integer grams and half-up once per segment (D-013/D-014);
zero price requires explicit segment confirmation/reason. Unpriced/empty drafts
cannot be reviewed; subtotal equals grand total with no assumed discount/tax/shipping.
Immutable review snapshots bind current customer details, revision, all segment
identities, quantities, dimensions, prices and zero-price evidence. Subsequent draft
or customer revisions invalidate review without erasing history.

M1 accepts no final sale. Future finalization must atomically commit immutable
commercial version, SALE_OUT, a separate customer-receivable ledger effect and
idempotent receipt; either posting failure rolls everything back. Neither supplier
finance nor inventory activation implicitly activates customer receivables. No
partial posting, automatic cutover, new public API or inherited device permission.
Contract and executable boundaries: [SALES_FOUNDATION.md](SALES_FOUNDATION.md).

## D-026 — Atomic internal sale and separate customer receivable

**Status:** Implemented for Phase 4 M2; no public Sales API or real activation tool.

One final sale requires the latest valid review by the current OWNER/ADMIN actor.
The sale ID is the stable posting source; the operation ID is a separate retry
identity. Immutable commercial snapshot, grouped SALE_OUT, customer-receivable
effect/entry and receipt commit together under the business lock. Either effect
failure rolls everything back. Zero sales keep effects/receipts without zero entries.
Final sales cannot be edited or re-finalized, including via a new operation ID.

Customer ledger activation is independent and default-disabled. Explicit OPENING
requires every existing customer/revision, reconciled nonnegative integer amount
(including explicit zero), reason, digest and OWNER approval. Historical credit,
late historical import and backfill remain blocked pending policy. Both inventory
and customer cutovers must precede finalization in committed transactions. Only
disposable fixture helpers activate customer cutover; no endpoint/executable exists.
Future partial payments require separately authorized append-only effects. Existing
supplier finance and inventory device permissions grant no Sales access.
Contract: [SALES_POSTING.md](SALES_POSTING.md).

## D-027 — Separate Sales access and bounded customer payments

**Status:** Implemented for Phase 4 M3.

Fresh OWNER/ADMIN Sales credentials carry independently selected `sales.read`,
`customer.write`, `sales.write`, `receivable.read` and `customer.payment` scopes.
Existing module grants confer no Sales permission. Write scopes include only their
own device receipts, without receivable balances; independent readers can reconcile
receipts after device loss. Namespace, operation, device, actor and payload stay
bound across retries. Expiry/revocation checks cover every operation and replay.

Customer payment records money already received. Require positive integer Rupiah
no greater than the locked positive outstanding; append one negative receivable
effect/entry atomically with audit and receipt. Do not create credit, refund or
offset. Payment requires only ACTIVE customer receivables; sales finalization still
requires both cutovers and the same actor as the latest valid review. The API wraps
the existing M2 Store transaction with authorization and receipts; no second posting
path or activation endpoint. Contract: [SALES_API.md](SALES_API.md).

## D-028 — Lifecycle history and unapproved enforcement gate

**Status:** Read-only history implemented for Phase 7 M3; enforcement recommendation
pending explicit approval, not a runtime authorization change.

Platform `platform.tenants.read` may read authentic lifecycle evidence per business
with tenant-bound cursors and immutable read audit. The M2 revision-1 UNSET database
gate remains intact. A future write capability, authenticated independent approval,
transition/posting ordering, UNSET rollout, Android offline hold/recovery and closure
rules must be approved together before any transitions or enforcement are shipped.
ACTIVE never grants module access or performs cutover; accepted receipts remain
recoverable only under current explicit authorization, without duplicating effects.
Detailed recommendations and approval checklist:
[PLATFORM_TENANT_LIFECYCLE.md](PLATFORM_TENANT_LIFECYCLE.md#m3-policy-gate-final-recommendation-awaiting-approval).

## D-029 ? Authenticated independent approval without lifecycle execution

**Status:** Implemented for Phase 7 M4; enforcement remains unapproved.

Stable verified platform principals receive separate short-lived
`platform.approvals.propose` / `platform.approvals.decide` grants. Different tokens
for the same person do not permit self-approval. Trusted enrollment references
record identity administration; only authenticated API decisions constitute
approval evidence. Proposal, terminal decision, operation receipt and audit are
immutable and atomic, with stable IDs, digest/revision binding and live-grant
checks under locks. Rejection, expiry and revocation never grant execution.

M4 leaves the UNSET baseline database gate intact. It adds no apply endpoint,
Android enforcement, auto-revoke, cutover or billing behavior. Browser intents and
tokens remain memory-only; uncertain outcomes require same-ID recovery before a
replacement is considered. See [PLATFORM_APPROVALS.md](PLATFORM_APPROVALS.md) for
contracts, provisioning trust boundary, tested guarantees and pilot limits.

## D-030 ? Read-only lifecycle readiness, no inferred execution permission

**Status:** Implemented for Phase 7 M5; activation policy remains unapproved.

Preflight reuses M4 approval scopes and actor visibility, verifies immutable hashes,
revision, independent identity and current source authority, and audits one
repeatable-read observation. Source-grant share locks fence concurrent revocation;
serialization/audit failures release no partial report. Proposers cannot learn
other principals' proposal existence through conflict counts or booleans.

No tenant financial/module data is queried. Unverified policy, queues, rollout and
closure obligations remain UNKNOWN; execution is always BLOCKED. A preflight is
not a reservation, grant or transferable approval. Future apply/posting ordering
and safe rollback must be reviewed together; never roll an enforced tenant back
to a server that ignores lifecycle. Contract and pending decisions:
[PLATFORM_LIFECYCLE_PREFLIGHT.md](PLATFORM_LIFECYCLE_PREFLIGHT.md).

## D-031 ? Explicit lifetime trial, independent from operational permission

**Status:** Implemented for Phase 7 M6 pilot.

One explicit STARTED event per business, permanently unique even after expiry.
The operator chooses integer duration 1?90 days without a default; each day is
exactly 24 hours from PostgreSQL acceptance time. Status is derived from server
time and immutable period, not a mutable status or renewal job. The cap is a pilot
input policy, not a commercial plan. Corrections/extensions require separate review.

Fresh `platform.trials.start` grants use the registered-person identity and a
distinct bearer/table; M1 directory grants can read trial metadata but cannot start
trials. Original IDs/content/grant bind replay and immutable receipts; renewed
same-person authority supports GET recovery only. Revoking the issuer grant does
not invalidate an accepted period. No trial outcome changes UNSET, module grants,
cutovers, subscription, billing or usage. Contract: [PLATFORM_TRIALS.md](PLATFORM_TRIALS.md).

## D-032 - Versioned draft catalog and explicit entitlement quantities

**Status:** Implemented for Phase 7 M7; publication policy remains unapproved.

Global plan identities have immutable codes and append-only commercial versions.
Create/edit uses expected revision, operation-bound receipts, audit and independent
`platform.plans.read` / `platform.plans.write` grants. Price is nullable BIGINT IDR;
new browser transport uses canonical decimal strings for money/quantities and
versions. Null price/period is unspecified, never an assumed free/monthly offer.

Feature boolean availability is independent of user/device/usage limits. Quantity
mode distinguishes UNSPECIFIED, CAPPED (including zero) and explicit UNLIMITED.
No catalog identifier grants tenant permissions or starts counters. Database gate
permits only DRAFT despite PUBLISHED/ARCHIVED vocabulary. No seeded names, prices,
production limits, subscription or enforcement. M8 must pin a reviewed published
version and preserve historical prices/entitlements. Contract and pending decisions:
[PLATFORM_PLANS.md](PLATFORM_PLANS.md).

## D-033 - Exact offer publication by two authenticated independent people

**Status:** Implemented for Phase 7 M8 pilot, policy M8_V1.

Immutable proposal and publication bind exact plan/version/snapshot digest.
Separate propose/approve grants use verified principals; lifecycle approvals and
two tokens belonging to one person do not suffice. Both grants and the proposal
deadline must remain valid through acceptance. Both actors explicitly consent to
zero IDR. Price/period must be specified, DAYS 1–3660 or MONTHS 1–120, user/device
limits specified, at least one configured feature and all listed capacities
specified. Bounds validate safe input and invent no commercial offer or default.
Existing draft rows/receipts are never updated; PUBLISHED is a projection backed by
immutable evidence. New drafts do not replace old offers. Accepted publication
survives issuer revocation; withdrawal/archive needs a separate reviewed operation.

## D-034 - One initial pinned subscription, operational enforcement OFF

**Status:** Implemented for Phase 7 M8 pilot.

One lifetime assignment per tenant, separately authorized, pins publication and
exact `(plan_id, version, snapshot_digest)`. PostgreSQL acceptance supplies start;
end is exclusive. DAYS is exact 24-hour UTC time; MONTHS is UTC calendar arithmetic
clamping the original day once into the target month. Operation/evidence/audit and
receipt are atomic, immutable and idempotent; renewed same-principal/same-scope
authority can recover the original receipt without changing old request identity.
ACTIVE/EXPIRED describes the server interval only. No renewal, plan change,
cancel, billing, usage enforcement, Android access, cutover or trial/lifecycle
change follows. Contracts and pilot recovery limits:
[PLATFORM_SUBSCRIPTIONS.md](PLATFORM_SUBSCRIPTIONS.md).

## D-035 - Explicit immutable SaaS invoice and manually attested payments

**Status:** Implemented for Phase 7 M9 pilot.

Exactly one initial invoice per assignment pins its published version/price and
original interval; it never bills the latest draft or creates renewal. Technical
UUID reference is globally unique and explicitly not tax-invoice numbering.
Separate read/issue/payment grants use verified people and current authority.

Accepted payments are positive integer IDR, append-only and server-timestamped,
with explicit received confirmation, method, reason and namespaced external proof.
One proof key is unique platform-wide (trimmed, case-insensitive), so split proof
allocation is unsupported and new operation IDs cannot duplicate the same proof.
No bank verification is claimed. Paid/remainder/status derive from immutable
effects with checked arithmetic; invoice locks and PostgreSQL guards reject
overpayment. Zero invoices are settled without synthetic payments. Receipt/replay
is effect evidence, never current balance. No refunds/corrections, automatic tax,
auto-charge, renewal, gateway or operational enforcement. Details and reconciliation
limits: [PLATFORM_BILLING.md](PLATFORM_BILLING.md).

## D-036 - Read-only configured entitlement, no inferred operational permission

**Status:** Implemented for Phase 7 M10 pilot; enforcement remains OFF.

Resolve only M8's exact published version/hash/period in one repeatable-read SaaS
snapshot. RESOLVED means verified configuration, including after expiry, never
permission to operate. Trial, subscription, invoice and accepted payment facts stay
separate; active trial, ACTIVE subscription or PAID invoice confers no module access.
No fallback to a latest draft or default offer. Uncertain state/limit is UNKNOWN.
Without approved real counters, used/remaining/exceeded are null and labeled
“Belum diukur”, never zero usage. Explicit configured CAPPED zero and UNLIMITED
remain distinct. Separate `platform.entitlements.read` authorizes narrow platform
SaaS summaries only, with current authority and immutable read audit.

Append-only payment correction, renewal, plan change, trial expiry behavior,
entitlement enforcement and supervised offline recovery need separate reviewed
policies/grants. No read preview approves those actions. Contracts and acceptance:
[PLATFORM_ENTITLEMENTS.md](PLATFORM_ENTITLEMENTS.md), [SAAS_ACCEPTANCE.md](SAAS_ACCEPTANCE.md).
