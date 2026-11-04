# V1.1 native + platform visual verification

Evidence dates: 2026-11-02–03. Branch `revamp/lame-design-v2`, base `b2ebc9b`.
Status: **VISUAL REJECTED** by the user; technical results below remain historical evidence. See [VISUAL GAP matrix](../docs/V11_VISUAL_REVIEW.md).

## Environment and safety

Android API 35 x86_64 disposable emulator `emulator-5580`, isolated application ID
`id.lame.app.v11.debug`. Native Compose, Room fixture databases, and controlled
transports; no pilot enrollment or real tenant/cutover. Field journeys clear only
this explicitly isolated emulator UID between independent fixtures. Owner tests
create and delete their own named fixture databases. No physical-device claim.
No backend, migration, Android persistence, transport, grant, cutover or enforcement
code changed. Keystore and existing installations were not reset.

Chrome headless screenshots execute the actual React application. Responses reuse
the unit tests' contract fixtures, with explicit synthetic names and observation
expiry. No POST is allowed by the visual harness; no fixture goes into production
source. This is **controlled transport**, not a new Go/PostgreSQL integration run.
Read/write authority, replay, privacy and receipt behavior remain covered by the
existing web tests. The PDF test renders the existing Go PDF test artifact natively;
its checked hash/provenance lives in `app/src/androidTest/assets/visual/README.md`.
It does not bypass `DocumentActivity.FLAG_SECURE` or prove fresh server authorization.

## Checks and results

| Check | Actual result / boundary |
| --- | --- |
| Android debug + release | Passed via managed Gradle wrapper, including final normal application-ID builds; isolated UID artifacts used for emulator only |
| Android JVM | 47 tests, 0 failures/errors/skips; includes checked presentation totals, unknown, signed values and overflow |
| Android lint | Passed, `No issues found` |
| FieldRedesignAcceptanceTest | Passed at 360/393/420dp font 100% and 360dp font 160%: 20 entries, double tap, Undo, next grade, exact 163456g, review sheet, full audit, finalization, history/recreation, offline queue |
| OwnerRedesignTest | 6 tests passed at each of the same four configurations: tabs, original IDs, notices, signed balances, payment, advance, preserved draft ID, stock/shrinkage, receivable separation, daily/offline and long sheet |
| PurchaseScreenTest + DocumentVisualTest | 8 tests passed at each of the four configurations; source/provisional/zero/late-revision safeguards, receipt layout, actual server fixture PDF pages/zoom |
| Affected module regression | Initial 33-test run: 31 passed, 2 failed. Both failures resolved below; not described as a single 33/33 run |
| Targeted failure rerun + DocumentUiTest | 12/12 passed: Sales UI 6, Owner UI 2, Documents UI 4; permission denial, replay/response loss, pending balances, original IDs, inactive/unknown, export/revocation preserved |
| Web | `npm.cmd run typecheck`, `npm.cmd run lint`, `npm.cmd test`, `npm.cmd run build`: passed; 74 tests in 11 files |
| Browser | Four platform routes, access, list/detail, plan/payment forms, adaptive navigation and controlled error at 1440/768/390; no document overflow, JS errors or persistent credentials |

The 33-test regression comprised WeighingPersistenceTest, PurchaseScreenTest,
PurchaseWorkspaceTest, FinanceUiTest, InventoryUiTest, SalesUiTest, OwnerUiTest,
and DailyUiTest. Its failures were:

1. `SalesUiTest.fieldWorkerCannotEnroll`: fixture closed Room before the cancelled
   ViewModel job finished. Teardown now joins that job before closing the database.
   No production coroutine or denial assertion changed.
2. `OwnerUiTest.emptyInactiveAccessLoadingAndErrorNeverRenderZeroFallback`: the old
   “Stok” locator now matched the new home shortcut before the stock section.
   The test opens the actual stock tab and asserts its inactive state. No zero or
   access assertion was removed.

The field harness also correctly refused a reused enrolled fixture UID before a
new width run. Harness setup was corrected to reset **only** the disposable V1.1
UID between independent field fixtures. Guard remains intact; all four final
journeys pass. Initial web harness failures were selectors/response shape, not
application failures (invoice list cannot contain payment-detail rows).
Visual inspection caught the billing action wrapping character-by-character on
390px; mobile invoice rows now use a two-column layout with a full-width action.

## Evidence

Directory: `../.cache/lame-v11-review/`. Open `comparison.html`; image links and
`screenshots.sha256.json` refer to original PNGs, not mockups or edited screenshots.
Owner and field fixtures deliberately differ from reference names/amounts. Some
owner values stress signed int64, and purchase fixtures omit catalog names; the
UI displays that absence honestly. Field checks use a fresh disposable fixture
for each viewport. The gallery chooses captures produced by the relevant suite,
not incidental old files retained when another suite pulls its evidence folder.

- `reference-*.png`: actual local React reference in Chrome, three phone widths.
- `android-{width}-{font}/a1-evidence/`: Petugas native screenshots.
- `android-{width}-{font}/files/a2-evidence/`: owner module/sheet/PDF screenshots.
- `web-*.png`: all four platform routes at three widths, controlled responses.
- `field-*.txt`, `owner-*.txt`, `purchase.PurchaseScreenTest,documents.DocumentVisualTest-*.txt`:
  final instrumentation outcomes. `regression-393-1.txt` retains initial failures;
  `sales.SalesUiTest,owner.OwnerUiTest,documents.DocumentUiTest-393-1.txt` records their rerun.
- `web-visual-results.json`: browser matrix; `comparison.mjs`, `reference*.mjs`,
  `web-visual.mjs`, `android-verify.mjs` are local reproduction helpers.

## Gradle wrapper questions

Used `C:/Users/there/.agents/skills/gradle-run/scripts/gradle_run.py`, workflow
`1caf6df7c7f3e0d8612ede088ccb19e4`, existing `D:/DevCache` cache, JDK 17 toolchain.
Every invocation was standalone. The following bounded questions returned exit 0:

- “Do V1.1 owner totals and shared sheet changes compile and pass JVM tests?”
- “Can the isolated V1.1 debug and instrumentation APKs be built for visual verification?”
- “Do the final V1.1 layouts, exact totals, and new sheet and receipt UI tests compile and pass JVM checks?”
- “Do the corrected stock navigation locator, joined fixture teardown and full audit tests compile?”
- “Does the server PDF visual fixture test compile with the final debug and release layouts and lint?”
- “Do purchase screenshot hosts compile with the same canvas, module bar and sheets as the application?”
- “Do normal application-ID debug/release builds, 47 JVM tests and lint pass after the isolated UI verification?”

The first launcher attempt used Unix `./gradlew.bat`; Windows rejected it before
Gradle started. The Windows entrypoint is **`.\gradlew.bat`**. Windows
`DEBUG` environment echoes `E:\...` command lines; the wrapper labels these as
failure fingerprints even when task exit status is zero. Task outcomes, XML and
lint reports were used; no raw build log was exposed. Node 24.22.0 was available;
the repository recommends Node 22.x, which was not used for this run.
The wrapper workflow was finished after verification; finish removed only its
managed build logs. Screenshots, test-result XML and local evidence remain.
Gallery validation passed for three categories and four Android size selectors;
documentation links and `git diff --check` passed.

No hosted CI, physical-device, fresh API/PostgreSQL or production-readiness result
is claimed. Existing domain acceptance is preserved, not re-executed for this UI task.
