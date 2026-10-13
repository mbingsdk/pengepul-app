# Phase 1B.2 M2 — Supplier Finance API

Implemented by `internal/supplierfinance`, using the unchanged M1
[`supplierledger`](SUPPLIER_LEDGER.md) domain and migration 000007. Migration
000008 adds separate finance grants, immutable grant audit and operation receipts.
No balances are stored in mutable columns. No endpoint or executable activates
a cutover; migration, startup and credential provisioning leave it disabled.

## Access and provisioning

An existing purchase grant or FIELD_WORKER bearer grants **no finance access**.
An independently verified operator must issue a fresh credential to an existing
OWNER/ADMIN membership with explicit scopes:

| Scope | Allows |
| --- | --- |
| `finance.read` | Position, complete history, any same-business finance receipt |
| `payment.record` | Record payment; recover this device's payment receipts |
| `advance.record` | Record kasbon; recover this device's advance receipts |
| `advance.apply` | Apply kasbon; recover this device's application receipts |

Write scopes include their own receipts and the recorded `position_after` snapshot;
they do not grant general position/history reads. Issuance has no default
capabilities or duration. The
operator sets approved `FINANCE_PILOT_MAX_GRANT_HOURS` (1–720), an explicit expiry,
verified existing user/role, operator, independent approval and reason. Example
arguments (replace placeholders; set the environment variable using your shell):

```sh
npm run dev:provision-finance -- --action issue --business-id <business-uuid> --user-id <owner-or-admin-uuid> --role OWNER --capabilities finance.read,payment.record,advance.record,advance.apply --expires-at <RFC3339-expiry> --operator <operator-ref> --approval <verification-ref> --reason <reason> --output ../.cache/finance-device.json
npm run dev:provision-finance -- --action revoke --business-id <business-uuid> --device-id <finance-device-uuid> --operator <operator-ref> --approval <verification-ref> --reason <reason>
```

Output paths are relative to `backend/`; the example writes to the ignored root
`.cache/` directory. The private output contains the only bearer copy; owner-only Windows ACL / POSIX
0600 handling is shared with purchase provisioning. PostgreSQL stores only its
hash. Never put the bearer in shell arguments, logs, git or chat. No HTTP issuance,
renewal or role promotion exists. Scope/expiry changes require a fresh issuance;
revoke the previous grant explicitly. Revocation is permanent. Membership role
changes revoke grants and append audit, even if the role is later restored.

Every request, including receipt retrieval/replay, checks current tenant,
membership, device, scope, grant revocation and server-clock expiry. Transactions
lock business → membership → device → grant, in the existing purchase order;
expiry is checked again before commit. Revocations serialize with in-flight
transactions. Database/operator credentials remain privileged.

## HTTP contract

All routes require `Authorization: Bearer …`, return JSON with `Cache-Control:
no-store`, and use the credential's business scope. Money is an exact JSON integer
Rupiah within signed int64. Clients must use integer-capable decoding (ordinary
JavaScript `Number` cannot represent all supported values).

| Method / route under `/v1/supplier-finance` | Response |
| --- | --- |
| `GET /capabilities` | `access` (identity, scopes, expiry), `cutover_state`, `policy_version` |
| `GET /suppliers/{supplier_id}/position` | `business_id`, `supplier_id`, `position` |
| `GET /suppliers/{supplier_id}/history?limit=100&after=…` | `business_id`, `supplier_id`, `items`, `next_cursor` |
| `POST /operations` | Immutable accepted receipt, HTTP 200 on initial acceptance and replay |
| `GET /operations/{operation_id}` | Same accepted receipt; independent `finance.read` grant supports supervised recovery |

`position` contains `payable_rupiah`, `available_advance_rupiah` and
`net_position_rupiah` (= payable − advance). Negative payable/net are preserved
credits. Inactive businesses receive **409 `FINANCE_INACTIVE`** on financial
writes and position/history reads; the API does not misrepresent unknown opening
positions as zero. Capabilities can report `DISABLED` without activation.
Missing or foreign supplier/receipt/source returns 404. Inactive suppliers remain
readable/payable so historical obligations can be settled.

History includes every immutable M1 effect, including opening, purchase base,
signed/zero adjustment, payment, advance and application. Fields include kind,
source/operation IDs, supplier, actor, reason, deltas, server `posted_at`, purchase
version or advance reference, and M2 record `occurred_at`/`device_id` where present.
`available_from_source_rupiah` is an explicitly current projection for ADVANCE or
OPENING sources, not a mutation of the historical effect. Pagination is ordered by
server posting time/kind/source ID, limit 1–200. Pass the opaque `next_cursor`
unchanged; empty means end. Each page is consistent under the business lock;
multiple pages are not a frozen export while new operations arrive.

Example explicit payment operation:

```json
{
  "business_id": "11111111-1111-4111-8111-111111111111",
  "device_id": "22222222-2222-4222-8222-222222222222",
  "operation_id": "33333333-3333-4333-8333-333333333333",
  "source_id": "44444444-4444-4444-8444-444444444444",
  "supplier_id": "55555555-5555-4555-8555-555555555555",
  "kind": "PAYMENT",
  "amount_rupiah": 2000000,
  "reason": "Pembayaran tunai yang telah dikonfirmasi",
  "occurred_at": "2026-10-13T09:00:00+08:00"
}
```

