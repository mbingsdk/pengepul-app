# Phase 1B.1 proposal: purchase pricing and lifecycle

**Status: M1 foundation, M2 Go API/operator enrollment, M3 Android Room/outbox
and M4 purchase UI implemented.** Phase 1A contracts remain unchanged.
The following sections are the full slice contract. M5 verification evidence is in
[PURCHASE_ACCEPTANCE.md](PURCHASE_ACCEPTANCE.md). See [PURCHASE_ANDROID.md](PURCHASE_ANDROID.md) for M3/M4 and
[PURCHASE_API.md](PURCHASE_API.md) for the implemented wire
contract, operator commands and verification. Open pilot decisions are in section 14.

M1 adds migrations 000004/000005, pure Go purchase lifecycle/source/price/review
rules, Kotlin money/source/review rules and a shared executable golden fixture.
M2 adds migration 000006, authorized purchase routes, operation/audit storage and
operator-only expiring grants. M3 adds Room 2→3, repository and purchase sync.
M4 adds purchase UI; no external financial effects are implemented.

Phase 1B.2 M1 subsequently adds a [supplier ledger foundation](SUPPLIER_LEDGER.md)
without changing this wire/domain contract. Posting remains disabled until a
separately approved cutover; after activation, accepted commercial versions and
their financial effects commit atomically. Existing history is never auto-posted.

## 1. Scope and existing boundaries

The proposed slice turns an explicitly selected, finalized weighing session into
an auditable commercial purchase: source snapshot, price segments, provisional
pricing, reviewed final prices, totals, finalization and explicit adjustments.
It prepares stable references for future payments and ledger entries. It does
not record payments, advances, payable balances, inventory, sales, billing,
notifications, PDFs or hardware operations. No automatic purchase is created
when weighing finishes, when a screen opens, or when sync receives a session.

This extends [DOMAIN_MODEL.md](DOMAIN_MODEL.md), [PRD.md](PRD.md),
[OFFLINE_SYNC.md](OFFLINE_SYNC.md) and [API_GUIDELINES.md](API_GUIDELINES.md).
The broader roadmap's purchase/ledger/payment phase is split here: **1B.1 means
purchase only**, not approval to implement the remaining financial workflow.
No Phase 1A decision in [DECISIONS.md](DECISIONS.md) is replaced. D-012–D-017
now record the accepted M1 policies; pilot enrollment duration remains unresolved.
The shared
[golden vectors](PHASE1_PURCHASE_VECTORS.md) make arithmetic and canonical bytes
reviewable before Go/Kotlin implementation. Section 14 retains the open risks.

### Phase 1A implementation reviewed

| Existing implementation | Consequence for purchase design |
| --- | --- |
| `backend/migrations/000002_weighing.up.sql` and `000003_weighing_insert_guards.up.sql` | Originals and corrections are immutable; business-scoped foreign keys enforce ownership and grade/commodity relationships. Keep these migrations unchanged. |
| `backend/internal/weighing/service.go` | Finalized sessions still accept append-only corrections and increment revision. Therefore `FINALIZED` alone cannot identify an unchanging purchase source. |
| `backend/queries/weighing.sql` | Mutations lock the business row; corrections are ordered by session revision. Reuse that lock order for cross-aggregate consistency. |
| `weighing_operations` and `/v1/weighing/operations` | Receipts deduplicate accepted mutations, but the DTO and route are weighing-specific. Do not send new purchase commands through old clients' envelopes. |
| Android `WeighingRepository`, Room schema 2 | Local domain changes and outbox payloads commit atomically; totals use effective corrections. Preserve all existing tables, triggers and unsent operations. |
| Android `SyncEngine`, `Protocol.kt`, `WeighingWork` | Ordered weighing uploads, protected pending catalog data, explicit conflicts. Catalog is downloaded; sessions are not currently imported to another device. |
| `weighing.Scope`, device provisioning and bootstrap | Business/user/device identity exists, but bootstrap does not return role/capabilities. Provisioning a new business currently creates a FIELD_WORKER. Authentication is not purchase authorization. |

Implementation remains Go modular monolith, PostgreSQL with pgx/sqlc, Kotlin
domain/repository/ViewModel layers, Room and WorkManager. No new infrastructure
or framework is needed. Admin-web remains the platform shell.

## 2. Explicit creation and source ownership

An authorized owner/admin selects **Buat pembelian** from a finalized session or
from a list of completed weighings. Confirmation creates a DRAFT purchase, not a
payable. Weighing finalization retains its current behavior for every client.

Proposed cardinality: **one purchase aggregate per business/session for its entire
lifetime**, enforced by `UNIQUE (business_id, weighing_session_id)`. It covers all
active effective entries in that session. No partial purchases, combined sessions,
split suppliers or second purchase after finalization/reversal in 1B.1. A canceled
draft can explicitly reopen under the same purchase ID. A concurrent create using
a different ID returns the existing purchase reference as a conflict; it never
silently attaches one device's queued edits to another device's purchase.

Creation requires the session to be FINALIZED at the client's expected revision,
with at least one active entry. Supplier/business are derived from that session,
not selected again. Price context may be prepared locally after local weighing
finalization; server acceptance waits until that weighing revision is accepted.
Canceled source entries are retained in the source manifest but excluded from
pricing and active package count. A net-zero package remains auditable; an initial
purchase requires positive total net grams. The all-canceled/zero-total case goes
to examination, not an invented purchase value.

The purchase records an immutable source version: session ID and revision,
supplier ID and name snapshot, original entry IDs and sequences, and the latest
effective correction ID (nullable) for each entry at that revision. Copy effective
commodity/grade/preset IDs, names, gross/tare/net grams and ACTIVE/CANCELED status.
Read all of these from one consistent transaction, not separate changing reads.
The client supplies a source-version UUID for create/refresh so Room and server
can use the same identity offline; the server constructs and verifies its content.
Reuse an existing purchase/source-revision version for a price-only adjustment.
Historical source version R resolves corrections with revision <= R; never
reconstruct a historical purchase using today's latest correction unconditionally.

On import/finalization the server resolves the referenced version and verifies
the client's canonical source hash. Hash schema `weighing-source-v1`: UTF-8 JSON
array ordered by sequence; fixed tuple order `[entry_id, correction_id_or_null,
sequence, commodity_id, grade_id, preset_id_or_null, gross_grams, tare_grams,
net_grams, status]`; UUIDs lowercase, integer decimal tokens, no whitespace.
The outer object contains only `version`, `business_id`, `session_id`,
`session_revision`, `supplier_id`, `entries`, in that order. SHA-256 is a comparison
aid; scoped relational validation and revision checks remain authoritative.
Catalog display names are separately snapshotted by the server at acceptance,
not part of this weighing hash. A rename never recalculates a purchase price.

