# Phase 4 M1 — customer and sales commercial foundation

This document records the M1 boundary. [M2 sales posting](SALES_POSTING.md) now
implements the previously closed internal finalization boundary with atomic stock,
customer-receivable and receipt effects. M1 commercial arithmetic remains unchanged.

`internal/sales` and additive migration **000012** implement internal customer
master revisions, sale drafts and immutable reviewed snapshots. There is no public
sales/customer HTTP route, Android feature, credential provisioning, final sale,
inventory posting or customer ledger in M1. Existing Purchase/Finance/Inventory
contracts and migrations 000001–000011 remain unchanged.

## Domain decisions

- Customers have independent `(business_id, id)` UUID identities in
  `sales_customers`; they do not inherit supplier identity or supplier balances.
  `sales_customer_versions` retains name, optional phone, address, notes, active
  flag, revision, operation, actor, reason and server time. Names/phone are not
  assumed unique; blank phone is rejected, absent phone is NULL. No mutable balance.
- Customer and commercial content changes append revisions; old rows cannot be
  updated, deleted or truncated. The current customer/draft is the greatest revision.
  Changes require the expected prior revision (0 for create); no last-write-wins.
- A sale has independent UUID identity. Each complete draft revision selects one
  same-tenant active customer and 0–1000 segments. Empty/unpriced drafts are permitted
  but cannot be reviewed. Each segment contains a stable sale-scoped ID, commodity,
  grade, positive Long/int64 grams and nullable nonnegative integer Rupiah/kg.
  Commodity/grade membership has a business-scoped catalog foreign key plus kind
  validation. Inactive catalog grades may describe already-held stock, following
  Inventory M3; customer inactivity blocks new commercial revisions/reviews.
- A segment is one explicitly priced aggregate weight; repeated commodity/grade
  pairs with distinct segment IDs are permitted. Weight is not replicated across
  price segments automatically. Splits are explicit audited revisions.
- Reuse `purchase.CalculateLine`, `purchase.Sum`, `purchase.NextRevision` and policy
  **IDR_PER_SEGMENT_HALF_UP_V1** unchanged: round `(grams × Rupiah/kg) / 1000` half-up
  once per segment, then sum rounded subtotals without another rounding. Go uses
  wide integer intermediates; SQL independently uses NUMERIC with checked BIGINT
  conversion. Review rejects overflow of line amount, grand total or total grams.
  Two 1 g segments at Rp500/kg total Rp2; combining into one 2 g segment totals Rp1.
- Zero price requires affirmative segment confirmation and a nonblank reason in
  the submitted revision. Missing price never means zero. Nonzero/unpriced segments
  cannot carry an unrelated zero-price confirmation. Review binds this evidence.
- Subtotal equals grand total. There are no discount, tax, shipping, payment,
  return or credit-policy fields; those business policies are unresolved.

## Internal operations, review and audit

`Store.SaveCustomer` and `Store.SaveDraft` commit complete revisions atomically and
return their entity/revision/operation receipt. Retries with the same operation ID
and same request return that historical revision; changed content rejects reuse.
Operation IDs are unique per business **within each command namespace** (customer
save or draft save); review IDs are separate immutable identities. A future public
protocol must preserve command kind when looking up these receipts. Draft segment
IDs are unique within a sale revision, retained when editing that segment; revisions
preserve changed categories, weights and prices. IDs are never recycled by deletion.

Every internal Store operation requires explicit business and trusted actor identity.
`sales_lock` takes the existing business lock, then verifies current OWNER/ADMIN
membership under a share lock, including on reads/replays. These are internal
application calls, **not authentication of a supplied user ID**. No existing
Purchase/Finance/Inventory bearer is interpreted as sales permission; future HTTP
access must add separately approved explicit authorization. Privileged database
administrators remain outside the device security boundary.

`Prepare` reads the current draft/customer under that lock and computes a review.
`Review` requires the exact draft revision and digest, then SQL independently
reconstructs and verifies its canonical content, customer revision and totals.
`sales_reviews` stores the immutable text/hash, total, source revisions, actor and
server time. Its private-field Go value cannot alias mutable draft slices/prices.
Late segment insertions into committed or already-reviewed draft revisions fail.

