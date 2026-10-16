# Phase 4 M3 — Sales and customer receivable API

`internal/salesapi` and additive migration **000014** expose the
[M1 commercial foundation](SALES_FOUNDATION.md) and
[M2 atomic posting](SALES_POSTING.md). No Android, bank execution, return,
correction, discount, tax, credit/refund or production activation is included.

## Independent authorization

Only currently authorized OWNER/ADMIN memberships may receive a fresh Sales
credential. Purchase, Supplier Finance, Inventory and FIELD_WORKER credentials gain
no Sales/Receivable permission. Explicit independent scopes:

| Scope | Access |
| --- | --- |
| `sales.read` | Customer, draft/detail/review reads and all commercial API receipts in this business |
| `customer.write` | Customer revision commands and this device's customer receipts |
| `sales.write` | Draft/review/finalize commands and this device's corresponding receipts |
| `receivable.read` | Customer balances, immutable history and all payment receipts in this business |
| `customer.payment` | Record received payments and recover this device's payment receipts |

Write scopes imply no general read permission. Payment receipts deliberately omit
current/after balances, customer contact data and unrelated history. Commercial
write receipts contain only the accepted command's identity/result; final receipts
are exactly the M2 receipt. Possession of `sales.read` does not expose payment
receipts or receivable totals. A writer without cached/source data needs separately
approved read access to fetch it; writes are not a backdoor read workflow.

Provision through the existing operator-only private-file pattern:

```sh
# Set SALES_PILOT_MAX_GRANT_HOURS explicitly to an approved 1..720 value first.
npm run dev:provision-sales -- --action issue --business-id <uuid> --user-id <uuid> --role OWNER --capabilities sales.read,customer.write,sales.write,receivable.read,customer.payment --expires-at <RFC3339> --operator <ref> --approval <ref> --reason <reason> --output ../.cache/sales-device.json
npm run dev:provision-sales -- --action revoke --business-id <uuid> --device-id <uuid> --operator <ref> --approval <ref> --reason <reason>
```

There is no default duration, renewal in place, public issuance or automatic
activation. The caller verifies identity/delegation out of band. Issuance creates
a fresh bearer, stores only its hash and writes its sole copy to an owner-only
private file before commit (Windows ACL/POSIX 0600). Scope/expiry changes require
a new credential. Revocation is permanent; membership role changes revoke with
immutable audit even when the role later returns. Never print/commit credentials.

Every read, write, receipt and replay uses business → membership → device → grant
locking and checks tenant, current role, revocation, capability and server-clock
expiry. Expiry is rechecked before commit; new command/payment SQL triggers also
check authorization at deferred commit. Device and grant revocations serialize
with requests. Privileged database/operator access is outside the bearer boundary.

## Routes and envelopes

All routes below are under `/v1/sales`, require `Authorization: Bearer …`, return
JSON and `Cache-Control: no-store`. POSTs return HTTP 200 for both initial acceptance
and identical replay. Bodies are limited to **1 MiB**; unknown fields, duplicate
keys, trailing JSON and null required scalars reject. IDs are canonical lowercase,
nonzero UUIDs. Integer fields reject fractions, exponents, strings and overflow.
Clients must preserve int64 JSON numbers without JavaScript Number conversion.

| Method / route | Required scope / response |
| --- | --- |
| `GET /capabilities` | Any valid Sales grant; access identity/scopes/expiry, inventory and receivable ACTIVE/DISABLED states |
| `GET /customers?limit=100&after=…` | `sales.read`; current profiles in `items`, `next_cursor` |
| `GET /customers/{id}` | `sales.read`; current profile/revision |
| `POST /customers/commands` | `customer.write`; CUSTOMER receipt |
| `POST /drafts/commands` | `sales.write`; DRAFT receipt |
| `GET /drafts/{sale_id}` or `/details/{sale_id}` | `sales.read`; draft, state, review candidate/error and final snapshot/receipt when accepted |
| `POST /reviews` | `sales.write`; REVIEW receipt |
| `GET /reviews/{review_id}` | `sales.read`; immutable canonical review, actor, revisions/hash/total/time |
| `POST /finalizations` | `sales.write`; original M2 FINALIZE receipt |
| `GET /receivables/{customer_id}` | `receivable.read`; business/customer and exact `receivable_rupiah` |
| `GET /receivables/{customer_id}/history?limit=100&after=…` | `receivable.read`; immutable effects and `next_cursor` |
| `POST /payments` | `customer.payment`; immutable PAYMENT receipt |
| `GET /receipts/{kind}/{operation_id}` | Matching reader scope, or matching write scope plus original device |

