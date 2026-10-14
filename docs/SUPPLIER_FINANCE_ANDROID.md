# Android supplier finance persistence and sync (Phase 1B.2 M3)

The native M4 presentation is now implemented on this repository; see the M4
section below. The M3 delivery and server authorization contracts remain unchanged.

M3 implements the data layer for [M2](SUPPLIER_FINANCE_API.md), without financial
screens, bank execution or changes to purchase/ledger rules. Server balances
remain projections of the M1 immutable ledger. No new runtime dependency or
PostgreSQL migration is required.

## Storage and access

`FINANCE_MIGRATION_3_4` adds eight Room tables: `finance_access`,
`finance_positions`, `finance_history`, `finance_advances`, `finance_operations`,
`finance_outbox`, `finance_receipts` and `finance_issues`. Schemas 1–3 and existing
weighing/purchase tables remain unchanged. Composite tenant keys, foreign keys,
unique source/operation identities and triggers protect immutable intents,
history, receipts and examination records. Integer-type/sign guards reject REAL
money even though SQLite INTEGER affinity alone would accept it. Both the Lame
and legacy installation variants use this additive migration; downgrading a
schema-4 database is unsupported and never invokes destructive fallback.

`AppContainer.enrollFinance(token)` is an operator entry point with no UI. It
verifies the separate finance grant, OWNER/ADMIN role, policy, scopes and cutover
status before storing its bearer with AES-GCM/Android Keystore. Finance uses
its own key alias and preferences, independently of weighing and purchase.
Purchase enrollment cannot create finance access. Scopes are `finance.read`,
`payment.record`, `advance.record` and `advance.apply`.

The capabilities HTTP Date header bounds cached grant duration, conservatively
including second precision and request duration. Offline checks reject expiry,
known revocation, local clock rollback and unverified/inactive cutover. These
checks are advisory: all reads/writes/retries reauthorize on the server. There is
no cutover operation in the Android layer. Expired/revoked grants retain work as
`ACCESS_REQUIRED`. M2 grants cannot be renewed or transferred to a new device;
this client rejects replacement actor/device identity for an existing context.
Credential loss/expiry/revocation therefore requires supervised reconciliation
with an independently authorized reader. Never clear data or assign new IDs to
guess the outcome of an old cash event. Automated takeover/recovery is deferred.

## Repository and cache semantics

`FinanceRepository` exposes `verify`, `refresh`, `position`, `history`,
`operations`, `recordPayment`, `recordAdvance` and `applyAdvance`. Callers allocate
and retain both the business event's `source_id` and its `operation_id`. Repeating
the same local command returns its original intent; changing it under the same
ID or reusing its source under a new operation is rejected. Intent bytes,
SHA-256 request hash and outbox commit in one Room transaction before scheduling
network work. All money is `Long`, with checked wide intermediate arithmetic.
JSON rejects fractional/exponent/string money and values outside signed int64.

Position queries return `knowledge=LAST_KNOWN`, `stale=true` and `fetchedAt`, even
immediately after refresh. A device cannot assert that its snapshot is the
current server balance. Pending intents never optimistically change balances;
receipts describe the position **at that operation**, not the current position.
Negative payable/net credit positions are preserved. Cached checks cannot
guarantee current availability; the server rejects races/insufficient funds.

Refresh downloads position and all history pages before an atomic Room publish.
Interrupted/invalid pages publish nothing. Immutable effects are compared with
existing history; changes are rejected. The mutable
`available_from_source_rupiah` projection is stored separately from immutable
effect payloads. Advance application requires a cached source belonging to the
same supplier, position and remaining amount; unobserved local applications
reserve source capacity until their immutable effect has been downloaded.
Position and paginated history are separate M2 observations, not a frozen
transactional server snapshot. The import has a 100,000-effect safety limit and
rejects repeated cursors/duplicate sources. Incremental large-history caching
is deferred.

## Durable delivery

`finance-upload` and `finance-recovery` are separate WorkManager jobs with
connectivity constraints, exponential retry and 15-minute recovery. App startup
also enqueues recovery. Android force-stop prevents background execution until
the app is launched again; Room retains all work across that interval.

