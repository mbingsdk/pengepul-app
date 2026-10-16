# Sales & receivables acceptance — Phase 4 M5

**PASS within the documented pilot boundaries.** Audited 2026-10-16 against
M1 `a8d0531`, M2 `61d41c0`, M3 `b15c18d`, M4 `c3fd38c`; repository baseline
`a2702c1` additionally removes the obsolete Android schema folder. No critical
acceptance gap remains in the evidence below. This is not production readiness.
M5 adds this report only: no new runtime tests, production changes or cutover.

Contracts: [foundation](SALES_FOUNDATION.md), [atomic posting](SALES_POSTING.md),
[API](SALES_API.md), [Android](SALES_ANDROID.md). Earlier milestone limits describe
their implementation stage; the remaining limits below apply to M1–M4 together.

## Evidence index and reused results

| Key | Existing source and evidence layer |
| --- | --- |
| D | [Go domain tests](../backend/internal/sales/domain_test.go): integer calculations and canonical review binding. |
| S | [Go/PostgreSQL foundation](../backend/internal/sales/store_integration_test.go): customer revisions, isolation, review integrity and migrations. |
| P | [Go/PostgreSQL posting](../backend/internal/sales/posting_integration_test.go): atomic effects, SQL constraints, concurrency and migrations. |
| A | [Go/PostgreSQL HTTP/service](../backend/internal/salesapi/service_integration_test.go): grants, payments, receipts and history. |
| K | [Sales JVM tests](../android/app/src/test/java/id/lame/app/sales/SalesProtocolTest.kt): exact arithmetic, strict input, review and receipt binding. |
| R | [Android Room/repository tests](../android/app/src/androidTest/java/id/lame/app/sales/SalesPersistenceTest.kt): actual SQLite with controlled `SalesFixture` transport. |
| U | [Compose tests](../android/app/src/androidTest/java/id/lame/app/sales/SalesUiTest.kt): real ViewModel/Room with controlled transport, 360dp emulator and 160% font scale. Confirmation double invocation is exercised through the ViewModel. |
| E | [Go harness](../backend/internal/salesapi/android_acceptance_test.go) `TestAndroidSalesAcceptance` + [Android stages](../android/app/src/androidTest/java/id/lame/app/sales/SalesAcceptanceTest.kt) `durableSalesLifecycle`: real HTTP/PostgreSQL, repository/sync stages, port disconnection, force-stop and dropped committed response. **Not Compose-click end-to-end.** Without stage arguments, the Android test uses controlled transport instead. |
| I | [Inventory JVM tests](../android/app/src/test/java/id/lame/app/inventory/InventoryProtocolTest.kt) `saleOutIsAnImmutableNegativeMovement`. |

The existing milestone reports and retained local logs were read, not rerun:

- M1: two domain and six PostgreSQL tests, migrations through 12, revision/replay
  race test and affected backend regression passed. Evidence: `.cache/sales-m1-targeted.log`
  and `sales-m1-regression.log` (including the later exact-limit SQL test).
- M2: seven posting tests, fault subcases, SQL boundaries, migrations through 13,
  concurrent posting race test and affected regression passed (`sales-m2-targeted-fix.log`,
  `sales-m2-regression.log`). The initial opening-validator SQL alias defect was fixed.
- M3: seven API tests, migrations through 14, populated-M2 preservation, payment
  race test and affected regression passed. `sales-m3-access-fix.log` closes the
  earlier scope-count/fixture-clock failures; `sales-m3-regression.log` and
  `sales-m3-history.log` cover validation, preservation and final receipt linkage.
- M4: debug/release/lint passed; retained JVM XML records **27 tests, zero failures**.
  Two real E harness executions passed, including the later recovery/Inventory fixes
  (`sales-m4-acceptance.log`, `sales-m4-final-acceptance.log`: six stages each).
  Legacy build and targeted migration passed (`sales-m4-legacy-migration.log`: 1/1).
  Device regression and subsequent targeted results are detailed below.

These `.cache` logs and build XML are local audit inputs, not committed artifacts
or new M5 executions. Stable test references above and milestone reports remain
in the repository. No hosted CI result is asserted or polled.

## Acceptance matrix

Method names below refer to the linked evidence index. COVERED means sufficient
combined evidence for this pilot, not that every layer tests every permutation.