Receipt kinds are uppercase `CUSTOMER`, `DRAFT`, `REVIEW`, `FINALIZE`, `PAYMENT`.
Each POST takes exactly one corresponding nested payload plus:

```json
{
  "business_id": "11111111-1111-4111-8111-111111111111",
  "device_id": "22222222-2222-4222-8222-222222222222",
  "operation_id": "33333333-3333-4333-8333-333333333333",
  "reason": "Uang pembayaran telah diterima",
  "payment": {
    "source_id": "44444444-4444-4444-8444-444444444444",
    "customer_id": "55555555-5555-4555-8555-555555555555",
    "amount_rupiah": 705,
    "occurred_at": "2026-10-16T09:00:00+08:00"
  }
}
```

Actor is derived from the authenticated membership; a client-supplied actor is
not accepted. Business/device must match the bearer. Reason is required, nonblank,
at most 500 UTF-8 bytes. Payloads:

- `customer`: `id`, expected prior `revision` (0 creates), `name`, optional nullable
  `phone`, `address`, `notes`, required boolean `active`. Existing M1 size rules
  apply. Updates append audited versions; no deletion or mutable balance.
- `draft`: `id`, expected prior `revision` (0 creates), `customer_id`, `segments`.
  Each segment has `id`, `commodity_id`, `grade_id`, positive integer `grams`,
  nullable `rupiah_per_kg`, boolean `zero_confirmed`, and `zero_reason`. Zero price
  requires explicit confirmation/reason; null means unpriced. All M1 validation,
  segment limits and per-segment half-up rounding remain unchanged.
- `review`: `sale_id`, stable `review_id`, `draft_revision`, `review_hash`. Read the
  current `review_candidate` (canonical/hash/total), or calculate the M1 canonical
  document from complete source data. Unreviewable drafts return null candidate
  plus `review_error`; they remain readable for correction.
- `finalize`: the review fields plus `customer_id`, `source_id` equal to sale ID.
  Finalization **still requires the same actor who created the latest valid review**.
  An ADMIN cannot finalize another actor's review without reviewing it themselves.
- `payment`: stable `source_id`, `customer_id`, positive integer `amount_rupiah`,
  required RFC3339 `occurred_at`. Client time is audit evidence, not ordering or
  authorization. Store UTC normalization; PostgreSQL timestamps have microsecond precision.

CUSTOMER/DRAFT receipts contain business/operation/entity/revision and ACCEPTED.
REVIEW receipts contain business/operation/sale/review/revision/hash and REVIEWED.
FINALIZE returns the unchanged M2 receipt. PAYMENT receipts contain business,
operation/source/customer/device/actor, amount/reason, occurred/accepted times and
ACCEPTED. `sales_api_operations` is immutable command audit and receipt storage.

## Posting and retry safety

The API owns one authorized outer transaction. M1 Store methods use savepoints
inside it; `sales.Store.Finalize` is the sole commercial posting path. Authorization,
domain changes and API receipt commit together after the final expiry check. No
second SALE_OUT or final-sale posting implementation exists.

Customer payments append one `PAYMENT` effect with a negative delta and matching
nonzero entry. Under the same business lock, SQL checks positive outstanding and
`0 < payment <= outstanding`; concurrent payments cannot create credit. Final sale,
prices, original entries and SALE_OUT remain unchanged. Effect, entry, payment
audit and receipt are atomic. Customer inactivity does not erase obligations or
prevent settlement. A zero/nonpositive outstanding never accepts payment.

Payment requires only committed ACTIVE customer receivable cutover. Finalization
still requires both ACTIVE inventory and receivables. Customer master/draft/review
work before activation. Inactive receivable reads/writes return 409
`CUSTOMER_RECEIVABLE_INACTIVE`, not zero; finalization may also return
`INVENTORY_INACTIVE`. No route or provisioning command activates either subsystem.

