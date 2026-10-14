# Phase 3 M2 — inventory read API

`internal/inventoryapi` exposes reads over the unchanged
[M1 foundation](INVENTORY_FOUNDATION.md). Migration 000010 adds separate grants,
immutable access audit and a history index. No activation or backfill is performed.

[M3 operations](INVENTORY_OPERATIONS.md) extend this contract with explicit write
scopes and immutable operation receipts. Read endpoints still require `inventory.read`;
capabilities can also describe a write-only grant without granting balance access.

## Explicit access and provisioning

Stock and movement routes require a separately provisioned OWNER/ADMIN bearer with
`inventory.read`. FIELD_WORKER, Purchase and Finance credentials confer no inventory
access, including capabilities. First grants require fresh devices; issuance stores
only the bearer hash in PostgreSQL and cannot promote an existing FIELD_WORKER.
M3 capability/receipt access for write-only grants is described in the extension above.

The operator independently verifies membership/approval and supplies scope,
expiry, reason and an approved `INVENTORY_PILOT_MAX_GRANT_HOURS` (1–720). There is
no default duration, public enrollment or in-place scope renewal. Scope/expiry
changes require a fresh credential; revoke the previous grant explicitly.

```sh
npm run dev:provision-inventory -- --action issue --business-id <uuid> --user-id <uuid> --role OWNER --capabilities inventory.read --expires-at <RFC3339> --operator <operator-ref> --approval <approval-ref> --reason <reason> --output ../.cache/inventory-device.json
npm run dev:provision-inventory -- --action revoke --business-id <uuid> --device-id <uuid> --operator <operator-ref> --approval <approval-ref> --reason <reason>
```

Output paths are relative to `backend/`. Bearers go only into a new private file
using existing Windows ACL/POSIX 0600 handling, flushed before commit; never logs.
An ambiguous commit preserves the file for operator reconciliation. Provisioning
grants neither Purchase/Finance scopes nor cutover authority. Database credentials
remain privileged.

Every read rechecks tenant, membership, device, role, scope, revocation and
server-clock expiry. Role changes permanently revoke grants and append audit even
if the role is restored. Expiry is checked again before commit; no data response
precedes authorized commit. Grant scope/expiry and audit history are immutable.
Rollback 000010 refuses to erase issued grants; unused installations can roll back
without changing M1 stock/history.

## HTTP contract

Responses are JSON with `Cache-Control: no-store`. Tenant comes exclusively from
the credential; client `business_id` parameters are rejected. Quantities are exact
JSON integer grams within int64, without floating point or kg rounding. Clients
must use integer-capable decoding, including for values above 2^53.

| GET route under `/v1/inventory` | Response |
| --- | --- |
| `/capabilities` | `access` (business/user/device/role, capabilities, grant_expires_at), `cutover_state` (`DISABLED` or `ACTIVE`), `policy_version: "inventory-read-pilot-v1"` |
| `/stocks` | `business_id`, `observed_at`, `items: [{commodity_id, grade_id, quantity_grams}]` |
| `/movements` | `business_id`, `observed_at`, `items`, `next_cursor` (empty string at page end) |

Each movement contains `commodity_id`, `grade_id`, signed `quantity_grams`,
`source_id`, `kind`, nullable `purchase_version_id`, `actor_id`, `reason` and server
`posted_at`. Multiple dimensions of one source share its timestamp. Only actual
movements appear: PRICE_ONLY and zero-quantity audit sources remain in M1 storage
but produce no movement item. Negative correction movements remain signed; M1
still disallows a negative derived stock balance.

Stocks aggregate immutable movements in one query, sorted by commodity/grade ID.
Dimensions whose movements now sum to zero remain present. Dimensions without
movements are omitted (zero within an active business); a valid filter with no
movements returns `items: []`. An inactive business instead returns **409
INVENTORY_INACTIVE** from both data routes. Capabilities can report DISABLED.

