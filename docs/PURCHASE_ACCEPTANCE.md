# Phase 1B.1 M5 acceptance

M5 verifies the existing purchase slice without adding payments, balances, ledger,
inventory, new authentication, or a visual redesign. No PostgreSQL or Room schema
change is needed. Existing migrations and shared golden vectors are retained.

## Reproduction and isolation

Use the prerequisites in [DEVELOPMENT.md](DEVELOPMENT.md), Docker, and a **disposable**
API 35 emulator. Set `ANDROID_SERIAL` to that emulator and `ANDROID_HOME` to its
SDK. The purchase harness resets only `id.lame.app.debug` on that emulator. Never
point it at a phone with developer/pilot work. Each command creates a random
Compose project, fresh database volume and loopback API port and removes its own
resources afterward. Existing development databases are not used.

```sh
npm run verify:phase1-weighing
npm run verify:purchase-android
npm run verify:purchase-ui
npm run verify:purchase-reliability
npm run verify:purchase-volume
npm run verify:infra:race
npm run check:android -- -PlegacyInstall=true
npm run test:android:device -- -PlegacyInstall=true
npm run check:android
```

The last command restores the default application ID/API URL after legacy and
ephemeral-port checks. `verify:infra:race` runs Go's race detector with all integration
tests in the pinned backend Go Linux image, before and after migration rollback
and reapply. It works on Windows without a host C compiler.

## Evidence boundaries

| Scenario | Executable evidence |
| --- | --- |
| Entire offline weighing to purchase | `verify:purchase-reliability`: real MainActivity clicks and text input, distinct FIELD_WORKER/OWNER credentials, locally created supplier/two commodities/three grades/tare preset, 23 packages, context changes, append-only correction, finalization and actual WorkManager upload |
| Purchase lifecycle and access | Same UI harness: denied field credential, complete source import, explicit create, grade grouping and negotiated split, provisional blocking, final review, offline finalization, restart, accepted sync, positive adjustment and fresh ADMIN read-only access |
| Lost response after commit | Fault proxy closes the actual HTTP socket after Go commits the finalization; Room remains pending. Force-stop precedes acknowledgement. Retry uses the original outbox and must reconcile to one base version |
| Duplicate WorkManager execution | The reliability sync stages enqueue two independent real `PurchaseWorker` requests, wait for both to succeed, then compare Room/server receipts and versions; controlled concurrent transport tests additionally exercise deterministic lost-response interleavings |
| Room/PostgreSQL reconciliation | Original weighing IDs/grams and operation receipts; purchase request hashes; immutable canonical commercial bytes, review hashes, totals and signed deltas; complete commercial memberships |
| Negative/zero adjustments | Unchanged real-server `verify:purchase-android` repository harness, plus API/Room tests; these are not represented as UI acceptance |
| Concurrent delivery, dependency wait, conflicts | `PurchasePersistenceTest` uses real Room with a controlled transport: concurrent sync instances, lost response, exact weighing prerequisite, stale source/review receipt, interruption/incomplete import, retained conflict/access queues; Go API integration independently checks real receipt replay and transaction conflicts |
| Financial correctness | Shared Go/Kotlin `golden.json`: half-up once per segment, null/confirmed zero/provisional price, wide integer intermediates, safe overflow rejection, canonical sources/reviews. SQL/Room tests reject fractional persistence and immutable-history updates |
| Authorization | Real API tests cover OWNER/ADMIN scopes, FIELD_WORKER denial even after role promotion, expired/revoked grants, revocation racing receipt replay, foreign business references and receipts. Room tests verify cached capabilities cannot override server rejection |
| Compatibility | Room 2→3 instrumentation retains existing weighing records, pending operation identity and credential reference; normal/legacy build and device suites retain old worker compatibility names |
| Larger sessions | `verify:purchase-volume` creates 100/500/1,000-entry fixtures through the actual weighing API, then performs purchase import/group/price/review/finalize/sync through UI. These larger weighing fixtures are **not** entered manually through UI |

Credentials are passed through stdin into a disposable app-private fixture file,
not command-line arguments, screenshots or reports. Cleanup clears the debug app.
Only synthetic business data and non-secret timing/reconciliation evidence are
exported. Screenshots are captured after enrollment, with the keyboard hidden.

## Performance interpretation

The volume harness reports elapsed import/create/group/review/finalize/sync UI
actions, ten repeated Room workspace reads with exact recalculation, Android PSS,
API fixture preparation and the PostgreSQL reconciliation query duration. Timing
includes instrumentation, scrolling, scheduling and emulator overhead; it is not
a release-device latency guarantee or a statistical benchmark. PSS is one sample
after each independently reset scenario, not proof of absence of memory leaks.

## Results

Observed on 2026-10-12, with full regression verification completed on 2026-10-13,
Windows host, disposable API 35 x86_64 emulator (Pixel 2
profile, 1080×1920), debug/instrumented app, Docker PostgreSQL 17.11 and loopback API.
No new dependencies or production infrastructure were introduced.