Each execution rechecks capabilities and processes at most 200 sendable intents
per business in queue order. Only the earliest unacknowledged intent for a
supplier may be sent. A conflict blocks that supplier, without starving another
supplier behind a long blocked queue. Concurrent workers are safe through stable
bytes/IDs and server idempotency; no in-memory mutex is relied upon for posting.

Every attempt first retrieves the original operation receipt. A 404 permits
POST of the saved request; `UNKNOWN` is persisted before POST. IO, 408, 429, 5xx
and `RETRY_REQUIRED` retry the same operation. Response loss/process restart
therefore recovers the receipt without guessing or regenerating IDs. Full intent,
actor, timestamp and internally consistent signed receipt position must match
before receipt and `ACKNOWLEDGED` commit atomically. The receipt position need not
equal an old device cache: other approved devices may have posted meanwhile.
Semantic rejections/mismatches persist as `CONFLICT` with an immutable issue;
401/403 blocks access while retaining intent. No automatic financial correction,
cash refund, discard/reissue or manual reconciliation UI is included.

## Verification

Use an explicitly disposable emulator and Docker Desktop. Set `ANDROID_SERIAL`
to that emulator (and `ANDROID_HOME` if needed), then run:

```sh
npm run verify:phase0
npm run test:android:device
npm run verify:finance-android
npm run verify:purchase-android
npm run verify:infra:race
```

The finance harness owns a fresh Compose PostgreSQL project, applies migrations
and activates cutover only on its test business. It installs the debug/test APKs
and sends synthetic credentials via private app storage, never command arguments
or committed files. It exercises offline intent creation, partial payment,
advance/application, real response loss, force-stop/restart, concurrent delivery,
receipt/hash parity with Go, signed overpayment, a subsequent purchase adjustment,
a competing device consuming payable, and access revocation. It checks exact
server effect/receipt counts and removes its database/container/volume/credentials.
Never point this command at a pilot device or an existing financial database.

JVM tests cover exact arithmetic/overflow, strict JSON and receipt validation.
Instrumentation covers migration 3→4 preserving weighing identity and purchase
snapshots/outbox/receipts, independent credential stores, atomic rollback,
tenant isolation, immutable history, access/cutover/expiry, local overflow,
response recovery and blocked-supplier queue fairness. Normal device tests run
a local fixture lifecycle as well; the real PostgreSQL path requires the explicit
finance harness. No hosted CI monitoring is part of this task's verification.

Local verification on 2026-10-13 passed:

- `npm run verify:phase0`: clean install, format/tooling, Go vet/tests/build,
  web typecheck/lint/6 tests/build, Android debug/release/19 JVM tests/lint/test
  APK, sqlc regeneration, source/secret scan, eight PostgreSQL migrations
  up/down/up/repeated-up, integration and health outage/recovery. npm audit: 0
  vulnerabilities.
- `npm run test:android:device`: 33 tests on disposable API 35 x86_64 emulator,
  0 skipped and 0 failed, including existing Timbang/Pembelian screens.
- `npm run verify:finance-android`: real Go/PostgreSQL stages all passed; six
  retained local intents, four matched local receipts, five server financial
  receipts including the competing device, final signed net position -257900.
- `npm run verify:purchase-android`: existing repository acceptance and positive,
  negative and zero purchase adjustments passed.
- `npm run verify:infra:race`: PostgreSQL integration suites passed with the race
  detector before and after migration rollback/reapply.
- `npm run check:android -- -PlegacyInstall=true`: legacy variant build/JVM/lint
  checks passed. `git diff --check` passed.

The first response-loss acceptance attempt exposed OkHttp's immediate retry; the
fixture now drops every POST response during that stage after committing, then
restores delivery only after force-stop. This tests actual durable UNKNOWN-state
recovery while preserving the production HTTP client's existing retry behavior.
No assertion, lint rule or financial constraint was weakened. All owned Compose
projects/volumes and fixture credentials were removed; no real business cutover
was performed. Hosted CI was deliberately not queried or awaited.

