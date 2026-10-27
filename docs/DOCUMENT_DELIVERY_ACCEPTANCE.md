# Documents & delivery acceptance — Phase 6 M5

**PASS within the delivered pilot scope**, audited 2026-10-27 against `dda7c47`.
No critical gap was found in canonical documents, secure PDF reads, Android
preview/save/share/open or Android system printing. This is not acceptance of all
communication roadmap features, legal issuance or production readiness.

M5 reuses M1–M4 results and inspects their assertions and implementation guards.
It introduces no runtime tests, production changes, migration or cutover. Document
links, test references, arithmetic and the scoped diff are the M5 checks; backend,
PostgreSQL, emulator, PDF rendering, builds and lint are not rerun.

## Evidence index and actual QC history

| Evidence | Existing result reused; not a new M5 execution |
| --- | --- |
| [M1 record](DOCUMENT_FOUNDATION.md), [canonical tests][model], [source integration][sources] | Three unit cases and three PostgreSQL cases passed; adjacent Purchase/Sales domain tests passed. The final purchase source/review integrity change passed its affected integration rerun. |
| [M2 record](DOCUMENT_PDF.md), [PDF tests][pdf], [HTTP tests][http], [HTTP integration][http-pg], [inspection script][inspection] | Three PDF and two HTTP unit cases plus the retained three canonical cases passed. Three extended source integration cases and one new FIELD_WORKER HTTP case passed on disposable PostgreSQL. Seven PDFs passed text/structure inspection; first, continuation, long-text and int64 PNGs were visually reviewed in M2. |
| [M3 record](DOCUMENT_ANDROID.md), [protocol][protocol], [device][device], [UI][ui], [smoke][smoke], [Go smoke fixture][smoke-go] | Four JVM tests; seven PDF device tests (three native/provider and four UI/SAF/lifecycle); one existing Sales regression; one real Android–Go/PostgreSQL smoke passed. Debug/release/test APKs and lint passed. Device results are cumulative targeted passes. |
| [M4 record](DOCUMENT_DELIVERY_PRINT.md), [print JVM][print-jvm], [print device][print-device], [print UI][print-ui] | Six JVM tests = two new print tests + four M3 protocol tests. Five new device tests + one M3 preview regression passed cumulatively. Debug/release/test APKs and lint passed. These are not six new JVM tests or one full device-suite pass. |

M3 initially had fixture/lifecycle failures: a fake grant raced the startup recovery
worker, a LazyColumn scroll helper targeted Column, a system dialog obscured SAF,
and Activity launch/back assertions raced lifecycle/task transitions. Fixture
isolation, appropriate scrolling, dialog handling and lifecycle synchronization
were corrected. A targeted five-test run passed four; the remaining Activity
return-to-origin test then passed its targeted rerun. The final seven PDF device
passes are cumulative, alongside the separate Sales regression and smoke.
The KTX bitmap lint finding was fixed without suppression.

M4's initial six-device-test run passed four and failed two: an identity-replacement
fixture violated Room's sealed identity constraint, and a window assertion ran
before the print spooler appeared. The fixture now **asserts** Room's rejection and
separately exercises request-actor mismatch; the dialog test waits for the actual
system window. Both affected tests passed their targeted rerun. The added second
dialog also exercises framework cancellation during a gated download; a nullable
adapter capture was fixed before its test APK and scenario passed. No authorization
constraint or security assertion was removed. There is no claim of a later single
six-of-six device run.

Existing Go PASS records and the M4 JVM XML (four protocol + two print, zero
failures/errors/skips) corroborate these records. Ignored local artifacts are
supporting evidence, not required checked-in dependencies. Upstream acceptance is
reused from [Purchase](PURCHASE_ACCEPTANCE.md),
[Supplier Finance](SUPPLIER_FINANCE_ACCEPTANCE.md) and [Sales](SALES_ACCEPTANCE.md);
M5 does not re-certify their entire suites.

## Acceptance matrix

Every COVERED row is scoped to the assertions below, not to untested physical
devices or delivery services. There is no critical GAP in the delivered scope.

