# Phase 3 M3 — inventory sorting and shrinkage

Migration **000011** extends [M1](INVENTORY_FOUNDATION.md) and the [M2 API](INVENTORY_API.md).
No old migration is changed. No activation, backfill, Android workflow or financial
ledger effect is introduced. Existing Purchase/Finance behavior remains unchanged.

## Domain and persistence

- `SORT` consumes a positive int64 gram input from one commodity/source grade and
  produces 1–100 distinct positive grade outputs in that same commodity. Explicit
  `shrinkage_grams >= 0` is mandatory: **input = sum(outputs) + shrinkage**.
- `SHRINKAGE` has no outputs and requires `input_grams = shrinkage_grams > 0`.
  A wholly lost batch uses SHRINKAGE. Every operation requires a nonblank reason
  (at most 500 UTF-8 bytes); actor identity comes from the authenticated membership.
- Source/output dimensions must exist in the same tenant with the correct catalog
  kinds/commodity. Inactive catalog grades remain eligible to process physical stock
  already held; the catalog active flag is not an authorization mechanism.
- An output may retain the source grade. **Gross input must be available before
  returned output is counted**, even when its net movement is zero.
- Gram sums use Go wide integers and SQL NUMERIC intermediates, checked before int64
  persistence. Negative stock, output-balance overflow, unexplained losses and
  duplicate grades fail the complete transaction; no clamping or kg rounding.

`inventory_operations` stores immutable gross inputs, ordered outputs, loss, reason,
actor/device and the server-generated receipt. Its `(business_id, operation_id)` and
`(business_id, source_id)` keys are unique. An AFTER trigger creates the immutable
`SORT`/`SHRINKAGE` source, movements and `inventory_operation_audit` ACCEPTED receipt
atomically. SQL independently checks grant, tenant, mass balance and available stock.

M1 has one movement per source/commodity/grade, so a SORT source posts **net** grade
deltas: `-input` at the source plus each output at its destination. Its loss is already
contained in that difference and is never subtracted a second time. Gross SORT_OUT,
SORT_IN and process-loss evidence is retained in the operation/receipt. Same-grade
zero deltas have no movement but still have a source, operation, audit and receipt.
M2 movement history exposes source kind `SORT` or `SHRINKAGE`; it does not fabricate
extra loss legs. Receipts provide the complete process breakdown.

The existing business lock serializes purchase posting, cutover and manual consumption.
Two competing requests cannot spend the same stock. Membership/device/grant locks
fence revocation; expiry is checked before commit. No network side effects run inside
the transaction. Opening/exclusion, historical purchase-correction restrictions and
PRICE-only zero stock effects are preserved. Only a previously committed ACTIVE
cutover permits consumption; no historical stock is assumed.

## Grants and API

Provision a **fresh** OWNER/ADMIN credential through the existing operator command:

```sh
npm run dev:provision-inventory -- --action issue --business-id <uuid> --user-id <uuid> --role OWNER --capabilities inventory.sort,inventory.shrinkage --expires-at <RFC3339> --operator <ref> --approval <ref> --reason <reason> --output ../.cache/inventory-writer.json
```

The existing explicit `INVENTORY_PILOT_MAX_GRANT_HOURS` policy, private output,
revocation and immutable access audit apply. Supported scopes are independently
selected `inventory.read`, `inventory.sort`, `inventory.shrinkage`; none implies
another. Migration does not upgrade existing read grants. Scope changes require a
new device/bearer, never modification of an old grant. FIELD_WORKER, Purchase and
Finance credentials cannot write. No endpoint provisions grants or activates stock.

`POST /v1/inventory/operations` accepts one explicit operation (all fields required,
32 KiB body limit; JSON integers, no null quantities, unknown fields or query params):

```json
{
  "business_id": "<uuid>", "device_id": "<uuid>",
  "operation_id": "<stable-uuid>", "source_id": "<stable-uuid>",
  "kind": "SORT", "commodity_id": "<uuid>", "source_grade_id": "<uuid>",
  "input_grams": 1000, "shrinkage_grams": 50,
  "outputs": [
    {"grade_id": "<grade-a-uuid>", "quantity_grams": 600},
    {"grade_id": "<grade-b-uuid>", "quantity_grams": 350}
  ],
  "reason": "Hasil sortir dan susut proses yang diperiksa"
}
```