## M4 native supplier finance UI

`finance/ui/FinanceViewModel.kt` owns presentation state and serializes UI actions;
`FinanceApp.kt` uses existing Lame Compose primitives, official logo and semantic
tokens. The entry point is **Keuangan pemasok** from purchases, with separate
finance enrollment. No purchase grant becomes a finance grant. Tokens are transient
masked input, cleared on submission and persisted only by the existing Keystore
enrollment path. FIELD_WORKER/expired/revoked access reveals no financial workspace.
Write-only grants show only permitted own-device operations/receipts, never general
positions/history. Advance application in the UI additionally requires finance.read
to select and review a cached source. Inactive cutover disables financial actions;
there is no activation button.

The existing authenticated weighing catalog supplies supplier names, downloaded
through FinanceRepository into its own tenant-scoped catalog cache without altering
the weighing workspace. It is non-financial metadata. Financial reads still use M2
finance scopes and endpoints. Lists and details explicitly label positions **Saldo
terakhir diketahui**, show refresh time, retain negative credits and never apply
pending operations to cached balances. History displays immutable signed effects;
receipt positions are labeled as historical acceptance snapshots.

Room migration **4→5** adds only `finance_suppliers` and `finance_drafts`. Schemas
1–4 and all PostgreSQL migrations are preserved. One durable form per business
holds stable source/operation IDs and EDIT/REVIEW/SAVED state. Its text amount is
unvalidated form input, not a persisted financial amount; review parses a positive
Long with overflow checks, and M3 still persists financial money as Long. Foreign
keys and triggers protect tenant membership and draft identity. Confirmation
matches the exact reviewed form, checks current cached scope/activation and commits
the M3 intent/outbox plus SAVED state in one Room transaction. Double taps,
concurrent confirmation and restart reuse the original IDs. Removing a form never
removes its financial intent, receipt or outbox.

Payment and kasbon forms explain that they record money already handed over, not
bank transfers. Payment can use an explicit partial amount or copy the last known
positive payable; there is no automatic pay-all operation. A potential credit,
unknown position, or unresolved operation requires explicit excess-payment
confirmation. Review and confirmation recheck the proposal; a changed review is
rejected. Kasbon application selects an existing source and uses M3's exact
availability/reservation checks. Conflicts and access failures remain inspectable
while authorized; blocked/expired access hides data and directs the user to the
operator without deleting the queue or suggesting a new operation ID.

`npm run verify:finance-ui` runs Compose actions against the same disposable
Go/PostgreSQL fixture as M3, including offline creation, lost responses, force-stop,
receipt recovery, competing application, signed purchase adjustment and revoked
access. Only test businesses activate cutover. `npm run test:android:device` adds
UI/ViewModel checks, Room 4→5 preservation, durable drafts, rollback, stale review,
write-only filtering, 360dp/large-font scrolling and existing weighing/purchase
regressions. `npm run verify:finance-android` retains the M3 acceptance path.

No Figma/React artifacts, runtime dependencies, server domain rules, PostgreSQL
schema, payment reversal, transfer execution or other financial features changed.
UI composition may be restyled independently of FinanceRepository and M2. Room's
debug/release exporters now run in order when both are requested, preventing a
first-export race reading an incomplete new schema file; no lint/tests are disabled.

Local M4 verification on 2026-10-14:

- Full `verify:phase0` passed: Go/web/Android, 21 JVM and 6 web tests, lint,
  generated/source/secret checks, disposable PostgreSQL migration round trip and
  health checks; npm audit reported 0 vulnerabilities.
- Device regression passed 45/45, zero skipped, on API 35 at 360dp. Finance form
  tests opened the keyboard and used 160% font scale; review was visually checked.
- `verify:finance-ui`, `verify:finance-android`, and `verify:purchase-android`
  passed against disposable PostgreSQL. Real cutovers remain untouched.
- Android legacy build/JVM/lint checks and `git diff --check` passed. No dependency
  versions changed. Hosted CI was not queried or awaited.
