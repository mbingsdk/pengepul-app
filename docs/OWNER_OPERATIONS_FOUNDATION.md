# Owner/admin operational overview — Phase 5 M1

Implemented in [`internal/ownerops`](../backend/internal/ownerops/store.go).
Internal Go projection only: no HTTP registration, Android/UI, summary table,
migration, new grant, transaction command or activation path.

[M2](OWNER_OPERATIONS_API.md) now wraps this projection with an authenticated
read-only HTTP endpoint and snake_case serialization. `Request.PrimaryToken` and
`PrimaryModule` are mandatory in that adapter and revalidated in the locked read,
even for a write-only primary. Trusted internal M1 callers remain supported.

## Contract and source ownership

`Store.Read(ctx, Request)` accepts a tenant, **trusted server actor identity**,
independently supplied source credentials, and an optional needs-attention filter.
It returns an `Overview` with six independently gated sections:

| Section | Authoritative source / values | Required source access |
| --- | --- | --- |
| Weighing | Server sessions: identity, state, revision, start time. No estimate of unsent device work. | Explicit Purchase grant, matching the Purchase API's owner/admin weighing-source access. A field weighing token is insufficient. |
| Purchases | Purchase state/revision, weighing session, imported source revision versus current server revision, source version and latest accepted commercial version/value. | Purchase grant; current pilot has no separate purchase-read scope. |
| Sales | Latest draft/customer revisions, immutable review identity, effective DRAFT/REVIEW/FINALIZED state, stale-review flag, operation reference and final commercial value when accepted. | `sales.read` |
| Supplier Finance | Ledger-derived signed payable, available advance and signed net per supplier. | `finance.read` |
| Inventory | Sum of immutable movements per commodity/grade, including signed SALE_OUT. | `inventory.read` |
| Customer Receivables | Ledger-derived outstanding per customer, independently of sale receipts. | `receivable.read` |

All returned references include `BusinessID`. Activity `ID` identifies the transaction;
`SourceID` is the weighing session for Purchase and customer for Sales. `VersionID`
identifies the Purchase source snapshot or Sales review. Purchase `AcceptedVersionID`
separately identifies the price version behind `FinalRupiah`. Sales `OperationID`
identifies its final command, or latest draft command when not finalized.
Balance references identify the supplier/customer or commodity+grade whose entries
are aggregated; history remains in the original source tables/APIs, not copied here.

Commercial final values are **not current balances**. Money is `int64` Rupiah,
stock is `int64` grams. SQL uses exact numeric sums and checked `::bigint` conversion;
overflow fails the entire read with `OWNER_OPERATIONS_OVERFLOW`, never truncates or
wraps. Supplier net is payable minus advance within that supplier only. Supplier
payable and customer receivable are never netted together. No cash/profit estimate.
Only parties/dimensions represented by ledger/movement rows appear; an absent party
is not a newly inferred zero-balance account.

## Availability and observation

| Status | Meaning / data contract |
| --- | --- |
| AVAILABLE | Authorized, activated where required, successfully read. `Data` is non-nil; empty lists or an observed zero are legitimate. |
| INACTIVE | Authorized but required cutover absent/not ACTIVE. No numerical data; an observation time is supplied. |
| ACCESS_REQUIRED | Missing, wrong-module, wrong-actor/tenant, expired, revoked or insufficient source grant. No data, counts, attention items or source observation time. This takes precedence over disclosing cutover state. |
| UNKNOWN | Read failed/canceled, authorization expired before completion, overflow, serialization failure or result limit exceeded. No partial data is returned; caller must handle the error. |
| LAST_KNOWN | Reserved for a future explicitly authorized cache adapter. M1 has no cache and never emits it. M2 must not relabel cached/failed reads AVAILABLE or expose previously cached values after access loss. |

All AVAILABLE/INACTIVE sections come from **one PostgreSQL REPEATABLE READ MVCC
snapshot**. `Snapshot` records its identifier; `ObservedAt` is the first snapshot
statement's database start time, not a device clock or transaction event time.
The same timestamp across sections denotes that shared visibility boundary, not
simultaneous physical measurement, current bank cash or knowledge of offline phones.
`RecordedAt` retains source event metadata (weighing start, purchase creation, sales
draft/final acceptance); it is not when an attention condition first arose.

The transaction performs SELECTs only. PostgreSQL READ WRITE mode permits row locks;
it does not authorize this projection to issue DML. Lock order is business →
membership → device/grant, as in existing source APIs. The business lock serializes
with domain posting/provisioning; repeatable read also keeps Phase 1A changes outside
that lock from mixing observations. Grant/device/membership locks fence revocation,
and database-clock expiry is checked again before commit. Nothing is returned
before successful commit. Serialization/cancellation errors require a new read;
there is no hidden retry, cached fallback or partial success.

Activity lists sort by transaction UUID; balance lists by party or commodity/grade.
Each section is capped at 10000 rows. The query reads one extra row and fails with
`OWNER_OPERATIONS_LIMIT_EXCEEDED` rather than presenting a truncated total/list.
There is no period filter, daily close, historical snapshot API or pagination yet.
Large-tenant lock contention/performance requires evaluation before a public endpoint.

## Needs attention

Only authorized, server-persisted Purchase/Sales records participate. One item per
transaction uses the highest applicable condition:

