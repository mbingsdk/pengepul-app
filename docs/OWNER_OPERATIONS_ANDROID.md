# Android Owner Operations - Phase 5 M3

Phase 5 M4 adds the online-only daily report and read-only closing review; see [OWNER_DAILY_REPORTS.md](OWNER_DAILY_REPORTS.md). Room remains version 8.

Native owner/admin Beranda consumes [M2](OWNER_OPERATIONS_API.md) through
[`owner`](../android/app/src/main/java/id/lame/app/owner/OwnerRepository.kt).
No backend/domain changes, grants, enrollment, cutover, writes or background polling.

## Access and transport

Existing verified module access records identify eligible OWNER/ADMIN contexts.
The caller selects an explicit business/actor pair when multiple contexts exist.
Only matching, unblocked, unexpired grants are composed. The primary is the first
eligible module in deterministic alphabetical order (finance, inventory, purchase,
sales); remaining modules use the exact M2 `X-Lame-*-Authorization` headers. No
additional header is sent for the primary. Headers exist only in the transport;
the existing separate Keystore stores supply each bearer. Redirects are disabled.
No token is stored in Room, ViewModel, saved state, logs or user errors.

Local role/grant metadata gates display, not server authorization. Write scopes do
not imply read scopes. Every visible section also needs its independent local read
permission. A response that expands local read authority is rejected as a whole.
A 401/403 blocks the primary locally, removes that actor's overview and hides data.
An ACCESS_REQUIRED section replaces older data with null; it never inherits an old
balance or cutover. Room invalidations and one-shot expiry alarms hide an invalid
cache while the page remains open. Resume rechecks access and refreshes the page.

## Cache and response contract

Room migration 7->8 only adds `owner_overviews`, keyed by business/actor. Each row
stores one validated response, snapshot ID, observed_at and a SHA-256 binding of
module/device/role/scope/expiry/verification/cutover metadata (not a token hash).
All six sections and attention belong to that one response. Grant metadata is
rechecked in the save transaction; a change while HTTP is in flight rejects the
save. Changing any relevant grant invalidates the entire cached overview, a
conservative pilot rule rather than recombining sections from different snapshots.

Parsing checks exact snake_case keys, UUID references, RFC3339 timestamps, MVCC
snapshot syntax, known status, attention/source linkage and ordering, null versus
empty, section limits, and signed integer Long values. Decimal, exponent, quoted
numbers and int64 overflow are rejected. It performs no financial aggregation.
The transport streams on the I/O dispatcher and rejects bodies over 32 MiB, including chunked responses, without
storing a truncated snapshot. Validation runs off the UI thread and links attention
through indexed references. This client memory bound may reject a very large
otherwise-valid server overview; bounded read APIs remain future work.

A validated successful refresh can display AVAILABLE with its observation time.
Restart/offline reads display LAST_KNOWN / "Data terakhir diperbarui", only when
the full local access binding remains valid. Network I/O failure can retain this
last-known view. HTTP/read/protocol errors display UNKNOWN/retry, not a partial
success. INACTIVE is "Belum diaktifkan"; ACCESS_REQUIRED has no amounts or hidden
counts. Neither is converted to zero. Cache does not include unsent work on this
or another phone. No optimistic balance, cash, profit or cross-ledger net is added.

## Presentation and navigation

[LameApp](../android/app/src/main/java/id/lame/app/ui/LameApp.kt) opens Beranda when
an eligible module grant exists; otherwise it preserves the field entry flow.
The field entry's owner action can still reach existing module enrollment.
No Owner-specific enrollment is introduced.

Attention is first, with Indonesian reason, original transaction/source IDs and
observation context. Filters operate on the complete authorized local snapshot;
they preserve server order and do not alter operational sections. Empty attention
explicitly refers only to accessible sources, not completion of all work.
Compact section previews show up to three records and disclose that preview limit.
Supplier payable/advance/net and customer receivable remain separate; signed
credit amounts and exact kg formatting are preserved. Lame tokens and official
wordmark are reused, with a scrollable layout and keyboard dismissal on entry.

