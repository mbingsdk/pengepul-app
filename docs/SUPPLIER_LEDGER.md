# Phase 1B.2 M1 — supplier ledger foundation

Implemented by migration `000007_supplier_ledger` and Go package
`internal/supplierledger`. This is a supplier subledger, not a general ledger or
cash-execution system. M1 adds no endpoint or device grant; the subsequent
[M2 Supplier Finance API](SUPPLIER_FINANCE_API.md) provides explicit records and
separate permissions over this foundation. Android financial UI, startup activation,
background backfill and external financial execution remain outside the implementation.
Existing purchase/weighing API contracts and migrations 000001–000006 are retained.

## Positions and immutable sources

`supplier_financial_effects` records an accepted financial source with tenant,
supplier, kind, stable source ID, financial operation ID, signed BIGINT deltas,
actor, reason, server posting time and sealed transaction. Each nonzero delta
creates an immutable `supplier_ledger_entries` leg in the same transaction:

| Source | PAYABLE | ADVANCE |
| --- | --- | --- |
| Accepted purchase BASE_FINAL | Original total | 0 |
| Applied purchase adjustment | Signed replacement-minus-prior delta | 0 |
| Supplier payment | Negative amount | 0 |
| Supplier advance/kasbon | 0 | Positive amount |
| Explicit advance application | Negative applied amount | Same negative amount |
| Audited opening position | Signed payable | Nonnegative available advance |

Positions are sums of entries. Net position = payable − available advance. Neither
negative payable nor negative net is clamped: these are retained credit/refund
positions for later explicit resolution. Payment arithmetic permits such a credit;
M1 performs no payment execution; M2 separately authorizes payment records. An advance
application must reference one same-tenant/same-supplier advance (including an
opening advance), fit its remaining amount and the supplier's positive payable.
It never silently applies more than requested or automatically consumes a credit.

Go uses exact wide sums with checked int64 results. SQL uses NUMERIC only as an
exact intermediate; all persisted amounts/deltas are BIGINT. Both account totals
and their net must fit int64. Overflow rolls back the source, entries and purchase
receipt together. Zero purchase totals/deltas retain an effect receipt and audit
reference but create no zero-value ledger row. No price or weight is recalculated
by the ledger: accepted immutable commercial totals/deltas remain authoritative.

Financial identity is `(business_id, kind, source_id)`; financial operation identity
is `(business_id, kind, operation_id)`, independent of HTTP retry identity. For
purchase sources both UUIDs are the immutable commercial version ID; a separate
unique purchase-version constraint prevents duplicate source effects across kinds.
Opening identity uses the supplier ID in the OPENING namespace. Cross-namespace
UUID reuse does not accidentally reserve an unrelated business entity's identity.

Compound foreign keys enforce tenant/supplier/source references. Triggers reject
wrong amounts, wrong source actors, non-supplier catalog references, append-after-
seal, UPDATE, DELETE and TRUNCATE. Applications lock the business row before
posting, so concurrent sums and per-advance consumption are serialized. Entries
are created automatically from validated effects; clients cannot submit amounts
for a purchase version. `PostPurchase` returns DISABLED, EXCLUDED, POSTED or
ALREADY_POSTED and verifies scoped source existence even when posting is disabled.

## Default-disabled activation and cutover

**Absence of a `supplier_financial_cutovers` row means DISABLED.** Migration,
application startup, existing receipt replay and purchase acceptance do not create
one. No real business was activated during this milestone.

`DryRun` opens a read-only repeatable snapshot and returns every accepted version,
its immutable review hash, historical value per supplier, proposed positions and
a canonical SHA-256 approval digest. It writes nothing. The two policies are
mutually exclusive for the entire business:

- **BACKFILL:** explicitly approve all committed BASE_FINAL versions and all
  applied adjustment deltas, including zero versions. No opening rows. M1 does
  not offer arbitrary historical subsets or fabricate missing payment history.
- **OPENING:** explicitly approve a payable/advance position and reason for every
  historical supplier, including explicit zero positions. Additional existing
  suppliers may be included. Every pre-cutover commercial version is captured as
  excluded history; receipt/financial replay can never post it later.

Opening amounts may differ from historical purchase totals because paper-book
settlements may already exist. Dry-run shows both, without assuming equality or
inventing payment details. The owner must reconcile and approve those differences.
BACKFILL is unsuitable when it would ignore historical settlements or advances;
the operator must choose an approved policy, not infer it from purchase totals.

The internal `Activate` function exists for executable foundation tests and future
supervised tooling only. No executable or HTTP route calls it. It requires an
explicit OWNER approval, operator/approval references, reason, a new cutover ID,
policy and the exact dry-run digest. It locks business then membership, recomputes
the report under the business lock, and rejects changed history/openings. An
empty financial history is still an explicit owner decision, not auto-activation.

