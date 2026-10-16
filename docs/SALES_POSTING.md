# Phase 4 M2 — atomic internal sales posting

This document records M2. [M3 Sales API](SALES_API.md) now wraps these unchanged
posting invariants in separate device authorization and adds bounded append-only
customer payment effects. The M2 same-reviewer finalization rule remains mandatory.

Migration **000013** and `sales.Store.Finalize` extend the immutable
[M1 commercial foundation](SALES_FOUNDATION.md). No HTTP Sales API, device grant,
activation executable, Android feature or customer payment command is exposed.
Existing Purchase/Finance/Inventory credentials confer no Sales permission.

## Internal contract

`FinalizeRequest` supplies business, sale, stable source, operation, customer,
review ID/hash, draft revision, trusted actor and explicit reason. Source ID must
equal sale ID. The actor must currently be OWNER/ADMIN and must have personally
created the referenced review. A different authorized actor must first review the
same commercial content. Internal actor IDs are not bearer authentication.

The business row is locked first, followed by membership with a share lock. Drafts,
reviews, customer changes and inventory consumption use the same business lock.
No external calls occur inside the transaction. SQL independently validates:

- The latest review ID (server creation time, then ID), current draft revision,
  customer identity/revision/active status, actor and hash.
- Every segment and customer snapshot through the exact M1 canonical document.
  Go and SQL retain per-segment half-up integer pricing; no new rounding policy.
- Both inventory and customer-receivable cutovers exist and were committed in
  **earlier transactions**. No finalization can activate either subsystem.

One insertion into `sales_finals` creates all of these in the same transaction:

1. Immutable commercial version: reviewed canonical text, customer/draft revision
   references, total, actor, reason and server time. Referenced segment/customer
   records remain immutable; the canonical snapshot also preserves their values.
2. One inventory `SALE_OUT` source. Sum each distinct sale segment's grams once,
   group by commodity/grade and post negative movements. Segment IDs are unique
   within the reviewed revision; grouping does not repeat weight by price.
3. One customer `SALE` effect and its nonzero receivable entry.
4. Immutable operation receipt containing business/sale/source/operation,
   review/hash/revisions/customer, actor/reason, exact total, accepted time and
   `FINALIZED` status. The final version and receipt are the finalization audit.

Stock sums remain nonnegative int64. Receivable sums use NUMERIC intermediates
and checked BIGINT results. Failure of stock, ledger, overflow, receipt or a
deferred completeness check rolls back **all** final records and effects.
Immutable guards reject updates, deletion, truncation and late child insertion.
Original inventory source validation is retained for all preexisting source kinds;
its expected-movement function is extended additively for SALE_OUT.

State is now `DRAFT → REVIEW → FINALIZED`. A final sale cannot acquire another
draft/review or another final version. Later customer-master changes do not rewrite
the final customer snapshot or revert final state. Pre-final customer edits still
invalidate review. Historical SaveDraft/Review retries can return their original
receipts; they cannot change a final sale.

An identical `Finalize` retry returns the stored receipt, including after response
loss or later customer edits. Every replay rechecks current membership. Operation
IDs are unique within business/finalization; sale/source IDs are permanent. A
changed payload, changed operation for the same sale, or reused operation for
another sale rejects. Concurrent consumption/replay is serialized by the business
lock. No new ID is generated to resolve an unknown previous result.

## Separate customer ledger and conservative cutover

`customer_receivable_effects` and `customer_receivable_entries` form a separate
subledger; supplier payable/advance tables are untouched. `Store.Receivable`
authorizes the internal caller and sums entries for the scoped customer. Disabled
returns `CUSTOMER_RECEIVABLE_INACTIVE`, never an invented zero. Missing/foreign
customers cannot be read as zero. Zero-value sales retain an effect and receipt,
but create no zero-valued entry. Future partial payment will require a separately
authorized immutable negative effect; no payment or adjustment command exists now.

Absence of `customer_receivable_cutovers` means DISABLED. The only available policy
is explicit OPENING. `customer_receivable_plan` builds canonical JSONB binding the
business, every existing customer/latest revision and sorted proposed openings.
Every customer, including inactive and zero-balance customers, needs an explicit
integer amount and reason. Missing amounts, duplicates, foreign customers,
fractions, stale manifests and invalid SHA-256 digests reject. OWNER approval,
operator reference, approval evidence and reason are mandatory. Approval creates
immutable opening effects/entries atomically; deferred checks verify completeness.

M2 conservatively permits **nonnegative opening receivables only**. Historical
customer credit, late import of historical customers, backfill, opening correction
and returns require approved policies and remain unsupported; do not substitute
zero for unknown history. Customers genuinely created after cutover have no entry
until an explicit business effect. No command imports historical customers/debts.

Activation is invoked only by integration-test helpers on disposable schemas.
There is no Go activation service, executable, endpoint, startup hook or background
backfill. Real activation still needs separately approved reconciliation, verified
owner/operator identity, freeze/offline-queue procedure and recovery rehearsal.
Privileged database administrators remain outside the device security boundary.

Down migration refuses once a customer cutover or final sale exists. While unused,
it preserves M1 drafts/reviews and original Inventory data and restores original
inventory functions/triggers. Never bypass this refusal to erase audit history.

## Focused verification

Reuse M1 math/canonical/tenant tests. New evidence is in:

- `sales/posting_test.go`: full request binding and SALE_OUT direction/availability.
- `sales/posting_integration_test.go`: exact/replayed/zero/large-value posting,
  immutable history, stale customer/draft/review, role/tenant checks, inactive
  subsystems, concurrent consumption/replay, injected ledger/receipt failures,
  missing movement detection, overflow rollback, cutover validation and migration.
- `purchase/sales_compatibility_integration_test.go`: original purchase final,
  price-only adjustment, replay, sorting and shrinkage with migration 13 installed.

Reconciliation fixture: opening **10,000 g** in each of two dimensions; sale
segments **1 g × Rp500/kg**, **1 g × Rp1,500/kg** and **1,001 g × Rp1,001/kg**
round to **Rp1 + Rp2 + Rp1,002 = Rp1,005**. Two outgoing movements total
**−1,003 g**; remaining stocks are **9,998 g** and **8,999 g**. Opening customer
receivable **Rp700** becomes **Rp1,705**, unchanged by identical retries.

With `TEST_DATABASE_URL` set only to disposable PostgreSQL:

```sh
cd backend
go test ./internal/sales ./internal/inventory
go test -tags=integration -count=1 -run '^TestSalesPosting' ./internal/sales ./internal/purchase
go test -race -tags=integration -count=1 -run '^TestSalesPostingConcurrentConsumptionAndReplay$' ./internal/sales
```

No production-ready claim: payment/credit/correction policies, public Sales
authorization, mobile persistence and supervised real activation remain future work.

Local verification on 2026-10-16 passed: seven new Sales PostgreSQL tests (with
rollback/zero/large-value subcases), the focused existing-Inventory compatibility
test, migrations 1–13 up/down-all/up/repeated-up, and targeted finalization
concurrency with `-race` in the pinned Linux Go image. One proportional PostgreSQL
regression covered existing Purchase/Finance/Inventory, Timbang and M1 Sales;
already-passed M2 tests were excluded from that regression. Backend vet/unit/build,
the new request/direction unit test, sqlc reproducibility, formatting, source audit
and changed-document links passed. The first integration attempt exposed an
ambiguous PL/pgSQL alias in opening validation; it was corrected and affected tests
rerun without relaxing assertions. Disposable resources were removed. No Android
suite, real cutover, dependency upgrade or hosted-CI polling was performed.