| Area | Status | Existing assertions |
| --- | --- | --- |
| Customer tenant isolation / immutable revisions | COVERED | S `TestSalesTenancyDuplicateIdentityAndMissingCustomer`: foreign/missing customer, supplier ID reuse and duplicate identity rejected. S `TestSalesReviewImmutableInvalidationAndNoEffects`: original canonical review preserved; update/delete/truncate rejected for customer versions and reviews. A `TestSalesAPIStaleReadValidationAndForeignTenant`: foreign customer/review/receipt unreadable. |
| Multi-segment gram/Rupiah, rounding, zero price | COVERED | D `TestCommercialMathAndSnapshotBinding`, `TestZeroMissingPriceAndOverflow`; S `TestSalesReviewedZeroAndExactLimits`; K `exactSegmentsAndCanonicalBinding`, `zeroOverflowAndStrictIntegers`: half-up per segment, explicit zero reason/confirmation, missing price and overflow rejection, exact values above 2^53. |
| Draft → review → finalize; same reviewer / stale review | COVERED | S review invalidation; P `TestSalesPostingInactiveStaleAndAuthorization`; A `TestSalesAPIScopeDeviceTenantAndRole`: another actor cannot finalize the owner's review, but can explicitly review then finalize. R `dependenciesReviewActorAndStaleSnapshots`, `definitiveRejectionRequiresExplicitNewReviewButUnknownCannotBeReplaced`; U `explicitReviewAndFinalizeAreSeparateActions`: review alone creates no final intent. |
| Atomic SALE_OUT + receivable + receipt | COVERED | P `TestSalesPostingExactReplayAndImmutable`, `TestSalesPostingRollbackAndOverflow`: stock/ledger/receipt failure and suppressed movement leave zero final/source/SALE effect/entry/receipt via `noFinalEffects`; state remains REVIEW. A `TestSalesAPIRollbackExpiryInactiveAndMigration` also injects API receipt failure. |
| Partial/full payment, outstanding, no overpayment | COVERED | A `TestSalesAPILifecyclePaymentsAndRecovery`: 1705 → 1000 → 0, rejects 1001 against 1000 and any payment against zero; changed payload/source rejected. A `TestSalesAPIConcurrentPayments`: competing 700 payments against 1000 yield one success, then six deliveries of the remaining 300 produce one payment. U `partialPaymentKeyboardLargeFontDoubleTapAndLostResponse`; E real lifecycle. |
| Separate grants, FIELD_WORKER denial, write-only isolation | COVERED | A `TestSalesAPIScopeDeviceTenantAndRole`, `TestSalesAPIExistingCredentialsAndRevocation`; R `separateKeystoreAndReceiptMismatchRetainsIntent`, `scopeIsolationRevocationExpiryInactiveAndAtomicRollback`; U `fieldWorkerCannotEnroll`, `adminWriteOnlyNoBalanceAndRevocationHidesWorkspace`. Existing Purchase/Finance/Inventory tokens confer no Sales permission; write receipts omit balances. |
| Offline drafts, dependencies, receipt recovery | COVERED | U `customerAndDraftDependencyRemainOffline`: CUSTOMER dependency, two PENDING intents and no server receipt. R `dependenciesReviewActorAndStaleSnapshots`: rejected dependency blocks child, unrelated sale progresses. E prepares final intent disconnected, then recovers its committed-but-lost response. |
| Restart, double tap, concurrent sync, replay | COVERED | R `offlineRestartDoubleTapResponseLossConcurrentRecoveryAndImmutableRecords`: reopened Room/form, one intent/receipt, original payload and barrier-controlled workers. E force-stops, launches three recovery workers, replays all five original operations and compares receipts. P `TestSalesPostingConcurrentConsumptionAndReplay` proves one final/receipt under six replays. |
| Room 6→7 / old module preservation | COVERED | R `migrationSixToSevenPreservesInventoryFinanceAndInstallation`: schema-6 installation plus Finance/Inventory UNKNOWN payloads survive, Sales starts empty; also passed on legacy installation ID. Existing [Purchase migration test](../android/app/src/androidTest/java/id/lame/app/purchase/PurchasePersistenceTest.kt) `migrationTwoToThreePreservesWeighingQueueIdentityAndCredential` and [Finance migration test](../android/app/src/androidTest/java/id/lame/app/finance/FinancePersistenceTest.kt) `migrationThreeToFourKeepsPurchaseAndWeighingDataAndKeys` passed in M4 with migration to current Room registered. This combines preservation tests; it is not a single fixture seeding every old table at version 6. |
| Stale cache, inactive cutovers, revocation, conflicts | COVERED | R scope/rollback and recovery tests retain rejected/unknown intents, enforce expiry/clock rollback and keep cached 1705 until explicit refresh despite accepted payment. U inactive/write-only/recovery tests assert disabled payment, hidden workspace and “Saldo terakhir diketahui”. A inactive/expiry tests reject finalization with either cutover missing and reject payment without receivable activation. |
| Android Inventory negative SALE_OUT | COVERED | I accepts −1003 g and rejects positive SALE_OUT. Existing M4 red test reproduced the old decoder defect; `sales-m4-gap-checks.log` and final JVM XML prove the fix passed. E separately proves real server SALE_OUT −1003 g. This is protocol compatibility evidence, not an Inventory-screen click test against the Sales harness. |
| Exact disposable reconciliation | COVERED | A `TestSalesAPILifecyclePaymentsAndRecovery`, P exact posting/replay tests and E assertions below cover totals, operation identities, history and receipt equality; database uniqueness/completeness supplies the explicitly identified structural counts. |

## Exact reconciliation and count evidence

Three commercial segments: `1 g × Rp500/kg → Rp1`,
`1 g × Rp1500/kg → Rp2`, `1001 g × Rp1001/kg → Rp1002`.
Half-up rounding once per segment gives **Rp1005**, **1003 g** total.
The two same-grade segments produce one −2 g movement, not duplicated stock;
the other commodity/grade produces −1001 g.