The weighing device and purchasing device can differ. The initial purchase has a
single owning device for writes, even when several owners/admins have read access.
The original weighing device alone continues to write its weighing corrections.
For another owner device to work offline, it first downloads a complete source
snapshot online into a separate read-only Room cache. Importing it must not grant
weighing write ownership or overwrite the field device's pending data. Session
list/detail APIs already exist; the Android import/cache flow is new proposed work.

### Complete source cache is a prerequisite

A session list row, totals summary or partial page is never a purchase source.
Cache identity is business + session + source revision; completeness requires the
entire original-entry and effective-correction manifest, including canceled entries,
matching counts, references and canonical source hash. The initial import uses
the existing complete session response from one consistent snapshot. Validate and
publish it atomically in Room; a download in progress is staging data, not usable
purchase data. Any future pagination must bind every page to that same revision.

| Device condition | Visible behavior and allowed action |
| --- | --- |
| No complete local snapshot, offline | Show **Rincian timbangan belum tersimpan lengkap di HP ini. Sambungkan internet untuk mengunduh.** Keep supplier/session summary only, without a calculated purchase total. Disable **Buat pembelian**, review, finalize and adjustment apply. Weighing remains usable. |
| No complete snapshot, online | Offer **Unduh rincian timbangan**. Show progress and **Menyiapkan rincian**; enable purchase work only after validation and atomic cache publication. Do not create an empty draft while waiting. |
| Interrupted download, missing entries, mixed revision or hash mismatch | Show **Rincian belum lengkap. Coba unduh lagi.** Retain staging for safe retry or restart; never combine it with another revision or treat missing entries as zero. No purchase/outbox mutation is created. |
| Existing purchase but cache lost/incomplete | Keep previously accepted totals labeled **Ringkasan terakhir**, read-only; preserve local proposals/outbox. Block new source-dependent commands until the exact referenced snapshot is restored and validated. Do not reconstruct it from totals. |
| Complete cached snapshot, offline | Allow local purchase work against that revision with **Belum terkirim**. Completeness does not prove freshness; the server still rejects a stale source. A known newer source shows **Timbangan berubah** and requires complete refresh before finalization. |

Both repository/domain guards and server validation enforce completeness; disabling
a button alone is insufficient. The server constructs the entire scoped source
itself and verifies the expected revision/hash; client `complete=true` is no proof.
Already queued operations retain immutable source references and data, and are never
rewritten from a partial cache. An owning weighing device may use its complete local
finalized snapshot while waiting for its declared weighing-operation receipts.

## 3. Proposed relational model

All rows below include `business_id`. IDs created on clients are UUIDs; revisions
are positive BIGINT. Every relationship includes the business key. Monetary
columns use BIGINT Rupiah, weights use BIGINT grams, server timestamps use
TIMESTAMPTZ. Store device capture time separately from server acceptance time.

| Proposed table | Main fields and purpose |
| --- | --- |
| `purchases` | `(business_id,id)` PK; unique source session; supplier FK; owning device and creator FKs; lifecycle state; aggregate revision; active source version ID; reviewed revision/hash; finalized version ID/time; notes. No `current_debt`, `paid_amount` or mutable balance. |
| `purchase_source_versions` | `(business_id,id)` PK; purchase/session IDs, source revision/hash and hash version; supplier name snapshot; creator/device/time. Append-only. Unique purchase + source revision. |
| `purchase_source_entries` | Source version + original entry PK; sequence, effective correction ID, ACTIVE/CANCELED, category/container IDs and names, integer gross/tare/net snapshots. Composite FKs establish entry and correction belong to the source session and business. |
| `purchase_price_segments` | Stable UUID, purchase ID, commodity/grade IDs, display order and optional label identifying one negotiated price segment. No global category enum. Retire draft segments with audit, never erase used IDs. |
| `purchase_price_versions` | Append-only segment version, PROVISIONAL/FINAL status, nullable unit price while unpriced, reason, actor/device/time, predecessor version ID. A price revision creates a new row; even a FINAL price version is never overwritten. |
| `purchase_entry_assignments` | Current draft mapping `(business_id,purchase_id,entry_id)` to source version and segment; one whole active entry per segment. Changes append an audit event; final versions freeze their own membership. |
| `purchase_versions` | Immutable commercial snapshot: purchase/version ID, BASE_FINAL or ADJUSTMENT, source version, prior commercial version ID, rounding policy version, subtotal/grand total, actor/device/effective/accepted times. The initial version is inserted only by explicit finalize. |
| `purchase_version_lines` | Commercial version + stable segment ID PK; category/name snapshots, selected immutable price version, unit price, package count, net grams, exact numerator remainder and rounded subtotal. |
| `purchase_version_entries` | Commercial version + original entry PK; line segment, source entry snapshot reference. Frozen membership proves every effective active entry was priced exactly once. |
| `purchase_adjustments` | UUID, purchase/base commercial version, expected aggregate revision, proposed source version, reason/type, DRAFT/REVIEW/APPLIED/CANCELED, resulting commercial version and signed delta on apply. No editing APPLIED records. |
| `purchase_adjustment_lines` / `purchase_adjustment_assignments` | Draft replacement price selections and complete entry assignments, analogous to purchase draft lines; application freezes a new commercial version. Required even for an unchanged price or zero delta. |
| `purchase_operations` | `(business_id,operation_id)` PK; device, canonical request hash, immutable receipt, accepted timestamp. Separate namespace from existing weighing receipts; includes command kind and purchase ID in the hash. |
| `purchase_audit_events` | Append-only `(business_id,id)`; purchase/revision, command, safe before/after references, reason, actor, device, occurred/accepted times. Unique purchase revision. No credentials in audit payloads. |
| `purchase_device_grants` | Proposed additive pilot authorization row keyed by business/device, bound to the same user as `weighing_devices`; issued role OWNER/ADMIN, expiry, revocation, operator and approval references. No grants are backfilled for existing devices. See section 10. |

`purchases.revision` serializes accepted commands, including adjustment changes;
it is not a financial balance. Immutable commercial versions are the source of
truth for values. A latest-version pointer is a rebuildable index, guarded against
arbitrary updates; original finalized values are never rewritten. Initial scope
allows at most one open adjustment per purchase. Finalized header fields and
BASE_FINAL snapshot remain immutable while later audit/version rows accumulate.

### M1 physical implementation boundary

