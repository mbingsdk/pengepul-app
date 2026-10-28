# SaaS Acceptance — Phase 7 M6–M10

Decision: **PASS within the documented pilot boundary**, based on the executed
M10 verification below. This accepts explicit SaaS records and
read-only integration; **operational enforcement is OFF**. It does not certify
production identity assurance, bank verification, tax compliance or field rollout.

## Evidence matrix

Existing M6–M9 assertions are reused unchanged and included in the requested
affected platform regression. They are not newly authored M10 tests.

| Requirement | Evidence | Result |
| --- | --- | --- |
| Explicit trial, immutable period, replay, no activation | `trial_integration_test.go`: `TestTrialHTTPScopesReplayHistoryAndNoEnforcement`, `TestTrialConcurrentStartAndPermanentUniqueness` | COVERED |
| Exact draft amounts/caps, immutable canonical versions | `plan_test.go`: `TestPlanExactDecimalAndEntitlementSemantics`, `TestPlanCanonicalSnapshotsAndVersionOverflow`; `plan_integration_test.go`: concurrent/stale draft and receipt assertions | COVERED |
| Independent publication and exact pinned subscription | `commercial_integration_test.go`: `TestCommercialIndependentApprovalPinnedSubscriptionAndCompatibility` | COVERED |
| UTC month-end/DST period semantics, expiry independent of trial | `TestCommercialSQLPeriodParityAndMigration`, `TestCommercialSubscriptionPreservesTrialAndExpiry` | COVERED |
| One immutable invoice, partial/full totals, replay/recovery | `billing_integration_test.go`: `TestBillingHTTPExactInvoicePartialFullReplayAndIsolation` | COVERED |
| Concurrent payment, duplicate proof, max int64, zero invoice | `TestBillingConcurrentPaymentsProofReuseAndMaxInteger`, `TestBillingDatabaseGuardsConcurrentIssueAndPinnedPrice`, `TestBillingMigrationZeroPriceRevocationAndAtomicRollback` | COVERED |
| Combined M6–M9 price/period/payment reconciliation and expiry | New `entitlement_integration_test.go`: `TestEntitlementSaaSAcceptanceExactSnapshotPartialExpiryAndReplay` | COVERED |
| Independent preview authority, tenant binding, sanitized read-only projection | New `TestEntitlementAuthorizationIsolationUnknownAndNoWrites` | COVERED |
| No trial-to-offer fallback, UNKNOWN, unmeasured caps/usage | New `entitlement_test.go`: `TestEntitlementUnknownAndUnmeasured`; new Web `entitlements.test.tsx` | COVERED |
| One coherent snapshot during a real concurrent payment | New `TestEntitlementSnapshotDuringConcurrentPayment`: PostgreSQL audit barrier, old consistent report, subsequent refresh sees payment | COVERED |
| Preview expiry/revocation/audit rollback and migration | New `TestEntitlementMigrationExpiryRevocationAndUnknownTime` | COVERED |
| No operational posts/cutover/lifecycle transition | New combined fixture asserts no purchase/stock/cutover effects and all lifecycle events UNSET; source/diff audit excludes Android changes | COVERED |
| UI facts versus permission, error/late/expired clearing | Eight new Web tests: exact limits, monetary reconciliation, tenant/source binding, UNKNOWN, independent read transport, expiry/late-response clearing, escaped presentation | COVERED |

Test sources are in [platformadmin](../backend/internal/platformadmin/) and
[Web entitlement tests](../admin-web/src/entitlements/entitlements.test.tsx).
Contracts: [Trial](PLATFORM_TRIALS.md), [Catalog](PLATFORM_PLANS.md),
[Publication/subscription](PLATFORM_SUBSCRIPTIONS.md), [Billing](PLATFORM_BILLING.md),
[Preview](PLATFORM_ENTITLEMENTS.md).

## Exact reconciliation

The new disposable integrated fixture publishes v1 at **Rp1,005 / one UTC calendar
month**, assigns it, starts a separate explicit 14-day trial, then saves v2 with
price Rp9,999 and different draft entitlements. Preview and invoice stay bound to
v1/hash/publication and the original server interval.

- Initial invoice: Rp1,005, one ISSUE effect.
- Partial payment: Rp705; remainder Rp300; one payment.
- Identical invoice/payment/trial replay: same receipts, no duplicate effect.
- Final payment: Rp300; total Rp1,005; remainder Rp0; two payments.
- Exact counts: one invoice, two payments, three billing operations. Separate
  immutable trial and one subscription assignment remain unchanged by preview.
- Disposable-only elapsed-period fault injection preserves matching invoice/
  subscription periods and yields EXPIRED trial/subscription plus PAID invoice.
  Configured v1 remains RESOLVED, never operationally authorized or auto-renewed.
- User cap `"0"`, explicit unlimited devices and capacity cap
  `"9223372036854775807"` stay exact. All usage/remaining/exceeded values are null
  and labeled “Belum diukur”; none are fabricated zero counters.

The snapshot race test starts preview with an unpaid invoice and blocks its audit
after source reads. A real Rp705 payment commits while it waits. The first report
retains unpaid/zero payments/Rp1,005 remainder consistently; the next read returns
partial/Rp705/Rp300. No fields are assembled from independent transactions.

## Executed local verification

Executed and passed locally:

- Targeted M10 Go/PostgreSQL tests: 11.390s; then one full affected platform M1–M10
  regression: 81.256s. Migration 000023 up/down/reapply and rollback refusal after
  use are included. No existing assertions or constraints were weakened.
- Go vet and API/preview-provisioning builds; sqlc generation/reproducibility;
  source audit (566 candidate files, no detected secrets or local absolute paths).
- Web typecheck/lint, **74 tests across 11 files**, and production build. Eight
  entitlement tests are new; other platform tests remain unchanged.
- Real Chrome → Go HTTP → disposable PostgreSQL smoke: actual Web preview at
  1440/768/390, independent credentials, v1 despite later v2 draft, partial/full
  invoice payment, unchanged receipts after replay, expired subscription/trial,
  trial-only UNKNOWN, configured zero/unlimited versus unmeasured usage, tenant
  switching, controlled read 503 and actual grant revocation. Directory access
  remains independent after preview revocation. Local screenshots are in
  `.cache/platform-entitlements/`: `preview-*`, `limits-*`, `expired-paid-390.png`,
  `trial-only-390.png`, `error-390.png`. Fixtures were removed afterward.

Browser source setup uses real M6–M9 HTTP operations, not another financial harness
or fabricated balances. Initial smoke locator assumptions about the invoice status
were corrected to select its status field rather than the explanatory warning;
all amount/remainder assertions remain intact. No production code change was needed.
No Android emulator or hosted CI was run. This is Web/HTTP/PostgreSQL evidence,
not a claim of new Android UI/device acceptance or production readiness.

## Remaining pilot limits / decisions

No critical gap may be hidden by the PASS label. Physical devices/OEMs, production
datasets/performance, durable browser tab-loss recovery, production IdP/MFA,
external bank evidence and legal tax invoices remain unvalidated. Hosted CI is
intentionally not run or polled and remains unverified.

There is no suspend, auto-renewal, refund, gateway, expiry blocking, SaaS usage
counter or operational enforcement. The pending append-only payment correction,
renewal, plan change, trial-expiry, enforcement and supervised offline recovery
decisions are explicitly listed in [PLATFORM_ENTITLEMENTS.md](PLATFORM_ENTITLEMENTS.md#policies-awaiting-separate-approval--not-implemented).
No read grant/preview, paid invoice or active subscription approves those actions.
