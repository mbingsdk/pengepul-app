# Phase 1B.2 M5 — lean finance acceptance

**PASS — local M1–M4 acceptance at `b256a8b`, audited 2026-10-14.** Existing
assertions and recorded successful executions cover the required financial
invariants. No critical unverified gap or production defect was identified.
This is acceptance within the pilot boundaries below, not production activation.

## Evidence reused (not new M5 executions)

| Milestone | Existing execution record reused |
| --- | --- |
| M1 `0c92b4c` | [Ledger verification](SUPPLIER_LEDGER.md#local-verification-record--2026-10-13): domain/SQL invariants, cutover policies, migration protection and race tests passed. |
| M2 `b2d8193` | [API verification](SUPPLIER_FINANCE_API.md#verification): nine PostgreSQL HTTP integration tests, integer protocol tests, rollback and race checks passed. |
| M3 `26e2554` | [Android verification](SUPPLIER_FINANCE_ANDROID.md#verification): 33 device tests, real Android/API/PostgreSQL acceptance and PostgreSQL race suite passed on 2026-10-13. |
| M4 `b256a8b` | [UI verification](SUPPLIER_FINANCE_ANDROID.md#m4-native-supplier-finance-ui): 45/45 device tests, 21 JVM tests, full baseline, legacy build/lint and Finance UI/repository plus purchase PostgreSQL acceptance passed on 2026-10-14. Final presentation changes also passed the Android checks and six targeted Finance UI tests. |

Audit corroborated these records with existing local logs:
`.cache/finance-m3-race.log`, `finance-m4-baseline.log`,
`finance-m4-device-final.log`, `finance-m4-ui-api.log`,
`finance-m4-m3-regression.log`, `finance-m4-purchase.log`,
`finance-m4-legacy.log`, `finance-m4-final-android.log` and
`finance-m4-final-ui.log` (all under `.cache/`). Logs are ignored local artifacts;
committed verification records and the executable assertions linked below are the
repository evidence. Backend production code and M1/M2 integration tests did not
change between M3 and M4; M4 extended only the Android acceptance harness there.
The [purchase acceptance](PURCHASE_ACCEPTANCE.md) remains the upstream evidence
for weighing-to-purchase behavior and commercial golden vectors.

## Acceptance matrix

Each test name below identifies an existing function in the linked source file.
Room/UI tests use real Room and controlled transport unless explicitly identified
as the real API harness. COVERED refers to reused executions, not tests run in M5.

| Requirement | Existing test/assertion | Result |
| --- | --- | --- |
| Finance authorization and tenant isolation | [API][api]: `TestSupplierFinanceExplicitAuthorizationAndInactiveCutover`, `TestSupplierFinanceTenantIsolationAndOpeningAdvance`, `TestSupplierFinanceForeignReceiptAndGrantExpiryDuringLockWait`: separate grant, foreign business/supplier/receipt denied; expiry checked after lock wait. [Room][room]: `cacheIsolationReceiptMismatchAndImportFailure` rejects foreign cache/intent and publishes no interrupted import. | COVERED |
| Partial/full payment, kasbon and application | [API][api]: `TestSupplierFinanceLifecycleReceiptsAdjustmentsAndHistory` checks partial payment, advance, explicit application and full payment; `TestSupplierFinanceTenantIsolationAndOpeningAdvance` checks opening-source application. [UI][ui]: `advanceApplicationAndExplicitCreditAtLargeFont` requires explicit credit confirmation. | COVERED |
| Purchase base and signed adjustments | [Ledger][ledger]: `TestSupplierLedgerAcceptedHistoryExactlyOnce` asserts base 8659700, deltas +1082400 / -1082400 / 0, four effects but three nonzero ledger entries, unchanged canonical base after replay. `TestSupplierLedgerCutoverPoliciesAndDisabledReplay` checks BACKFILL and OPENING exclusion, including later delta-only posting. | COVERED |
| Immutable history, receipts and exact totals | [API][api]: `TestSupplierFinanceLifecycleReceiptsAdjustmentsAndHistory` asserts seven unique paginated effects, unchanged original purchase/receipt after adjustments, and rejects UPDATE/DELETE/TRUNCATE. [Room][room]: `offlineIntentAtomicRetryAndSignedBalances` rejects history/receipt mutation and REAL money; retains negative payable/net. | COVERED |
| Integer arithmetic, overflow and atomic rollback | [Go domain][domain]: `TestSignedAmountsZeroAndOverflow`; [API][api]: `TestSupplierFinanceCheckedOverflowAndStrictAmounts`, `TestSupplierFinanceReceiptFailureRollsBackPosting`; [Kotlin][protocol]: `overflowAndInsufficientAdvanceReject`, `wireMoneyNeverCoercesFractionsQuotesOrOverflow`. MinInt64 credit is retained; account/net overflow and fractional/exponent/quoted amounts cannot post. | COVERED |
| Offline intent and receipt recovery | [Real harness][harness]: `TestAndroidFinanceAcceptance`, `TestAndroidFinanceUIAcceptance` remove connectivity, assert zero server operations, drop committed POST responses, force-stop, then reconcile original hashes and receipts. [Room][room]: `cacheIsolationReceiptMismatchAndImportFailure` cannot acknowledge a mismatched receipt. | COVERED |
| Restart, double tap, duplicate delivery | [Draft][draft]: `draftAndConfirmedIntentSurviveRestartWithSameIds` reopens Room before/after concurrent confirmation and preserves one intent/source/outbox. `atomicConfirmationFailureKeepsReviewWithoutPosting` rolls back intent/outbox if SAVED fails. [UI][ui]: `partialPaymentOfflineDoubleTapReceiptAndStalePosition` double-confirms one operation and recovers the same ID. [API][api] lifecycle rejects changed content or a new operation ID reusing a source. | COVERED |
| Concurrent workers and source consumption | [Room][room]: `responseLossConcurrentSyncAndRestartKeepOriginalIds` runs four sync instances, one send/receipt. [Real harness][harness] sync stages also run four instances and repeat delivery. [API][api]: `TestSupplierFinanceConcurrentDuplicatesAndAdvanceConsumption` checks 12 identical concurrent requests, competing applications (exactly one succeeds), and same-source/different-operation races. | COVERED |
| Cutover inactive | [API][api]: `TestSupplierFinanceExplicitAuthorizationAndInactiveCutover` asserts FINANCE_INACTIVE, zero cutovers/effects/receipts and no cutover route. [UI][ui]: `inactiveDisablesFinancialActions`; [Room][room]: `rejectedMismatchRevocationAndUnknownCutoverRetainIntent`. | COVERED |
| FIELD_WORKER, revoked/expired grants and scope separation | [API][api]: `TestSupplierFinanceCapabilityRevocationExpiryAndRecovery` covers scope denial, ADMIN, revocation, role restoration, expiry and independently authorized receipt recovery. [Draft][draft]: `purchaseGrantNeverBecomesFinanceGrant`. [UI][ui]: `fieldWorkerCannotEnrollOrRead`, `adminWriteOnlyDoesNotExposeCachedBalancesOrHistory`, `conflictAndRevokedAccessRetainOperations`. | COVERED |
| Room migrations and compatibility | [Room][room]: `migrationThreeToFourKeepsPurchaseAndWeighingDataAndKeys` preserves weighing identity, purchase canonical version, UNKNOWN payload/receipt and separate credential stores through the current migration chain. [Draft][draft]: `migrationFourToFivePreservesFinancePendingAndReceipt` preserves finance source/bytes/UNKNOWN/receipt, with empty new tables. | COVERED |
| UI states, stale balances and conflicts | [UI][ui]: `partialPaymentOfflineDoubleTapReceiptAndStalePosition` checks pending/unknown/accepted labels while cached payable stays 1000; `conflictAndRevokedAccessRetainOperations` retains work while hiding inaccessible data. `advanceApplicationAndExplicitCreditAtLargeFont` checks negative credit, scrolling and confirmation at 160% font; M4 device run used 360dp with keyboard input. [Draft][draft]: `changedReviewAndInsufficientAdvanceNeverPost` rejects stale review and excessive application. | COVERED |

## Reconciliation already proved

The real M3/M4 Android harness uses a purchase finalized through the Go purchase
API (`ledgerExample`), finance actions through Android, and a later explicit
purchase adjustment through the Go API. Purchase entry/finalization is **not**
clicked through Android in this finance harness; that has separate purchase
acceptance evidence. All amounts below are exact integer Rupiah; net = payable
minus available advance.

| Accepted event | Payable | Available advance | Net |
| --- | ---: | ---: | ---: |
| Final purchase | 8659700 | 0 | 8659700 |
| Partial payment 2000000 | 6659700 | 0 | 6659700 |
| Kasbon 1000000 | 6659700 | 1000000 | 5659700 |
| Apply 600000 | 6059700 | 400000 | 5659700 |
| Payment 7000000 (explicit credit) | -940300 | 400000 | -1340300 |
| Purchase adjustment +1082400 | 142100 | 400000 | -257900 |
| Competing device applies 142100 | 0 | 257900 | -257900 |

Final reconciliation: payable = 8659700 + 1082400 − 2000000 − 7000000 −
600000 − 142100 = **0**; advance = 1000000 − 600000 − 142100 = **257900**.
The first device's now-insufficient application is rejected; its later 1-Rupiah
payment is blocked after grant revocation. Neither changes these totals.
The harness asserts **five server finance receipts** (including the competing
device), **six retained local intents**, and **four matching local receipts** with
Go/Kotlin request-hash and full receipt equality. Purchase effects are separate
from the five finance receipts. M2 additionally proves a negative adjustment
after full settlement: payable **-1082400**, advance **400000**, net **-1482400**.

## M5 delta and remaining pilot boundaries

No new runtime tests, harness, dependency, migration or production change was
needed. The missing consolidated acceptance mapping is closed by this audit;
the prioritized integrated financial lifecycle was already covered. M5 checks
only document links/test references, reconciliation arithmetic and
`git diff --check`; no build/regression suite is rerun. Hosted CI is not queried,
awaited or represented as new evidence.

- Fixtures use a disposable emulator and fresh PostgreSQL Compose project, with
  isolated schemas and explicit test-only activation. M5 starts no database or
  emulator and performs no development/pilot cutover. Real activation still needs
  approved policy, paper-book reconciliation, operator evidence and recovery plan.
- Cached balances/permissions remain last-known observations, not server
  authority. Disconnected devices cannot discover revocation or competing writes;
  rejected/unknown operations must remain available for supervised reconciliation.
- Lost/expired credentials cannot be replaced to guess an old payment's outcome.
  Independent authorized receipt recovery is supported; automatic device takeover,
  payment reversal/refund and bank transfers are not. Purchase remains single-writer.
- Concurrent FinanceSync execution is proved; the thin [FinanceWorker][worker]
  delegates to that same path. These tests do not force two OS-scheduled finance
  workers to overlap or prove Android scheduling latency. Force-stop recovery is
  tested after relaunch, not background execution while force-stopped.
- Emulator/transaction-boundary tests do not establish power-loss durability,
  physical-device/outdoor/accessibility readiness, production TLS/signing/backups,
  or unbounded history performance. The M3 100000-effect import limit remains.

[api]: ../backend/internal/purchase/supplier_finance_integration_test.go
[ledger]: ../backend/internal/purchase/supplier_ledger_integration_test.go
[domain]: ../backend/internal/supplierledger/domain_test.go
[harness]: ../backend/internal/purchase/android_finance_acceptance_test.go
[room]: ../android/app/src/androidTest/java/id/lame/app/finance/FinancePersistenceTest.kt
[draft]: ../android/app/src/androidTest/java/id/lame/app/finance/FinanceDraftTest.kt
[ui]: ../android/app/src/androidTest/java/id/lame/app/finance/FinanceUiTest.kt
[protocol]: ../android/app/src/test/java/id/lame/app/finance/FinanceProtocolTest.kt
[worker]: ../android/app/src/main/java/id/lame/app/finance/sync/FinanceWork.kt
