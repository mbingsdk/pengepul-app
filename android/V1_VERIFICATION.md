# Lame V1 visual rebaseline verification

Date: 2026-11-02. Branch `revamp/lame-design-v2`, base `13d4672`.
**Technical checks recorded below; visual acceptance awaits user review.**
No merge/push to `main`, hosted CI, physical-device validation or production
fixture is claimed. [UX_REBASELINE](../docs/UX_REBASELINE.md) contains the design
audit, deliberate differences, priorities and V2–V4 contracts.

## Inspect the actual renders

Open `../.cache/lame-v1-redesign/comparison.html` locally. It links the original
screenshots and shows reference/implementation side by side. PNG contact sheets:
`comparison-home-393.png`, `comparison-weigh-keypad-393.png`,
`comparison-review-393.png`, `comparison-web.png` in that directory.

| Evidence | Coverage |
| --- | --- |
| `reference-*-360/393/420.png` | Original local React prototype: home, setup, weighing, review, note |
| `reference-*-1440.png` | Original marketing aside + phone prototype; no platform directory exists in the reference |
| `android-{360,393,420}-1/a1-evidence/` | Native Compose home, supplier, setup, long grade sheet, keypad, IME, Undo, review, history and recreation |
| `android-360-1.6/a1-evidence/` | Same actual journey at 160% font scale, scrollable context and sheet, Save above IME |
| `web/` | 1440/768/390 directory, detail, empty/error; adaptive navigation, denied/login, 160% text |
| `screenshot-hashes.json` | SHA-256 manifest of local PNG evidence; no bearer or real tenant data |

The older `android/` subfolder contains the first 360dp iteration with the
slightly clipped keypad. It is retained as diagnosis evidence, excluded from
the final comparison. Reference values are prototype samples; Android uses
explicitly disposable local Room fixtures; Web uses real disposable SQL rows.
Neither is a fabricated live business dashboard.

## Executed checks

- Gradle, through `gradle-run.py`, using the existing JDK 17 toolchain:
  `:app:assembleDebug :app:assembleRelease :app:testDebugUnitTest
  :app:lintDebug :app:assembleDebugAndroidTest`. Debug/release compile/package,
  **45 JVM tests** and lint passed. The test init script changes only the app
  ID to `id.lame.app.v1` (`.debug` for the debug variant); it does not replace
  sources, grants or transactions. No signed production release is claimed.
- `FieldRedesignAcceptanceTest.nativeFieldJourneyOfflineUndoAndRestart` passed
  at **360×800, 393×852, 420×900, density 160**, and 360×800/font 1.6 on an
  Android 35 x86_64 disposable emulator. The existing journey now checks native
  keypad edits/Hapus, no unexpected IME, explicit system keyboard, fixed
  supplier, 40-option sheet scroll, Save above keyboard, double tap, 21 original
  entries, one append-only Undo, grade changes only for future packages,
  finalization/history, Activity recreation and all outbox rows still PENDING.
  Expected effective total: **20 packages, 203,456g gross − 40,000g tare =
  163,456g net**. Four individual runs, not four different test methods.
  After the final spacing/fixed-sheet-header change, only these four visual
  runs were repeated; the 32-test regression below was not unnecessarily rerun.
- ADB/UIAutomator Back smoke passed on the isolated emulator app: grade sheet
  → setup → supplier picker → home, with the same finalized 163,456g session
  still visible and no new session saved (`back-smoke.json`).
- **32 instrumentation regression tests** passed in one run:
  `WeighingPersistenceTest` (4), `PurchaseScreenTest` (6),
  `PurchaseWorkspaceTest` (1), `FinanceUiTest` (6), `InventoryUiTest` (5),
  `SalesUiTest` (6), `OwnerUiTest` (2), `DailyUiTest` (2). Weighing persistence
  includes reopen, concurrent duplicate intent, replay/conflict and migration
  coverage. UI modules use their existing controlled fixtures, not live
  financial HTTP transactions.
- After each visual run the script force-stopped/relaunched only the isolated
  V1 app. The assertions above prove Activity recreation and database reopen;
  the shell restart itself is only a process smoke, not an additional asserted
  financial recovery test. Existing phone installations were not touched.
- Web: `npm.cmd run test` **74/74**, `typecheck`, `lint`, `build` passed.
  Node used was **24.22.0**, whereas the repository declares Node 22.x; no
  dependency versions were changed. This run does not validate Node 22 itself.