Operation namespaces remain independent per business: CUSTOMER versus DRAFT versus
REVIEW versus FINALIZE versus PAYMENT. Preserve command kind on receipt lookup.
Identical typed content/device/actor returns the original receipt, even after later
business changes. Changed content/device rejects. Existing internal M1/M2 operation
IDs cannot be adopted as a new device command. Payment source IDs are unique within
business/payment, independent of transport operation IDs. A second operation cannot
reuse the source. Same real cash event recorded under entirely new source and
operation IDs requires human reconciliation; automatic semantic deduplication is
not claimed.

After timeout/response loss, GET the original kind/operation receipt or retry the
same complete request. Never allocate new IDs to guess the result. A separately
authorized reader may reconcile after device loss/revocation; it may not replay
another device's command. Pre-M3 internal final receipts remain available in sale
detail, without manufacturing a new API operation/device association.

## Reads, pagination and errors

Balances are sums of customer entries, never receipt snapshots or mutable columns.
History includes OPENING, SALE and PAYMENT effects, including zero sales, with
source/customer, signed amount, actor/reason and server posting time. SALE/PAYMENT
items include `operation_id` for receipt reconciliation; OPENING has null. Page order is
`posted_at, kind, source_id`. Cursor binds business and customer; limit is 1–200.
Customer-list cursor is the last customer UUID, ordered ascending. Unknown,
duplicate or empty query parameters reject. Each page is transactionally consistent;
multiple pages are not a frozen export, and current customer versions may change.

Errors use `{"error":{"code":"…","message":"…"}}`:

- 401 `UNAUTHORIZED`: invalid/revoked bearer.
- 403 `FORBIDDEN`: missing/expired/revoked grant, role/scope/device/tenant mismatch.
- 404 `NOT_FOUND`: missing scoped entity/receipt/source.
- 409 `CUSTOMER_RECEIVABLE_INACTIVE`, `INVENTORY_INACTIVE`, `STALE_REVIEW`,
  `OPERATION_REUSED`, `SOURCE_ALREADY_RECORDED`, `INSUFFICIENT_STOCK`,
  `INSUFFICIENT_OUTSTANDING`, `RETRY_REQUIRED`.
- 422 `INVALID_REQUEST`, `INVALID_STATE`, `AMOUNT_OVERFLOW`.
- 500 `UNAVAILABLE`: outcome requires receipt reconciliation before a new action.

Migration down refuses issued access/command/payment history. An unused M3 can
roll back/reapply while preserving M1/M2 customer, sale and ledger data. Actual
cutover and correction/recovery policies remain separately supervised work.

## Local verification

Verified on 2026-10-16 using disposable PostgreSQL 17.11 schemas/businesses:

- Seven new PostgreSQL HTTP/service tests cover lifecycle, same-reviewer enforcement,
  partial/full payments, replay/response-loss recovery, receipt-history linkage,
  independent scopes/modules/devices/tenants, expiry/revocation, concurrent payment,
  atomic receipt failure, inactive subsystems, stale review, strict body/query
  validation, amounts above 2^53 and migration preservation of accepted M2 history.
- Fixture reconciliation: Rp700 opening + Rp1,005 sale − Rp705 partial payment
  − Rp1,000 full payment = **Rp0**. Sale stock remains **−1,003 g**; payments do not
  change movements. Duplicate delivery creates no extra payment or ledger effect.
- One affected PostgreSQL regression passed Purchase/Finance/Inventory, Timbang
  and Sales M1–M2. Targeted concurrent-payment `-race` passed in the pinned Linux
  Go image. New API tests were not repeated as a full regression.
- Migrations 1–14 up/down-all/up/repeated-up, separate populated-M2 preservation,
  backend format/vet/unit/build, sqlc reproducibility, source and formatting checks
  passed. The JSON unit test rejects noninteger/overflow/null/duplicate input.

Initial provisioning validation had the wrong scope-count limit; it was corrected
to five while retaining the 720-hour ceiling. Fixture expiry now uses PostgreSQL
time to avoid host/server clock skew; runtime authorization was not relaxed.
Affected tests were rerun. One final targeted lifecycle run verified the added
operation IDs in history. Disposable resources were removed; no real cutover,
Android/emulator, dependency upgrade or hosted-CI polling was performed.