Canonical format `sales-review-v1` uses UTF-8 text: business/sale/draft revision,
customer identity/revision, hex-encoded name/phone/address/notes (NULL phone is `-`),
rounding policy, segments sorted by UUID, and total. Segment records bind ID,
commodity/grade, grams, unit price, confirmation/reason and rounded subtotal.
SHA-256 lowercase hex is the review digest. SQL/Go equality is tested with
delimiters/newlines, confirmed zero and integers beyond 2^53; no float encoding.

State is derived: **DRAFT → REVIEW** after an accepted review matching the current
draft and customer; any new commercial or customer-master revision returns the
sale to **DRAFT** until re-reviewed. Customer detail changes conservatively invalidate
review too. Old review retries return the original snapshot, never current authority.
The reviewed text includes historical contact values even after master-data edits.
Revision records with actor/reason/operation/time are the append-only audit; no
second audit framework is added. Migration down refuses to erase customer/sale
identities once present; an unused foundation can roll back and reapply.

## Finalization boundary remains closed

M1 has no FINALIZED state/column, finalization API or accepted-sale table.
`FinalizationIntent` names the future business/sale/review/hash/operation binding,
but `ValidateForPosting` always returns `SALES_FINALIZATION_UNAVAILABLE`.
No callback can opt into partial posting. A review is neither a stock reservation
nor proof of current stock/credit availability.

Future implementation must, in **one PostgreSQL transaction**, reauthorize the
caller, lock the business and current commercial sources, validate the exact review,
require independently approved ACTIVE inventory and customer-finance cutovers,
check available stock/overflow, and create all of:

1. An immutable final commercial version with a stable source identity.
2. SALE_OUT movements, grouping physical segment grams by original commodity/grade
   exactly once, with no negative stock.
3. Receivable effects in a **separate customer ledger**, never supplier payable.
4. The immutable audit and idempotent operation receipt.

Failure of either stock or receivable posting must roll back the whole version,
both effects and receipt. Stable source and operation uniqueness must prevent
duplicates on retries. Payments/returns, zero-value ledger representation and real
customer-finance activation require future policy; nothing is auto-activated or
backfilled here. This document does not claim those future effects are tested in M1.

## Targeted verification

- `domain_test.go`: multi-commodity/grade/price segment totals, ordering independence,
  review invalidation for customer/item/weight/grade/commodity/price, snapshot value
  immutability, zero/unpriced handling, exact >2^53 amounts, line/total/gram overflow,
  duplicate segment IDs and unconditional finalization denial. Existing purchase
  golden-vector tests remain unchanged and run in backend unit regression.
- `store_integration_test.go`: real PostgreSQL Go/SQL canonical equality, immutable
  snapshots, customer detail invalidation, operation replay/reuse, duplicate entity
  IDs, missing/foreign customer and invalid grade, separate supplier identity, inactive customer,
  FIELD_WORKER denial, no inventory/finance effects, direct SQL forgery/zero/overflow
  guards, concurrent revision/replay, migration rollback/reapply and populated
  rollback refusal.

With `TEST_DATABASE_URL` pointing **only to disposable PostgreSQL**, reproduce:

```sh
cd backend
go test ./internal/sales
go test -tags=integration -count=1 -run '^TestSales' ./internal/sales
go test -race -tags=integration -count=1 -run '^TestSalesConcurrentRevisionAndReplay$' ./internal/sales
```

Fixtures create isolated schemas, apply all migrations and remove their own schemas;
they never activate cutover. The existing infrastructure verifier's expected table
inventory includes the six additive tables. Use its documented disposable Compose
procedure for migration up/down-all/up/repeated-up; no new test harness is shipped.

Local verification on 2026-10-15 passed: two domain tests, six targeted PostgreSQL
tests, fresh migrations 1–12 up/down-all/up/repeated-up, and the sales revision/replay
test with `-race` in the pinned Linux Go container. One affected PostgreSQL regression
run covered Purchase/Finance/Inventory and Timbang. `check:backend` passed vet,
unit tests (including unchanged purchase goldens) and API build; sqlc regeneration
was reproducible. Disposable resources were cleaned. No Android, full project QC,
real cutover, dependency upgrade or hosted-CI polling was performed.
