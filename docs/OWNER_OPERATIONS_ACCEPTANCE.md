# Owner Operations acceptance - Phase 5 M5

**PASS within the documented pilot boundaries**, audited 2026-10-19 against
`07aa58c`. No critical gap was found in the delivered M1-M4 scope. This is an
evidence audit, not a new test run or a production-readiness certification.
Hosted CI is **unverified**: the user reports a free-tier limit. M5 did not query,
trigger, retry, wait for or poll hosted CI.

## Evidence reused

| Milestone | Recorded local evidence |
| --- | --- |
| M1 `f6af2de` | [Foundation](OWNER_OPERATIONS_FOUNDATION.md): two unit cases, seven distinct PostgreSQL cases across targeted runs, snapshot case under race detector, vet/build. |
| M2 `76ea7d1` | [API](OWNER_OPERATIONS_API.md): three HTTP unit cases, six PostgreSQL HTTP cases, primary expiry/revocation race checks, vet/API build. |
| M3 `366b39f` | [Android](OWNER_OPERATIONS_ANDROID.md): six JVM cases, seven distinct new device cases across targeted runs, four selected legacy regressions, debug/test/release builds and lint. See initial-failure audit below. |
| M4 `07aa58c` | [Daily reports](OWNER_DAILY_REPORTS.md): two date/arithmetic unit cases, six new PostgreSQL cases (including both snapshot/expiry subcases), affected M1/M2 regression, three new JVM cases, three new device cases plus two Owner UI regressions, real repository/API/PostgreSQL smoke, builds/lint/vet. |

[Finance](SUPPLIER_FINANCE_ACCEPTANCE.md), [Inventory](INVENTORY_ACCEPTANCE.md)
and [Sales](SALES_ACCEPTANCE.md) acceptance remain the upstream evidence for
immutable posting, adjustment, replay and migration invariants. Owner projections
do not replace or reimplement those domains.

Retained ignored `.cache/owner-m1-*`, `owner-m2-*`, `owner-m3-*` and `daily-*`
logs were inspected alongside the assertions. They are supplementary local
artifacts, not portable CI evidence. The linked committed tests and milestone
verification records define the reproducible checks. M5 ran only document/link,
test-reference, arithmetic and diff validation; no application tests, builds,
emulator, database harness or migrations were rerun.

## Acceptance matrix

Test names below are exact; file keys link to the committed source index below.
"COVERED" means evidence for the delivered boundary, not every future scenario.

