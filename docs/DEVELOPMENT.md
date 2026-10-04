# Phase 0 development

This repository currently contains foundation code only. There are no weighing,
purchase, ledger, billing, document, notification, or sync mutation workflows.
The only HTTP routes are `GET /livez` and `GET /healthz`.

## Prerequisites

- Go 1.26.8 (pinned in `backend/go.mod`; Go can download this toolchain automatically).
- Node 22 LTS (CI pins 22.23.3) / npm 10; dependencies are locked in the root `package-lock.json`.
- Docker with Compose v2 and Linux containers.
- JDK 17; set `JAVA_HOME` to its installation directory.
- Android SDK: platform 36, build tools 35.0.0, platform tools. Set `ANDROID_HOME`
  or set `sdk.dir` in the ignored `android/local.properties`.
- Android Studio is optional. Open the `android/` directory to use it.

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

```sh
npm run check
npm run test:integration
npm run generate
```

`check` runs formatting, Go vet/tests/build, web TypeScript/build/tests, Android
debug and unsigned release builds, JVM tests, lint, and instrumentation APK build.
Integration tests require the migrated database, use rollback-only fixtures, and
verify health connectivity, membership scoping, uniqueness, role, and foreign-key
constraints. CI additionally checks Go's race detector, migration down/up/repeated
up, and generated SQL/Room schema drift.

Use `npm run format` to format owned JS/TS/CSS/config and Go sources. Existing
product documentation is intentionally excluded from automatic formatting.
Android lint treats warnings as errors, except newer-version suggestions: dependency
upgrades are handled by reviewed Dependabot PRs. The root Vite override keeps the
web build and test runner on the same deliberately selected major version.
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