Migrations 000004/000005 create nine tables: `purchases`, source versions/entries,
price segments/versions, commercial versions/lines/entries, and device grant storage.
Applied adjustments are immutable `purchase_versions` rows with a unique adjustment
ID, predecessor, reason/type and signed delta. M1 implements their draft/review/apply
rules in the Go domain; persisted adjustment drafts/assignments and operation/audit
delivery storage were deferred to M2. They are now implemented by migration 000006
and the service documented in PURCHASE_API.md; M1 migrations remain unchanged.

Deferred PostgreSQL triggers validate complete source manifests against effective
weighing corrections, exact sums, final prices, canonical hashes, version chains
and header pointers at commit. Snapshot parents and children must be inserted in
one transaction: server-assigned `sealed_transaction` prevents appending children
after commit, in addition to rejecting UPDATE/DELETE. Version uniqueness prevents
duplicate base finalization, adjustment IDs and predecessor forks. One commercial
version is accepted per transaction. Money uses BIGINT; NUMERIC is an exact
intermediate only. Rollback of 000005 then 000004 preserves all Phase 1A tables/data.

Use typed normalized columns, not a JSON financial entity store. Receipt/audit
JSON may carry versioned metadata; it must not be the only copy of price, weight,
membership or amount. Further backend migrations must remain additive after M1.
Room would migrate 2→3 additively with corresponding tables, a read-only imported
source cache, purchase capabilities cache and a dedicated purchase outbox.

## 4. Grouping and historical prices

A line's key is **commodity ID + grade ID + price segment ID**, not category name,
time-of-day or unit price alone. Same category and same numeric price in two
separate agreements remain separate segments; no automatic merging on sync.
Initially assign one segment per commodity/grade. The owner can explicitly split
selected package numbers into another segment. Every active source entry belongs
to exactly one segment, and its category must match that segment. No fractional
package allocation in 1B.1. Missing or duplicate assignments block review/finalize.

A new price for subsequent packages creates a new segment and an explicit entry
selection. It does not rewrite weighing entries or automatically reprice all
earlier packages. Price suggestions from a future default/market history module
are copied as PROVISIONAL only on user action; future changes to that source never
affect copied values. 1B.1 needs transaction price history, not a market-price engine.

Unpriced is `unit_price_rupiah_per_kg = null`, never zero. A known tentative quote
is PROVISIONAL; **Tetapkan harga** records a FINAL price version. Zero is an
explicit entered price requiring a reason/confirmation, not a substitute for
missing input. The confirmation is affirmative, not preselected, and bound to the
specific immutable price version/segment and actor in audit. Each new zero-price
version requires its own reason/confirmation. A new price version after review
returns the draft to DRAFT.
A final *price version* before purchase finalization is immutable but can be
superseded explicitly; a finalized *purchase* can change economically only through
an applied adjustment. The broader domain's OFFERED/AGREED/ADJUSTED concepts do
not require extra price states in this first slice.

## 5. Integer calculations, rounding and totals

Proposed policy identifier: `IDR_PER_SEGMENT_HALF_UP_V1`.
Prices are whole Rupiah per kilogram; no floating point or fractional Rupiah input.
For each segment sum effective net grams before multiplying:

```text
W = sum(net_weight_grams of assigned active entries)
P = unit_price_rupiah_per_kg
N = W * P                        # exact wide integer intermediate
q = N div 1000
r = N mod 1000                   # 0..999; audit remainder, not fractional money
line_subtotal_rupiah = q + (1 if r >= 500 else 0)
purchase_subtotal_rupiah = sum(line_subtotal_rupiah)
grand_total_rupiah = purchase_subtotal_rupiah
```

There are no taxes, transport fees, discounts, deductions, payments or advance
offsets in this slice, so subtotal and grand total are equal. Never call this
amount a supplier balance or remaining payable. Zero prices/zero net lines can
produce zero; show them for review rather than quietly dropping them.

Round **once per segment**, never per package and never again at grand total.
The selected segment membership is therefore commercially significant: splitting
segments can change rounding by a Rupiah and must be an explicit audited action.
An incomplete purchase returns `grand_total_rupiah: null`, `unpriced_line_count`
and a labeled `priced_subtotal_rupiah`; it must not present the known subtotal as
a complete total. A fully priced provisional draft has an estimated grand total
with **Harga belum final**. Finalization requires all active segments FINAL.

| Case | Exact calculation | Result |
| --- | --- | --- |
| 51,400 g gross, 2,200 g tare; Rp 8,000/kg | 49,200 × 8,000 / 1000 | Rp 393,600 |
| Two packages of 1 g at Rp 500/kg, same segment | 2 × 500 / 1000 | Rp 1, not Rp 2 |
| 1 g at Rp 499 / 500 / 501 per kg | 0.499 / 0.500 / 0.501 Rupiah | Rp 0 / 1 / 1 |
| 100,001 g at Rp 8,000/kg; another segment 49,200 g at Rp 8,500/kg | 800,008 + 418,200 | Rp 1,218,208 |
| Correction from 100 g to 200 g at Rp 6/kg | old rounded 1; new rounded 1 | delta Rp 0, not round(100 × 6 / 1000) = Rp 1 |

Use Go `math/big.Int` and Kotlin/JVM `BigInteger` for intermediates; do not reject
a representable result just because W×P overflows int64. PostgreSQL validation
may use exact scale-zero NUMERIC intermediates, with persisted monetary values
remaining BIGINT. Require each weight sum, rounded line, grand total and signed
delta to fit signed int64; reject overflow with a safe validation error and roll
back the operation. Unit price and ordinary totals are nonnegative. Never clamp,
wrap, convert through Double/Float, or use floating SQL `round`.

JSON weights, prices and amounts remain integer tokens under the existing API
convention, parsed directly to Go int64/Kotlin Long. Any future JavaScript client
must use lossless integer parsing/BigInt (including receipt/error details); native
`JSON.parse`/Number is not safe for the full range. No web purchase UI is included.
Canonical request hashes use integer decimal tokens, never formatted currency.

## 6. Lifecycle and review guarantees

Domain lifecycle, price state, source freshness and sync state are separate axes.
`FINALIZED + PENDING` means a local finalization awaiting server acceptance; it
does not authorize an external financial effect. A conflict does not revert or
erase a local final snapshot.

```mermaid
stateDiagram-v2
    [*] --> DRAFT: explicit create from finalized weighing
    DRAFT --> REVIEW: validate source, assignments and prices
    REVIEW --> DRAFT: revise price, assignment, or source
    REVIEW --> FINALIZED: explicit confirm / all prices final
    DRAFT --> CANCELED: explicit cancel with reason
    REVIEW --> CANCELED: explicit cancel with reason
    CANCELED --> DRAFT: explicit reopen same purchase ID
    FINALIZED --> FINALIZED: apply separate immutable adjustment
```