Both data routes accept optional `commodity_id` and `grade_id` UUID filters.
They must belong to the credential's tenant with the correct catalog kind; when
both are provided, the grade must belong to that commodity. Inactive catalog items
remain readable. Unknown/foreign/mismatched references return 404 without exposing
another tenant's data.

Movements additionally accepts `limit` (default 100, range 1–200) and opaque
`after=<next_cursor>`. Return the cursor unchanged with the same filters. Ascending
order is `(posted_at, source_id, commodity_id, grade_id)`; the full key prevents
skipping multiple dimensions of one source. Cursors are checked against tenant,
filters and an existing immutable movement anchor. They convey position, not
authority. Malformed, duplicate, empty or unknown query parameters, changed cursor
filters and foreign/invalid cursor anchors are rejected.

Errors use `{"error":{"code":"...","message":"..."}}`:

- 401 `UNAUTHORIZED`: missing/invalid/revoked device bearer.
- 403 `FORBIDDEN`: missing/expired/revoked inventory grant or wrong role/scope.
- 404 `NOT_FOUND`: unknown/foreign catalog reference or incompatible grade filter.
- 409 `INVENTORY_INACTIVE`: no approved cutover; `RETRY_REQUIRED`: transaction conflict.
- 422 `INVALID_REQUEST`: invalid query/cursor; `QUANTITY_OVERFLOW`: unrepresentable aggregate.
- 500 `UNAVAILABLE`: read could not complete; no partial result is returned.

## Consistency and boundaries

Reads follow business → membership → device → grant lock order. The business lock
serializes with M1 posting/cutover and provisioning; row locks fence revocation.
One stock response includes all legs of a committed adjustment or none, with
`observed_at` captured while locked. Data is last observed, not guaranteed current
after response. This coarse lock can make reads wait behind purchase/finance writes.

Each movement page is independently consistent. Pagination is **not a frozen
export**, change feed or exactly-once sync protocol: later pages can see new
commits, and clock changes can insert sources before an earlier cursor. Separate
stock/history requests need not share an observation. A complete later
reconciliation must refresh from the start; there is no retained database snapshot,
upper watermark or inventory offline repository in M2.

M2 introduced no write/cutover endpoint; M3 adds the operations documented above,
without a cutover endpoint. M1 opening/exclusion, PRICE-only zero effect,
exactly-once posting, overflow checks and blocked negative stock/historical weighing
adjustments remain unchanged. Android, sorting, shrinkage, transfers and sales are
outside this milestone.

## Verification

`inventoryapi/protocol_test.go` covers query/cursor boundaries.
`purchase/inventory_api_integration_test.go` exercises real HTTP/PostgreSQL grants,
inactive state, OWNER/ADMIN, exact >2^53 grams, same-source pagination, scoped filters,
tenant isolation, immutable history after price/weight adjustments, expiry/revocation/
audit, stock snapshot consistency during grade correction, and 000010 rollback/
reapply/refusal preserving M1 data. Only disposable test businesses activate cutover.

Local verification (2026-10-14):

- `go test ./internal/inventoryapi` and all seven `TestInventoryAPI*` PostgreSQL
  integration tests passed; `npm run check:backend`, `check:generated` and
  `check:source` passed.
- The integration run with `-race -tags=integration ./...` found one old rollback
  fixture dropping migration 000006 while 000010 still referenced its grant guards.
  All other tests passed without reported races. The fixture now rolls dependencies
  back in order; its targeted race rerun (`TestPurchaseAPIMigrationRollback`) passed.
- Fresh disposable Compose PostgreSQL applied 000001–000010, rolled all down,
  reapplied all, and accepted repeated up with no change. The populated M1
  preservation and issued-grant rollback refusal are covered by the API tests above.
- The broad infrastructure command stopped at that initial fixture failure;
  remaining migration checks were completed separately, without rerunning passed
  regressions. Container health/brand-transition checks were not repeated for M2.
  No Android run, real-business activation, backfill or hosted-CI polling occurred.