| Requirement | Status | Concrete assertions reused |
| --- | --- | --- |
| 1. Six overview sections and source truth | COVERED | P1 `TestOwnerOperationsAttentionAndSourceFreshness` checks accepted purchase version/amount and source changes; `TestOwnerOperationsExactSourceBalancesAndReadOnly` checks signed ledger positions, exact movement-derived stock and unchanged source-table fingerprints. S1 `TestOwnerOperationsBalancesUseLedgerNotReceipt` keeps sale value 1005 while receivable falls to zero. H `TestOverviewJSONExactIntegersAndUnavailableShape` asserts the response shape. |
| 2. Attention priority, filters, order | COVERED | U `TestAttentionClassificationAndDeterministicFilters` reverses input without changing output, prioritizes changed/stale sources over unfinalized work, excludes canceled/final sources, and rejects fictional OFFLINE/OVERDUE/LOW_STOCK filters. SH `TestOwnerOverviewHTTPSalesAttentionAndReceivableScopes` checks stale-review ordering and source/code filters. |
| 3. Snapshot and observed_at | COVERED | P1 `TestOwnerOperationsConsistentSnapshotDuringSourceChange` pauses a real query, commits a concurrent revision, and checks old snapshot versus next read. PD `TestOwnerDailySnapshotAndFinalExpiry` exercises the daily barrier. PH `TestOwnerOverviewHTTPExactValuesReferencesAndFilter` and PD reconciliation assert common observation metadata; no mixed section snapshots. |
| 4. Tenant, actor and role isolation | COVERED | P1 `TestOwnerOperationsAccessTenantAndInactive` rejects foreign tenant/actor and FIELD_WORKER while allowing the authorized ADMIN. PH `TestOwnerOverviewHTTPPrimaryAndIndependentGrants` asserts HTTP denial and actor/tenant credential mismatch. AP `accessChangeDuringReadAndRoomRevocationHideLiveState` asserts Room rejects FIELD_WORKER access metadata. |
| 5. Primary bearer, headers, independent scopes | COVERED | PH `TestOwnerOverviewHTTPPrimaryAndIndependentGrants` checks primary versus supplemental grants, duplicate-module rejection and write-only isolation. AJ `realHttpHeaderCompositionForEveryPrimary` asserts all four primary choices and their supplemental headers; `refusesMixedActorsTenantsDuplicateModulesAndUnsafeCredentialWithoutEcho` rejects identity mismatch. DJ `transportUsesDailyGetDateAndIndependentHeaders` checks the daily request. |
| 6. Availability without leaks | COVERED | U `TestUnavailableNeverBecomesZeroAndOverflowFailsClosed` never calls an unauthorized reader and keeps authorized zero distinct. PH authorization and limit tests check null inaccessible data, no counts/cutover leakage and error-only output. AP `serverHidingWriteOnlyAndMalformedResponseCannotLeakOrMixSnapshots` replaces formerly visible data and rejects server scope expansion. UNKNOWN fails closed; LAST_KNOWN exists only in the authorized Android overview cache. |
| 7. Room 7->8 and cache invalidation | COVERED | AP `migrationSevenToEightPreservesEveryLegacyTableAndPendingData` compares every legacy table before/after, including seeded installation, access and pending Finance intent/outbox. Other legacy tables may be empty; this is not exhaustive populated-fixture coverage of every module. `atomicSnapshotOfflineRestartExpiryRevocationAndNoCrossActorCache` checks DB reopen, binding, expiry and deletion on denial. M3 also reused selected weighing/purchase/sales migration regressions. |
| 8. Original IDs and guarded navigation | COVERED | AU `viewModelFiltersOriginalNavigationRefreshAndRevocationAtLargeFont` checks original reference callbacks, business/actor mismatch rejection and revoked access. DU `dateReviewNavigationLargeFontKeyboardOfflineAndAccessLoss` checks the daily original purchase reference and loss of navigation permission. The production route guard preserves actor/business and passes the original reference to existing detail-module authorization. This is guided reference navigation, not automatic detail fetching or a full cross-module click journey. |
| 9. Daily dates, DST and server time | COVERED | D `TestDailyCivilDayBounds` covers Makassar, 23/25-hour New York days, missing midnight, Lord Howe half-hour shift, skipped Apia date and invalid dates/timezone. PD `TestOwnerDailyServerBoundariesAndAttention` includes exactly start and just-before-end, excludes adjacent events, retains original actor attribution and separates historical events from current attention. PD/SD reconciliation uses old device timestamps while server-posted events remain included. |
| 10. Independent event totals | COVERED | PD `TestOwnerDailyPurchaseFinanceStockNoDoubleCounting` asserts base, signed price adjustment, payment, advance and application separately, replay unchanged, purchase stock once and no PRICE_ONLY movement. SD `TestOwnerDailySalesPaymentsReconciliation` asserts one sale, two payments and exactly two SALE_OUT rows totaling -1003 g; payment/replay does not grow inventory history. |
| 11. Exact integer and no partial report | COVERED | H `TestOverviewJSONExactIntegersAndUnavailableShape` preserves MinInt64/MaxInt64; `TestOverviewFailureNeverSerializesPartialData` checks SQL/encoding/error-only failures. D `TestDailyExactSeparatedTotalsAndOverflow` checks exact values above 2^53 and both overflow directions. PD `TestOwnerDailyAggregateOverflowNoPartial` generates real aggregate overflow and asserts error-only HTTP 422. DJ `mismatchedTotalsTenantDatesOverflowAndUnknownFailClosed` rejects malformed integers, totals, dates, tenant and UNKNOWN. |
| 12. Read-only Closing Review | COVERED | PD reconciliation compares source-table fingerprints before/after. DU `dateReviewNavigationLargeFontKeyboardOfflineAndAccessLoss` displays "Hari belum ditutup" during review; `emptyLoadingInactiveAndErrorDoNotBecomeZeroOrClosed` distinguishes loading/error/empty from a loaded report. GET-only transport and code inspection confirm no close command, approval, lock or permanent attestation. |
| 13. Android connectivity, access and layout | COVERED | AP restart/offline and `fieldWorkspaceWithoutModuleGrantCannotEnterOwnerAndExpiryAlarmHidesCache` check LAST_KNOWN, absent grants and expiry alarm. AP `accessChangeDuringReadAndRoomRevocationHideLiveState` invalidates an in-flight refresh. AU and DU run at 360dp/font 1.6 with scrolling/keyboard. DU `noCacheScopeRaceExpiryRevocationAndRestoredDate` checks daily offline failure, scope race, expiry, revocation, write-only rejection and saved date without saved report. |
| 14. Real Android/API/PostgreSQL smoke | COVERED | RS `TestAndroidOwnerDailySmoke` explicitly invokes AS `realHttpRepositoryRead` with `dailySmoke=true`, real HTTP and a disposable migrated PostgreSQL fixture. Android asserts sale 1005, payment 705, hidden inventory and no owner cache; Go checks unchanged final/payment counts and stock -1003 g. It does not click Compose against PostgreSQL or exercise every module through Android HTTP. |