| Operation | Preconditions and result |
| --- | --- |
| Create | No purchase for source; source finalized/current/positive net; authorized actor. DRAFT revision 1 and source snapshot; zero financial effects. |
| Assign segment / price | DRAFT or REVIEW, expected purchase revision and owning device; new history. REVIEW becomes DRAFT. |
| Refresh source | Explicit diff acceptance in DRAFT/REVIEW; source revision current. Preserve only still-valid assignments; category changes require reassignment. Review is invalidated. |
| Review | Complete assignments and known prices, at least one active entry; source current. Provisional prices allowed for inspection, but cannot finalize. Store source version plus review digest. |
| Finalize | REVIEW, all prices FINAL, expected purchase/source revisions and review digest match, fresh authorization. Freeze BASE_FINAL version, receipt and audit in one transaction. |
| Cancel / reopen draft | No final version; reason required; retain source, price history, receipts and ID. Reopen requires source refresh if changed. |
| Apply adjustment | Purchase finalized; adjustment REVIEW; expected purchase/base commercial/source revisions match; all replacement prices FINAL. Append new version and signed delta; preserve BASE_FINAL. |

Review digest `purchase-review-v1` covers tenant/purchase/reviewed revision, source
hash, sorted segments and assigned entry IDs, category IDs, immutable price version
IDs, price status/rate, integer weights/totals and rounding policy. Adjustment review
also binds adjustment ID and base commercial version. Exact key/tuple ordering,
normalization and expected SHA-256 values are in
[PHASE1_PURCHASE_VECTORS.md](PHASE1_PURCHASE_VECTORS.md); both languages must match.
Server recalculates it. Finalize sends the digest returned by review, not a client
editable total. Any intervening purchase edit or source revision invalidates it.
Offline review computes the same canonical digest in the Kotlin domain layer and
queues review before finalize, using their predicted contiguous purchase revisions.
The worker verifies the accepted review receipt matches that local digest before
sending finalize; disagreement becomes examination, never a rewritten queued total.
No network receipt is needed to complete the local review/finalize interaction.
The reviewed purchase revision is the post-review revision returned in the receipt;
finalize uses that revision as its `base_revision`, avoiding a self-invalidating
review transition. Source names remain those of the selected source version.
Identical successful finalize replay returns the original receipt even when later
weighing corrections exist; check receipts before checking current source state.

## 7. Late weighing corrections and purchase adjustments

Weighing corrections remain usable offline and must not fail merely because a
purchase exists. They never mutate original entries, final price versions, purchase
snapshots or balances. Source freshness compares the latest session revision with
the draft's active source version before finalization, or the latest **applied**
commercial version's source revision after finalization. Reviewing an unapplied
adjustment does not clear this condition. A difference is **Timbangan berubah —
periksa pembelian**, even if the total change is zero.
This durable condition can be queried after a crash; no notification is required.

Before purchase finalization: block final acceptance of stale source, show the
entry/category/weight diff, require explicit **Perbarui dari timbangan**, then
review again. Do not silently merge an owner's prices with newly regraded entries.

After finalization: show original purchase, current accepted adjustments and the
unreviewed source diff separately. An authorized actor explicitly creates an
adjustment with a reason, from the last accepted commercial version to a complete
replacement snapshot at the selected latest source revision. Unchanged categories
retain agreed price versions; changed categories require explicit segment/price
selection. Canceled entries disappear from effective payable quantity, never from
history. Reinstated entries re-enter only through explicit adjustment review.

Applying an adjustment records:

```text
delta_rupiah = replacement_grand_total - previous_effective_grand_total
effective_purchase_value = original_final_total + sum(applied_adjustment_deltas)
```

Do not price only the weight difference: full segment recomputation is needed for
rounding, cancellations, changed grades and price segments. Price-only corrections
use the same flow, may keep the same source revision, and require an explicit new
price version/reason. A zero-delta adjustment is still a recorded review/version,
but creates no future zero-value ledger posting. APPLIED adjustments cannot be
edited; correcting one creates another linked adjustment against the latest version.

An adjustment may reduce the replacement value to zero, including when all source
entries are canceled; the replacement then has an empty set of active priced lines
and a zero total. This is an audited weighing correction, not deletion. A commercial
reversal unrelated to a weighing/price correction is reserved for a later reviewed
policy together with payments/ledger; 1B.1 must not simulate it by zeroing an agreed
price or deleting a finalized purchase. BASE_FINAL remains immutable in all cases.

Concurrency rule: lock business, then purchase, in the same order as weighing
mutations. If the correction commits first, finalize/apply with the old source
revision conflicts. If finalize commits first, that purchase stays valid at its
recorded revision and the subsequent correction makes it need examination. Even
a correction captured earlier but received later uses this rule; client clocks
never decide which commercial value wins. Multiple corrections are reconciled
against the latest source as one reviewed replacement, with no duplicate deltas.

## 8. API contracts (implemented in M2)

Keep all existing `/v1/weighing/` routes, response shapes and client behavior.
Add purchase routes with separate typed command DTOs:

| Method / route | Contract |
| --- | --- |
| `GET /v1/purchases/capabilities` | Authenticated business/user/device, allowed actions, role-policy version and fetched time. UI hint only; server rechecks every write. |
| `GET /v1/purchases?after=<uuid>&limit=100` | Scoped UUID keyset pagination, maximum 100; summaries and source freshness, not supplier balances. |
| `GET /v1/purchases/{id}` | Current purchase metadata, source/commercial version references, review/sync-independent domain state and unreviewed source revision. |
| `GET /v1/purchases/{id}/versions/{version_id}` | Immutable source/price/totals summary; no implicit lookup of current prices. |
| `GET /v1/purchases/{id}/versions/{version_id}/entries?after_sequence=...&limit=200` | Stable version-scoped package membership; maximum 200. Draft/source cache downloads likewise pin one source-version ID across pages. |
| `POST /v1/purchases/operations` | One idempotent explicit domain command; receipt only after atomic acceptance. |

Envelope example (symbolic UUID values shown):

```json
{
  "operation_id": "<offline UUID>",
  "business_id": "<authorized business UUID>",
  "device_id": "<authorized device UUID>",
  "purchase_id": "<offline purchase UUID>",
  "base_revision": 0,
  "kind": "purchase.create",
  "occurred_at": "2026-10-08T03:00:00Z",
  "payload": {
    "weighing_session_id": "<session UUID>",
    "source_version_id": "<offline source-version UUID>",
    "expected_source_revision": 27,
    "source_hash_version": "weighing-source-v1",
    "source_hash": "<SHA-256 hex>",
    "depends_on_weighing_operation_id": "<operation producing source revision, or null>"
  }
}
```

