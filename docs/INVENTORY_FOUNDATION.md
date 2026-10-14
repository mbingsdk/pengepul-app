# Phase 3 M1 — inventory movement foundation

Migration `000009_inventory_foundation` and `internal/inventory` implement internal
stock foundations. Inventory is independent of supplier finance activation and is
**disabled when no inventory cutover exists**. No command, startup task, HTTP route,
device grant, Android/Room feature or background backfill activates it.

The subsequent [M2 read API](INVENTORY_API.md) provides independently granted
stock/history reads over this unchanged foundation; it adds no activation path.

## Source and quantity contract

Stock per `(business_id, commodity_id, grade_id)` is the exact sum of immutable
`inventory_movements.quantity_grams` BIGINT values. Go uses int64 results and
`math/big` intermediates; SQL uses exact NUMERIC intermediates and checked BIGINT
conversion. There is no mutable stock column, money calculation or kg rounding.

`inventory_sources` is an immutable posting receipt with source kind, actor,
reason, server posting time and a same-tenant accepted purchase-version reference.
For purchases, source identity is the commercial version UUID, independent of the
transport operation UUID. Unique `(business_id, source_id)` and purchase-version
keys prevent replay under a second transport identity. Opening uses its cutover UUID.

| Accepted source | Stock effect |
| --- | --- |
| `BASE_FINAL` / `PURCHASE_IN` | Effective active package grams, grouped once by original snapshot commodity/grade. |
| `WEIGHING` / `PURCHASE_ADJUSTMENT` | Current accepted quantities minus predecessor quantities per dimension. Grade changes remove old-grade grams and add corrected-grade grams; canceled packages contribute zero to the replacement. |
| `PRICE` / `PRICE_ONLY` | Immutable source receipt, no movements. SQL additionally rejects a price version that changes physical quantities. |
| `OPENING` | Explicit approved nonnegative physical stock by dimension; zero remains in the approved plan without a zero movement. |

Quantity comes from unique `purchase_version_entries` joined to the matching
immutable `purchase_source_entries`, **never price lines or segments**. Splitting
one grade into negotiated prices does not duplicate its packages. Late raw weighing
corrections alone do nothing; only explicit commercial adjustment acceptance posts.
Original weighing entries, commercial versions, prices and financial rules remain
unchanged. All-canceled replacement snapshots remove the remaining purchase stock.

The existing purchase transaction invokes a deferred inventory trigger. It posts
source and movements atomically with purchase acceptance and any active supplier
ledger effects. The business lock serializes cutover, posting and retries. SQL
verifies source kind/actor/reason, predecessor, tenant, dimensions and exact deltas;
sealed-source guards reject extra movements after commit. UPDATE, DELETE and
TRUNCATE are rejected. Overflow aborts the whole transaction, including receipts.
`PostPurchase` returns DISABLED, EXCLUDED, POSTED or ALREADY_POSTED and still checks
scoped version existence when disabled. `ReadStock` returns an inactive error,
not a misleading zero balance, before activation.

## Conservative cutover boundary

M1 implements **OPENING only**. `DryRun` is read-only and produces a versioned,
canonical JSONB review document and SHA-256 digest binding business, every committed
purchase version/review hash, and sorted opening dimensions/grams/reasons. Missing
dimensions explicitly mean zero in this reviewed opening policy. The owner must
review the complete physical count, including any omissions, before approval.

Internal `Activate` requires current OWNER membership, explicit operator/approval/
reason references and the exact reviewed plan/digest. SQL locks the business and
rechecks the manifest; a newly accepted purchase invalidates an earlier review.
One immutable cutover inserts the complete excluded-version manifest and opening
movements atomically. Purchase acceptance and activation cannot share a transaction.
Migration and receipt replay never backfill those excluded versions.

Unresolved policies are deliberately blocked:

- Historical purchase BACKFILL is unavailable: purchases alone do not establish
  unsold physical stock after historical sales, sorting and losses. It cannot be
  mixed with opening or selected implicitly.
- WEIGHING adjustments to purchases represented in the excluded history cannot
  be accepted while inventory is active. Whether their goods remain in opening
  stock needs an explicit reconciliation policy. Historical PRICE-only adjustments
  remain possible and produce no stock. Raw weighing corrections remain available.
- Negative derived stock is rejected, never clamped or guessed. Deficit resolution,
  transfers/warehouses and opening correction require future policy and reviewed
  workflows. M3 consumption may use stock explicitly included in an approved opening;
  it does not infer availability from excluded historical purchases.
- M1 introduced `SORT_IN`, `SORT_OUT`, `SHRINKAGE` direction types only. The subsequent
  [M3 operations](INVENTORY_OPERATIONS.md) now implement explicitly granted sorting
  and shrinkage over activated stock. Real activation tooling and compensation/
  recovery policies remain future work.

Only disposable fixtures invoke activation. Real cutover requires separately
approved identity evidence, physical count, offline-queue handling, reconciliation,
backup/restore and historical-correction policy. Ordinary down migration works while
disabled, preserving purchase/finance history; it refuses to erase activated stock.
Privileged database administrators remain outside the device authorization boundary.

## Verification

`internal/inventory/domain_test.go` checks exact effective membership, cancellation,
grade/weight deltas, price-only zero delta, duplicate packages, directions and
overflow. `purchase/inventory_integration_test.go` uses existing disposable fixtures
and real purchase API operations: multi-price quantity, immutable history, replay,
weight/grade/all-canceled corrections, inactive cutover, opening exclusion, blocked
historical correction, tenant/OWNER checks, fractional-opening rejection, stale
review, overflow rollback including supplier ledger/receipt, concurrent finalization/
replay, activation races, and migration preservation/refusal.

The infrastructure verifier expects the four additive tables and checks all nine
migrations up/down/up/repeated-up on fresh PostgreSQL. Existing purchase/finance API
fixtures include 000009 with inventory disabled, exercising their unchanged contracts.
No old migration, production purchase/finance Go code or dependency is changed.

Local verification on 2026-10-14 passed:

- Targeted inventory unit/integration tests, followed by `npm run check:backend`
  (vet, unit tests and API build). Two new domain tests and nine new PostgreSQL
  integration tests cover the scenarios above.
- `npm run verify:infra:race`: backend integration/race suites, including existing
  weighing/purchase/finance tests, passed before and after all nine migrations
  down/up/repeated-up; container build, database-backed health recovery and shutdown
  also passed. The verifier ran once; no Android/emulator suite was invoked.
- `npm run generate` and `npm run check:generated`: sqlc models updated and
  regeneration reproducible. Source audit, Go/changed-tool formatting, documentation
  link checks and `git diff --check` passed.

The first targeted run found an ambiguous PL/pgSQL opening-validation alias; it was
fixed before the passing runs without relaxing assertions. All owned disposable
containers/volumes were cleaned. No real cutover or hosted CI polling was performed.