Attention opens the corresponding existing Purchase/Sales module, explicitly
selecting the same business before any module data is rendered. The original ID
remains in a reference strip; the user selects/loads that ID using the module's
existing controls. This is a guided module entry, **not automatic detail fetching
or transaction creation**. No source snapshot is invented. Other modules also
receive explicit business context and a Beranda return control. Saved navigation
is also bound to the original business/actor; restoring a different context cannot
reuse an old destination/reference. The weighing
workflow opens only if its local workspace matches both business and actor;
otherwise the page explains why enrollment is needed. Inaccessible/inactive
sections have no detail action. Existing module authorization remains in force.

## Focused evidence

- [OwnerProtocolTest](../android/app/src/test/java/id/lame/app/owner/OwnerProtocolTest.kt):
  exact int64, malformed JSON contract, references, filters, independent scopes,
  actor/tenant isolation, expiry/overflow, credential ambiguity; real Retrofit and
  MockWebServer requests for all four primary/header compositions. This controlled
  HTTP test does not claim a new Android-Go/PostgreSQL end-to-end run.
- [OwnerPersistenceTest](../android/app/src/androidTest/java/id/lame/app/owner/OwnerPersistenceTest.kt):
  Room restart/offline, atomic replacement, no stale hidden section, write-only
  isolation, invalid response, access change during a blocked request, live Room
  revocation, expiry alarm, absent grants and database rejection of FIELD_WORKER;
  7->8 migration compares every old table's contents including a pending intent.
- [OwnerUiTest](../android/app/src/androidTest/java/id/lame/app/owner/OwnerUiTest.kt):
  real ViewModel/Room with controlled transport, 360dp / 160% font, attention
  filters and original-reference navigation callback, reachable bottom action,
  offline refresh, live denial, empty/inactive/loading/error states. It is not
  Compose-click end-to-end against PostgreSQL or a full cross-module UI journey.
- Reused: M2 HTTP/PostgreSQL evidence; existing domain acceptance. No PostgreSQL
  harness, cutover or entire previous milestone suite is repeated here.

Run owner JVM tests with `:app:testDebugUnitTest --tests
id.lame.app.owner.OwnerProtocolTest`. Select `id.lame.app.owner.OwnerPersistenceTest`
and `id.lame.app.owner.OwnerUiTest` through
`-Pandroid.testInstrumentationRunnerArguments.class=...` for the existing
`:app:connectedDebugAndroidTest` task on a disposable emulator. Build/lint use
`:app:assembleDebug :app:lintDebug`; JDK/SDK setup is in [DEVELOPMENT.md](DEVELOPMENT.md).

## Pilot boundaries

Offline revocation is unknowable until the server or another module reports it;
access expires according to inherited verified local timing. Controlled devices,
correct device clock and HTTPS remain prerequisites. No biometric unlock,
production identity/recovery, remote cache erasure or multi-device offline work
aggregation is added. M1/M2 query-size/contention limits continue to apply. The
reference strip uses IDs because M2 does not return party/commodity display names.
Final Figma styling and direct detail routes remain presentation follow-ups.

## Local verification (2026-10-19)

- Six owner JVM tests passed, including all real HTTP header compositions and a
  deliberately oversized unfinished HTTP body rejected before buffering it fully.
- Seven distinct new owner device cases passed across targeted runs on a disposable
  API 35 emulator at 360dp, with Compose font scale 1.6. The initial run was 5/6:
  its FIELD_WORKER fixture incorrectly attempted to bypass an existing Room role
  constraint. The corrected case asserts that constraint and passed; a separate
  absent-grant/expiry-alarm case also passed. No security assertion was removed.
- Four selected regressions passed: weighing 1->current installation preservation,
  purchase 2->current queue/credential preservation, sales 6->current legacy data,
  and Sales Compose partial payment/keyboard/double tap/response loss.
- The added restored-route identity guard passed its affected ViewModel/Compose
  case; moving response validation off the UI thread passed the affected
  access-change-during-request test. These were targeted checks, not repeated
  full device runs. No combined one-shot full-suite result is claimed.
- Debug/test APKs, release APK, debug lint, source/secret audit and document links
  passed. All 51 existing Room table definitions are unchanged in schema 8.
  The new migration's test compares every legacy table before/after migration.

Two lint indentation findings were resolved with explicit braces. A Windows JAR
file lock interrupted an early Gradle invocation before device tests; stopping
idle daemons and using sequential single-use invocations resolved it. Neither
required exclusions, baselines or relaxed lint settings. Logs are ignored local
artifacts under `.cache/owner-m3-*`; reproducible tests remain in source.