| Kind | Required payload and scope |
| --- | --- |
| `purchase.create` | Source reference above. Offline-generated purchase UUID; base revision 0. |
| `purchase.segment.create` | Offline `segment_id`, commodity/grade IDs and label; no entry weight override. |
| `purchase.entries.assign` | `segment_id`, selected original `entry_ids`, expected source version; max 100 IDs per operation. |
| `purchase.price.set` | `segment_id`, offline `price_version_id`, PROVISIONAL/FINAL, nullable integer `unit_price_rupiah_per_kg`, predecessor price-version ID, reason (required for revisions/zero price), affirmative `zero_price_confirmed` when price is zero; audit binds confirmation to version and authenticated actor. |
| `purchase.source.refresh` | New source-version UUID, expected new source revision/hash; explicit acknowledgement of diff. Server copies source, does not accept client-rewritten weights. |
| `purchase.review` | Expected source version/revision; server validates and returns review digest and calculated totals. |
| `purchase.finalize` | Expected source revision, reviewed digest, `rounding_policy_version`, offline final `commercial_version_id`. |
| `purchase.cancel`, `purchase.reopen` | Nonblank reason; draft-only lifecycle rules. |
| `purchase.adjustment.create` | Offline adjustment ID, base commercial version, latest source reference/hash and source-version UUID (existing when unchanged), reason and WEIGHING/PRICE kind. Commercial reversal is outside 1B.1. |
| `purchase.adjustment.segment.create` | Adjustment ID, new segment UUID and commodity/grade IDs; permits a corrected category without editing original segment identity. |
| `purchase.adjustment.entries.assign`, `purchase.adjustment.price.set` | Adjustment ID and bounded mapping/price payload analogous to draft commands, revision-checked on the purchase aggregate. |
| `purchase.adjustment.review`, `purchase.adjustment.apply` | Adjustment ID, expected base commercial/source versions; apply also requires returned review digest and new commercial version UUID. |
| `purchase.adjustment.cancel` | Adjustment ID/reason; only an unapplied proposal. |

Accepted response HTTP 200: `operation_id`, `purchase_id`, `entity_id` (affected
segment/adjustment/purchase), new aggregate `revision`, lifecycle `state`,
`accepted_at`, `source_revision`, optional immutable `commercial_version_id`,
review digest and integer totals/delta when relevant. Identical replay returns
the stored response byte-equivalent at the JSON value level; latest details are
read separately. A receipt acknowledges one purchase revision, not source sync.

Errors retain the existing `error: {code, message, details?}` shape. Proposed codes:
401 UNAUTHORIZED; 403 FORBIDDEN/DEVICE_NOT_OWNER; scoped 404 NOT_FOUND; 409
STALE_REVISION, SOURCE_CHANGED, PURCHASE_ALREADY_EXISTS, OPERATION_REUSED or
DEPENDENCY_PENDING; 422 INVALID_STATE, PRICE_INCOMPLETE, ASSIGNMENT_INCOMPLETE,
AMOUNT_OVERFLOW, INVALID_AMOUNT, INVALID_SOURCE. Unknown fields/kinds and decimal
monetary tokens are rejected. These purchase-only codes do not alter Phase 1A errors.
Return safe current revisions/existing purchase ID only after tenant authorization.
`DEPENDENCY_PENDING` is retryable only for a known declared predecessor not yet
accepted; failed/conflicting predecessors put the purchase into examination.

Keep the 32 KiB request boundary; no 10,000-entry array in create/finalize. Server
copies source by revision/hash, and assignments use batches of up to 100 UUIDs.
Partial draft assignment is acceptable; finalization validates completeness over
all pages. Importing the existing Phase 1A full-session snapshot remains bounded
by its 10,000-entry limit; cache a complete snapshot atomically before enabling
offline purchase work. A future paged source download must pin one version across
pages, not interleave two session revisions.

## 9. Local-first creation and idempotent acceptance

Room remains the immediate source of truth. Every purchase command transaction
writes its domain/audit changes and immutable queued operation together. Double-tap
protection uses a stable operation ID plus a UI in-flight guard. Reopen and process
death must recover both. Finalizing offline freezes the local reviewed snapshot
and clearly shows **Pembelian final di HP — belum terkirim**, pending server checks.

Use a separate purchase outbox/worker; the current weighing outbox is a typed
`WeighingOperation` and its sync engine treats most 4xx as conflicts. Do not simply
reuse it for new purchase errors or change the behavior of queued Phase 1A payloads.
Room migration preserves old outbox ordering and operation IDs. Schedule weighing
and purchase delivery independently, with network constraints, recovery and backoff.

Purchase operations have their own contiguous revision chain. Creation/refresh and
adjustment source import depend on the weighing operation that produced the
referenced source revision: finalization or a later correction. The purchase worker
waits for that predecessor's receipt before sending; waiting only for an earlier
finalization is insufficient when a correction is still queued. An imported,
already accepted source needs no local dependency. A purchase conflict blocks that
purchase chain only, not weighing or another purchase. Missing source data is not
interpreted as zero weight. Future commands are never sent after an unresolved predecessor. 401/403
retain local work and request access review; timeout/408/429/5xx retry; stale source,
amount and semantic conflicts retain a visible examination state.

Server transaction order:

1. Authenticate device, authorize action/business and validate envelope bounds.
2. Lock business; find operation receipt in that scope. If identical, return it
   before examining latest purchase/source revisions. Different content is 409.
3. Lock purchase if it exists; check owning device, revision, source and lifecycle.
   For a new ID, permanent source-session uniqueness arbitrates concurrent creates.
4. Resolve effective source, validate assignments, calculate integer totals and
   persist command/version/audit changes. Never trust client totals as authoritative.
5. Insert immutable operation receipt and any future effect intent atomically;
   commit once. Lost response after commit is recovered by replay, not reapplication.

Use a semantic hash over typed normalized data: command kind, business/device,
purchase, base revision, source references and payload; equivalent assignment sets
are UUID-sorted and duplicate IDs rejected. Hash timestamps in canonical UTC.
Do not expire financial operation receipts independently of retained business data.
Entity/source/version unique constraints also prevent duplication with a fresh
operation ID; HTTP retries are not the only duplicate path.

No last-write-wins or automatic rebase. On conflict, preserve the rejected local
proposal and blocked dependent operations. An explicit recovery flow downloads the
authoritative scoped snapshot, shows the diff and creates new operations against
current revisions after user acceptance. Old queued payloads are marked superseded
with linkage, not edited/reused. If two devices created the same source purchase,
only its owning device continues writes in 1B.1. The pilot recovery boundary is
defined below; no automatic takeover is authorized.

### Single writer and supervised pilot recovery