| Event | Receivable effect | Outstanding | Sale stock effect |
| --- | ---: | ---: | ---: |
| Opening | +Rp700 | Rp700 | 0 g |
| Final sale | +Rp1005 | Rp1705 | −1003 g |
| Partial payment | −Rp705 | Rp1000 | 0 g |
| Full payment | −Rp1000 | **Rp0** | 0 g |
| Original-operation replay | Rp0 additional | **Rp0** | 0 g additional |

Counts are scoped to this fixture/sale; opening stock rows are not SALE_OUT rows:

- **One final operation / final receipt:** E asserts zero finals before sending,
  one after response loss. P concurrency asserts exactly one `sales_finals` and
  one `sales_final_receipts` after six replays; P/A compare original receipts.
- **One SALE_OUT source, two movements totaling −1003 g:** E directly counts the
  two sale-source movements and sum after payments; rechecks sum after all replays.
  P checks grade balances 9998 and 8999 from two 10000 g openings. Source cardinality
  is a **constraint-backed inference**, not an E `COUNT(inventory_sources)` assertion:
  [migration 13](../backend/migrations/000013_sales_posting.up.sql) `sales_final_complete`
  requires the matching source; [inventory primary keys](../backend/migrations/000009_inventory_foundation.up.sql)
  prevent a duplicate source or commodity/grade movement. P rejects forged sources
  and missing movements. Payments only post customer ledger effects.
- **Two distinct payment operations/sources:** E and A count exactly two
  `customer_payment_operations`, including after replay; A rejects a new operation
  reusing a payment source. [Migration 14](../backend/migrations/000014_sales_api.up.sql)
  makes both operation and source unique per tenant.
- **Four receivable effects:** E directly counts four; A paginates four history
  records, asserts signed sum zero and checks payment/final receipt identity links.
  A directly checks ledger entry sum zero. Four nonzero entries follow from the
  unique effect/entry keys and `customer_receivable_effect_complete` plus payment
  completeness; this is structural evidence, not a separate E entry-count query.
- **Five Android operations and five matching receipts:** DRAFT, REVIEW, FINALIZE,
  PAYMENT, PAYMENT. E checks report length five and compares every persisted receipt
  to replay through Go `Service.Apply`. The customer's setup command is seeded by
  Go and excluded from this Android count. This does not claim a five-row count of
  the entire API audit table. Receipt/ledger insertion failures roll back in P/A.

Thus reconciliation uses direct counts/sums plus exercised uniqueness/completeness
constraints, rather than claiming the harness independently counts every table.
No extra harness or duplicate count-only test is needed for this acceptance.

## M4 concurrency audit

The retained connected-test XML and `sales-m4-regression.log` record **70 executed,
69 passed, one failed, zero skipped/errors**. The only failure was R
`offlineRestartDoubleTapResponseLossConcurrentRecoveryAndImmutableRecords`:
the lookup-count assertion assumed both workers would reach receipt recovery.
A worker could legitimately see ACKNOWLEDGED after the other finished and skip
its lookup; the preceding one-receipt, balance and payload assertions had passed.

The fixture now places an `AtomicInteger`/`CompletableDeferred` barrier after each
worker retrieves the original operation's receipt and before either returns to
acknowledge it. Both must arrive; `withTimeout(10000)` fails if one does not.
Assertions still require one receipt, balance 1000 after the 705 payment, original
payload, ACKNOWLEDGED, stale cache until refresh, final balance zero, immutable
history and at least four lookups. No production synchronization was weakened.

`sales-m4-targeted-recovery.log` records **one targeted run of two cases, 2/2 PASS**:
that recovery case and `definitiveRejectionRequiresExplicitNewReviewButUnknownCannotBeReplaced`
after the explicit re-review guard was tightened. It is not two full-suite reruns
and **not a full 70/70 run**. Final debug/release/lint passed after the guard change
(`sales-m4-final-guard-build.log`). All 57 pre-existing device cases passed in the
original regression. No other unresolved failure was found in the audited evidence.

## Remaining pilot limits and M5 verification

Online enrollment/server review, supervised grant/device replacement and uncertain
outcomes, one active local form per tenant, bounded non-snapshot history refresh,
and last-known caches remain. Force-stop delays work until relaunch. Separate read
scopes are required to see customer/balance data; limited discovery can require a
verified customer UUID. A genuinely new ID for the same real cash event still
requires human reconciliation. No refunds, returns, compensation, bank transfers,
automatic activation or real business cutover was exercised or added.

Compose and repository evidence does not establish physical-device performance,
all OEM background behavior, all accessibility configurations or production readiness.
Activation exists only in disposable test fixtures; no development/pilot business
was activated for M5. No critical GAP remains; these pilot limits are retained.

M5 verification is limited to document links, named test/constraint references,
integer reconciliation arithmetic and git diff/scope checks. No emulator, build,
PostgreSQL harness, migration or regression suite was run again. The user's obsolete
schema removals were already committed at baseline `a2702c1`; M5 does not touch them.
