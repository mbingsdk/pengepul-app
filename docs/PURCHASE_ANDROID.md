# M3 Android offline purchase data layer

M3 implements data persistence and synchronization, without purchase UI or new
runtime dependencies. M1 math/hash fixtures and M2 commands remain authoritative.
No payments, ledger, balance, inventory or other external effects are emitted.

## Room and transaction boundary

`PURCHASE_MIGRATION_2_3` adds 14 tables: `purchase_access`, `purchase_sources`,
`purchase_source_entries`, `purchase_source_heads`, `purchase_headers`,
`purchase_segments`, `purchase_prices`, `purchase_selections`,
`purchase_assignments`, `purchase_versions`, `purchase_adjustments`,
`purchase_outbox`, `purchase_receipts`, and `purchase_conflicts`.
Every row has business scope. Composite foreign keys, uniqueness and SQLite
triggers protect source membership, tenant boundaries, version chains, immutable
history and queued intent. Integer-type guards also reject SQLite REAL values;
INTEGER affinity alone would not enforce exact persisted Rupiah/grams.
Original schema 1/2 files and weighing tables are
unchanged; migration adds tables/indices/triggers without destructive fallback.
Both current and legacy installation paths use this migration. Credentials and
installation identifiers are not rewritten.
Downgrading an existing schema-3 database to a schema-2 APK is unsupported; no
destructive downgrade path is provided.

Each repository command commits its domain mutation, immutable request bytes,
SHA-256 request hash, predicted receipt and outbox row in one Room transaction.
The caller must retain a Save intent's operation UUID until that intent finishes;
replaying it returns the same local result, and changed intent is rejected.
Derived entity UUIDs remain stable. Expected revisions never silently advance.
Arithmetic, source hashes and review digests reuse M1's exact integer domain.
Commercial versions retain full canonical membership/pricing and signed deltas.

## Repository surface

`PurchaseRepository` exposes `createPurchase`, `createSegment`, `assignPackages`,
`setPrice`, `review`, `finalizePurchase`, `cancel`, `reopen`, `refreshSource`,
`createAdjustment`, `applyAdjustment`, `cancelAdjustment`, `summaries`, and
`history`. Segment/assignment/price/review methods accept an optional adjustment
ID. `summaries` exposes local lifecycle, accepted revision, sync status and
`sourceChanged`. Access is checked on commands and query emissions.

Finalization creates an immutable local version and `FINALIZED` header while
`syncState=PENDING`. `acceptedRevision` advances only after the server's matching
receipt commits locally. `SYNCED` means all local revisions are acknowledged.
A locally final proposal rejected by the server remains immutable for examination;
it is not silently reopened, repriced or replaced. `CONFLICT` and `ACCESS_REQUIRED`
retain queued bytes and history. No automated reconciliation/takeover is provided.

## Source cache

`PurchaseSources.download` uses the narrowly added
`GET /v1/purchases/sources/{session_id}` manifest. The reason and wire contract are
in [PURCHASE_API.md](PURCHASE_API.md). Network reads complete before the Room
transaction. Count, entry uniqueness/sequence, integer weights, revision and M1
canonical hash must agree; invalid or interrupted imports publish nothing.
Separate immutable source tables never overwrite the field device's weighing
workspace. Canceled entries stay in source history. Missing data returns
`SourceAvailability.Missing` with an actionable download message, never zero weight.

Newly imported revisions mark summaries stale and block pricing/review/finalize
against the old source. Explicit `refreshSource` clears draft assignments for
reselection. A finalized purchase uses an explicit WEIGHING adjustment instead.
Offline devices cannot discover corrections they have not downloaded; current
server revision checks prevent accepting stale work. No background auto-refresh
rewrites a draft or final proposal.

`copyLocalWeighing` creates a separate snapshot from the owning local weighing
workspace and binds it to the exact current finalization/correction operation.
Sync waits for that operation's `ACKNOWLEDGED` state, not connectivity or an
unrelated earlier finalization. Failed prerequisites block dependent purchases.

## Access and sync

Operator-only `AppContainer.enrollPurchase` verifies M2 capabilities and stores
the purchase bearer in a separate per-business Android Keystore-encrypted store.
It does not replace weighing credentials, elevate FIELD_WORKER, or add login UI.
Cached OWNER/ADMIN capabilities are advisory; offline checks bound access by the
server grant duration and local elapsed wall time, rejecting clock rollback.
Known role/grant rejection invalidates the cache. Server authorization remains
authoritative and is checked again during every operation, including retry.
Grant renewal can resume retained access-blocked work on the same device/context;
changing writer identity requires the separately reviewed supervised recovery.

`PurchaseWork` uses distinct `purchase-upload` and `purchase-recovery` WorkManager
names, connectivity constraints, exponential retry backoff and 15-minute recovery.
App startup also enqueues recovery. `PurchaseSync` bounds each execution to 200
queued operations per business and processes only the earliest unacknowledged
operation per purchase. Separate worker instances may deliver the same head;
original IDs/bytes and durable receipts make that safe. HTTP 408/429/5xx or IO
failure retry. Semantic errors preserve a conflict and block later operations in
that purchase; unrelated purchases/weighing remain independent. HTTP 401/403
retains work as access-required. Receipt IDs, revisions, lifecycle, digest and
exact integer totals must match the local prediction before acknowledgement.
Server totals are authoritative; a mismatch requires examination, never coercion.

## Reproducible acceptance

On a disposable running emulator, set `ANDROID_SERIAL` (and `ANDROID_HOME` if
needed), then run:

```sh
npm run verify:phase1-weighing
npm run verify:purchase-android
```

The latter builds/checks Android, creates a unique Compose PostgreSQL project,
and runs the explicitly tagged Go `TestAndroidPurchaseAcceptance`. All six
existing migrations are applied in its isolated test schema. A separate field
credential creates/finalizes 23 entries through the real Phase 1A API. A fresh
OWNER grant imports the complete manifest into a dedicated Room database. The
harness disconnects adb forwarding to the API, then the repository creates
two price segments and provisional/final versions offline, reviews and finalizes
Rp 8,659,700 locally. No purchase exists on the server at this point. The harness
force-stops the app, reopens/syncs through Retrofit to Go, and compares PostgreSQL
totals, 23 memberships, receipts and Go/Kotlin canonical request hashes. A second
force-stop/sync must retain exactly one purchase and one commercial version.
It then applies PRICE adjustments with deltas +Rp 1,082,400, -Rp 1,082,400 and
Rp 0, checking all 23 operation receipts/hashes, four immutable versions and
another duplicate sync. The original commercial total remains unchanged.

Disposable credentials travel over adb stdin into private test files; no token
is printed or put in process arguments. Cleanup removes only harness files,
database, port forwarding and its own Compose resources. Never run this harness
on a pilot's emulator/installation: instrumentation tests intentionally use
synthetic credentials. Normal device tests run the same 23-entry repository
scenario with a fixture transport, plus migration/concurrency/conflict cases.

M4 owns purchase screens, source/status messages and supervised enrollment UX.
M5 still requires two-device and operator recovery drills and hosted CI evidence.
M3 does not make a lost writer transferable or approve real-money rollout.