One purchase has one immutable writer device for this pilot. Other authorized
devices may read; a second owner/admin is not another writer. Show **Pembelian ini
dikelola di HP lain** and provide an operator contact path, not a takeover button.
Weighing ownership is independent and remains governed by the unchanged Phase 1A
contract. Do not clone a token/device ID or overwrite ownership with direct SQL.

For a lost phone, reinstall, lost Keystore key or suspected credential leak:

1. Owner requests assistance; the operator verifies identity and business authority
   through the enrollment procedure, records the incident and affected device/IDs.
   Revoke the lost/compromised bearer and purchase grant promptly. Stop further
   purchase work on that device; preserve accessible Room/outbox data securely.
2. Compare accepted server receipts/versions with retained local operation IDs.
   A timeout is not evidence of failure: establish whether each operation committed
   before proposing any replacement. Never edit queued payloads or replay them with
   a replacement device identity. Missing unsynced data cannot be recovered from
   server totals; document what is unknown and do not invent a replacement purchase.
3. A newly provisioned device may download complete accepted snapshots read-only
   and create purchases for other eligible sessions. Existing purchases remain
   read-only/blocked if their writer is unavailable; permanent session uniqueness
   prevents a second purchase. Preserve accepted history and unresolved proposals.
4. Resuming writes to those existing purchases requires a separately reviewed,
   supervised recovery protocol: owner approval, operator audit, reconciliation of
   pending work, revocation/fencing of the old writer, atomic ownership/revision
   transition and tests rejecting old-device writes. That protocol is **not** part
   of the five implementation milestones below. Until approved, no transfer occurs.

Grant expiry on an intact device is different from device loss: after supervised
re-verification the operator may renew a grant for the same device/user/role with
audit, then deliver unchanged queued operations. Suspected compromise always uses
revocation, not renewal. Explain this limitation before enrolling a pilot; there is
no promise of backup restoration or recovery of work never synchronized.

## 10. Tenant isolation and authorization

Proposed capabilities: `purchase.read`, `purchase.create`, `purchase.price`,
`purchase.finalize`, `purchase.adjust`. OWNER and ADMIN have these; FIELD_WORKER
has none of these money capabilities and retains all existing weighing permissions.
No implicit access for PLATFORM_ADMIN. Field-worker financial delegation is outside
this pilot. Role alone is insufficient: a separately issued purchase device grant
is required for every purchase read/write, including capability discovery.

Backend must obtain current membership/role for each command, including retries.
The existing Scope lacks role, so add a purchase-specific authorization lookup
instead of assuming successful weighing authentication grants financial authority.
Cache capabilities for offline UX, keyed by business/user/device, but treat them as
advisory: revocation or role removal can reject queued purchase operations without
deleting local weighing records. Local finalization never overrides server denial.

Every query and FK includes business scope, including source correction, catalog,
segment, operation receipt, audit event and future posting reference. Supplier is
derived from the source and cannot change after creation. Historical inactive
catalog items remain valid references for a snapshot; do not demand today's active
status to reproduce an old agreed purchase. Current role/user/device validity is
still mandatory. Never trust client-supplied actor IDs or cross-tenant source IDs.

### Secure pilot enrollment proposal (not an available command)

Keep `provision-weighing` unchanged, including its FIELD_WORKER default. Its
existing-business path can issue a weighing token for an existing member; such a
token still receives **no** purchase grant. Do not add a role flag to public APIs,
trust bootstrap/client roles, seed an owner automatically, or elevate old tokens.

Proposed operator-only enrollment is a narrowly scoped Go command using the existing
database and cryptographic libraries, not a new auth service or framework:

1. An individually accountable deployment operator verifies the business and owner
   through a pre-established independent contact/in-person check, records a reason,
   approval reference and intended business/user/device/role. First OWNER enrollment
   requires verification of business control; ADMIN enrollment requires that verified
   owner's explicit delegation. A phone number supplied by the requester alone or
   a FIELD_WORKER bearer is not sufficient evidence. No self-service grant endpoint.
2. Provision a separate owner/admin user membership for the pilot, or verify an
   existing OWNER/ADMIN membership. Reject an existing FIELD_WORKER membership;
   never update it in place. Identity reuse/promotion is outside the pilot flow.
   Require explicit role selection; no default elevated role or unscoped grant.
3. In one transaction create a **fresh** device with a cryptographically random
   32-byte bearer, stored server-side only as SHA-256, and its purchase grant. Bind
   grant/business/user/device with composite FKs, record issued role, operator,
   approval, issuance and expiry. Proposed expiry is at most 30 days, with no
   automatic renewal. No first grant for a pre-existing weighing-only device and no
   migration backfill; supervised renewal only extends a previously approved grant.
   Serialize enrollment/grant revocation with purchase authorization using the
   business lock. Recheck and lock device, membership and grant rows inside each
   purchase write transaction so existing bearer revocation or membership updates
   cannot race the authorization check. Preserve the existing weighing revoke API.
4. Use a new exclusive private output file (POSIX 0600/private directory, verified
   owner-only Windows ACL), never stdout, shell arguments/history, logs, git or chat.
   Transfer it directly to the intended device through a supervised trusted channel;
   validate business/user/device on online enrollment before enabling capabilities.
   Store the bearer with the existing Keystore AES-GCM storage and exclude it from
   backup. Remove the temporary enrollment copy after verification. A failed output
   or enrollment is reconciled/revoked, never silently issued twice on retry.
5. Every purchase request requires a non-revoked authenticated device, matching
   business/user membership, current role equal to grant's issued OWNER/ADMIN role,
   and an unrevoked, unexpired grant. Check with server time, including receipt reads
   and replays. Expired/revoked grant or changed role returns 403 without changing
   purchase state; invalid/revoked bearer returns 401. Revocation/renewal records an
   append-only security audit without token/hash contents. Membership role changes
   revoke outstanding grants; later restoration requires supervised re-enrollment
   or renewal, never an automatic privilege restoration.

Only the enrollment operator has controlled DB access; ordinary API/Android users
cannot invoke this path or hold database credentials. All proposed grant mutations
and membership changes use audited operator tooling; no ad-hoc role UPDATE runbook.
M1 creates grant storage with an explicit expiry and no duration default. M2 adds
operator issuance/renewal/revocation with mandatory explicit expiry and configured
maximum duration. No grant is issued by a migration or API. See PURCHASE_API.md.

