# V1.2 verification

Branch `revamp/lame-design-v2`, base `ec5f1bb`. V1.1 was visually rejected.
V1.2 design status is **USER REVIEW PENDING**. Technical checks do not establish
visual acceptance. See [design review](../docs/V12_DESIGN_REVIEW.md).

## Boundaries

Android emulator API 35, isolated application ID `id.lame.app.v12.debug`.
Only this disposable UID is cleared for the field test's fresh-workspace guard.
No phone, pilot enrollment, backend, schema, grant, or real transaction is changed.
Compose tests use real Room/repositories where their existing fixtures support
them, with controlled transport. They are not a new physical/API/PostgreSQL E2E.
The PDF test renders the existing synthetic server PDF asset through PdfRenderer;
production FLAG_SECURE and export authorization are preserved.

Web captures use Chrome and controlled GET-only contract fixtures. Bearers in
these helpers are synthetic; application credentials remain memory-only.
Reference Vite caches are outside `Lame Design v2/`.

## Execution evidence

- Web: `npm.cmd run test/typecheck/lint/build --workspace admin-web`, invoked as
  separate npm scripts: 74 tests / 11 files passed; typecheck, lint and build passed.
- Android JVM: 47 tests / 17 classes, zero skipped/failures/errors. Lint reported
  `No issues found`. Debug and release builds passed via the managed Gradle wrapper.
- Initial proportional regression: **32/33**, not a claimed 33/33 full run.
  Weighing persistence, Purchase, Finance, Sales, Owner and Daily passed. Sorting
  exposed the nested picker/IME problem. A diagnostic assertion proved the output
  grade remained empty; validation correctly refused review.
- After replacing the nested picker with a separate sheet: targeted Inventory
  (5) and Sales (6) tests passed, including explicit grade, mass balance, original
  operation/receipt, recovery, write-only and revocation assertions. No domain
  constraint or assertion was relaxed.
- Owner's first anchor test was updated from text lookup to the accessible
  description of the new information icon; all original checks remain.

### Final viewport checks

The emulator session stopped between captures; completed logs were retained and
only unfinished configurations were resumed. Screenshots are real native renders,
not reference images copied into implementation slots.

| Configuration | Field journey | Owner/module captures | Purchase/PDF captures |
| --- | --- | --- | --- |
| 393dp / 100% | 1 passed | 7 passed | 8 passed |
| 360dp / 100% | 1 passed | 6 passed initially; Back test passed after synchronization fix | 4 passed |
| 420dp / 100% | 1 passed | 7 passed | 4 passed |
| 360dp / 160% | 1 passed | 7 passed | 4 passed |

The 393dp purchase run includes all seven existing purchase tests plus the PDF
visual test. Other sizes intentionally run three visual purchase cases and the
PDF case, not the whole purchase suite again. Counts are executions, not distinct
test coverage. Field includes repeated entries, Undo, keyboard, offline storage,
restart, review, audit and the unavailable-note state.

At 360dp, the popup assertion initially raced asynchronous system Back dispatch.
The test now checks dispatch success and waits up to five seconds for the sheet
to disappear, retaining the absence assertion. Its targeted rerun passed; no
production dismissal behavior was changed.

Document security regression initially passed 2/4: two tests still selected the
old text Back button instead of the new accessible icon. Only those selectors
were changed; export authorization, revocation and source-navigation assertions
remain intact. Both affected tests passed in the targeted rerun (2/2); the other
two passing cases were not rerun. This is not a claimed single 4/4 full rerun.

Normal application-ID debug and release builds also passed (managed run 0010,
156.695 seconds); these APKs were not installed over any existing pilot app.
The Back synchronization and document-selector test APK builds passed (0011/0012).

Gallery validation passed in Chrome: three roles, four Android configuration
selectors, working local images and no JavaScript errors/page overflow. Web smoke
covered 1440/768/390px directory, filter, empty/denied/error, detail, approvals,
plans, billing and form/navigation states. The three anchor comparison captures
are `comparison-field.png`, `comparison-owner.png`, and `comparison-web.png`.
Native 393/420dp anchors and 360dp/font-160% weighing, long picker, purchase detail,
Owner home and payment keyboard were visually inspected alongside the reference.
At 160%, content and navigation scroll; fixed Save/review actions remain reachable.
Some ComponentActivity fixture screenshots use different system-bar icon contrast
from MainActivity; they are not new physical-device evidence.

## Reproduce locally

The ignored `.cache/lame-v12/` contains reference capture scripts,
`android-verify.mjs`, the isolated Gradle init script, `web-visual.mjs`,
`comparison.mjs`, `verify-gallery.mjs`, screenshots and test output.
`VISUAL_WIDTH`, `VISUAL_FONT`, and `VISUAL_SUITE` select the emulator capture.
Do not run its disposable reset against an existing application ID.

Gradle was run with `gradle_run.py` workflow `9d82fa45a7aafc24e4c52c6831d242b4`,
the repository wrapper, JDK 17 and the installed SDK. Intermediate questions
checked anchor compilation, keypad/amount layout compilation, shared component
compilation, tab/selector compilation and diagnostic test compilation; each
returned exit 0. The broader question “Apakah hasil UI V1.2 lolos debug/release,
JVM, lint, dan APK instrumentation?” returned exit 0. The sheet fix was verified
by the subsequent 11 instrumentation tests, not compilation alone.
The workflow was finished after validation; only wrapper-owned temporary logs
were removed. Screenshot/test evidence remains in `.cache/lame-v12/`.
The disposable emulator's size, density and font scale were restored before shutdown.

No hosted CI, backend regression, physical-device acceptance or real cutover was
run for this presentation change. Existing pilot evidence is historical, not
relabelled as a new pass. Production authentication, reference-price feeds,
weighing notes and digital-scale integration remain separate functional gaps.
