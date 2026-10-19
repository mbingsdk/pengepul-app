# Owner daily operational reports - Phase 5 M4

`GET /v1/owner/daily-report?date=YYYY-MM-DD` is a read-only reconstruction of
accepted server events, not a frozen historical close, profit/loss, official cash
flow, net accounting revenue or physical cash balance. No write, closing approval,
lock, activation, backfill, PDF or new source-of-truth table is introduced.

## Authorization and snapshot

Uses the exact primary bearer and independent source headers of
[Owner Operations API](OWNER_OPERATIONS_API.md). OWNER/ADMIN membership, tenant,
actor, issued role, device, scopes, revocation and expiry are rechecked under the
shared business -> membership -> device/grant locks. Primary write-only credentials
identify the actor but confer no read access. Additional invalid credentials
hide only their source; invalid primary credentials reject the request. There is
no merging of two credentials for one module.

All report queries and current attention run in one PostgreSQL REPEATABLE READ
snapshot. Final grant expiry and commit must succeed before JSON can leave the
server. SQL, overflow, encoding or limit failures return only an error, never a
partial report. Existing overview remains unchanged. No current balance queries
are used to manufacture historical closing balances.

The six `sections` keys are `weighing`, `purchases`, `sales`, `supplier_finance`,
`inventory`, `customer_receivables`. Each contains `status`, `observed_at`, `data`:

- AVAILABLE: `data` has `events` and `totals` arrays (empty arrays mean no events).
- INACTIVE: authorized Finance/Inventory/Receivables without active cutover;
  `data:null`. Neither a zero nor evidence of no transactions.
- ACCESS_REQUIRED: `observed_at:null,data:null`; no amounts, counts, attention or
  activation status from that source. `finance.read`, `inventory.read`,
  `sales.read`, `receivable.read` remain independent. Purchase grants cover
  weighing and purchase commercial activity as in M2.

Response metadata: `business_id`, `date`, `timezone`, UTC `start_at`/`end_at`,
`snapshot_id`, `observed_at`, `sections`, `needs_attention`. UNKNOWN is an error,
not a successful section. Attention is the existing authorized current source
freshness/unfinalized list **at observation**, irrespective of the selected date.
It is not a historical list of what was unresolved then, an aging report, low-stock
alert, or discovery of unsent device work.

## Civil day and precise definitions

The date is interpreted in the business's **currently configured IANA timezone**.
The interval is `[first instant of date, first instant of next date)`, not a fixed
24 hours. Missing/repeated midnight, DST and half-hour changes are supported.
A skipped civil date or malformed date is rejected; supported years 1970-9998.
A later timezone configuration change can change a reconstructed historical
report. UTC timestamps retain server precision. No input-device timestamp selects
the day; server acceptance/posting timestamps are not claims about commit time.

| Section/event | Authoritative timestamp and row | Number / counting rule |
| --- | --- | --- |
| Weighing | `weighing_operations.accepted_at`; receipt entity linked to session, entry or correction | Count accepted ENTRY, CORRECTION or SESSION_state receipts; catalog changes excluded. Original session reference and operation/actor retained. No sum of original plus replacement weights. Legacy receipt lacks command kind: session records classify recorded state, not guessed device actions; ambiguous entity links fail closed. |
| Purchase BASE_FINAL | One `purchase_versions` base; matching immutable audit acceptance, or server `created_at` for internal foundation versions without an API audit | Count once and sum original `grand_total_rupiah`, not latest adjusted value. |
| Purchase ADJUSTMENT_PRICE / ADJUSTMENT_WEIGHING | One accepted commercial version, same timestamp rule | Sum signed `delta_rupiah` separately by adjustment kind. Never sum replacement grand totals. |
| Other purchase activity | `purchase_audit_events.accepted_at`, excluding events already referencing a commercial version | Count commands separately, with no money attached. |
| Sale FINAL | `sales_finals.accepted_at` | Count once and sum `grand_total_rupiah`; no duplicate receivable or API-audit projection. |
| Supplier PAYMENT / ADVANCE / ADVANCE_APPLICATION | `supplier_finance_operations.accepted_at` (linked to immutable financial effect posting) | Positive recorded amount in three distinct groups; never combine as cash paid/received. No purchase/opening ledger effects mixed in. |
| Customer PAYMENT | `customer_payment_operations.accepted_at` | Positive payment amount, separately from supplier payments and sales. No opening receivable presented as payment. |
| Inventory | Each `inventory_movements` composite key joined to `inventory_sources.posted_at` | Signed integer grams grouped by source kind + commodity + grade. Count **movement rows**, not operations/packages. SORT is net per grade (retained source stock already netted), not gross sorting throughput. Zero/no-movement PRICE_ONLY receipts do not create stock rows. OPENING is explicitly labeled; no automatic backfill. |

Every event carries `business_id`, original `kind`/`id`, `event_kind`, `actor_id`,
`posted_at`, source and, when available, operation/version IDs. Inventory additionally
has `commodity_id`,`grade_id`. `rupiah`/`grams` are optional int64 fields: absent
means not applicable, not hidden zero. Inventory `id` is commodity (plus grade),
Finance/Receivables `id` is party, and commercial `id` is purchase/sale. References
are audit links, not extra authorization to dereference another module.