Capabilities return grant expiry/policy version for offline UX. Require first online
enrollment; stop new local purchase commands at known expiry/revocation and show
**Akses pembelian perlu diperbarui. Hubungi pengelola.** Preserve unsent work and
Phase 1A weighing. Offline cached authority cannot detect remote revocation or prove
server freshness: local finalization remains pending, never an external effect.
Pilot remote connections require HTTPS, a locked controlled device and supervised
operation. This does not relax SECURITY.md's production identity/TLS requirements
or claim to provide OTP, biometric re-entry or remote deletion of cached data.

## 11. Future payment, ledger and inventory boundary

1B.1 stores commercial values, **not a payable balance**. No payment button or
"Belum dibayar" balance appears until that domain exists. A finalized purchase
is an immutable input for later ledger integration, not evidence that money moved.

Future supplier ledger convention: positive amount increases what the business
owes the supplier. An accepted BASE_FINAL contributes +grand total; each applied
adjustment contributes its signed delta; payments reduce it; advances/offsets have
their own explicit operations. Balances are sums of ledger entries, never a mutable
purchase/supplier `current_debt`. Existing payments are never rewritten by a later
weight/price correction. A reduction greater than unpaid value may produce a
supplier credit/refund position, which needs its own later workflow; do not clamp
it to zero or issue a refund automatically.

Stable future uniqueness: `(business_id, source_type, source_id, effect_kind)` for
each financial effect, where source is the BASE_FINAL version or applied adjustment
ID, not transport operation ID. This blocks duplicate posting even if a different
operation is replayed. When ledger is added, prefer purchase/version + ledger rows
in one transaction in this monolith. External side effects use a transactional
outbox; delivery can repeat, consumers must deduplicate. Financial posting must
not depend on WhatsApp/email/PDF availability.

Before enabling ledger on existing 1B.1 data, choose an explicit cutover policy:
either import approved BASE_FINAL + all applied adjustment deltas using those stable
source keys, or use an audited opening position and exclude the same purchases
from backfill. Never both. Persist the cutover decision and reconcile totals before
activation. No posting worker/backfill runs in this task or automatically on upgrade.
Inventory would likewise use its own unique source/version effects; price-only
adjustments must not create stock movements. That mapping is deferred.

## 12. Required constraints and test plan

The identical Go/Kotlin contract suite must consume the fixed cases in
[PHASE1_PURCHASE_VECTORS.md](PHASE1_PURCHASE_VECTORS.md): exact canonical bytes,
SHA-256 digests, monetary outputs and overflow/error expectations. Neither language
may generate its own expected answers from its implementation. Review changes to
these fixtures as protocol/policy changes; do not regenerate them to make tests pass.

Database constraints are mandatory alongside domain validation. Enforce business
scoping, permanent session uniqueness, valid state/price enums, nonnegative weights
and prices, tare <= gross, net = gross - tare, positive revisions, required reasons,
one entry assignment per version and matching category/segment. FINAL price rows
require a price. Only FINAL price versions may occur in a commercial version.
Correction references must target the same original entry/session. Restrict deletes
on referenced historical data and reject UPDATE/DELETE on source snapshots, price
versions, commercial versions, applied adjustments, receipts and audit events.

Cross-row completeness/totals require deferred constraint triggers or one guarded
finalization path with a deferred validation trigger at commit: exact active entry
coverage, matching sums, final price selections, state/version consistency and
`delta = new total - prior total`. A row CHECK alone cannot enforce these. Mirror
the supported invariants in SQLite triggers/transactions, with repository checks
for cross-row totals. Do not disable immutable Phase 1A triggers for imports.

| Test area | Required cases before implementation is accepted |
| --- | --- |
| Arithmetic | Golden identical Go/Kotlin vectors above; 499/500/501 remainders; comma kg input; null versus zero price; no per-package rounding; intentional segment splits; intermediate overflow with representable result; int64 overflow rollback; negative delta and zero-delta correction. |
| Lifecycle/prices | Non-final source rejected; explicit create only; provisional review cannot finalize; missing assignment/price; final price supersession audit; stale review digest; cancel/reopen same ID; no destructive final edits; applied adjustment cannot be applied twice. |
| Source history | Snapshot before/after correction, cancel/reinstate, grade change, catalog rename/deactivate and preset changes; originals unchanged; positive initial net rule; all-canceled post-final adjustment to zero; price-only adjustment with unchanged source revision. |
| Tenant/auth | Valid but foreign UUID for every relationship; FIELD_WORKER denied money actions; OWNER/ADMIN rules; revoked device/removed role on reconnect; foreign receipt lookup; importing a source grants no weighing write permission. |
| Pilot enrollment/recovery | Legacy token denied after role promotion; existing-device grant rejected; role/grant mismatch; grant expiry and concurrent revocation; scoped OWNER/ADMIN approval; private output failure/retry; same-device supervised renewal; lost device stays blocked, no cloned identity or second purchase. |
| DB enforcement | Direct SQL bypass attempts for duplicate source/entry/segment, mismatched correction/grade/tenant, invalid weights/prices/totals, immutable snapshot writes and invalid final state; transaction rollback leaves no receipt or partial version. |
| Idempotency | Double tap; same payload replay; changed payload/same ID; same source/new purchase IDs; duplicate finalize and adjustment under fresh operation IDs; lost response after commit; concurrent workers/devices. |
| Races | Weighing correction before versus after finalize lock; correction during adjustment review/apply; stale price/assignment revisions; two adjustment proposals; failed predecessor does not block unrelated weighing. |
| Offline/Room | Migration from schema 2 with unsent weighing work; force-stop before/after Room commit and receipt acknowledgement; source cache missing/incomplete/mixed-revision import rejected; no draft/outbox on interrupted download; atomic validated publication; reconnect dependency order; preserve conflict and superseded proposal history. |
| Future integration contract | Replay/backfill produces one posting per stable financial source; base + deltas equals latest commercial value; later correction leaves payments intact; price-only change has no stock effect. Executable posting tests belong to the later ledger slice. |
| UX/regression | All Phase 1A tests/scenario remain; routine weighing still one input + save; purchase controls restricted by capability; offline provisional/final distinction; explicit source/price diff; large font/keyboard/outdoor contrast; no payment or false balance controls. |

Future implementation must pass `npm run verify:phase0` and
`npm run verify:phase1-weighing`, plus new purchase unit/integration/device tests.
Use fresh PostgreSQL migrations and an additive Room migration fixture, retaining
the existing weighing schema-drift and emulator checks. Manual purchase acceptance
should reuse the 23-package Phase 1A session, introduce two rates within one grade,
leave a provisional rate, verify the finalize block, finalize offline, lose one
response and retry, then apply a late weighing correction with a signed delta.

## 13. Android UX and implementation boundaries

Keep field weighing unchanged. Authorized owners/admins get **Buat pembelian** as
a separate explicit action after completed weighing; field workers get no pricing
or accounting controls. The purchase workspace shows supplier, source count/net
weight, source status and structured commodity → grade → segment rows.