Kinds are `PAYMENT`, `ADVANCE`, `ADVANCE_APPLICATION`. Application additionally
requires `advance_kind` (`ADVANCE` or `OPENING`) and `advance_source_id`, identifying
one existing same-business/same-supplier source. These fields are forbidden on
the other kinds. Amount must be positive; reason is nonblank, at most 500 UTF-8
bytes. UUIDs must be nonzero. `occurred_at` is client-reported audit time, never
ordering, authorization or cutover authority. Unknown fields, trailing JSON,
decimal/exponent/quoted/null/overflowing amounts are rejected. Body limit is 8 KiB.

A receipt contains `operation` (normalized accepted request), `actor_id`, server
`accepted_at` and `position_after` (the three balances at acceptance). This snapshot
is audit evidence, **not** the source for current balances; later adjustments do
not rewrite it. Read the position endpoint for the current ledger sums.

## Posting, retries and signed credits

Clients allocate and retain both stable financial `source_id` and transport
`operation_id` before submission. Canonical typed JSON normalizes UUID case and
timestamp timezone, preserves exact integers/reason and hashes with SHA-256.
Same business/operation ID plus same device/content returns the original receipt,
even after later payments or adjustments. Changed content/device is rejected.
Another operation ID cannot post the same `(business_id, kind, source_id)` again.

The business lock serializes purchase and finance writes. Effect, ledger legs,
audit intent and receipt commit together. Failed receipt insertion or overflow
rolls everything back. SQL independently verifies tenant/source/actor/grant and
that the receipt references an effect created in the same transaction.

Payment subtracts the explicit amount from payable; partial/full payment is the
same operation. There is no racing `pay_all` shortcut. Overpayment or a later
negative purchase adjustment may produce a signed credit. Advance increases the
separate advance account. Application reduces both accounts and checks aggregate
advance, the chosen source's remainder and positive payable. It never nets
automatically, borrows another supplier's advance, or clamps negative balances.
Both accounts and their net must fit int64, using wide checked intermediates.

On timeout, lost response, 500 or `RETRY_REQUIRED`, look up the original receipt or
retry the **same IDs and exact request**. Do not create a new payment to guess the
outcome. After credential loss/revocation, an independently approved reader can
reconcile the receipt/history; it cannot replay another device's write. Recording
the same real-world cash event under *new source and operation IDs* cannot be
detected automatically; supervised reconciliation remains required.

Errors use `{"error":{"code":"…","message":"…"}}`:

- 401 `UNAUTHORIZED`: missing/invalid/revoked bearer.
- 403 `FORBIDDEN`: absent/expired/revoked grant, wrong role/scope/device/tenant.
- 404 `NOT_FOUND`: unknown scoped supplier, source or receipt.
- 409 `FINANCE_INACTIVE`, `OPERATION_REUSED`, `SOURCE_ALREADY_RECORDED`,
  `INSUFFICIENT_ADVANCE_OR_PAYABLE`, `RETRY_REQUIRED`.
- 422 `INVALID_REQUEST`, `INVALID_AMOUNT`, `INVALID_STATE`, `AMOUNT_OVERFLOW`.
- 500 `UNAVAILABLE`: outcome may need receipt reconciliation.

No payment reversal/refund endpoint, external transfer execution, Android finance
repository/UI, inventory, sales or new infrastructure is included. Incorrect
accepted financial records require a future reviewed append-only correction
operation; never edit ledger rows. Actual cutover and pilot duration remain
separately approved operational decisions.

## Verification

The subsequent [Android M3 data layer](SUPPLIER_FINANCE_ANDROID.md) consumes these
unchanged contracts with independent finance enrollment and durable receipt
recovery. Its real Android/PostgreSQL harness is `npm run verify:finance-android`.

`npm run verify:phase0` runs the full build/regression suite and fresh PostgreSQL
migrations up/down/up; `npm run verify:infra:race` repeats the PostgreSQL suites
with Go's race detector. Tests activate only disposable fixture businesses. They
exercise scope/role/expiry/revocation, inactive cutover, tenant isolation, both
cutover policies, partial/full payments, signed adjustments/credits, immutable
history and receipts, duplicate delivery, lost HTTP response, concurrent source
replay/advance consumption, arithmetic boundaries and receipt-failure rollback.
Rollback 000008 refuses to erase issued grants or financial receipts; unused
installations can roll back while retaining all M1 purchase/ledger contracts.

Local verification on 2026-10-13 passed:

- Two exact-integer/canonical request unit tests and nine finance PostgreSQL HTTP
  integration tests, alongside all existing weighing/purchase/ledger tests.
- `npm run verify:phase0`: clean npm install, Go format/vet/test/build, web
  typecheck/lint/6 tests/build, Android debug/release/JVM/lint/test APK, sqlc/source
  checks, fresh Compose/migration round trip and health outage/recovery; npm audit
  reported zero vulnerabilities.
- `npm run verify:infra:race`: all integration tests twice around eight migrations
  down/up/repeated-up, with the race detector; no race failures.
- `npm run verify:purchase-android`: existing Android repository/server lifecycle
  and signed adjustments with financial cutover disabled.
- `npm run test:android:device`: 25 tests passed on disposable API 35 emulator,
  zero skipped or failed. `git diff --check` passed.

An initial SQL trigger CASE-expression syntax error was corrected before these
passing migration runs. No test, lint or financial invariant was weakened. No
dependency versions changed. Development/pilot businesses were not activated.
Hosted CI for the resulting commit is reported separately in the completion report.
