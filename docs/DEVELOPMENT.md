# Local development

Phase 7 M2 adds migration 000016 and [tenant lifecycle](PLATFORM_TENANT_LIFECYCLE.md):
existing/new businesses receive immutable UNSET baselines, readable/filterable
with the unchanged M1 platform read grant. Transition APIs and enforcement are
not implemented. Apply migrations before using the updated Web Admin; do not
interpret UNSET as a cutover or access decision.

Phase 7 M1 [Platform Tenant Directory](PLATFORM_TENANT_DIRECTORY.md) adds migration
000015, explicit `provision-platform` issue/revoke commands and the live Web Admin
`/tenants` page. Follow its private credential and approved-expiry procedure before
opening the directory; existing tenant grants do not work. No cutover is needed.

Phase 1B.2 M1 adds migration 000007 and the [supplier ledger foundation](SUPPLIER_LEDGER.md).
It leaves financial activation disabled. Use `verify:infra` / `verify:infra:race`
for disposable cutover tests; no activation CLI/API is provided. M2 adds migration
000008 and the [Supplier Finance API](SUPPLIER_FINANCE_API.md), with separate
operator-provisioned grants and atomic payment/advance receipts.

M5 purchase reliability, isolated emulator/database setup, full verification
commands and measured results: [PURCHASE_ACCEPTANCE.md](PURCHASE_ACCEPTANCE.md).

For an existing pre-rename installation, follow [BRAND_TRANSITION.md](BRAND_TRANSITION.md)
before starting the new Compose project or installing a new Android package.
Fresh installations use Lame identifiers. The compatibility build preserves an
existing pilot's local data and credentials; it is not a cross-UID data transfer.

## Phase 1B.1 M4 Android purchase UI — 2026-10-12