Each segment shows package selection, net kg, **Harga per kg**, and subtotal using
`MoneyText`, `WeightText`, `LameTextField` and existing semantic tokens. Select
packages by number/range with count and category checks rather than typing their
weights again. **Harga sementara**, **Harga final**, **Belum diisi**, and
**Timbangan berubah** always use text alongside semantic status color. A suggested
rate is never silently treated as agreement.

The review screen shows all segments, rounded subtotals, grand total and any
rounding explanation. **Finalkan pembelian** is the single primary action, with
explicit supplier/total confirmation; it is disabled with a clear reason when
source, prices or assignments need review. Corrections show original value,
replacement, signed difference, reason and actor/time. Final history keeps both
**Nilai awal** and **Nilai setelah koreksi**; it does not label either as a balance.
Offline messages reuse **Data sudah aman di HP**, **Belum terkirim**, and
**Perlu diperiksa**. No HTTP/SQL/ledger terminology is exposed to field workers.

Use light matte surfaces, structured rows/separators, 48dp targets, tabular numeric
roles, numeric keyboard and visible labels/actions above the keyboard. No card-wall
dashboard, raw colors, new icon family, decorative gradients or brand redesign.
Compose renders state and dispatches intents; arithmetic/state machines belong in
pure Kotlin domain code, transactions in repositories, IO in workers/adapters.
Backend HTTP handlers only authenticate/decode/dispatch; purchase use cases own
transactions, source resolution and rounding, with explicit sqlc queries.

### Reviewable implementation milestones (M1–M3 implemented; M4–M5 remain future work)

| Milestone | Deliverable and review boundary | Required exit evidence |
| --- | --- | --- |
| M1 — Database/domain invariants | Additive PostgreSQL schema after 000003, purchase/grant constraints, pure Go and Kotlin money/hash/state rules and shared golden fixtures. No routes or screens. Do not alter existing migrations or weighing invariants. | Fresh migration/rollback review, direct-SQL invariant failures, exact Go/Kotlin vector parity including overflow, immutable snapshots and tenant FKs. |
| M2 — Go API and supervised enrollment | Explicit purchase operations/reads, scoped grant authorization, narrowly scoped enrollment/revocation/renewal tooling, business-lock order and durable receipts. No generic permission framework or background financial posting. | FIELD_WORKER/legacy-token denial even after a role change, grant expiry/revocation races, owner/admin scope, duplicate delivery, stale-source/digest conflicts, transaction rollback and immutable adjustments. |
| M3 — Android Room/outbox | Additive Room 2→3, complete-source import/cache publication, separate typed purchase outbox/worker and pure repository behavior. Preserve old queues/DTOs; no pricing UI yet. | Migration with pending Phase 1A operations, interrupted/mixed-revision download, process death, dependency ordering, lost receipt and conflict preservation; complete-cache guards independently of UI. |
| M4 — Android UI | Capability-gated owner/admin flow with Lame primitives, prices/review/history/adjustment states, zero-price confirmation and cache/access/single-writer messages. No field-worker financial controls. | UX tests for incomplete cache, provisional/zero prices, offline/pending versus accepted finalization, second device, accessibility/large fonts and unchanged routine weighing. |
| M5 — End-to-end and pilot readiness | Integrate approved milestones; run full existing suites plus purchase integration/device tests and an operator enrollment/revocation/lost-device drill. No new business scope. | Two separate field/owner devices, 23-package scenario with split prices, offline finalization/replay/late correction, denied legacy token, unsupported takeover remains blocked; hosted Foundation green and explicit pilot sign-off. |

Review each milestone separately; M2 and M3 depend on M1, M4 on both, M5 on all.
An accepted design does not authorize any milestone automatically. Implement with
small purchase-owned packages, existing pgx/sqlc, Room/WorkManager, standard SHA-256
and Go math/big/Kotlin BigInteger. No generic event-sourcing/sync/authorization engine,
new DI framework, shared cross-language runtime or dependency is needed for this plan.
The shared fixture file is data, not a new production library. Any later dependency
proposal needs a concrete need and separate review.
No real-money rollout until authorization, correction and recovery tests pass.
M1 stops at database/domain foundations and tests. Do not add purchase routes,
Room entities, pricing UI, workers, feature flags or finance side effects in M1.

## 14. Decisions requiring review

| Decision | Proposed default | Alternative / consequence |
| --- | --- | --- |
| Purchase cardinality | One permanent purchase per complete session; canceled draft reopens same ID | Partial/multi-session purchases need entry allocation and different uniqueness rules. |
| Rounding | Whole Rupiah/kg, half-up once per segment; versioned policy | Per-package or grand-total rounding gives different legitimate totals; choose before data is finalized. |
| Provisional prices | Draft/review only; never financially finalize an estimate | Estimated liability needs a separate ledger/accrual policy outside 1B.1. |
| Zero prices | Explicit value, reason and review confirmation | Disallow free goods/zero-price agreements if operational policy requires it. |
| Permissions | OWNER/ADMIN price/finalize/adjust; FIELD_WORKER weighs | Delegated field pricing needs explicit capability grants, thresholds and audit. |
| Pilot enrollment | Verified operator + owner approval, fresh device and explicit grant; proposed maximum 30-day grant | Confirm identity evidence, accountable operators, private delivery/ACL procedure and renewal interval before pilot. No old credential elevation. |
| Commercial reversal | Outside 1B.1; never simulate by deleting a purchase or zeroing prices | A later OWNER-only reversal needs settlement/return rules and stable compensating ledger references. |
| Source handoff/recovery | Complete snapshot required; one purchase writer; lost-writer purchases stay blocked/read-only | Owner must accept the pilot limitation. Supervised write transfer requires a separately reviewed protocol, not direct SQL or token cloning. |
| Late corrections | Explicit full replacement adjustment and signed delta, no automatic repricing | Automatic adjustments risk applying an unagreed price to changed grades. |
| Offline finalization | Local final snapshot pending authoritative acceptance; no external effects | Server-only finalization simplifies authorization but restricts offline purchasing. |
| Production limits | int64 persisted values and existing 10,000-entry session limit; batch assignments 100 | Practical price/amount limits, performance budgets and approval thresholds need field input. |
| Legacy financial activation | Explicit reviewed backfill OR opening-position cutover, never both | Must be settled before payment/ledger rollout; no automatic posting in 1B.1. |

The current instruction authorizes M3 Android persistence and sync. M4–M5 need
their own task authorization. Phase 1A weighing behavior, credentials and sync
contracts remain unchanged; existing field credentials cannot use purchase APIs.