## Source index

| Key | Test source |
| --- | --- |
| U | [Owner model unit](../backend/internal/ownerops/model_test.go) |
| H | [Owner HTTP unit](../backend/internal/ownerops/http_test.go) |
| D | [Daily unit](../backend/internal/ownerops/daily_test.go) |
| P1 | [Purchase-hosted overview integration](../backend/internal/purchase/owner_operations_integration_test.go) |
| S1 | [Sales-hosted overview integration](../backend/internal/salesapi/owner_operations_integration_test.go) |
| PH | [Purchase-hosted overview HTTP integration](../backend/internal/purchase/owner_operations_http_integration_test.go) |
| SH | [Sales-hosted overview HTTP integration](../backend/internal/salesapi/owner_operations_http_integration_test.go) |
| PD | [Purchase-hosted daily integration](../backend/internal/purchase/owner_daily_integration_test.go) |
| SD | [Sales-hosted daily integration](../backend/internal/salesapi/owner_daily_integration_test.go) |
| AJ | [Owner JVM protocol](../android/app/src/test/java/id/lame/app/owner/OwnerProtocolTest.kt) |
| DJ | [Daily JVM protocol](../android/app/src/test/java/id/lame/app/owner/DailyProtocolTest.kt) |
| AP | [Owner Room/repository instrumentation](../android/app/src/androidTest/java/id/lame/app/owner/OwnerPersistenceTest.kt) |
| AU | [Owner Compose/ViewModel](../android/app/src/androidTest/java/id/lame/app/owner/OwnerUiTest.kt) |
| DU | [Daily Compose and repository instrumentation](../android/app/src/androidTest/java/id/lame/app/owner/DailyUiTest.kt) |
| RS | [Go real Android smoke host](../backend/internal/salesapi/android_owner_daily_test.go) |
| AS | [Android real HTTP repository smoke](../android/app/src/androidTest/java/id/lame/app/owner/DailySmokeTest.kt) |

## Business definitions and reconciliation

The six sections are weighing, purchases, sales, supplier finance, inventory and
customer receivables. Weighing/commercial activity comes from the existing source
records and immutable accepted versions/finals; supplier and customer positions
come from their respective ledgers; stock comes from immutable movements.
A receipt identifies an accepted operation, **not a current balance**.
Supplier payable, available advance and customer receivable remain independent;
the supplier net position is not netted with customers or labeled cash.

Reused disposable fixture assertions establish:

| Fixture | Exact reconciliation |
| --- | --- |
| Purchase/Finance daily | BASE_FINAL Rp8,659,700 and PRICE adjustment +Rp1,082,400 are separate single events, not two replacement totals. PAYMENT Rp2,000,000, ADVANCE Rp1,000,000 and ADVANCE_APPLICATION Rp600,000 each occur once in separate groups. |
| Purchase inventory | PURCHASE_IN 1,083,400 g occurs once. The price-only adjustment creates no movement. Purchase Rupiah and inventory grams are not added together or counted as two purchases. |
| Sales/customer daily | One final sale Rp1,005; two payments Rp705 + Rp1,000 = Rp1,705. Opening receivable Rp700 + Rp1,005 - Rp705 - Rp1,000 = Rp0. The commercial final remains Rp1,005. S1 additionally checks two payment operations and four receivable effects. |
| Sales inventory | Two SALE_OUT movements total -1,003 g. SD asserts these rows and original operation/actor references; duplicate sale/payment delivery adds no movement. The negative sign is retained, not subtracted twice. |
| Real Android daily smoke subset | Sale Rp1,005 and partial payment Rp705 only. It does not claim the full-payment reconciliation above was performed by Android. Server checks one final, one payment and SALE_OUT -1,003 g; Android inventory section is inaccessible. |