The 23-package UI run reconciled 23 immutable originals, one append-only weighing
correction and 35 weighing receipts. Purchase review was Rp8,659,700; offline final
survived force-stop. Dropping the committed server response and replaying preserved
one base version. A UI price adjustment produced Rp9,742,100, delta +Rp1,082,400,
without changing the original. A separately granted ADMIN could read both versions
but could not become their writer.

Volume results (one observation per size; milliseconds unless specified):

| Packages | Import UI | Create UI | Group UI | Review UI | Finalize UI | Sync UI | 10 Room reads + calculations | PSS KiB | Receipts / final versions |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 100 | 449 | 570 | 430 | 1,066 | 377 | 212 | 272 | 145,864 | 6 / 1 |
| 500 | 885 | 748 | 782 | 1,033 | 427 | 26,755 | 828 | 147,190 | 10 / 1 |
| 1,000 | 817 | 773 | 1,895 | 1,133 | 477 | 27,336 | 1,166 | 158,379 | 15 / 1 |

Go weighing-fixture preparation took 580 / 4,223 / 9,028 ms respectively; the final
PostgreSQL reconciliation query took 2,687 / 9,822 / 1,606 microseconds. Each scenario
verified membership count, canonical version bytes/digest, exact total, original
operation hashes and one commercial finalization. UI actions completed without ANR
or test timeout. This is not a frame-time/jank benchmark.

The sync observations include WorkManager scheduling. The existing worker uses a
30-second retry policy when pending work remains; its timing is consistent with
the longer observations, but this run does not isolate that cause. Upload may already be
running before the timed retry action, so these numbers are **not** isolated network
or SQL throughput measurements. The observed delay remains visible as pending work;
there is no unsafe optimistic acknowledgement. No speculative optimization or
weakened constraint was introduced to shorten these observations.

Local verification results:

| Command | Result |
| --- | --- |
| `npm run verify:phase1-weighing` | Passed: clean npm install, formatting/tooling, Go format/vet/test/build, web typecheck/lint/6 tests/build, Android debug/release/JVM/lint/test APK, sqlc reproducibility, source audit, infrastructure and 25 device tests with no skips |
| `npm run verify:purchase-android` | Passed: existing M3 real-server acceptance, including positive/negative/zero adjustments |
| `npm run verify:purchase-ui` | Passed: existing M4 UI acceptance and Room/server reconciliation |
| `npm run verify:purchase-reliability` | Passed: full 23-package UI workflow, dropped committed response, restart and duplicate workers |
| `npm run verify:purchase-volume` | Passed: 100/500/1,000 packages; measurements above |
| `npm run verify:infra:race` | Passed: all Go/integration checks with race detection twice, around rollback/reapply of all six migrations |
| `npm run check:android -- -PlegacyInstall=true` | Passed: legacy debug/release build, lint and 15 JVM tests |
| `npm run test:android:device -- -PlegacyInstall=true` | Passed: 25 legacy device tests, no skips |

The final full suite restored the default Android configuration and passed the same
15 JVM tests. The source audit covered 217 candidate files with no detected leaks;
`npm audit` reported zero vulnerabilities. No migrations, schemas, dependency
versions, SDK targets or lint requirements changed. The interrupted first full-suite
attempt was not counted as a pass: its disposable resources were removed, and the
entire command was rerun successfully.

Hosted Foundation CI runs backend, web and Android build/JVM/lint checks, including
the legacy build. It does not execute the emulator acceptance scenarios above;
those are local evidence. The completion report links the hosted run for the
pushed M5 commit separately so that a previous M4 green run is not counted as M5.

Harness corrections during execution: wait for supplier navigation after save,
avoid scrolling the fixed weighing SAVE button, settle the keyboard before taps,
and perform a fresh weighing review after correction. These preserve the existing
domain rules and financial assertions; they do not bypass the UI or weaken tests.
No production-domain defect was reproduced by these runs. Phase 1B.1 local
acceptance passes within the pilot boundaries below; physical-device and production
readiness are not established by this milestone.

## Remaining pilot boundaries

- One immutable writer device per purchase. Lost-device recovery/takeover is not
  implemented; preserved work requires supervised reconciliation.
- A disconnected device cannot discover a new correction or revocation. Server
  acceptance remains authoritative; rejection preserves the local proposal.
- Process termination is exercised at observable before/after persistence and
  acknowledgement boundaries. This is not power-loss/filesystem fault injection
  inside SQLite's commit implementation.
- Two actual WorkManager requests are exercised in addition to concurrent
  sync-engine tests; their precise OS execution interleaving is nondeterministic.
- Emulator results do not replace physical mid-range/outdoor/TalkBack testing,
  long-duration memory profiling, production identity, TLS, signing or backups.
