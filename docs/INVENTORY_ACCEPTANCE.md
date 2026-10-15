# Phase 3 M5 — lean inventory acceptance

**PASS — local Inventory M1–M4 at `c7380bd`, audited 2026-10-15.** Existing
assertions and successful execution records cover the requested scope below.
No critical evidence gap or production defect was identified. This accepts the
implemented pilot scope, not production readiness or a real-business cutover.

## Reused evidence (no new M5 test executions)

| Milestone | Existing execution evidence |
| --- | --- |
| M1 `99c9500` | [Foundation verification](INVENTORY_FOUNDATION.md#verification): purchase deltas, immutable movements, opening/exclusion, overflow/atomicity, races and disposable migration round trip passed on 2026-10-14. |
| M2 `45601ca` | [Read API verification](INVENTORY_API.md#verification): seven PostgreSQL HTTP tests, authorization, exact reads, pagination/snapshot and migrations passed on 2026-10-14. The broad race run found an old rollback-order fixture failure; its targeted correction and fresh 1–10 migration round trip passed. The original failed run is not counted as a full pass. |
| M3 `1195d94` | [Operations evidence](INVENTORY_OPERATIONS.md#boundaries-and-evidence): nine new HTTP/PostgreSQL tests, SQL guards, 1–11 migration round trip, affected backend regression and targeted duplicate/consumption race tests passed on 2026-10-15. |
| M4 `c7380bd` | [Android verification](INVENTORY_ANDROID.md#verification): debug/release/lint, 23 JVM tests, 12 inventory instrumentation tests and 45 existing device regression tests passed on 2026-10-15. Five-stage real Android/Go/PostgreSQL acceptance passed; API 35 emulator, 360dp and UI font 160%/keyboard were exercised. |

The audit corroborated these records with existing ignored logs under `.cache/`:
`inventory-infra-race.log`, `inventory-api-targeted.log`,
`inventory-api-roundtrip.log`, `inventory-m3-targeted.log`,
`inventory-m3-regression.log`, `inventory-m3-reason.log`,
`inventory-real-acceptance.log`, `inventory-targeted-device.log`,
`inventory-additional-device.log`, and `inventory-legacy-regression.log`.
Logs are supplementary local artifacts; committed verification records and the
linked executable assertions are the repository evidence. The first M4 device log
uses the former test name `migrationFiveToSixRetainsFinanceDraftAndIdentity`;
the committed name below describes the unchanged pending-Finance preservation test.

## Acceptance matrix

COVERED means existing executed assertions were audited, not rerun in M5.
Room/UI tests use controlled transport unless identified as the real API harness.
Each function below belongs to the linked source file.

| Requirement | Existing test/assertion | Result |
| --- | --- | --- |
| Purchase inventory-in and adjustment | [Purchase integration][purchase]: `TestInventoryPurchaseExactQuantityReplayAndPriceOnly` posts 1,083,400 g from 23 packages across two prices without duplicating weight. `TestInventoryWeightGradeAndCanceledPackages` checks raw corrections have no effect until acceptance, weight/grade deltas, cancellation to zero and unchanged base version. | COVERED |
| PRICE-only without stock effect | [Purchase integration][purchase]: `TestInventoryPurchaseExactQuantityReplayAndPriceOnly` retains one movement and 1,083,400 g after repricing/replay. [Read API][read]: `TestInventoryAPIExactStocksAdjustmentAndImmutableHistory` retains stock items after repricing. | COVERED |
| Integer grams, immutable movement, overflow and atomicity | [Domain][domain]: `TestEffectivePackagesAndExactDelta`, `TestInventoryOverflowAndDirections`. [Operations][ops]: `TestInventoryOperationsDestinationOverflow`, `TestInventoryOperationsDatabaseGuardsAndRollback` reject overflow/direct invalid SQL and roll back injected audit failure. `TestInventoryOperationsMassBalanceAndShrinkage` rejects UPDATE/DELETE/TRUNCATE and late movement insertion. [Kotlin][protocol]: `exactKgAndOverflow`. [Room][room]: `draftRestartDoubleConfirmResponseRecoveryAndConcurrentWorkers` rejects REAL stock and immutable-record deletion. | COVERED |
| Sortir: input = output + susut | [Transformation][transform]: `TestTransformationMassBalance` covers multiple outputs, zero/nonzero loss, retained source grade, duplicate grades and unexplained loss. [Operations][ops]: `TestInventoryOperationsMassBalanceAndShrinkage`, `TestInventoryOperationsDatabaseGuardsAndRollback` prove API and independent SQL enforcement. | COVERED |
| Standalone shrinkage; negative-stock prevention | [Operations][ops]: `TestInventoryOperationsValidationAndAvailability` rejects insufficient gross input even when output returns to the source grade. `TestInventoryOperationsConcurrentConsumption` permits exactly one competing consumption; `TestInventoryOperationsMassBalanceAndShrinkage` checks shrinkage totals. [Real harness][harness] and [Android lifecycle][android] prove 123 g shrinkage and 8,877 g remaining. | COVERED |
| Authorization, separate scopes, tenants, expiry/revocation | [Read API][read]: `TestInventoryAPIExplicitAccessAndInactive`, `TestInventoryAPITenantIsolation`, `TestInventoryAPIRevocationExpiryAndAudit`. [Operations][ops]: `TestInventoryOperationsAuthorizationAndInactive`, `TestInventoryOperationsTenantIsolation` deny FIELD_WORKER/Purchase/Finance/read-only writes, wrong command scope, foreign references/receipts and expired/revoked/restored-role grants; authorized ADMIN succeeds. [Room][room]: `credentialsScopesAndClockFailClosed`, `fullPaginationImmutableHistoryAndIndependentTenants`. | COVERED |
| Offline, restart, double tap and receipt recovery | [Real harness][harness]: `TestAndroidInventoryAcceptance` disconnects the emulator, asserts zero server operations, drops a committed response, force-stops and recovers original receipts. [Android lifecycle][android]: `durableInventoryLifecycle` double-confirms one draft and checks PENDING/UNKNOWN/ACKNOWLEDGED. [Room][room]: `draftRestartDoubleConfirmResponseRecoveryAndConcurrentWorkers`, `atomicQueueRollbackAndMismatchedReceipt` prove reopen, atomic intent/outbox and refusal to acknowledge a mismatched receipt. | COVERED |
| Duplicate/concurrent posting | [Purchase integration][purchase]: `TestInventoryConcurrentFinalizationAndReplay` leaves one purchase version/movement. [Operations][ops]: `TestInventoryOperationsReplayAndResponseLoss` rejects changed payload/reused source; `TestInventoryOperationsConcurrentConsumption` returns identical receipts for 12 concurrent duplicates. [Android lifecycle][android] runs three concurrent sync instances during real API recovery; final server operation count remains two. | COVERED |
| Room 5→6 and old-data preservation | [Room][room]: `migrationFiveToSixRetainsPendingFinanceAndIdentity` preserves installation, Finance intent bytes and UNKNOWN outbox. [Finance migration][finance]: `migrationThreeToFourKeepsPurchaseAndWeighingDataAndKeys`; [Finance draft migration][draft]: `migrationFourToFivePreservesFinancePendingAndReceipt`. These existing tests ran through the current chain to v6 in M4, retaining weighing identity, purchase canonical history/payload/receipt and Finance receipt/source. | COVERED |
| UI states, stale cache, write-only access | [UI][ui]: `sortingLargeFontKeyboardOfflineDoubleTapAndRecovery`, `shrinkageConflictExpiryAndRevocation`, `adminWriteOnlyCannotReadOldCacheOrSort`, `fieldWorkerCannotEnroll` check pending/unknown/accepted/conflict/access-required, unchanged cache, keyboard/large text and hidden stock. [Room][room]: `accessIsolationInactiveConflictAndInterruptedRefresh`, `fullPaginationImmutableHistoryAndIndependentTenants` retain old snapshot on failure, preserve signed movements, restart pagination and reject changed history. [Read API][read]: `TestInventoryAPIReadSnapshotDuringAdjustment` checks whole-adjustment visibility. | COVERED |
| Default-disabled cutover | [Purchase integration][purchase]: `TestInventoryDisabledOpeningExclusionAndStaleApproval`, `TestInventoryHistoricalWeighingCorrectionBlocked` prove disabled posting, exclusion/no backfill and blocked historical corrections. [Read API][read]: `TestInventoryAPIExplicitAccessAndInactive` returns inactive rather than zero. [Operations][ops]: `TestInventoryOperationsAuthorizationAndInactive` leaves zero cutovers before explicit fixture activation. [UI][ui]: `inactiveDisablesBothActions`; [Room][room]: `accessIsolationInactiveConflictAndInterruptedRefresh`. | COVERED |

## Reconciliation already proved

The [Go harness][harness] invokes [Android repository stages][android] through real
HTTP/PostgreSQL. It is not a Compose-click end-to-end test; Compose forms have the
separate UI evidence above. This fixture starts with approved **opening** stock,
not purchase backfill. Purchase inflow/corrections have the separate assertions
identified in the matrix.

| Accepted source | Source-grade movement (g) | Result-grade movement (g) | Source stock (g) | Result stock (g) | Total stock (g) |
| --- | ---: | ---: | ---: | ---: | ---: |
| OPENING | +10000 | — | 10000 | 0 | 10000 |
| SORT: input 10000, outputs 2000 source + 7000 result, process loss 1000 | -8000 | +7000 | 2000 | 7000 | 9000 |
| SHRINKAGE: result-grade loss 123 | — | -123 | 2000 | 6877 | **8877** |

Mass balance: **10000 = 2000 + 7000 + 1000**. Final sum:
**10000 − 8000 + 7000 − 123 = 8877 = 2000 + 6877**.
SORT posts net per-grade movements; process loss is already included in the -1000
net change and must not become another -1000 movement.

Existing assertions check **four movements** (one opening, two sort, one shrinkage),
**two operation rows and two operation audit rows**, and two local intents with
ACKNOWLEDGED state. Each local receipt is decoded and compared with the original
server receipt returned by replay, including operation, actor and accepted time.
Replay retains two operations/four movements. Opening is a separate cutover source,
not a third command receipt. PostgreSQL stock reads assert 2000/6877; Android refresh
asserts 8877 and four history items. Supplier ledger entries remain zero. These are
reused assertions, not new M5 database observations.

## Gaps and pilot limits

No critical GAP remains within the requested acceptance matrix. M5 adds only this
evidence mapping and discoverability. No new test, harness, dependency, schema or
production-code change was needed. M5 checks only document links/test references,
reconciliation arithmetic and diff hygiene; no emulator, PostgreSQL harness,
regression suite or hosted-CI polling is required.

Remaining boundaries are **not validated for production**:

- Real physical-count cutover, operator identity/approval procedures, backup/restore
  and device-loss/grant-replacement recovery have no field rehearsal here. Activation
  remains default-disabled; acceptance uses explicitly approved disposable fixtures.
- Historical backfill, excluded-purchase weighing corrections, opening corrections
  and final-operation compensation require separate policy. Transfers/sales remain
  outside scope; no negative-stock workaround or automatic compensation is accepted.
- Cache is last known; history pagination is not a frozen snapshot. The 100,000-row
  pilot cap, production-scale contention/performance and long-duration offline queues
  have not been load/soak qualified.
- Emulator tests prove process stop/reopen and competing sync invocations, not
  physical OEM battery restrictions, reboot scheduling or Keystore loss. Force-stop
  requires reopening; an unresolved conflict holds that business's queue. Recovery
  must retain original IDs/receipts under operator supervision.

[purchase]: ../backend/internal/purchase/inventory_integration_test.go
[read]: ../backend/internal/purchase/inventory_api_integration_test.go
[ops]: ../backend/internal/purchase/inventory_operations_integration_test.go
[domain]: ../backend/internal/inventory/domain_test.go
[transform]: ../backend/internal/inventory/operations_test.go
[harness]: ../backend/internal/purchase/android_inventory_acceptance_test.go
[protocol]: ../android/app/src/test/java/id/lame/app/inventory/InventoryProtocolTest.kt
[room]: ../android/app/src/androidTest/java/id/lame/app/inventory/InventoryPersistenceTest.kt
[android]: ../android/app/src/androidTest/java/id/lame/app/inventory/InventoryAcceptanceTest.kt
[ui]: ../android/app/src/androidTest/java/id/lame/app/inventory/InventoryUiTest.kt
[finance]: ../android/app/src/androidTest/java/id/lame/app/finance/FinancePersistenceTest.kt
[draft]: ../android/app/src/androidTest/java/id/lame/app/finance/FinanceDraftTest.kt