`totals` groups the exact same returned events by event kind and commodity/grade:
`count`, optional signed `rupiah`/`grams`. Checked int64 accumulation fails the
whole report on overflow (including intermediate overflow). No floating point,
kg rounding, cross-section grand total, party netting or inferred balance.
Replay adds no row because each projection reads the existing immutable source
identity. Maximum 10,000 events per section and current activity section; no
truncated success. Existing error codes include INVALID_REQUEST (400),
UNAUTHORIZED (401), FORBIDDEN (403), RETRY_REQUIRED (409), INTEGER_OVERFLOW and
OVERVIEW_LIMIT_EXCEEDED (422), UNAVAILABLE (503). GET-only/no body/no extra query
keys; every response has `Cache-Control:no-store`.

## Android and closing review

Beranda Pemilik -> Laporan Harian offers a native date picker, editable ISO date,
explicit load/refresh, module status, compact grouped figures, expandable original
event references, and Pemeriksaan Akhir Hari. The initial date follows the phone;
the loaded report prominently shows the business timezone. Review shows current
attention and warns that offline queues from other phones may be missing. The
label "Laporan berhasil dimuat" never becomes "Hari telah ditutup". There is no
approval/close action or durable audit attestation.

DailyRepository is GET-only, uses existing per-module Keystore credentials and
Room access metadata, and validates the entire response/tenant/scopes and grouped
integer totals before presentation. No report persistence or new Room migration:
schema stays **8**. Date survives saved-state recreation; report and review do not
survive process death. Date change, refresh start/failure, local grant change,
expiry, or resume hide the prior result. Offline shows an explicit online-required
message, not a LAST_KNOWN fallback. The visible successful result remains an
observation at its timestamp, never a real-time or certified closing balance.
Unobserved remote revocation still requires a server request, as with M3.

Navigation preserves tenant/actor and original transaction/party/commodity ID,
with the existing guided reference strip in the destination module. It does not
automatically fetch/open every detail screen or perform a write. Detail module
permissions remain authoritative. Lame tokens/logo, a scrollable layout and IME
insets are retained; no full-app redesign or added dependency.

## Verification

Existing Finance, Inventory and Sales [acceptance](SALES_ACCEPTANCE.md), plus
[Owner M1-M3](OWNER_OPERATIONS_ANDROID.md), remain upstream domain evidence; they
are not presented as newly rerun full suites. New assertions live in:

- Go `ownerops/daily_test.go`: valid/DST/midnight/skipped-date boundaries, exact
  totals, negative movement, separation and overflow.
- PostgreSQL `purchase/owner_daily_integration_test.go`: server-time inclusion,
  historical report/current attention, purchase + adjustment + payment + advance
  reconciliation, replay, read-only fingerprints, grants/tenant/inactive/revocation,
  snapshot barrier, final expiry and aggregate overflow without partial response.
- PostgreSQL `salesapi/owner_daily_integration_test.go`: sale Rp1,005, payments
  Rp1,705, exactly two SALE_OUT movements totaling -1,003 g, independent scopes.
- JVM `DailyProtocolTest`: exact integers, strict dates/tenant/status/total validation
  and real HTTP request shape using MockWebServer.
- Device `DailyUiTest` / `DailyRepositoryTest`: Compose/ViewModel at 360dp/160%,
  keyboard/date/review/original navigation, empty/loading/error/inactive, no cache,
  offline, access race/revocation/expiry/write-only isolation and restored date.
- `TestAndroidOwnerDailySmoke` / `DailySmokeTest`: real DailyRepository -> HTTP ->
  Go -> disposable PostgreSQL. Separate from Compose clicks; source sales/payment
  fixtures are set up through the Go API. No real-business activation.

Reproduction: run `go test ./internal/ownerops`, and with a disposable migrated
`TEST_DATABASE_URL`, `go test -tags=integration -run '^TestOwnerDaily' -count=1
./internal/purchase ./internal/salesapi` from backend. Android: targeted
`testDebugUnitTest --tests 'id.lame.app.owner.*'`, `assembleDebug`,
`assembleDebugAndroidTest`, `lintDebug`; select the above device classes via
`android.testInstrumentationRunnerArguments.class`. With verified APKs and
`ANDROID_SERIAL=emulator-...`, `node scripts/verify-purchase-android.mjs
--owner-daily` creates/cleans disposable PostgreSQL and performs the real smoke.

Local verification (2026-10-19): PASS for 6 new PostgreSQL report tests (including
both snapshot/expiry subcases), 2 Go date/arithmetic tests and existing owner unit
suite; affected Owner M1/M2 PostgreSQL regression; 3 new JVM tests plus 6 existing
Owner protocol tests; 3 new device cases plus 2 Owner UI regressions; real Android
repository/API/PostgreSQL smoke; debug/test/release APK builds and debug lint.
Go vet/build, source secret/path audit, formatting and diff checks passed. The
actor-attribution refinement was checked separately with the affected boundary
integration case. Disposable containers/volumes were cleaned; schema 8 and all
old modules/migrations remain intact. No hosted CI was queried or awaited.

Pilot limits: bounded non-paginated reports, no cached offline report, current
configured timezone rather than historical timezone policy, legacy session-state
classification, guided reference navigation, and unknown remote offline queues.
Emulator evidence does not certify physical-device readability or production
capacity/security/readiness. No financial close or real cutover was performed.
