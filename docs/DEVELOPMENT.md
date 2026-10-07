# Phase 0 development

This repository currently contains foundation code only. There are no weighing,
purchase, ledger, billing, document, notification, or sync mutation workflows.
The only HTTP routes are `GET /livez` and `GET /healthz`.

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
  no permissive CORS policy is needed. There are no authentication screens yet.

`npm run db:down` stops the local stack and retains its database volume.
`npm run db:rollback` reverses one migration and **drops the foundation tables**;
use only on a disposable development database. Never run it on production data.
Changing `.env` credentials does not rotate credentials in an existing volume.
The values supplied by `.env.example`, with its password placeholder replaced,
are sufficient for the default local stack. `npm run setup` performs that replacement
automatically. Never copy real credentials into `.env.example`.

## Android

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
DataStore, and WorkManager without adding a DI framework. Room persists only the
installation's device identifier, which is device-local metadata, not tenant data.
The repository and ViewModel expose it as Flow; composables contain no persistence
or domain rules. The WorkManager entry point has network constraints, unique work,
and exponential backoff but is deliberately unscheduled and performs no sync.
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
the developer's existing `pengepul` database remains intact. Ignored verification
scratch files remain under `.cache/`. If the process is forcibly killed, inspect
the unique `pengepul-verify-*` project printed at startup before cleaning it up.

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
| `npm run test:android:device` | Room test on a connected emulator/device |
| `npm run check:generated` | Regenerate sqlc and compare with existing generated files |
| `npm run check:source` | Candidate source/secret/path audit |
| `npm run verify:infra` | Fresh Compose/database/container verification |
| `npm run test:integration` | Integration tests against your already migrated development database |

Integration tests use rollback-only fixtures and verify business-scoped membership
lookups, uniqueness, role, and foreign-key constraints. CI uses the same fresh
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
membership query requires both business and user IDs. No protected endpoint is
exposed until trusted authentication and server-side authorization are implemented.
Platform administrator access is not a tenant membership role.

Backend HTTP infrastructure owns health routes and structured request IDs/logging.
Future use cases and domain behavior belong in their own modules, outside handlers.
The web shell uses project-owned neutral design tokens and native accessible
elements; no component framework is needed for these placeholder pages.

The backend Dockerfile produces a non-root binary image. Production hosting,
TLS, actual web security headers/reverse proxy, credentials, backups, telemetry
exporters, authentication and any external side effects remain future work.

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

There is one server migration, `000001_identity.up.sql` / `000001_identity.down.sql`.
It creates global users, tenant-root businesses, business-scoped memberships,
membership role/foreign-key/uniqueness constraints and the user lookup index.
Its down migration removes all three tables. Room has its exported version 1
installation-metadata schema. No operational or financial tables are present.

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
