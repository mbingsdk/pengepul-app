# Phase 4 M4 — Android Penjualan dan Piutang

Native Compose screens use the existing Lame components and tokens, with a separate
ViewModel, Room repository, Keystore credential and WorkManager upload/recovery.
No dependencies, PostgreSQL migrations, backend domain rules or activation tools
are added. The API contract remains [SALES_API.md](SALES_API.md).

## Persistence and delivery

Additive Room **6→7** adds `sales_access`, `sales_cache`, `sales_snapshots`,
`sales_positions`, `sales_history`, `sales_operations`, `sales_outbox`,
`sales_receipts`, `sales_issues` and `sales_forms`. Existing tables are preserved.
Composite tenant keys, foreign keys and triggers seal operation identity, payload,
dependencies, accepted snapshots, receipts and history. Integer columns reject
SQLite REAL values. Typed JSON snapshots use strict Long quantities/amounts;
unvalidated form text is never an authoritative monetary or stock quantity.

`SalesRepository` owns refresh, review verification, local intent and form writes.
Intent bytes, SHA-256, command kind/operation ID, dependencies and outbox commit
together. Payment source identity is unique per tenant; sale finalization always
keeps source ID equal to sale ID. Dependent commands cannot send before prerequisite
receipts are stored. Every delivery looks up the original kind/operation receipt
before replay, including recovery after force-stop or a lost POST response.
Concurrent workers use the same immutable request and server idempotency.

Receipt identity, actor, amount, timestamps and review bindings must match before
acknowledgement. Final receipt totals also match the verified accepted review.
Receipt acknowledgement and subsequent snapshot hydration are separate: failed
hydration retains acceptance and retries the read. No receipt mutates cached stock
or receivable balances. UI shows **Saldo terakhir diketahui** and refresh time;
balance and paginated history are separate observations. History refresh starts at
the beginning, rejects repeated cursors/changed immutable records and publishes
only after all pages succeed (100,000-record safety cap).

UNKNOWN, receipt mismatches and denied access retain their identities for recovery
or supervised reconciliation. A new final cannot replace an unresolved or accepted
final. Explicit server `STALE_REVIEW`, `INVALID_STATE` and `INSUFFICIENT_STOCK`
rejections preserve their records but do not become permanent prerequisites for an
explicit re-review/correction. A new final attempt after definitive rejection still
uses the original sale source, current accepted review and server atomic posting.
There is no automatic replacement, compensation or final correction.

## Authorization and operational flow

Sales enrollment verifies an independent OWNER/ADMIN grant before saving its bearer
under `lame_sales_device`. Purchase, Finance and Inventory credentials confer no
Sales permissions. Each of `sales.read`, `customer.write`, `sales.write`,
`receivable.read`, `customer.payment` is checked independently. Cache expiry uses
server Date plus elapsed local time and rejects local clock rollback. The server
reauthorizes every operation; cached grants never authorize server posting.

Write-only access hides read-scoped customer lists, sale details, balances and
history, including previously cached values. It can inspect its own permitted
commands/receipts. M3 has no receivable-only customer discovery or sale-list route:
read-only users can load a verified customer/sale UUID; locally known records are
listed, and customer names require `sales.read`. Full review/finalization in this
UI requires both `sales.read` and `sales.write`, because it must verify complete
source snapshots. Missing read permission never causes a guessed review.

Customer and multi-segment sale drafts can be prepared offline before activation.
Locally queued customers are selectable for dependent drafts without being labeled
server-accepted. Draft review recomputes Go's canonical document and SHA-256 from
complete draft/customer revisions. The existing `PurchaseMoney.line` implements
half-up once per segment; sums and gram parsing are checked integers. Zero price
requires reason and confirmation; unpriced drafts cannot be commercially reviewed.

Review submission and finalization are separate explicit actions. An offline final
requires a verified server-accepted review, the same actor, current local source
bindings and last-known eligible grant plus both ACTIVE cutovers. The server checks
latest review/customer revision and stock again. Payment requires only ACTIVE
receivables, explicit confirmation that money was received and a stable cash-event
identity. A last-known positive balance may supply the full-payment amount, but the
server rejects overpayment or changed outstanding. No bank transfer is executed.

One durable EDIT/REVIEW/SAVED form per business retains IDs across navigation and
restart. Saving a confirmed form and its outbox is atomic; repeated confirmation
returns the same command. Closing a saved form never removes its intent/receipt.
The UI is Indonesian, scrollable and IME-aware. Revoked/expired access hides the
workspace without deleting queued work. There is no cutover button.

## Verification

- `SalesProtocolTest`: per-segment arithmetic, >2^53 exact values, overflow,
  zero-price rules, canonical source binding, strict integers and receipt matching.
- `SalesPersistenceTest`: schema 6→7, retained Inventory/Finance/installation data,
  tenant/Keystore/scope separation, expiry/revocation/inactive state, atomic rollback,
  immutable records, dependencies, same reviewer/stale snapshots, restart, response
  loss, concurrent recovery, partial/full payment and definitive-rejection handling.
- `SalesUiTest`: customer/dependent offline draft, explicit review/final actions,
  partial payment, double tap and receipt recovery, FIELD_WORKER denial, ADMIN
  write-only isolation, inactive actions and revocation. Runs at 360dp with 160%
  font scale, keyboard input and scrolling.
- `npm run verify:sales-android`: extends the existing disposable Compose/emulator
  harness. Real Go/PostgreSQL stages cover import, draft/review, offline final intent,
  committed-but-lost response, force-stop, concurrent receipt recovery and payments.
  **Rp700 + Rp1,005 − Rp705 − Rp1,000 = Rp0**. SALE_OUT remains **−1,003 g** in two
  commodity/grade movements after payment and every original request replay.
  Fixture cutovers exist only in the harness's new database; resources are removed.

Set `ANDROID_SERIAL` to a disposable emulator and use the SDK/JDK setup in
[DEVELOPMENT.md](DEVELOPMENT.md). The legacy installation variant uses the same
additive migration. Existing Timbang/Purchase/Finance/Inventory device tests remain
the regression suite. No hosted CI monitoring is part of local verification.

An integration defect in the old Android Inventory reader was reproduced with a
focused failing test: it rejected valid negative `SALE_OUT` history from M2. The
decoder now accepts that existing movement type, rejects positive SALE_OUT, and
labels it **Penjualan final**. Backend Inventory rules are unchanged.

Pilot limits remain: online enrollment and server review, supervised device/grant
replacement and ambiguous outcomes, one active local form per business, bounded
full-history refresh, and no refunds/returns/credit/final adjustments. Real device
performance and production readiness are not claimed. Android force-stop suspends
workers until app launch; Room retains the queue throughout.

### Local results — 2026-10-16

Debug/release builds, lint (no issues), 27 JVM tests, tooling/format/source-secret
checks and both six-stage real HTTP/PostgreSQL runs passed. The second integration
run followed the recovery/Inventory fixes and retained the exact reconciliation
above. Legacy debug/test builds and the targeted 6→7 migration test passed.

One proportional device regression ran 70 cases: 69 passed, zero skipped, and one
new concurrent-recovery assertion failed because a worker could correctly observe
ACKNOWLEDGED before making its own receipt lookup. The fixture now uses a barrier
to force both workers into recovery; the original lookup-count and exactly-once
assertions remain. Only that case and the tightened explicit re-review guard were
rerun: **2/2 passed**. The 57 existing device cases and the other new Sales cases
were not rerun. Final debug/release builds and lint passed after the guard change.
No unresolved local test failure remains; no production/pilot cutover, hosted-CI
polling or full backend regression was performed.