SHRINKAGE uses `outputs: []` and matching positive input/loss. Client tenant/device
claims must match the bearer. `200` returns the persisted receipt:
`{operation: <normalized request>, actor_id, accepted_at}`. It contains no claimed
current balance. UUID case and output order are canonicalized; all remaining field
values, including reason, are bound to the operation identity. Quantities must be
decoded with int64-capable clients, including values beyond JavaScript Number precision.

Identical replay under the original device and current command grant returns the
original receipt/time without posting again. A changed request returns
`409 OPERATION_REUSED`; a different operation using a recorded source returns
`409 SOURCE_ALREADY_RECORDED`. Sources also cannot collide with opening/purchase IDs.
Never assign new IDs to resolve an uncertain server outcome.

`GET /v1/inventory/operations/{operation_id}` retrieves the same receipt for either
the original writer with its command scope or an independently granted inventory
reader in that tenant. Every retrieval/replay rechecks current authorization.
An unknown or foreign operation returns 404. After device loss/revocation, a reader
can reconcile the receipt; write ownership is not silently transferred.

`GET /capabilities` also works for write-only grants, showing only those explicit
scopes and ACTIVE/DISABLED. Stocks/movements still require `inventory.read`;
write-only credentials cannot infer balances from those routes.

Errors retain M2 JSON envelopes/no-store headers: 401 invalid/revoked device, 403
missing/revoked/expired scope or role, 404 unknown scoped dimensions/receipt,
409 `INVENTORY_INACTIVE`, `INSUFFICIENT_STOCK`, identity conflicts or `RETRY_REQUIRED`,
422 `INVALID_REQUEST`, `INVALID_QUANTITY`, `INVALID_STATE`, `QUANTITY_OVERFLOW`.
500/transport failures leave the outcome uncertain: fetch receipt or replay the same
IDs/payload. Validation failures create no accepted receipt or partial stock effect.

## Boundaries and evidence

No edit/delete/reversal endpoint exists. Correcting a finalized sorting/shrinkage
requires a separately designed compensation policy; manually rewriting history is
blocked. No warehouse transfer, sales, returns, cutover tool or new dependencies.
Migration 000011 down preserves M1/M2 data when unused; it refuses when any accepted
operation or any write grant exists (including revoked grants).

Reused tests: `inventory/domain_test.go`, `purchase/inventory_integration_test.go`
and `purchase/inventory_api_integration_test.go` cover purchase deltas, opening,
immutable stock, tenant reads, expiry/revocation and snapshot/pagination semantics.
Only fixture migration ordering and the now-existing POST route expectation change.
New `inventory/operations_test.go` and
`purchase/inventory_operations_integration_test.go` cover mass balance, retained
source-grade outputs, standalone loss, overflow, atomic audit failure, insufficient
gross input, duplicate/concurrent delivery, response-loss receipts, write scopes,
inactive cutover, tenants, SQL guards, immutable history and migration preservation.
All activation fixtures use disposable PostgreSQL; no development/pilot cutover.

Local verification completed 2026-10-15:

- Inventory domain/protocol unit tests and all nine new PostgreSQL HTTP integration
  tests passed; fresh migrations 000001–000011 up/down/reapply/repeated-up passed.
- One regression run of purchase/finance/inventory-read and weighing integration
  suites passed, excluding already-passed M3 tests. Targeted M3 concurrent duplicate/
  consumption tests passed with `-race` in the pinned Linux Go container.
- `npm run check:backend` (vet/unit/build) and `npm run check:generated` passed.
- Initial SQL terminator/alias errors were corrected before passing runs. Added
  assertions for canonical sort replay, specific SQL constraint failures and
  whitespace-only reasons were verified with targeted reruns. No assertions weakened.
- No Android/emulator tests or hosted-CI monitoring; no real-business activation.