| Contract | Status | Concrete existing assertions / inspected boundary |
| --- | --- | --- |
| 1. Four kinds, immutable source identity | COVERED | [Source tests][sources] `TestDocumentsSalePaymentHistoryAndAuthorization` and `TestDocumentsPurchaseVersionsAndSupplierPayment`: final sale, explicit purchase version and both payment **source** IDs; payment operation IDs remain distinct. [PDF][pdf] `TestPDFFourKindsHistoricalValuesAndDeterminism` covers all four. |
| 2. Accepted/finalized only | COVERED | The same source tests reject draft/review, unapplied purchase version, missing/pending source and ADVANCE-as-payment; [model][model] `TestRequestAndIncompleteSourceFailClosed` rejects incomplete content. Errors return no document. |
| 3. Original vs explicit replacement | COVERED | Purchase integration keeps original canonical bytes unchanged after PRICE replacement, rejects unapplied version and missing explicit version, checks prior-version/adjustment references and delta. [Protocol][protocol] `exactFourRequestsExplicitVersionAndIndependentScopes` checks the version query. |
| 4. Exact arithmetic / zero / signed limits | COVERED | [Model][model] `TestCommercialRoundingOrderingZeroAndOverflow`: per-segment half-up, explicit zero confirmation/reason, stored remainder/total consistency, empty accepted replacement, line/weight/total overflow. [PDF][pdf] `TestPDFLongUnicodePagesAndInt64Formatting` includes MaxInt64 and MinInt64 formatting. |
| 5. Historical snapshot | COVERED | Source tests edit customer/catalog and apply later payments/advance; prior document bytes stay unchanged. Sale retains customer revision 1. Purchase retains frozen labels. Payment projection has no current balance or invented current party name. |
| 6. Canonical v1 and checksum | COVERED | [Model][model] `TestCanonicalGoldenAndDefensiveCopy` checks fixed bytes/SHA-256, UTC normalization and defensive nested copies; commercial test checks segment ordering. [Protocol][protocol] `chunkedExactBoundaryAndDigestIsNotPDFHash` distinguishes content digest from PDF bytes. |
| 7. Bounded A4 Unicode PDF / visual | COVERED | Three [PDF tests][pdf] cover deterministic bytes, 24 long segments, unsupported text/cancellation and bounded output; [inspection][inspection] checks seven fixtures, embedded fonts, exact extracted text, A4, text bounds, all-page headers/footers and absence of active objects/links. M2 visual review reused. [Print device][print-device] `fiftyPagesAcceptedFiftyOneRejectedBeforePrintPreparation` proves native 50/51 boundary. |
| 8. HTTP authorization / isolation | COVERED | [HTTP][http] `TestPDFHTTPStrictTransport` rejects caller identity/token query overrides; `TestPDFHTTPCompleteResponseAndFailClosed` denies read or final-check failure without PDF metadata/secret error. [HTTP-PG][http-pg] `TestDocumentPDFHTTPFieldWorkerAndUnknownCredential` denies all four kinds. Source scenarios cover ADMIN, module/write-only isolation, foreign tenant, expiry and revocation. |
| 9. Android atomic download / native preview | COVERED | [Protocol][protocol] `rejectsProtocolErrorsTruncationRedirectAndChunkedOverflowWithoutFiles`; [device][device] `fourSourcesNativeRenderingAtomicityGrantRaceAndNoOfflineFallback` checks real Room, private partial-file visibility, native rendering, grant change and cleanup; `invalidPdfExpiryAndMissingModuleNeverExposePreview` rejects invalid native PDF. |
| 10. Paging / lifecycle / mobile layout | COVERED | [UI][ui] `nativePagesZoomFreshExportRestoredPageAndRevocationAtLargeFont`: three pages, zoom, fresh ViewModel saved-page restoration, 360dp/font 160%. `activityRecreationPreservesSourceAndBackReturnsToOriginalScreen`: actual Activity recreation with denied grant preserves source and returns to underlying screen. These are separate evidence, not process-kill restoration of a live preview. |
| 11. SAF / Share / Open | COVERED | [UI][ui] `systemCreateDocumentSavesAuthorizedBytesAndExternalCopySurvivesRevocation`: real SAF picker and exact saved bytes. Native-pages test requests fresh export for each action. [Device][device] `providerIsNarrowReadOnlyRevocableAndExportIntentsAreExplicit` checks provider paths, read-only descriptor and explicit intent flags/ClipData. |
| 12. Expiry / revocation / cleanup | COVERED | Device provider test rejects expired URI and revoked grant; invalid-PDF test checks expiry; UI `loadingErrorRetryAndAccessChangeDuringDownloadNeverShowPartial` cancels gated download. [Exports implementation][exports] binds permits to grant/identity with 15-minute maximum lifetime. No fallback after denied access. |
| 13. Four-kind printing / fresh write | COVERED | [Print device][print-device] `fourKindsOriginalBytesFreshEveryWriteLayoutAndSubsetDenial`: exact source/version, fresh GET on each write, original bytes and page count. [Printing][printing] `spool` checks identical grant, canonical digest and native page count **before copying**. Changed-digest/page-count guards were inspected; M4 does not contain separate fault-injection tests for each mismatch branch. |
| 14. A4 / ranges / failure / truthful status | COVERED | Same test rejects non-A4 and subsets before download; `cancellationFailureRevocationAndIdentityNeverReusePreparedBytes` checks cancellation, read-only spool descriptor failure, closure/cleanup and access denial. [Print JVM][print-jvm] `exactBoundedCopyCancellationAndSpoolFailure` checks exact byte boundary. [Print UI][print-ui] `realSystemPrintDialogCallsAdapterAndCancelHasNoDeliveryClaim` exercises real callbacks and two cancellation stages. `handoffMessagesNeverClaimDeliveryOrPhysicalPrinting` checks wording. |
| 15. Real HTTP/PG / no side effects | COVERED | [HTTP-PG][http-pg] `documentHTTPRead` compares actual HTTP bytes to authorized source render. [Sources][sources] `documentFingerprint` covers every fixture table before/after reads. [Smoke][smoke] `realHttpRepositoryAndNativePdf` fetches SALE_FINAL twice via real HTTP/Keystore/native renderer; [Go fixture][smoke-go] `TestAndroidDocumentSmoke` checks unchanged all-table fingerprint, one final, one payment and SALE_OUT −1,003 g. |
| 16. Business acceptance independent of export/print | COVERED | Source fixtures finalize/pay before any document read; failed/denied reads preserve all-table fingerprint. [Repository][repository] and [printing][printing] only consume the PDF GET and local files; they do not call transaction writes. No issuance/delivery effect is inserted into finalization or receipt handling. |