M4 connects [purchase screens and supervised enrollment](PURCHASE_ANDROID.md#m4-purchase-ui)
to the M3 repository, complete-source cache and original WorkManager outbox.
PostgreSQL migrations 000001–000006, Room schemas 1–3 and Phase 1A API contracts
are unchanged. Runtime dependency versions and targetSdk 36 are retained. Compose
instrumentation uses `ui-test-junit4` and the debug `ui-test-manifest`, both resolved
through the existing Compose BOM 2025.12.01.

On Windows, select a disposable emulator and a valid SDK before running:

```powershell
$env:ANDROID_SERIAL = 'emulator-5570'
$env:ANDROID_HOME = Join-Path (Get-Location) '.tools/android-sdk'
npm run check:android -- -PlegacyInstall=true
npm run test:android:device -- -PlegacyInstall=true
npm run verify:purchase-android
npm run verify:purchase-ui
npm run verify:phase1-weighing
```

Use your installed SDK path if not using the workspace toolchain. Docker Desktop's
Linux engine must be running. Each acceptance verifier owns a fresh Compose project
and volume. The UI verifier **clears the disposable emulator's debug application**
before/after the scenario; never select an installation containing pilot data.
It uses an ephemeral API port; the final full suite restores the default debug port.
No test grant or token is printed, passed in shell arguments or committed.

The first full device run exposed missing pre-branding WorkManager class bridges.
M4 restores the two delegating `id.pengepul` worker classes required by the existing
compatibility test and [installation transition](BRAND_TRANSITION.md). They keep
persisted job class names working; visible branding and current implementation
packages remain Lame. The test was retained unchanged.

| Final command/check | Result |
| --- | --- |
| `npm run verify:phase1-weighing` | Passed as one complete command: clean install, formatting/tooling, Go vet/tests/build, web, Android, sqlc, source audit, fresh infrastructure, npm audit and device tests. |
| Android debug/release, JVM and lint | Passed; 15 JVM tests including shared money/hash vectors. `warningsAsErrors` and existing lint checks retained. |
| Default and `-PlegacyInstall=true` device suites | Passed; 25 tests each, zero failures/errors/skips on the API 35 emulator. Includes old worker names, migration/persistence, Compose accessibility and source/history invariants. |
| `npm run verify:purchase-android` | Passed against real HTTP/PostgreSQL; original 23-package repository acceptance and positive/negative/zero adjustments retained. |
| `npm run verify:purchase-ui` | Passed through the actual UI: OWNER creation/finalization/positive adjustment, disconnected API, process restart, repeated sync, FIELD_WORKER denial and separate ADMIN read-only history. |
| Web TypeScript / ESLint / Vitest / production build | Passed; six tests, no lint warnings. |
| Fresh PostgreSQL / migration round trip / health | Passed with PostgreSQL 17.11; all six migrations up/down/up/repeated up, integration runs, container build, health outage/recovery and graceful shutdown. |
| sqlc / Room schema comparison / source audit / npm audit | Passed; no generated/schema drift, detected secrets or machine-specific paths; zero npm vulnerabilities. |

The form-state regression test preserves entered prices across a late Room revision
while invalidating the review checkbox. Finalization additionally compares the
displayed revision/digest to the current workspace before calling the repository;
it never silently approves a newer review. No local test/build failures remain.
These results do not claim a GitHub-hosted run for this change.

Evidence is stored locally in ignored `.cache/m4-legacy.log`,
`.cache/m4-m3-regression.log`, `.cache/m4-ui-final.log`, `.cache/m4-full-final.log`
and `.cache/purchase-ui-evidence/`. The real UI harness is distinct from the M3
repository acceptance. It drives provisioning, source import, grouping/splitting,
provisional-price blocking, review, offline finalization, force-stop/reopen,
server acceptance, duplicate retry and a positive price adjustment through
`MainActivity`. A separately provisioned ADMIN reads the remote history without
gaining writer controls. See PURCHASE_ANDROID.md for screenshots and exact totals.

Remaining pilot boundaries: one writer per purchase, supervised recovery, no
automatic conflict repair, and remote-only detail requiring network. Cached access
cannot detect unseen revocation or source changes while offline; server acceptance
rechecks both. Payment, ledger, inventory and production identity remain out of
scope. Physical-device and large-session performance, supervised writer recovery
and GitHub-hosted verification are not claimed by local emulator tests.

## Phase 1B.1 M3 verification — 2026-10-11

M3 implements the [Android purchase repository, Room and sync layer](PURCHASE_ANDROID.md).
Room migration 2→3 adds 14 purchase tables and invariant triggers, preserving the
original installation, weighing entries/corrections, pending operations and
credentials. Existing PostgreSQL migrations 000001–000006 and Room schemas 1/2
remain unchanged. No dependency or persistent installation identifier changed.
The only API addition is the authorized complete-source manifest described in
[PURCHASE_API.md](PURCHASE_API.md); existing M2 mutations remain unchanged.

| Command/check | Result |
| --- | --- |
| `npm run verify:phase1-weighing` | Passed: clean npm install, formatting/tooling, Go vet/tests/build, web, Android, sqlc, source audit, fresh infrastructure, audit and 17 device tests. |
| Web TypeScript / ESLint / Vitest / Vite build | Passed; six tests, no lint warnings. |
| Android builds / JVM / lint | Passed; 13 JVM tests including unchanged M1 golden vectors plus exact request encoding and offset/nanosecond timestamp tests. |
| `npm run check:android -- -PlegacyInstall=true` and `npm run test:android:device -- -PlegacyInstall=true` | Passed; 17 tests including migration and compatibility worker/credential checks. |
| `npm run verify:purchase-android` | Passed against real Go HTTP/PostgreSQL: complete 23-package import, disconnected offline creation, two segments, provisional/final prices, Rp 8,659,700, force-stop/reopen, 11 base receipts, identical Go/Kotlin request hashes and repeat sync without duplicates; positive/negative/zero adjustments also accepted, with 23 receipts and four immutable versions. |
| `go test -race -tags=integration -count=1 ./...` | Passed in the pinned Go Linux image twice, before/after isolated migration rollback and reapply. |
| Fresh Compose/PostgreSQL and all six migrations | Passed up/down/up/repeated up, source-copy rehearsal, API health outage/recovery and graceful shutdown. |
| `go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7 -shellcheck= .github/workflows/ci.yml` | Passed; local ShellCheck is unavailable. Hosted CI has not run for these uncommitted changes. |

Use a disposable emulator, Docker and the existing toolchain prerequisites. For
the real repository acceptance harness, set the emulator serial, for example:

```powershell
$env:ANDROID_SERIAL = 'emulator-5554'
npm run verify:purchase-android
```

Use the serial reported by `adb devices`; `ANDROID_HOME` must point to the SDK
containing platform-tools (or use the existing `.tools/android-sdk` fallback).
On POSIX, use `ANDROID_SERIAL=emulator-5554 npm run verify:purchase-android`.
The harness provisions only disposable test grants; no pilot grant-duration
policy is selected. It never uses the developer's regular Compose database or
production Android credential stores. Credentials pass through adb stdin/private
files and cleanup removes the harness's own database, files and infrastructure.

Device tests cover incomplete/interrupted/hash-mismatched source imports,
staleness, exact weighing correction prerequisites, duplicate Save and workers,
lost responses, expiry/revocation/role denial, receipt/revision conflicts,
immutable versions, overflow/confirmed zero and non-integer SQL rejection. A
201-operation blocked chain cannot starve an unrelated purchase.
Evidence is in ignored `.cache/purchase-m3-full-suite.log`,
`.cache/purchase-m3-acceptance.log`, `.cache/purchase-m3-race.log` and
`.cache/purchase-m3-legacy.log`.

Boundaries remain: no purchase screens/navigation, no financial external effects,
no automatic conflict reconciliation or lost-writer takeover. Cached offline
capabilities cannot detect an unseen server revocation/correction; acceptance
always rechecks authoritative state. Device verification used API 35, while the
app retains minSdk 23 / compileSdk and targetSdk 36. Real device/two-device pilot
drills and GitHub-hosted verification remain M5 work.

## Phase 1B.1 M2 verification — 2026-10-11

M2 implements the [Go purchase API and supervised enrollment](PURCHASE_API.md).
Migration `000006_purchase_api` adds eight scoped persistence/audit tables and
draft, adjustment and enrollment guards. Migrations 000001–000005, Phase 1A Go
code, Android code/Room schemas and shared golden fixtures remain unchanged.
No runtime dependency was added or upgraded.

| Command/check | Result |
| --- | --- |
| `npm run verify:phase1-weighing` | Passed as one complete command: clean npm install, formatting, tooling, Go vet/tests/build, web, Android, sqlc, source audit, fresh infrastructure, npm audit and device tests. |
| Web typecheck / ESLint / Vitest / production build | Passed; six tests, zero lint warnings. |
| Default Android debug/release, JVM tests, lint and instrumentation | Passed; 11 JVM tests including Kotlin golden vectors, seven device tests on a disposable API 35 emulator. |
| `npm run check:android -- -PlegacyInstall=true` and `npm run test:android:device -- -PlegacyInstall=true` | Passed; seven compatibility/Phase 1A device tests. The full suite afterward restored and verified the default Lame build. |
| `go test -race -tags=integration -count=1 ./...` | Passed twice in the pinned Go 1.26.8 Linux container against isolated PostgreSQL, before and after migration rollback/reapply. Includes existing domain/Phase 1A tests and 15 new M2 integration tests. |
| `npm run verify:infra` (included in the full suite) | Passed: fresh Compose/PostgreSQL, all migrations up/down/up/repeated up, integration twice, container build, health outage/recovery and graceful shutdown. |
| Branding database-copy rehearsal | Passed; verified all 28 fixture tables, including migration history and a temporary exact BIGINT/JSON probe; rejected restore into a nonempty destination. |
| sqlc, Room schema comparison, source/Gitleaks audit, `npm audit` | Passed; no generated/schema drift, detected secrets or machine-specific source paths; zero npm vulnerabilities. |
| `go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7 -shellcheck= .github/workflows/ci.yml` | Passed; ShellCheck is not installed locally. |

M2 tests cover tenant and writer isolation, access for OWNER/ADMIN, denial for
FIELD_WORKER, grant expiry, renewal, revocation, role changes, operation-ID reuse,
concurrent finalization, an HTTP connection dropped after commit, immutable price
history, null/provisional/confirmed-zero prices, exact large JSON integers,
overflow/invalid-command rollback, source dependency scope, late Phase 1A
corrections, canceled-source reuse and positive/negative/zero adjustment deltas.
Enrollment tests also reject treating an updated old device as newly enrolled.

Branding checks found only intentional legacy identifiers in compatibility workers,
installation/database selection and transition guards. Both package paths export
identical Room identity hashes for versions 1 and 2. Existing business/device/
operation IDs are preserved. Real pilot installations and databases were not
migrated by verification; follow BRAND_TRANSITION.md for supervised cutover.

Ignored evidence: `.cache/purchase-m2-final-suite.log`,
`.cache/purchase-m2-final-race.log` and `.cache/purchase-m2-legacy.log`.
Disposable verification containers/volumes are cleaned up by the verifier.
No unresolved local test/build/lint failures remain. Hosted CI must still run
after commit/push; these results do not claim a GitHub-hosted pass.

Remaining boundaries: explicit operator-approved grant duration with no default,
one writer device per purchase and no takeover protocol, no Android purchase
Room/outbox/UI yet, no payments/ledger/balances/inventory or external effects.
Production identity/TLS, signed release deployment, real-phone upgrade validation
and large-session performance measurements remain outside this milestone.

## Lame rename verification — 2026-10-09

The rename fixes align Go imports, Android source/schema paths, web token-test
paths and formatting. No dependency upgrades or changes to migrations 000001–000003
were needed. The following checks passed locally:

- `npm run verify:phase0`: clean install, format, tooling guard test, Go vet/tests/build,
  six web tests/typecheck/lint/build, Android debug/release/lint/11 JVM tests,
  sqlc drift, source audit, PostgreSQL migration up/down/up and integration,
  container health outage/recovery, and npm audit (zero vulnerabilities).
- `npm run check:android -- -PlegacyInstall=true` and
  `npm run test:android:device -- -PlegacyInstall=true`: compatibility build,
  11 JVM tests and seven device tests passed on a disposable API 35 emulator.
- `npm run check:android` and `npm run test:android:device`: restored the default
  new-ID build; its seven device tests also passed. Compatibility tests cover
  legacy worker lookup, database selection and Keystore credential persistence;
  they do not claim cross-UID transfer or an upgrade on a real pilot phone.
- `go test -race ./...` in the pinned Go Linux container and
  `go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7 -shellcheck= .github/workflows/ci.yml`
  passed. ShellCheck is not installed locally. Hosted CI remains to be run after push.

The infrastructure suite also copied and verified all 20 public tables in its
isolated fixture (including one temporary BIGINT/JSON probe), and rejected a second
restore into the nonempty destination. Real pilot databases/installs were not
migrated. Follow BRAND_TRANSITION.md for supervised cutover. Ignored evidence logs
are `.cache/lame-fix-*.log`. CI now includes tooling tests and compatibility builds,
and detects untracked Room schema output as well as modified tracked schemas.

The Phase 0 baseline is retained. Phase 1A adds Android offline weighing and the
authenticated `/v1/weighing/` API. Health routes remain `GET /livez` and
`GET /healthz`. M2 adds the [authorized Go Purchase API](PURCHASE_API.md).
Purchase Android UI, ledger, payments, inventory, billing, documents and
notifications are not implemented. Earlier verification records below describe
their historical Phase 0 commits; current setup is documented here.

## Phase 1A device setup and verification

Complete First run below, including migrations, then provision a pilot device:

```sh
npm run dev:provision-weighing -- --business-name "My weighing pilot"
```

This creates a business, field-worker membership and revocable device credential.
The one-time output is `.cache/weighing-device.json` (ignored); the command refuses
to overwrite an existing file and never prints the token. Read its `token` locally
and enter it in Android's **Hubungkan perangkat** screen while the API is running.
Do not commit, screenshot or share the credential. The Android emulator uses
`10.0.2.2:8080`; initial enrollment needs network, subsequent field entry does not.

To add a device to existing membership, use
`npm run dev:provision-weighing -- --business-id <uuid> --user-id <uuid> --output ../.cache/another-device.json`.
Output paths are relative to `backend/`. To revoke it, use
`npm run dev:provision-weighing -- --business-id <uuid> --revoke-device <uuid>`.
Provisioning is a local operator command with database access, not an exposed
registration service. A replacement device cannot take over existing sessions.

Phase 1B.1 purchase enrollment uses the separate **M2 operator command**
`npm run dev:provision-purchase`, not another option on the weighing command.
See [PURCHASE_API.md](PURCHASE_API.md) and [PHASE1_PURCHASE.md](PHASE1_PURCHASE.md#10-tenant-isolation-and-authorization)
for verified operator enrollment, fresh OWNER/ADMIN device grants and supervised
recovery limits. Do not promote a FIELD_WORKER membership or issue purchase access
using these weighing commands. Existing credentials gain no financial capabilities.
The policies and shared Go/Kotlin contract vectors are recorded in
[DECISIONS.md](DECISIONS.md) and [PHASE1_PURCHASE_VECTORS.md](PHASE1_PURCHASE_VECTORS.md).
M1 database/domain and M2 API/enrollment are implemented; M3–M5 remain separate.

## Phase 1B.1 M1 database/domain foundation

M1 adds pure Go purchase lifecycle, source/price snapshots, review digests and exact
money rules in `backend/internal/purchase`, with matching Kotlin money/source/review
rules in `android/app/src/main/java/id/lame/app/purchase`. Both test suites load
`testdata/purchase/golden.json`; do not regenerate expected hashes from production
code. M1 itself added no routes or capabilities. M2 now registers purchase routes,
which reject unauthenticated requests with 401 and require separate expiring grants.
No purchase Room/UI or external financial side effects are implemented.

New migrations, after the unchanged 000001–000003:

- `000004_purchase_foundation`: nine scoped tables for purchase headers, immutable
  source/price/commercial snapshots, applied adjustment chains and grant storage;
  identity/state/immutability/sealing guards. Grant expiry has no policy default.
- `000005_purchase_integrity`: canonical SQL serialization and deferred source,
  membership, price, totals, digest and version-chain validation at commit.

Applied adjustment facts are stored with their commercial version. M2 migration
`000006_purchase_api` adds draft selections/assignments, adjustment proposals,
immutable operation/audit/security events and authorization guards. The service
commits authorization-checked commands, audit and receipt atomically. Direct SQL
is not an operator purchase interface. Roll back 000006 before the M1 migrations.
Rollback 000005 before 000004; reverting M1 drops its tables/data while preserving
Phase 1A. The isolated integration suite verifies rollback with real weighing data
and reapplies both migrations. Do not use rollback on live data to revise history.

Verification for M1:

```sh
npm run verify:phase0
npm run test:android:device
```

The full Phase 0 suite passes clean install, formatting, Go vet/unit/build, web
typecheck/lint/tests/build, Android debug/release/JVM/lint/instrumentation APK, sqlc
drift, source audit, fresh PostgreSQL migrations/integration/rollback/container and
health checks, and npm audit (zero vulnerabilities). Device tests also pass on the
disposable API 35 emulator (five existing Phase 1A tests). Eleven Android JVM tests
pass, including five purchase test methods that consume the shared cases.

`go test -race ./...` cannot run in this Windows environment with CGO disabled;
the same command passes in the pinned Go 1.26.8 Bookworm container, with the repository
mounted read-only at `/workspace` and working directory `/workspace/backend`.
Local scratch logs are ignored under `.cache/purchase-m1-*.log`. No production
credentials, membership changes, Android schema changes or dependency upgrades are
part of M1. Hosted verification requires a new run of the changed commit.

### Target SDK 36 lint exception

Run [37745443171](https://github.com/mbingsdk/pengepul-app/actions/runs/37745443171/job/113205698146)
passed SDK setup, then failed `OldTargetApi` at `targetSdk = 36`. M1 keeps the tested
API 36 target and places `//noinspection OldTargetApi` only on that assignment in
`android/app/build.gradle.kts`. This release-policy advisory is deferred to a
separately tested target-SDK migration; remove that suppression with the migration.
`abortOnError`, `warningsAsErrors`, all other lint checks, APK/JVM/instrumentation
builds and Room schema-drift checks remain enabled. There is no blanket baseline
or SDK/dependency upgrade. Android checks pass locally with the exception applied;
this does not claim that a hosted run of these unpushed changes has succeeded.

## Phase 1A local runtime notes

If port 8080 is occupied, use PowerShell `$env:HTTP_ADDR='127.0.0.1:18080'` before
`npm run dev:backend`, and `$env:ANDROID_API_PORT='18080'` before Android builds.
POSIX equivalents are `HTTP_ADDR=127.0.0.1:18080 npm run dev:backend` and
`ANDROID_API_PORT=18080 npm run check:android`. Remove the overrides to restore
8080. This setting only affects debug; release still uses an invalid HTTPS
placeholder until production configuration and signing are supplied.

In Android, create commodities, their categories and optional tare presets using
**Atur komoditas dan wadah**. Then choose/create a supplier, choose weighing
context, optionally enter expected package count, and start. Every Save commits
entry, session revision and outbox in one Room transaction. Original entries and
corrections survive app force-stop; clearing app data/uninstalling is destructive.

```sh
npm run format
npm run verify:phase1-weighing
```

The Phase 1A command runs the entire `npm run verify:phase0` first, then
`npm run test:android:device`. Start an API 35+ emulator beforehand. The Phase 0
suite retains clean npm install, formatting, Go vet/tests/build, web checks,
Android builds/JVM tests/lint, sqlc/source checks, fresh Compose verification,
PostgreSQL integration and audit. Device tests add exact Room migration 1→2,
offline/reopen, duplicate save, grouped totals/corrections, lost-response retry,
duplicate sync execution and stale-revision conflict handling. Individual entry
points remain `npm run test:integration` and `npm run test:android:device`.

Use a disposable test emulator for instrumentation: the Gradle test runner may
uninstall the debug application afterward, deleting its local pilot data. Install
the debug APK again and re-enroll before manual UI tests. Do not run this suite on
a field device containing unsent work. The ordinary build/check commands do not
install or uninstall an application.

Manual acceptance: weigh Wortel Besar (8), Sedang (6), Kecil (4), Kentang Besar
(5) in one Pak Amir session, with airplane mode and Wi-Fi off. Force-stop after
four saves, reopen/resume, correct a deliberate error, review and finalize offline.
Reconnect and request sync. Use authenticated `GET /v1/weighing/sessions/{id}`
to compare 23 unique entry IDs/sequences, category counts, immutable original
weights, correction history and integer totals. Repeat sync and compare again.
Credentials and local screenshot evidence must remain in ignored directories.

Current server migrations: `000001_identity`, `000002_weighing` (device/catalog,
sessions, entries, corrections, operation receipts, scoped constraints and audit
guards), `000003_weighing_insert_guards` (closed-session insert protection).
Each has a down migration. Rollback of 000002 destroys weighing data and belongs
only in disposable verification databases. Room schema 2 adds the weighing
tables and explicit trigger constraints; additive migration preserves schema 1's
installation identity. Both schemas are exported under `android/app/schemas/`.

### Phase 1A verification record — 2026-10-08

`npm run verify:phase0` passed: Go format/vet/unit tests/build; web clean install,
typecheck, zero-warning lint, 6 tests and production build; Android debug/release,
6 JVM tests, lint and instrumentation APK; sqlc drift/source/Gitleaks checks;
fresh PostgreSQL 17.11 up/down/up/repeated-up and integration; API container health
200 → 503 → 200, liveness and graceful shutdown. npm audit reported 0 vulnerabilities.
`npm run test:integration` also passed against the development PostgreSQL instance.

Five emulator instrumentation tests passed (the original installation test plus
four Phase 1A persistence/migration/sync tests). The UI-driven API 35 x86_64
acceptance scenario created Pak Amir offline, saved 8/6/4 Wortel packages across
three configured categories and 5 Kentang packages in one session. After four
entries, force-stop/reopen preserved data and context. All 23 entries were saved
in airplane mode with Wi-Fi disabled. A wrong reading was corrected from 51.4 kg
to 52 kg with a reason, retaining the original entry; review/finalization worked
offline. After reconnect, the server had exactly 23 unique IDs and sequences,
one correction, and category counts 8/6/4/5. Bruto: 1,021,800 g; tare: 50,600 g;
net: 971,200 g. Repeated sync returned an unchanged snapshot. No AndroidRuntime
crash was observed. Ignored local evidence: `.tools/phase1-*.png` and
`.tools/phase1-verified-session.json`.

No runtime dependencies were added or upgraded. The dependency pins listed in
this document remain selected. Pilot enrollment, single-device ownership,
operator conflict examination, debug-only local API configuration and unsigned
release limitations are detailed in PHASE1_WEIGHING.md. Hosted CI and physical
outdoor/TalkBack testing are not claimed by these local results.

The final `npm run verify:phase1-weighing` also passed as one complete command,
including its clean Phase 0 suite and five device tests. `go test -race ./...`
passed in the pinned Go 1.26.8 Linux container. No unresolved build/lint failures
or dependency audit findings remain. The release APK remains unsigned.

A final Android layout check caught duplicated keyboard insets on small screens.
After fixing inset consumption, `npm run check:android` passed again. Emulator
inspection confirmed the input clears, numeric focus/keyboard return after save,
and the package/weight label, numeric input, running total and Save remain visible
at 960×1704 / 420dpi with 130% text and the keyboard open. Other context/actions
remain vertically scrollable. Screen size/font settings were restored. Source
audit and `git diff --check` passed after the documentation updates.

## Prerequisites

- Go 1.26.8 (pinned in `backend/go.mod`; Go can download this toolchain automatically).
- Node 22.23.3 (also pinned in `.node-version` and CI), with npm 10.9.9;
  dependencies are locked in the root `package-lock.json`. npm is the baseline
  package manager; do not generate or commit an additional package-manager lockfile.
- Docker with Compose v2 and Linux containers.
- JDK 17; set `JAVA_HOME` to its installation directory.
- Android SDK: platform 36, build tools 35.0.0, platform tools. Set `ANDROID_HOME`
  or set `sdk.dir` in the ignored `android/local.properties`.
- Android Studio is optional. Open the `android/` directory to use it.

The first install/build needs network access to download the pinned dependencies,
toolchains and container images. Subsequent cached builds may need fewer downloads.

Set the environment variables through your shell or Android Studio. Use an SDK
path belonging to your machine; do not copy another developer's `local.properties`.
JDK 17 is required to launch this Gradle wrapper, even when a Gradle toolchain
resolver is available for compilation. The root runner can also use ignored
project-local tools under `.tools/`, but these are not needed for a normal setup.

Gradle 8.13 is supplied through the official wrapper with distribution checksum
verification. Android uses AGP 8.13.2 and Kotlin 2.2.21. The AGP compatibility
table is at https://developer.android.com/build/releases/agp-8-13-0-release-notes.
AndroidX and compiler dependencies are pinned after resolving stable compatible
versions. Update them deliberately and run the full checks.

## First run

From the repository root, in PowerShell or a POSIX shell:

```sh
npm ci
npm run setup
npm run db:up
npm run db:migrate
npm run dev:backend
```

In another terminal:

```sh
npm run dev:web
```

The setup command creates `.env` with a randomly generated local PostgreSQL
password and preserves existing `.env` files. Credentials are never committed.
PostgreSQL binds only to `127.0.0.1:5433` by default, with its named volume managed
by Compose. Adjust `POSTGRES_PORT` in `.env` if needed. The backend binds to
`127.0.0.1:8080`. Its startup fails if PostgreSQL is unreachable. The root runner
constructs `DATABASE_URL` from local settings; an explicitly supplied
`DATABASE_URL` overrides that construction. For direct `go run`, set
`DATABASE_URL` yourself; the backend does not implicitly read files.

- `http://127.0.0.1:8080/livez`: process liveness, independent of the database.
- `http://127.0.0.1:8080/healthz`: database reachability; 200 when available, 503
  with a generic JSON body otherwise. This is not a migration-version check.
- `http://127.0.0.1:5173`: admin web shell. Vite proxies `/api` to the backend;
  no permissive CORS policy is needed. The login screen is a preview only and
  collects no credentials; authentication is not implemented.

`npm run db:down` stops the local stack and retains its database volume.
`npm run db:rollback` reverses one migration and **drops the foundation tables**;
use only on a disposable development database. Never run it on production data.
Changing `.env` credentials does not rotate credentials in an existing volume.
The values supplied by `.env.example`, with its password placeholder replaced,
are sufficient for the default local stack. `npm run setup` performs that replacement
automatically. Never copy real credentials into `.env.example`.

## Android

### GitHub Android setup failure and fix — 2026-10-08

Inspected Foundation runs
[37719704495](https://github.com/mbingsdk/pengepul-app/actions/runs/37719704495/job/113124298083)
and the newer
[37720523027](https://github.com/mbingsdk/pengepul-app/actions/runs/37720523027/job/113126871572),
both at Phase 1A commit `5817b525957f229eebc4244a939d572b97aa6433`.
Backend and web succeeded; Android failed before any Gradle checks ran.

The setup action downloaded command-line tools build 12266719 (revision 16.0)
and successfully accepted SDK licenses. It then invoked `sdkmanager tools` and
reported `Warning: Failed to find package 'tools'`, exiting 1. The failure is the
action's default package list, not a Kotlin/AGP/JDK incompatibility or a failed
test. The earlier "Wrong version in preinstalled sdkmanager" message was handled
successfully by downloading the requested command-line tools.

The minimal fix sets `packages: platform-tools` on the existing
`android-actions/setup-android@v3` step. Its
[input definition](https://github.com/android-actions/setup-android/blob/v3/action.yml)
defaults to `tools platform-tools`; Android's
[tool documentation](https://developer.android.com/tools) distinguishes current
command-line/platform tools from the replaced SDK Tools package. Setup still
installs command-line tools and accepts licenses. The following explicit SDK 36 /
build-tools 35.0.0 installation, JDK 17, Gradle, Android checks, Room schema-drift
check and report upload are unchanged. No dependency versions are upgraded and
no failures are ignored.

Local validation commands for this change:

```sh
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7 -shellcheck= .github/workflows/ci.yml
npm run check:android
git diff --exit-code -- android/app/schemas
npm run format:check
npm run check:source
git diff --check
```

`actionlint` 1.7.7 validates the workflow/action inputs; optional ShellCheck is not
installed locally, so only that external analyzer is disabled in this invocation.
This does not alter the workflow. Local Android checking includes both APK builds,
six JVM tests, lint and the instrumentation APK. The hosted job does not execute
emulator instrumentation; the separate device command is unchanged.
The source audit also passed for all 150 candidate files, with no detected secrets,
local credential files or machine-specific absolute paths.

An additional local Windows check installed command-line tools 16.0 (build
12266719, the same revision used by the failed action) into a fresh, ignored SDK
root, then used that revision to install the workflow's requested packages:

```powershell
# Set JAVA_HOME to JDK 17; use an existing sdkmanager to bootstrap the isolated SDK.
# This check reused locally accepted licenses in the isolated root's licenses/.
$validationSdk = Join-Path (Get-Location) '.cache/ci-sdk-setup'
sdkmanager "--sdk_root=$validationSdk" 'cmdline-tools;16.0' --verbose
& "$validationSdk/cmdline-tools/16.0/bin/sdkmanager.bat" "--sdk_root=$validationSdk" 'platform-tools' 'platforms;android-36' 'build-tools;35.0.0' --verbose
```

Both installs exited 0: command-line tools 16.0, platform-tools 37.0.1, Android
platform 36 revision 2 and build-tools 35.0.0. No obsolete `tools` package was
needed. Platform-tools is unpinned in the existing action; 37.0.1 is the observed
local resolution, not a new dependency pin. This verifies package availability
and SDK-manager compatibility on Windows, not the action's Linux execution.

Local checks cannot certify `ubuntu-latest` image contents, action runtime behavior,
Google download availability or GitHub artifact upload. After this change is
committed/pushed, the new hosted run must pass SDK setup, explicit package install,
all Gradle checks, schema drift and artifact upload. A rerun of the old commit still
uses its broken package defaults; no hosted success for the fix is claimed here.

The design-only proposal [PHASE1_PURCHASE.md](PHASE1_PURCHASE.md) is awaiting review.
This change does not add purchase migrations, APIs, Android features or effects.

### Hosted follow-up during purchase design review — 2026-10-08

Checked at 07:55 UTC: the newest Foundation run was
[37745443171](https://github.com/mbingsdk/pengepul-app/actions/runs/37745443171)
for commit `516d4ee3dc288152257a2b5fcd41e0de15c0451b` (push). Backend and web
passed. Android setup and explicit SDK package installation passed, confirming
that the earlier obsolete `tools` package failure is no longer the failing step.

The [Android job](https://github.com/mbingsdk/pengepul-app/actions/runs/37745443171/job/113205698146)
failed at `:app:lintDebug` with `OldTargetApi` on
`android/app/build.gradle.kts:15`, `targetSdk = 36`, at 07:54:40 UTC. The Room
schema-drift step was skipped after that failure; report upload succeeded.
The prior PR run 37744346056 at `0cffa737` showed the same lint issue.
This is a remaining hosted build blocker, not a successful complete Android run.
Resolving target-SDK compatibility needs a separate build investigation; this
design refinement does not change SDK/dependency versions, lint policy or CI.

The local documentation checks for this refinement passed formatting, source
audit and `git diff --check`. Five canonical source/review hashes matched Node
crypto and independent .NET SHA256 calculations; 15 money/overflow cases and six
adjustment deltas were checked with exact BigInt arithmetic. These checks validate
the proposed fixtures, not Go/Kotlin purchase implementations. Full application
builds/device tests were not rerun for this documentation-only change.

### Local Android commands

```sh
npm run check:android
```

The debug app uses `http://10.0.2.2:8080/`, the Android emulator's host address.
Only debug builds on API 24+ permit cleartext traffic to loopback/emulator host names.
Release builds use a deliberately invalid HTTPS placeholder; configure a real
deployment before distribution. Neither startup nor navigation requires network.
Debug APK: `android/app/build/outputs/apk/debug/app-debug.apk`.
Release APK is unsigned; no signing secrets are stored in this repository.

The application container provides Room, Retrofit/OkHttp with Kotlin serialization,
DataStore, and WorkManager without adding a DI framework. Room persists the
installation identifier plus business-scoped weighing data and a transactional
outbox. Repositories and ViewModels expose flows; domain validation and persistence
live outside composables. Weighing WorkManager jobs have network constraints,
unique work and exponential backoff, with periodic/startup recovery.
The exported Room schema is checked in. Future schema changes require migrations;
destructive migration fallback is not enabled.

With a running emulator or device, run the Room persistence instrumentation test
from the repository root:

```sh
npm run test:android:device
```

The command works on Windows and POSIX shells and fails if no device is connected.
The regular check builds the instrumentation APK without requiring a device.
CI runs JVM tests and lint; instrumentation execution
requires a separately provisioned emulator/device.

## Verification and generation

For the complete reproducible baseline (Docker and the Android SDK must be available):

```sh
npm run verify:phase0
```

This command performs a clean `npm ci`, then formatting, Go vet/tests/build,
web typecheck/ESLint/tests/production build, Android debug/release builds and JVM
tests/lint/instrumentation APK build, sqlc drift checking, a source audit, fresh
infrastructure checks, and `npm audit`. It does not require an existing `.env` or
development database. It intentionally fails on any failed check.

`npm run verify:infra` creates a unique Compose project and a new PostgreSQL volume.
It derives an isolated environment from `.env.example`, generates a disposable
password, and requests an ephemeral loopback port. It verifies an empty database,
all migrations, integration tests, complete rollback/reapply and repeated apply,
then builds and starts the non-root API container. Health checks cover database
availability, an outage (503 while liveness stays 200), recovery, and graceful
shutdown. Cleanup removes only that run's containers, volume, network and image;
the developer's existing `lame` database remains intact. Ignored verification
scratch files remain under `.cache/`. If the process is forcibly killed, inspect
the unique `lame-verify-*` project printed at startup before cleaning it up.

The source audit scans tracked and unignored candidate files with pinned Gitleaks,
and rejects local credential files and machine-specific absolute paths. It is a
detector, not a guarantee that arbitrary secrets cannot exist; review the staged
diff as well. A separate history scan can be run before publication.

Individual commands are also available:

| Command | Purpose |
| --- | --- |
| `npm run check:backend` | `go vet ./...`, `go test ./...`, and API build |
| `npm run format:check` | Prettier plus `gofmt -l cmd internal` |
| `npm run check:web` | Explicit typecheck, zero-warning ESLint, Vitest and Vite build |
| `npm run check:android` | APK builds, JVM tests and Android lint |
| `npm run test:android:device` | Installation, weighing, migration and sync tests on an emulator/device |
| `npm run check:generated` | Regenerate sqlc and compare with existing generated files |
| `npm run check:source` | Candidate source/secret/path audit |
| `npm run verify:infra` | Fresh Compose/database/container verification |
| `npm run test:integration` | Integration tests against your already migrated development database |

Identity integration tests use rollback-only fixtures; weighing tests create a
unique schema and remove only that schema afterward. They verify membership,
weights, tenant boundaries, revisions, receipts, corrections and database guards.
CI uses the same fresh
infrastructure script and additionally runs Go's race detector and checks Room
schema drift. Device tests remain an explicit command so ordinary build verification
works on machines without an emulator; they are required when changing Room behavior.

Use `npm run format` to format owned JS/TS/CSS/config and Go sources. Existing
product documentation is intentionally excluded from automatic formatting.
Android lint treats warnings as errors, except newer-version suggestions: dependency
upgrades are handled by reviewed Dependabot PRs. The root Vite override keeps the
web build and test runner on the same deliberately selected major version; the
ESLint override likewise keeps plugins on the selected supported lint runtime.
`npm run generate` runs pinned sqlc 1.31.1 against explicit migrations/queries.
golang-migrate 4.20.1 runs in a short-lived Compose tool container. Keep generated
Go access code in Git and review both migration directions. No ORM is used.

## Boundaries for subsequent phases

`backend/internal/identity` contains only principal/scope types; it is not an
authentication implementation. The global `users` table, tenant-root `businesses`
table and business-scoped `memberships` table are the initial model. The only
membership query requires both business and user IDs. Phase 1A weighing endpoints
use the approved scoped pilot-device authentication described above.
Platform administrator access is not a tenant membership role.

Backend HTTP infrastructure owns health routes and structured request IDs/logging.
Future use cases and domain behavior belong in their own modules, outside handlers.
The web shell uses project-owned Lame design tokens and native accessible
elements; no component framework is needed for these placeholder pages.

The backend Dockerfile produces a non-root binary image. Production hosting,
TLS, actual web security headers/reverse proxy, credentials, backups, telemetry
exporters, production identity and any external side effects remain future work.

## Lame brand and reusable UI foundation

Read [BRAND.md](BRAND.md), [DESIGN.md](DESIGN.md), and
[DESIGN_TOKENS.md](DESIGN_TOKENS.md) before changing visible UI.
`logo.png` is the immutable canonical raster; never replace it with an approximation.
All application assets are committed, so normal builds need no Python or image tools.

For asset maintenance only, create an isolated Python environment and install
the pinned Pillow 11.3.0 dependency from `scripts/brand-requirements.txt`:

```sh
python -m venv .tools/brand-venv
```

PowerShell:

```powershell
.tools/brand-venv/Scripts/python.exe -m pip install -r scripts/brand-requirements.txt
.tools/brand-venv/Scripts/python.exe scripts/generate-brand-assets.py
```

POSIX:

```sh
.tools/brand-venv/bin/python -m pip install -r scripts/brand-requirements.txt
.tools/brand-venv/bin/python scripts/generate-brand-assets.py
```

The script is repository-relative and checksum-guards the source. It crops the
mark/wordmark and resizes without repainting. Review the crop coordinates and
safe area if a new canonical source is explicitly approved. Review generated
image diffs, run it twice to confirm no changes on the second run, then run
`npm run verify:phase0`. Pillow is an optional asset-authoring tool only.

Android assets live under `android/app/src/main/res/`: raster wordmark/mark in
`drawable-nodpi`, launcher images in density-qualified `mipmap-*`, the adaptive
definition in `mipmap-anydpi-v26`, and the system splash in `values-v31/themes.xml`.
Android 12+ displays the adaptive mark; older versions use a light startup window.
Fresh installs now use `id.lame.app`; the display name is Lame. Existing pilot
installs require the compatibility build in [BRAND_TRANSITION.md](BRAND_TRANSITION.md).

Compose foundation: `android/app/src/main/java/id/lame/app/ui/designsystem/`:

- `Tokens.kt`: LameColors, LameTypography, LameSpacing, LameRadius, LameElevation,
  and semantic control/content sizes.
- `LameTheme.kt`: light Material theme and shapes; system bars stay legible even
  when the device prefers dark mode.
- `Primitives.kt`: primary/secondary/danger buttons, card, numeric/text inputs,
  list row, status chip, top bar, bottom navigation, empty/offline states, and logo.
- `LameIcons.kt`: one small project-owned outline icon family; brand art remains raster.
- `QuantityText.kt`: MoneyText/WeightText and exact Indonesian display formatting
  from integer Rupiah/grams, including signed Long limits. No financial calculations.

Future screens must consume these tokens/components; add shared variants here
instead of embedding raw colors or arbitrary spacing. Keep validation, persistence,
transactions, and use cases outside composables. Numeric input accepts text and
requests a decimal keyboard; it does not define weight parsing or business rules.
Labels stay above inputs. Error messages are explicit. Danger buttons include an
icon and label; any future destructive workflow must supply appropriate confirmation.

`ConnectivityObserver` only supplies an OS connectivity hint for the offline banner.
It does not assert backend availability or schedule sync. Phase 1A adds dedicated
weighing workers and safe pending/conflict status alongside the unchanged health
client. Android now offers device enrollment, Beranda, Timbang, Riwayat and About,
with real local weighing flows and no financial or inventory actions.

Web assets: `admin-web/public/brand/`. Shared tokens and minimum React primitives:
`admin-web/src/design-system/tokens.css` and `components.tsx`; shell layout lives
in `src/styles.css`. Use semantic CSS variables for new UI, normal native HTML
semantics, and the existing router. No UI framework or downloaded font is added.
`tokens.test.ts` checks palette parity with Android and WCAG text/control contrast.
The admin routes `/`, `/login`, `/about` and the not-found route are placeholders.
No login session, authorization, tenant endpoints, or business actions exist.

### Manual UI verification

After `npm run verify:phase0`, run `npm run test:android:device` with an emulator.
Install the debug APK; inspect the launcher, cold startup, logo, all three tabs,
About/back, and force-stop/relaunch with airplane mode enabled and Wi-Fi disabled.
Check a typical phone and a smaller width with enlarged system text; content may
scroll vertically but labels/actions must remain reachable. Restore emulator size
and font settings afterward. Keep scratch screenshots/logs under ignored `.tools/`.

Run `npm run dev:web`; verify desktop and 320px viewport widths, keyboard Tab and
Enter, the skip link, navigation, 200% text, visible focus, loaded logos, and no
horizontal clipping. Color never stands alone: nav has an active indicator and
selected semantics; offline/status messages have text. Interactive targets are
at least 48dp/48px. Automated contrast checks are necessary but do not replace
real-device/outdoor usability and assistive-technology testing before production.

## Pinned dependencies and migration inventory

| Area | Selected versions |
| --- | --- |
| Backend | Go 1.26.8, pgx 5.9.2, sqlc 1.31.1, golang-migrate 4.20.1 |
| Database | PostgreSQL 17.11 Alpine; immutable image digest in `compose.yaml` |
| Web runtime | React/React DOM 19.3.0, React Router 7.18.4, TanStack Query 5.104.1 |
| Web build/test | TypeScript 5.9.3, Vite 6.4.3, React Vite plugin 4.7.0, Vitest 4.1.11 |
| Web lint | ESLint 10.12.0, @eslint/js 10.0.1, typescript-eslint 8.71.0, React Hooks plugin 7.1.1, React Refresh plugin 0.5.7, globals 17.13.0 |
| Formatting/source scan | Prettier 3.6.2, Gitleaks 8.30.1 (digest-pinned container) |
| Android build | JDK 17, Gradle 8.13, AGP 8.13.2, Kotlin 2.2.21, KSP 2.2.21-2.0.5, Foojay resolver 0.10.0; compile/target SDK 36, minimum SDK 23 |
| Android UI | Compose BOM 2025.12.01, Activity 1.10.1, Navigation 2.9.7, Lifecycle 2.9.4 |
| Android data/background | Room 2.8.5, WorkManager 2.11.2, DataStore 1.2.1, Coroutines 1.10.2 |
| Android network | Retrofit 3.0.0, OkHttp 4.12.0, Kotlin serialization 1.9.0 |

ESLint and its TypeScript/React plugins are development-only dependencies added
to make web linting explicit. ESLint 10 was selected because the tested ESLint 9
package reports that it is no longer supported. The exact transitive npm graph
and Go checksums are committed in `package-lock.json` and `backend/go.sum`.

The foundation migration, `000001_identity`, creates users, businesses and
business-scoped memberships with role, foreign-key and uniqueness constraints.
Phase 1A adds `000002_weighing` and `000003_weighing_insert_guards`; see the current
migration inventory near the top of this document. Room exports versions 1 and 2
and migrates additively. Migrations 000004–000006 add the purchase foundations and
API persistence described above. Migration 000007 adds five supplier financial
foundation tables, with no activation rows or automatic history backfill. Payment
execution and inventory tables remain outside this milestone.

## Phase 0 verification record — 2026-10-04

Local verification completed on Windows with the pinned toolchains:

| Check | Result |
| --- | --- |
| `npm run check` | Passed: formatting, backend vet/build/tests, web build/tests, Android debug/release builds, JVM tests, lint, instrumentation APK |
| PostgreSQL integration and migration down/up/repeated up | Passed, including business-scoped membership lookup and database constraints |
| Go race detector in the pinned Linux Go container | Passed |
| Backend container build and HTTP smoke test | Passed: non-root runtime, PostgreSQL-backed health, liveness, request IDs, absent product routes |
| `npm ci` and `npm audit` | Reproducible installation; zero reported vulnerabilities |
| sqlc regeneration | No generated-code changes |
| `npm run test:android:device` | Passed: one Room persistence test on Android 15 / API 35, x86_64 emulator |
| Android offline smoke test | Startup, About navigation, and force-stop/relaunch passed in airplane mode with Wi-Fi disabled; no AndroidRuntime crashes |
| Repeated `npm run setup` | Existing `.env` remained byte-for-byte unchanged |
| GitHub Actions static validation | Passed with actionlint 1.7.7 |

The Room device test verifies that repeated initialization preserves the device
identifier and that it survives closing and reopening the database. Its report
is generated under `android/app/build/reports/androidTests/connected/`.

GitHub-hosted CI has not run for these local changes. Static workflow validation
and local checks do not substitute for a successful run after the changes are
pushed. No Phase 1 or other product features were added during verification.

## Reproducible baseline verification — 2026-10-07

`npm run verify:phase0` completed successfully from a clean npm installation.
It executed `npm ci`, Prettier/gofmt checks, `go vet ./...`, `go test ./...`, the
Go API build, web typecheck/ESLint/Vitest/production build, Android debug/release
builds, JVM tests, lint and instrumentation APK build, sqlc regeneration checking,
Gitleaks/source-path checks, the fresh infrastructure verifier, and `npm audit`.

Results:

- All configured backend checks passed. Web: 3 tests passed, typecheck and
  zero-warning lint passed, production assets built successfully.
- Android build verification passed. The device Room test and offline smoke test
  recorded on 2026-10-04 remain the completed device verification for this baseline;
  no Android application behavior changed in this verification pass.
- Two independent fresh Compose projects started from empty PostgreSQL 17.11
  databases. Both passed migration up/down/up/repeated up, integration tests,
  API health/liveness, database outage/recovery, and graceful shutdown. Their
  temporary infrastructure was removed; the existing development database remained.
- sqlc produced no changes. Source scanning found no detected secrets, local
  credential files, or machine-specific absolute paths. A separate Gitleaks scan
  of all 12 existing commits also reported no leaks.
- The npm dependency graph is locked, contains only ESLint 10.12.0, and reports
  zero vulnerabilities. Go race tests in the pinned Linux image and actionlint
  1.7.7 workflow validation also passed during baseline preparation.

Warnings and limits:

- The final complete run had no npm deprecation or lint warnings. Earlier clean
  Android builds reported that two bundled native libraries could not be stripped;
  they were packaged unchanged and the APK builds passed.
- No new server migration was needed: the sole baseline migration remains
  `000001_identity` and the Room installation schema remains version 1.
- This is a development foundation, not a production release. Authentication,
  tenant endpoints, sync delivery, product operations, production web hosting/TLS,
  release API configuration and Android signing are not implemented.
- GitHub-hosted CI must still validate the prepared changes after push. Static
  workflow validation and local checks do not claim a hosted CI result.

## Lame brand verification — 2026-10-07

The branding/design-system change remains within Phase 0. `logo.png` retains the
canonical SHA-256 recorded in BRAND.md; repeat asset generation produced identical
outputs. No runtime dependency versions, server migrations, or Room schema changed.
Pillow 11.3.0 is the only added optional asset-maintenance dependency.

Commands and results:

| Check | Result |
| --- | --- |
| Asset generator, repeated twice | Passed; byte-identical derivatives and unchanged source logo |
| `npm run format` / `npm run verify:phase0` | Passed on the final implementation after a clean npm install |
| Backend format/vet/tests/build | Passed |
| Web typecheck / ESLint / Vitest / production build | Passed; 6 tests, including shared-palette parity and text/control contrast |
| Android debug/release builds, JVM tests, lint, instrumentation APK | Passed; 4 JVM tests, including exact integer display at Long limits |
| `npm run test:android:device` | Passed; 1 Room persistence test on API 35 x86_64 |
| sqlc regeneration, candidate source/path scan, Gitleaks, npm audit | Passed; no generation drift, no detected leaks, 0 npm vulnerabilities |
| Fresh PostgreSQL/Compose verification | Passed: empty database, migration up/down/up/repeated up, integration tests, API health 200/503/recovery, liveness and graceful shutdown; isolated resources removed |
| `git diff --check` | Passed |

Emulator observations: the launcher displays Lame and the original isolated mark.
A recorded cold startup shows the centered mark on the light system splash, then
the login preview. Beranda, Timbang, Riwayat, About/back, offline startup and
force-stop/relaunch worked with airplane mode enabled and Wi-Fi disabled, without
AndroidRuntime crashes. Checked 1080×1920 at 420dpi (about 411dp wide), and
960×1704 at 420dpi (about 366dp) with 130% text. Content wraps/scrolls, navigation
labels remain readable, and longer About content has a reachable return button.
Emulator size/font settings were restored afterward.

Local Edge checks passed for `/`, `/login`, `/about`, and an unknown route at
1280px and 320px: loaded logos, no horizontal overflow, all link targets at least
48px, keyboard skip-to-content and navigation, 200% text, and no JavaScript
exceptions. Screenshot/recording evidence is retained locally under ignored
`.tools/lame-*.png` and `.tools/lame-startup.mp4`.

The initial contrast checks caught insufficient pressed-button/status text
contrast; accessible text aliases now pass without changing the base palette.
Android lint findings were fixed in the resources, without disabling any checks.
On Windows, stop Vite before `npm run verify:phase0`: a running server can lock
esbuild/Rollup files and prevent `npm ci` from replacing them. The final run passed
after stopping the verification server. No unresolved lint/build warnings remain.

Remaining limits: the supplied identity is raster-only, with no approved vector
or monochrome/themed launcher variant. Pre-Android-12 startup uses a plain light
window. Physical outdoor and full TalkBack testing, hosted CI, release signing,
and production configuration remain future validation. Login, weighing, history,
and admin operations are explicitly unavailable placeholders. No Phase 1 business
logic or new infrastructure was introduced.
## Supplier Finance API development (Phase 1B.2 M2)

See [SUPPLIER_FINANCE_API.md](SUPPLIER_FINANCE_API.md) for routes, receipt recovery
and `npm run dev:provision-finance -- ...` issuance/revocation arguments. Set the
separately approved `FINANCE_PILOT_MAX_GRANT_HOURS` environment variable before
issuance; purchase duration/grants are not reused. The private output file must be
new and excluded from git. No cutover command exists, and no development or pilot
business is activated by setup, migrations, tests or provisioning.

Run `npm run generate` after SQL changes, `npm run verify:phase0` for the complete
local build/integration suite, and `npm run verify:infra:race` for PostgreSQL race
coverage. The verifier owns a fresh Compose project and test schemas, applies all
eight migrations, tests down/up/repeated-up, and removes its resources. Activated
financial scenarios are confined to disposable test businesses. Migration 000008
can roll back only before any finance grants/receipts exist; preserve audit and
use a reviewed forward migration afterward. Android finance UI/offline persistence
and actual bank execution are outside M2.

## Android Supplier Finance data and sync (Phase 1B.2 M3)

See [SUPPLIER_FINANCE_ANDROID.md](SUPPLIER_FINANCE_ANDROID.md) for Room migration
3→4, separate operator-only finance enrollment, cache semantics and recovery
limitations. No new SDK, runtime dependency or PostgreSQL migration is needed.
With `ANDROID_SERIAL` set to a disposable running emulator,
`npm run verify:finance-android` builds/checks Android and exercises its finance
repository against real Go HTTP operations and a fresh, disposable PostgreSQL
fixture. Only that test business receives an explicit test cutover. The harness
removes its resources on completion. Run `npm run test:android:device` for Room
migrations, offline/concurrency/access tests and existing weighing/purchase UI
regressions; retain `npm run verify:purchase-android`, `npm run verify:phase0`
and `npm run verify:infra:race` for the existing server and project checks.

## Android Supplier Finance UI (Phase 1B.2 M4)

Open **Keuangan pemasok** from purchases and enroll with a separately issued
finance credential. UI behavior, Room 4→5 and access boundaries are documented in
[SUPPLIER_FINANCE_ANDROID.md](SUPPLIER_FINANCE_ANDROID.md#m4-native-supplier-finance-ui).
`npm run verify:finance-ui` uses real Compose input/confirmation with a disposable
API/database fixture and emulator. Keep `npm run verify:finance-android` for M3,
`npm run test:android:device` for UI/Room/Timbang/Pembelian regression, and
`npm run verify:phase0` for project checks. Use `npm run check:android --
-PlegacyInstall=true` to verify the in-place brand compatibility variant. All
current Java/Kotlin packages now live under `id/lame`; LameWorkerFactory retains
old persisted WorkManager names without the old package directory.

## Inventory Read API (Phase 3 M2)

See [INVENTORY_API.md](INVENTORY_API.md) for routes, filters, cursor consistency and
operator provisioning. `npm run dev:provision-inventory -- ...` requires its own
approved `INVENTORY_PILOT_MAX_GRANT_HOURS` (1–720), explicit `inventory.read` and
expiry. Credentials go only into a new private output file; issuance never activates
inventory. Purchase/Finance credentials cannot be reused for inventory access.

Backend tests and PostgreSQL migration checks use the existing `check:backend` and
`verify:infra` commands (`verify:infra:race` when checking concurrent authorization/
posting). Fixture activation belongs only in disposable test databases. Inventory
M2 does not require Android/emulator verification or any real-business cutover.

## Android Inventory (Phase 3 M4)

Open **Stok** from Pembelian and enroll a separately provisioned inventory grant.
See [INVENTORY_ANDROID.md](INVENTORY_ANDROID.md) for Room 5→6, drafts, scopes and
recovery limits. Follow Android environment setup above; set `ANDROID_HOME` to the
installed SDK and `ANDROID_SERIAL` to a disposable emulator.
`npm run verify:inventory-android` builds/checks Android and runs the real
Go/PostgreSQL sorting/shrinkage fixture, including offline intent, force-stop and
receipt recovery. Its fresh Compose database is removed afterward. Use
`npm run test:android:device` for Room/UI and Timbang/Pembelian/Finance regression.
No development/pilot cutover is needed or permitted by this verification flow.

## Android Sales and customer receivables (Phase 4 M4)

Open **Penjualan dan Piutang** from Pembelian and enroll a separate Sales grant
provisioned through [SALES_API.md](SALES_API.md). See [SALES_ANDROID.md](SALES_ANDROID.md)
for Room 6→7, scope separation, durable commands, review and recovery limits.
With Docker running and `ANDROID_SERIAL` pointing to a disposable emulator,
`npm run verify:sales-android` builds/lints/tests Android and runs real HTTP Sales
finalization/payment acceptance against its own fresh PostgreSQL project. It never
uses or activates the regular development/pilot database. Credentials are passed
through private emulator storage and removed with test resources afterward.
Use `npm run test:android:device` for the shared Android regression; use
`-PlegacyInstall=true` when building/testing the legacy installation variant.

## Platform approval pilot (Phase 7 M4)

Migration 000018 adds approval evidence without changing tenant lifecycle status.
[PLATFORM_APPROVALS.md](PLATFORM_APPROVALS.md) documents the trusted
`go run ./cmd/provision-platform-approval` register/issue/revoke commands, distinct
propose/decide grants, explicit maximum duration and private credential output.
The Web Admin `/approvals` route requires these credentials separately from the
directory login. Do not provision real operators merely to run tests.

Run `go test ./internal/platformadmin` from `backend/`; with an explicitly
disposable `TEST_DATABASE_URL`, run `go test -tags=integration -count=1
./internal/platformadmin`. The integration fixture creates/removes its own test
schema, tests migration up/down/reapply and never activates a tenant. Run
`npm run check:web` and `npm run check:generated` from the repository root.
Use real Go/API and separately enrolled disposable operators for browser smoke;
response-loss simulation must retain the original operation ID for receipt recovery.

## SaaS Trial pilot (Phase 7 M6)

Migration 000019 adds trial grants, immutable periods and audit. See
[PLATFORM_TRIALS.md](PLATFORM_TRIALS.md) for `provision-platform-trial` issuance/
revocation and verified-person registration, API contracts and Web Admin confirmation.
No grant issuance starts a trial, and no trial starts automatically after migration.
Run the targeted `go test -tags=integration -run TestTrial ./internal/platformadmin`
only with disposable `TEST_DATABASE_URL`, then affected platform regression as
needed. `npm run check:web` covers the directory/trial UI. Browser fixtures must
create disposable businesses and must never start trial on a development/pilot
tenant merely to test the UI. No Android or hosted CI execution is required here.

## SaaS plan catalog (Phase 7 M7)

Migration 000020 adds an empty, DRAFT-only platform catalog and separate plan
grants. Use `go run ./cmd/provision-platform-plan` with explicit read/write scope,
expiry, registered principal, custodian/evidence and new private output file.
Issuance creates no package; see [PLATFORM_PLANS.md](PLATFORM_PLANS.md). Web Admin
`/plans` accepts independent plan read access and separate write credentials.

Targeted tests: `go test -tags=integration -run TestPlan ./internal/platformadmin`
from `backend/` with disposable `TEST_DATABASE_URL`; never seed commercial offers
or tenants for QC. `npm run check:web`, `npm run generate` and
`npm run check:generated` cover the web and model contract. No Android or hosted
CI execution is needed. Browser fixtures must be disposable and clearly test-only.

## Plan publication and initial subscription (Phase 7 M8)

Migration 000021 adds immutable publication/assignment evidence; it seeds nothing.
[PLATFORM_SUBSCRIPTIONS.md](PLATFORM_SUBSCRIPTIONS.md) defines M8_V1, separate
`go run ./cmd/provision-platform-commercial` issue/revoke commands and private
credential delivery. Use two separately registered people and explicit propose/
approve scopes; assignment requires its own scope. Existing plan read and directory
read access are entered separately. Never publish real offers or assign development/
pilot tenants merely to run QC. All subscription enforcement remains OFF.

From `backend/`, with an explicitly disposable `TEST_DATABASE_URL`:

```text
go test -tags=integration -count=1 -run TestCommercial ./internal/platformadmin
go test -tags=integration -count=1 ./internal/platformadmin
go vet ./internal/platformadmin ./cmd/api ./cmd/provision-platform-commercial
go build ./cmd/api ./cmd/provision-platform-commercial
```

The first command targets M8; the second is the affected platform regression, not
a reason to repeat already-passing QC. Fixtures own/remove test schemas and test
migration up/down/reapply; rollback after accepted evidence is intentionally refused.
From root use `npm run check:web`, `npm run check:generated`, `npm run check:source`.
Real Chrome/HTTP/PostgreSQL smoke must use disposable businesses/grants and preserve
operation IDs after deliberately dropped responses. M8 screenshots are local under
`.cache/platform-subscriptions/`. No Android or hosted CI execution is needed.

## SaaS invoice and manual payment (Phase 7 M9)

Migration 000022 creates empty invoice/payment/grant/audit foundations. Provision
separate read, issue and payment capabilities with
`go run ./cmd/provision-platform-billing`; explicit verified principal, expiry,
private output and approved pilot maximum are required as described in
[PLATFORM_BILLING.md](PLATFORM_BILLING.md). Credential issuance does not issue or pay
an invoice. The `/invoices` Web Admin flow uses real assignment candidates and
separate confirmation/credentials for each write.

From `backend/`, with explicitly disposable `TEST_DATABASE_URL`:

```text
go test -tags=integration -count=1 -run TestBilling ./internal/platformadmin
go test -tags=integration -count=1 ./internal/platformadmin
go vet ./internal/platformadmin ./cmd/api ./cmd/provision-platform-billing
go build ./cmd/api ./cmd/provision-platform-billing
```

The second command is the affected M1–M9 platform regression, not a reason to
repeat previously passed checks. Tests own/remove isolated PostgreSQL schemas;
never invoice a development/pilot business as a fixture. From root run
`npm run check:web`, `npm run check:generated`, `npm run check:source` as needed.
Browser fixtures must use disposable businesses and actual published subscriptions,
drop responses only after successful POST to test same-ID recovery, and inspect
1440/768/390 layouts. Local evidence lives in `.cache/platform-billing/`.
No Android, real cutover or hosted CI execution is needed.

## Entitlement preview and SaaS acceptance (Phase 7 M10)

Migration 000023 adds only separate preview grant/audit foundations, no effective
permissions or counters. Use `go run ./cmd/provision-platform-entitlement` with
explicit `platform.entitlements.read`, verified principal, expiry/private output,
custodian/evidence and approved pilot maximum. Enter it separately in Daftar Usaha
detail → Entitlement & Langganan. Existing billing/directory grants do not suffice.
[PLATFORM_ENTITLEMENTS.md](PLATFORM_ENTITLEMENTS.md) specifies source/UNKNOWN rules;
[SAAS_ACCEPTANCE.md](SAAS_ACCEPTANCE.md) records reused and new evidence.

From `backend/`, with explicitly disposable `TEST_DATABASE_URL`:

```text
go test -tags=integration -count=1 -run TestEntitlement ./internal/platformadmin
go test -tags=integration -count=1 ./internal/platformadmin
go vet ./internal/platformadmin ./cmd/api ./cmd/provision-platform-entitlement
go build ./cmd/api ./cmd/provision-platform-entitlement
```

The second command is the affected platform regression, run once after targeted
tests. Root checks: `npm run check:web`, `npm run check:generated`,
`npm run check:source`. Browser smoke uses disposable SaaS businesses and actual
M6–M9 HTTP fixtures at 1440/768/390; local screenshots are under
`.cache/platform-entitlements/`. Elapsed-period fault injection is disposable-only,
never a production backdating path. No Android, real cutover or hosted CI checks.
