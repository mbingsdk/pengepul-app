# Phase 3 M4 — Android inventory workflows

Native Compose **Stok**, reachable from Pembelian, uses the existing
[read API](INVENTORY_API.md) and [operations API](INVENTORY_OPERATIONS.md).
`inventory/data/InventoryRepository` is the only Android operation path. No backend
domain, PostgreSQL migration, cutover mechanism or runtime dependency changes.

## Storage and access

Room **5→6** adds inventory access, catalog, last-known snapshot/quantities,
immutable history, intent, outbox, receipt, issue and draft tables. Existing
Timbang/Pembelian/Finance tables remain unchanged. Business keys, foreign keys,
unique source identity and triggers protect immutable records and integer grams.
Draft text is unvalidated input; review parses Long grams exactly using checked
BigInteger intermediates. Kg allows comma/dot decimals, at most three fractional
digits, no thousands separators or exponents.

OWNER/ADMIN enrollment verifies the dedicated capability response/server time
before storing the bearer in separate Keystore alias `lame_inventory_device` and
`inventory_credentials` preferences. Purchase/Finance grant no stock access.
Read/sort/shrinkage scopes are independent. Write-only grants see catalog metadata
and their permitted own receipts, never stock/history or hidden-cache availability
errors. FIELD_WORKER, expiry, revocation, identity changes and backwards clock fail
closed. Offline cached access permits intent only; server authorization is mandatory.

DISABLED or `INVENTORY_INACTIVE` disables actions and hides active stock data.
No activation/backfill path exists. Replacing a business's enrolled device/user is
blocked: reconcile pending IDs with the operator before supervised recovery. Never
clear data or issue a new ID to guess an unknown server outcome.

## Durable operations and presentation

One Room draft per business retains operation/source IDs and EDIT/REVIEW/SAVED state.
Confirmation checks the exact reviewed form and atomically stores immutable payload,
hash, intent, outbox and SAVED state. Double taps reuse it; closing the form retains
intent/receipt/history. Sorting requires unique positive result grades in the source
commodity and explicit nonnegative loss, input = outputs + loss. Susut is positive
with a reason. Visible cached stock checks gross availability; absent snapshots are
unknown, with server-authoritative validation. Pending operations never alter cache.

Separate `inventory-upload`/`inventory-recovery` WorkManager jobs look up the original
receipt before every POST, retaining IDs and bytes across response loss/restart.
Only an exact operation/actor receipt acknowledges the intent. Concurrent workers
use server idempotency and atomic Room receipt storage. Rejections remain recorded;
the earliest conflict blocks that business's later queue conservatively. Other
businesses continue. Force-stop suspends Android work until reopening schedules
recovery. No automatic compensation, conflict deletion or replacement operation.

Every refresh restarts history pagination at the beginning, validates tenant,
duplicates/cursors and immutable content, then atomically publishes the downloaded
stock response. Interrupted refresh retains the prior snapshot. Pages are independent
observations, not a frozen export; stock/history can represent different moments and
are never reconciled by summing pages. Older-started responses cannot overwrite a
newer local refresh. Pilot catalog/history downloads stop safely at 100,000 rows.

State/ViewModel, composables and domain/persistence are separate. Lame tokens and
official logo remain. Scroll/IME insets support narrow screens and large text.
**Stok terakhir diketahui** includes refresh time; signed history, multi-grade
sortir, susut, review, receipt and local/pending/accepted/conflict/access-required
states are visible without optimistic stock. No sales, transfer or compensation UI.

## Verification

- `InventoryProtocolTest`: exact grams, overflow, mass balance and receipt matching.
- `InventoryPersistenceTest`: 5→6 migration/pending Finance preservation, rollback,
  immutability, tenant/Keystore/scope isolation, pagination, restart, response loss,
  competing sync, expiry, inactive and conflict behavior.
- `InventoryUiTest`: Compose/ViewModel forms, 160% font/keyboard, FIELD_WORKER,
  write-only, inactive, stale cache, double tap, expiry/revocation and conflict.
- `npm run verify:inventory-android`: existing disposable harness, Android
  debug/release/JVM/lint, fresh PostgreSQL, explicitly approved test-only opening,
  real HTTP offline sorting, force-stop, committed-but-lost response, concurrent
  receipt recovery, shrinkage and original-request replay. Reconciliation:
  **10,000 g = 2,000 g source + 7,000 g result + 1,000 g loss**; additional **123 g**
  susut leaves **8,877 g**, exactly two operations/audits and four movements including
  opening, with no financial ledger effects. Harness resources are removed.

Use the configured JDK 17/SDK and an explicitly disposable running emulator via
`ANDROID_SERIAL`. `npm run test:android:device` retains Timbang/Pembelian/Finance
regression. Tests never activate development/pilot businesses or poll hosted CI.

Local verification, 2026-10-15: debug/release builds, lint (no issues) and all 23 JVM
tests passed. All 12 new inventory instrumentation tests passed (9 initial, then
3 additions plus one affected UI rerun); the unchanged 45-test device regression
passed once, with zero failures/skips. Emulator API 35 used 360dp width; inventory
UI tests opened the keyboard with 160% font. The five-stage real HTTP/PostgreSQL
acceptance above passed and cleaned its disposable resources. Source/secret audit,
changed-tool syntax/formatting and diff checks passed. The first harness launch
stopped before building because inherited ANDROID_HOME was invalid; selecting the
documented local SDK/JDK resolved it. No dependency versions changed.