The transaction inserts PREPARED plus a complete historical manifest and openings,
transitions once to ACTIVE, posts approved effects, and commits atomically. A
PREPARED row cannot commit. All manifest children seal with that transaction; the
policy/approval cannot later be rewritten. Deferred SQL checks independently
verify digest parity, full history, policy exclusion and complete posting. No
client time or timestamp cutoff classifies history: the locked set of committed
version IDs is the boundary. Purchase creation/finalization and activation cannot
share one transaction. Concurrent finalization either precedes activation and
invalidates its reviewed manifest, or follows activation and posts normally.

After activation, a deferred trigger on newly accepted `purchase_versions` calls
the same posting function in the purchase transaction. A late weighing correction
alone does nothing; an explicitly applied new commercial adjustment posts only its
signed delta, even when its earlier base was excluded by opening policy. Original
purchase versions/prices and prior financial entries remain immutable.

Rollback 000007 preserves purchases/weighing when disabled. It deliberately refuses
to drop an activated cutover or financial history; recovery after activation needs
a separately reviewed migration and backup/reconciliation procedure.

## Authorization and unresolved activation policy

This package provides internal repositories, not a new permission surface. Existing
FIELD_WORKER credentials cannot issue purchase operations, approve cutovers or
record financial transfers. Existing OWNER/ADMIN purchase grants gain no payment
or cutover endpoint. Database migrations/operator credentials remain privileged;
this is not protection against a database superuser disabling triggers.

Before a real cutover, separately approve the business-specific policy, signed
paper-book reconciliation, accountable operator/evidence procedure, freeze/offline
queue handling and backup/recovery rehearsal. No duration or role policy is guessed
to enable posting. Supervisor identity verification and a deployable activation
tool remain outside M1/M2. Financial payment/advance API authorization, idempotency
and audit are now implemented in [SUPPLIER_FINANCE_API.md](SUPPLIER_FINANCE_API.md);
raw repository/database access is not a device capability.

## Executable verification

Use disposable PostgreSQL through the existing infrastructure verifier:

```sh
npm run check:backend
npm run verify:infra
npm run verify:infra:race
npm run check:generated
npm run check:source
npm run verify:phase0
```

Go domain tests cover exact purchase/adjustment/partial-payment/advance arithmetic,
signed credit positions, zero deltas, invalid amounts and overflow. Integration
tests in `purchase/supplier_ledger_integration_test.go` use the real purchase API,
original canonical hashes, tenant isolation, immutable entries, receipt replay,
concurrent first finalization and financial replay, advance consumption, SQL bypass
attempts, stale approval, both cutover policies, activation races, atomic overflow
rollback and migration preservation/refusal. All existing purchase API fixtures
now apply 000007 with posting disabled, retaining Phase 1A/M1–M5 behavior.

The canonical example remains Rp8,659,700 with a +Rp1,082,400 price adjustment to
Rp9,742,100. Further negative/zero adjustments preserve the original canonical
version. No Android financial schema, UI or dependency change is needed for M1.

## Local verification record — 2026-10-13

| Check | Result |
| --- | --- |
| Go domain and PostgreSQL invariants | Passed: two new domain tests and eight new integration tests with policy/concurrency subcases, plus existing suites |
| `npm run verify:phase0` | Passed: clean install, format/vet/test/build, web typecheck/lint/6 tests/build, Android build/15 JVM tests/lint, sqlc, source audit, fresh infrastructure, npm audit |
| `npm run verify:infra:race` | Passed: Go race/integration twice around all seven migrations down/up/repeated up; database-backed health outage/recovery and shutdown |
| `npm run verify:purchase-android` | Passed: existing Android repository/server lifecycle and signed adjustments with posting disabled |
| `npm run verify:purchase-reliability` | Passed: real 23-package UI, 35 weighing receipts, correction, offline final/restart, lost response, duplicate workers, adjustment and independent ADMIN read |
| `npm run check:android -- -PlegacyInstall=true` | Passed: legacy build/JVM/lint; final default build restored afterward |
| `npm run test:android:device` | Passed: 25 tests on disposable API 35 emulator, no failures or skips |

Source audit covered 224 candidate files without detected leaks or machine-specific
paths; npm audit reported zero vulnerabilities. The initial SQL trigger syntax
failure was corrected before all passing migration and race runs. No checks were
removed or relaxed. Tests activated only isolated fixture businesses; development
and pilot databases were not migrated or activated. Hosted CI for the pushed
commit is reported separately in the completion report.