| Code | Priority | Proof |
| --- | ---: | --- |
| PURCHASE_SOURCE_CHANGED | 1 | Imported source revision differs from the server session revision, matching Purchase API `source_changed`. Includes finalized purchases requiring explicit correction review; excludes canceled purchases. |
| SALE_REVIEW_STALE | 1 | A non-final sale has a review, but its immutable draft/customer identity+revision tuple no longer matches the latest draft/customer, or customer is inactive. |
| PURCHASE_UNFINALIZED | 2 | DRAFT or REVIEW purchase without the higher-priority source-change condition. |
| SALE_UNFINALIZED | 2 | DRAFT or REVIEW sale without the higher-priority stale-review condition. |

Immutable draft/customer revisions bind the Sales canonical source. No monetary
recalculation is needed to detect staleness, including unpriced drafts. Finalized
sales remain informational even if customer master data later changes. A source
change is a request to inspect, not authority to alter accepted prices or post an
adjustment. Canceled purchases, weighing progress and unchanged final transactions
remain in activity sections as **information**, outside `NeedsAttention`.

Order: priority ascending, source event time ascending, source kind, transaction
UUID, code. Optional `Filter.Source` (PURCHASE/SALE) and `Filter.Code` apply only to
attention, not activity or balances. Unsupported filters fail validation. No alerts
for unseen offline commands, unrecorded payments, overdue/aging, low stock, cash or
profit; those claims lack approved server data/policies.
An empty attention list only covers AVAILABLE source sections; inaccessible sources
must remain visibly unavailable. REVIEW is descriptive, not permission to finalize:
the existing same-reviewer, fresh-review and write-scope checks still apply.

## Authorization boundary for M2

M1 verifies current OWNER/ADMIN membership in the requested business. Each supplied
bearer must independently match a non-revoked source device belonging to that same
actor/tenant, a matching issued role and an unexpired/non-revoked module grant.
Write-only scopes never imply read. A Sales commercial grant without
`receivable.read` reveals no receivable; a receivable-only grant reveals no sales.
No bearer from another module/actor is borrowed to fill a missing section.

M2 must authenticate the caller before assigning `TrustedActorID`, define approved
credential delivery/composition and response/error contracts, retain all independent
source checks and authorize cached content explicitly. This internal method must
not be registered directly as a handler accepting client actor claims. There is no
owner-wide super-grant or fallback to role-only financial access. Missing authority
stays ACCESS_REQUIRED; this milestone provisions nothing for real businesses.

## Evidence and verification

Reused domain evidence, without rerunning its full suites:
[Finance acceptance](SUPPLIER_FINANCE_ACCEPTANCE.md),
[Inventory acceptance](INVENTORY_ACCEPTANCE.md),
[Sales acceptance](SALES_ACCEPTANCE.md). Those establish posting, arithmetic,
immutable history, correction and replay rules; M1 does not rewrite those domains.

New tests cover only projection behavior:

- [Unit tests](../backend/internal/ownerops/model_test.go): attention classification,
  deterministic order/filters, no fictional offline alerts, unavailable versus zero,
  SQL overflow mapping and fail-closed sections.
- [Purchase fixture integration](../backend/internal/purchase/owner_operations_integration_test.go):
  draft/review/final/source-change attention, final-version reference, OWNER/ADMIN
  versus FIELD_WORKER, tenant/actor/module isolation, write-only denial, revocation,
  inactive sections, cancellation, expiry during read, exact signed money/grams above
  2^53, unchanged fingerprints of every source table, and a barrier-controlled
  concurrent source update proving one MVCC snapshot. Fixture activation is disposable only.
- [Sales fixture integration](../backend/internal/salesapi/owner_operations_integration_test.go):
  customer/draft changes invalidate review, explicit fresh review clears staleness,
  source scopes remain independent, and sale receipts do not become balances:
  customer outstanding 700 + 1005 − 705 − 1000 = 0 while final commercial value
  remains 1005 and SALE_OUT remains −1003 g.

Reproduce with the existing disposable Compose setup in [DEVELOPMENT.md](DEVELOPMENT.md),
setting `TEST_DATABASE_URL` only to that disposable database:

```sh
cd backend
go test ./internal/ownerops
go test -tags=integration -count=1 -run '^TestOwnerOperations' ./internal/purchase ./internal/salesapi
go test -race -tags=integration -count=1 -run '^TestOwnerOperationsConsistentSnapshotDuringSourceChange$' ./internal/purchase
go vet ./internal/ownerops
```

No production/pilot activation, Android/emulator, public endpoint, new dependency,
schema change or hosted-CI polling is part of M1. Physical-pilot readiness, daily
close, overdue policy, multi-device local status aggregation and production-scale
query performance remain outside these tests.

Local results (2026-10-16): two new unit tests and seven new PostgreSQL integration
tests passed. Six integration cases passed in the first run; only the affected
Purchase accepted-version assertion and the added expiry case ran afterward.
The snapshot/concurrent-source case also passed once with `-race` in the pinned Go
container. Targeted `go vet` (including integration test hosts), package build,
formatting and changed-document validation passed. Existing domain production code
was unchanged, so no full regression or emulator suite was repeated. Disposable
Compose resources were removed. Local logs: `.cache/owner-m1-targeted.log`,
`owner-m1-expiry.log`, `owner-m1-race.log`; these are supplementary, ignored artifacts.