Recorded supplier/customer payments are separate from purchases/sales. Advances
and applications are distinct business events, not inferred cash receipts or
cash expenditure. No cross-section cash total is manufactured.

Daily selection uses server acceptance/posting timestamps in the business's
currently configured IANA timezone, over `[start, next-start)`. It does not select
by device input time or manufacture historical closing balances from today's
positions. A historical report is a reconstruction, not a frozen historical
snapshot; a later timezone policy change can change its day boundaries.
Needs Attention is the condition **at observation**: the old-date fixture has no
purchase events but still reports one currently unresolved purchase.

All authorized sections share one REPEATABLE READ snapshot and `observed_at`.
The primary credential identifies an authorized OWNER/ADMIN; independent source
credentials grant only their own read scopes. Invalid primary access rejects the
request; unauthorized supplemental sources expose neither values nor activation
state. Empty AVAILABLE arrays differ from INACTIVE or ACCESS_REQUIRED null data.
Final expiry/revocation checks and complete serialization must succeed before
success is emitted. Limits, overflow and UNKNOWN never produce partial reports.

## Android evidence and failure audit

M3 Room tests use real SQLite/Room and controlled transport; Compose tests use real
ViewModels with controlled transport, not a live PostgreSQL click path. JVM
MockWebServer tests verify request headers and strict parsing separately.
The real M4 smoke uses Android repository -> HTTP -> Go -> disposable PostgreSQL,
with source transactions created by the Go fixture. The ordinary device smoke
test without `dailySmoke=true` only checks its local protocol fixture; it is not
counted as the real smoke. The retained `daily-real-smoke.log` records the explicit
real host case passing.

The M3 initial device run was **5/6**, not a clean full run: a fixture attempted to
insert FIELD_WORKER access metadata contrary to an existing Room constraint.
The corrected test asserts rejection and preserves the OWNER row, then passes its
affected access-race path. The separate absent-grant/expiry case and four selected
legacy regressions passed in the targeted follow-up. Subsequent navigation and
off-main-thread validation refinements passed their affected cases. Seven distinct
new cases passed across those runs; no single one-shot 7/7 run is claimed.
Early indentation lint findings and a Windows JAR lock were resolved as recorded
in M3, without exclusions or weakened checks. No unresolved failure was found.

M4's retained device run contains three new daily cases and two Owner UI
regressions, all five passing. The final build/lint and real smoke records also
pass. The later original-actor attribution check reran only the affected boundary
case; a companion package reporting "no tests to run" is not extra coverage.

Overview cache is actor/tenant/grant-bound and explicitly LAST_KNOWN offline;
grant change or access loss hides it. The daily report is **online-only**: there
is no report cache, no fallback to the overview cache, and no Room 8->9 migration.
Date restoration is tested, but the report and closing-review state are not
persisted. Date changes, refresh failures, expiry and access changes remove the
old result. A successful load never means the day has been closed, and other
phones' offline queues may still be absent from the server.

## Remaining pilot boundaries and M5 changes

- No permanent daily close, physical cash reconciliation or audit approval.
- No certified historical balance, official overdue/aging, profit/loss or cash-flow report.
- Real cutover and supervised device recovery remain unapproved; only disposable
  fixture businesses were activated in reused evidence.
- Production capacity/performance, physical devices, outdoor readability and OEM
  behavior are unvalidated. Reports remain bounded and non-paginated.
- Remote revocation not yet observed by an offline device requires a server check;
  local grant cache is not server authorization. Other devices' pending work is unknown.
- Navigation is a guarded source-reference handoff; broad multi-device and full
  cross-module Compose-to-server journeys are not claimed.
- Hosted CI remains unverified due to the reported free-tier limit.

M5 adds this evidence report, updates the stale roadmap delivery status and fixes
transcription characters in the daily-report documentation (including the negative
SALE_OUT sign). No production code, tests, migrations, domain rules or user files
were changed. No new test evidence was needed; PASS applies only to the delivered
read-only pilot scope above.