- Chrome smoke with existing Go API/provisioning executables and a new Docker
  Compose PostgreSQL project passed: real directory, 25+3 pagination,
  search/status/empty, modal identity, scroll/focus/Escape, responsive navigation,
  503 clearing/recovery, reload logout, grant revocation and no browser-stored
  credentials. SQL verified zero purchase/sale/finance/inventory effects.
  Read grant issued through official provisioning; no cutover. Project/volume
  removed afterward. This validates the existing API integration, not a new Go
  build or backend regression. Failure responses were deliberately intercepted
  for error-state coverage; normal reads and revocation used the real server.

## Failures found and corrected

- First Web test run: 73/74; the token parity assertion found the old Web action
  color diverging from native Lame v2. Brand/accent and text tokens now align;
  all contrast/parity assertions retained and passed.
- First emulator launch remained offline before boot. Stopped only that owned
  disposable process and restarted it with host hypervisor access; boot and
  the actual instrumentation runs then succeeded.
- Android lint caught `FieldChoice`'s Modifier after another optional argument.
  Reordered the API and named the optional call-site argument; no suppression,
  baseline or weakened lint setting. Final lint XML has no issues.
- Screenshot inspection found a cropped keypad in the first compact layout,
  then unused space above Save on tall screens and a scrolling sheet heading.
  The final layout distributes spare height around the weight display, keeps
  keypad near Save and pins sheet heading/close action. Four visual reruns passed.
- Initial reference desktop capture looked for the mobile "Petugas" label.
  Corrected the desktop locator to "Petugas timbang" and captured 1440px.

## Gradle workflow questions and bounded answers

The managed wrapper owns complete logs; only summaries and generated test/lint
reports were inspected. Windows `DEBUG=release` echoes launcher lines beginning
with `E:`; the summary erroneously categorizes these as compiler fingerprints.
Exit status, failed tasks and XML reports determine the outcomes below.

| Verification question passed to wrapper | Bounded answer |
| --- | --- |
| Does the native weighing keypad and field composition compile? | Initial sandbox attempts exited 1 without a failed task in the bounded summary; subsequent permitted host compile below passed. No source diagnosis is inferred from the launcher echoes. |
| Does the native field redesign compile with access to the existing Gradle cache? | `compileDebugKotlin` exit 0 |
| Do debug/release, JVM tests, lint and the disposable instrumentation APK pass for the V1 presentation changes? | Exit 0; all requested tasks completed |
| Do the compact keypad, inset setup and revised home retain debug/release builds, JVM tests, lint and instrumentation compilation? | Exit 1; `lintDebug` ModifierParameter, corrected as above |
| Does FieldChoice with the canonical Modifier parameter order pass lint and final Android artifacts/tests? | Exit 0, no failed tasks, empty lint issue list |
| Do adaptive weighing spacing and a fixed selector-sheet header compile and pass lint? | Exit 0; debug/release, lint and instrumentation APK passed |

Both managed workflows were finished after recording their outcomes; finish
removed only wrapper-owned logs. Screenshots and verification artifacts remain.

## Remaining visual and pilot limits

- User review is still required. This document is **not VISUAL PASS** and does
  not authorize merging to `main`.
- Native screens intentionally retain fixed supplier, three-decimal grams,
  tare, corrections, pending/receipt distinctions and a full review route.
  The prototype's smaller type, indicative price and note actions are not
  copied where there is no authorized source/document contract.
- Large fonts require scrolling; context can leave the viewport while entering
  weight. Save remains fixed above the keyboard. Test captures can contain
  transient pressed/ripple feedback. No screenshot retouch was applied.
- No physical outdoor/one-handed check was repeated in V1; prior A1.5 findings
  do not prove this new keypad's physical ergonomics. Hardware scale and
  authentication/indicative-price workflows remain V2–V4 design work.
- Owner financial screens were inspected as reference and regression-tested,
  but this branch's Android redesign is the requested Petugas vertical slice.
  Web is a desktop adaptation, not a port of reference mobile/tenant permissions.
- No new live Android–Go transaction acceptance, production performance or
  server deployment is claimed. Room, API, schema, grants, ledger/cutover,
  `.gitignore` and local design sources remain unchanged.