## Exact source and permission contract

`GET /v1/documents/{kind}/{source_id}/pdf` uses the appropriate module's bearer;
there is no document-wide grant or fallback to another module. Server-derived
business/actor, active OWNER/ADMIN identity, device binding, expiry and revocation
must all pass. FIELD_WORKER cannot obtain a PDF.

| Kind | Identity and authoritative data | Required independent access |
| --- | --- | --- |
| `PURCHASE_FINAL` | Purchase UUID + required `version_id`; accepted commercial/source/line/price snapshots and matching audit | Valid OWNER/ADMIN Purchase grant (existing Purchase authorization; no invented `purchase.read` scope) |
| `SALE_FINAL` | Sale UUID; immutable final, reviewed draft segments and fixed customer revision | Sales grant with `sales.read` |
| `SUPPLIER_PAYMENT` | PAYMENT source UUID; accepted supplier finance operation and original operation/actor references | Finance grant with `finance.read` |
| `CUSTOMER_PAYMENT` | Payment source UUID; accepted customer payment operation and original operation/actor references | Sales grant with `receivable.read` |

Write-only Finance/Sales scopes do not confer document read access. Internal Store
tests also pass deliberately mismatched trusted actor/business values; those cases
are not claimed as HTTP caller-controlled identity tests. HTTP derives identity
from the bearer and rejects such override parameters instead.

Accepted server time and original event references remain distinct from device
`occurred_at` and download time. Missing historical data fails closed; current
master data or balances do not fill gaps. A payment note proves the recorded event,
not bank execution or settlement of all balances. Tokens/private paths do not
enter canonical content, PDF, safe UUID-based export/job names or URI parameters;
raw source device credentials are not rendered. HTTP errors do not echo private
database/renderer errors. This is a scoped code/test audit, not a general log or
external-app security certification.

## Exact reconciliation and limits

- Half-up per segment: 1 g × Rp1,500/kg → Rp2; 1 g × Rp500/kg → Rp1;
  1,000 g × explicitly confirmed Rp0/kg → Rp0. Total **1,002 g / Rp3**, not
  aggregate-rounded Rp2. No floating-point calculation or current balance is used.
- Purchase fixture: 1,001 g, original Rp1; accepted PRICE replacement Rp2,
  delta **+Rp1**. Original remains Rp1. Supplier PAYMENT Rp1 has its own source
  and operation identity; replay cannot issue another financial effect.
- Sales fixture: **1,003 g / Rp1,005** from segment subtotals 1 + 2 + 1,002.
  Receivable 700 + 1,005 − 705 − 1,000 = **Rp0**, SALE_OUT **−1,003 g**.
  Two accepted payment operations; payments/replay do not alter sale content or
  create another stock effect. These balance assertions explain the fixture;
  current balances are not printed in the documents.
- Canonical golden preserves **9,007,199,254,740,993** as an integer. Expected
  SHA-256 is `338919b3a3afe32f59cdbe8b7c975375016c6163794a389c5423a57ad638c04b`.
  This hashes canonical v1 content, **not PDF bytes**, a signature or legal issuance.
- MaxInt64 gram display is `9.223.372.036.854.775,807 kg`; MinInt64 signed money
  display is `-Rp9.223.372.036.854.775.808`. No absolute-value overflow shortcut.
- PDF limits: **50 pages**, **8 MiB = 8,388,608 bytes**. Long-text fixture has
  24 × 1,001 g = **24,024 kg**, 24 retained segments across 10 pages in M2.
  Provider access lifetime is at most **15 minutes = 900,000 ms**; cleanup is
  best-effort and this is not a guarantee that the private file is deleted exactly
  at expiry during force-stop.

## Android and delivery evidence boundaries

M3 controlled-transport tests use real Room/native PDF/Compose, provider and SAF;
they are distinct from the real repository–Keystore–Go HTTP–PostgreSQL SALE_FINAL
smoke. The smoke is not Compose-click end-to-end for all four kinds. Other kinds
combine controlled Android transport with M2 real HTTP/PostgreSQL source tests.
No Room migration was introduced (schema remains 8); prior module preservation
evidence is reused, not counted as a new document migration test.

M4 uses the actual Android system print dialog/spooler with **controlled transport**,
not a printer or real HTTP end-to-end print. Adapter tests exercise the real write
path and descriptors; dialog tests cover framework callbacks. Supported ranges
are ALL_PAGES or a single exact full range; unsupported subsets fail rather than
silently printing everything. A4 is required. Files are cleaned on completion or
cancellation, with no fallback to prepared bytes when fresh authorization fails.

“Penyimpanan selesai” follows a successful authorized copy. Share/Open only report
handoff to an external application; Sharesheet does not prove recipient delivery.
Print only reports handoff to Android. `onWriteFinished` and `onFinish` do not
prove physical output. Copies already exported, open descriptors and bytes already
accepted by an external spooler cannot be recalled by grant revocation. Failed SAF
cleanup may leave partial output with an external provider. No durable delivery or
physical-print receipt is claimed.

## Deferred scope and remaining pilot limits

**DEFERRED**, not accepted as shipped: automatic WhatsApp/email providers,
notification outbox, verified provider delivery receipts, QR verification, direct
Bluetooth/58–80 mm thermal integration, legal invoice numbering, digital signatures
and durable document issuance/storage. Future communication failure must remain
independent of business finalization; retry must not create another transaction.

Physical printers/devices, OEM print/reader services, minimum-API hardware,
complex OS process-kill recovery, external recipient behavior/retention and
production volume/performance remain unvalidated. API 35 emulator results do not
certify them. Real-business cutover and recovery remain outside this acceptance;
only disposable fixtures were activated in reused integration evidence. M3's
orchestration used host Node 24.22.0 while project tooling declares Node 22; no
runtime/dependency policy change is implied.

Hosted CI is **unverified due to the reported free-tier limit**. M5 does not dispatch,
retry, wait for or poll it. No critical delivered-scope blocker remains; PASS does
not waive these pilot limits or approve the deferred communication features.

[model]: ../backend/internal/documents/model_test.go
[pdf]: ../backend/internal/documents/pdf_test.go
[http]: ../backend/internal/documents/http_test.go
[sources]: ../backend/internal/salesapi/documents_integration_test.go
[http-pg]: ../backend/internal/salesapi/document_pdf_integration_test.go
[inspection]: ../scripts/verify-document-pdfs.py
[protocol]: ../android/app/src/test/java/id/lame/app/documents/DocumentProtocolTest.kt
[device]: ../android/app/src/androidTest/java/id/lame/app/documents/DocumentDeviceTest.kt
[ui]: ../android/app/src/androidTest/java/id/lame/app/documents/DocumentUiTest.kt
[smoke]: ../android/app/src/androidTest/java/id/lame/app/documents/DocumentSmokeTest.kt
[smoke-go]: ../backend/internal/salesapi/android_document_test.go
[print-jvm]: ../android/app/src/test/java/id/lame/app/documents/DocumentPrintStreamTest.kt
[print-device]: ../android/app/src/androidTest/java/id/lame/app/documents/DocumentPrintDeviceTest.kt
[print-ui]: ../android/app/src/androidTest/java/id/lame/app/documents/DocumentPrintUiTest.kt
[exports]: ../android/app/src/main/java/id/lame/app/documents/DocumentExports.kt
[printing]: ../android/app/src/main/java/id/lame/app/documents/DocumentPrinting.kt
[repository]: ../android/app/src/main/java/id/lame/app/documents/DocumentRepository.kt
