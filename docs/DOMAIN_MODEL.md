# Domain Model

Phase 1A persistence and correction details are specified in
[PHASE1_WEIGHING.md](./PHASE1_WEIGHING.md). Its shared typed catalog represents
Supplier, Commodity, Grade, and Tare Preset, with business-scoped relational
constraints. Weighing originals are append-only even before finalization;
corrections carry replacement snapshots rather than updating original weights.
This slice creates no purchase, payment, ledger, or inventory records.

## Core aggregate map

```text
Business
├─ Members / Roles
├─ Suppliers
├─ Customers
├─ Commodities
│   └─ Grade schemes / Grades
├─ Price history
├─ Weighing sessions
│   └─ Weighing entries
├─ Purchases
│   └─ Purchase lines / price segments
├─ Ledger accounts + entries
├─ Payments
├─ Inventory movements
├─ Sales
├─ Documents
└─ Audit events
```

## Business and membership

### Business
Tenant/workspace representing one collector business.

Key fields:
- id
- name
- phone
- address/location text
- timezone
- status
- trial/subscription references

### Membership
Connects user to business.

Roles initially:
- OWNER
- ADMIN
- FIELD_WORKER

Permissions should be explicit enough to evolve beyond role names.

## Party model

Suppliers and customers are business contacts. A person/business may eventually act as both, but MVP may expose separate supplier/customer views.

Do not model balances as mutable fields on party rows.

## Commodity and grade

### Commodity
Examples: wortel, tomat, kubis, kentang.

### Grade
Configurable within commodity or grade scheme.

Examples for wortel may include Besar, Sedang, Kecil, Kotor, Campur, but these are data, not hard-coded enum values.

A grade can contain:
- display name;
- code;
- sort order;
- active flag;
- optional default buy/sell price.

## Weighing session

Represents one operational weighing context/visit.

Possible states:
- DRAFT
- IN_PROGRESS
- REVIEW
- FINALIZED
- CANCELED

Contains:
- supplier;
- field worker;
- started/finished timestamps;
- optional expected package count;
- notes;
- device/source metadata.

A session may include multiple commodities and grades.

## Weighing entry

One captured package/container/batch weight.

Fields conceptually include:
- session_id;
- sequence_number;
- commodity_id;
- grade_id;
- gross_weight_grams;
- tare_weight_grams;
- net_weight_grams;
- package/container type;
- status;
- captured_at;
- captured_by;
- device_id.

Canceled/reweighed entries retain history.

## Purchase

A finalized commercial result derived from a session.

Purchase lines group economically equivalent entries, normally by:
- commodity;
- grade;
- price segment.

A price change during one session creates another price segment rather than rewriting earlier entries.

Purchase contains immutable snapshots needed to reproduce totals.

## Price

Price history and transaction price are different concepts.

- market/default price may change freely with history;
- agreed/final transaction price is snapshotted;
- finalized transaction price never changes retroactively;
- corrections create explicit adjustment records.

Useful price states:
- DRAFT
- OFFERED
- AGREED
- PROVISIONAL
- FINAL
- ADJUSTED

## Ledger

Phase 1B.2 M1 implements the [supplier ledger foundation](SUPPLIER_LEDGER.md),
including separate payable/advance entries and a default-disabled cutover boundary.
No financial effects are emitted until a separately approved activation.

Ledger is the source of truth for balances.

Examples:
- purchase payable to supplier;
- supplier advance/kasbon;
- supplier payment;
- sale receivable from customer;
- customer payment;
- correction/reversal;
- opening balance.

Every entry records:
- business;
- party/account;
- type;
- amount rupiah integer;
- reference entity;
- effective time;
- created by;
- immutable audit metadata.

A displayed balance is the sum of relevant ledger entries.

## Payment

Represents transfer of money and references ledger effects.

Methods initially:
- CASH
- BANK_TRANSFER
- OTHER

Partial payments are first-class.

## Inventory movement

Phase 3 M1 implements the [inventory foundation](INVENTORY_FOUNDATION.md), with
independent default-disabled opening activation, immutable purchase source receipts
and checked gram movements. Broader movement types below remain roadmap concepts;
sorting, sales, negative stock and historical backfill are not enabled by M1.

Phase 3 M3 adds [sorting and shrinkage operations](INVENTORY_OPERATIONS.md) with
explicit write grants, exact mass balance and immutable receipts. Negative stock,
sales, historical backfill and compensation remain outside that implementation.

Inventory is derived from append-only movements.

Movement types:
- PURCHASE_IN
- SALE_OUT
- SORT_IN / SORT_OUT
- SHRINKAGE
- RETURN_IN / RETURN_OUT
- CORRECTION
- OPENING_BALANCE

Dimension at minimum:
- commodity;
- grade;
- business;
- weight grams.

Do not store only one mutable stock number without movement history.

## Sorting/regrading

A mixed input stock can be transformed into multiple graded outputs plus shrinkage.

Example:
```text
1000 kg Campur OUT
350 kg Besar IN
400 kg Sedang IN
180 kg Kecil IN
50 kg Kotor IN
20 kg Shrinkage
```

Mass balance should be validated.

## Sale

Phase 4 M1 implements the [customer/sales commercial foundation](SALES_FOUNDATION.md):
separate customer identities, append-only master/draft revisions and immutable
review snapshots. [Phase 4 M2](SALES_POSTING.md) adds internal atomic final sales,
SALE_OUT and a separate customer-receivable ledger. [Phase 4 M3](SALES_API.md)
adds separately granted HTTP commands and customer payment records, limited to
positive outstanding receivables. Correction/return/credit policies remain future work.

Sale mirrors purchase principles:
- customer;
- grouped sale lines;
- immutable price snapshots;
- inventory out;
- payment;
- receivable for remaining amount;
- correction/return history.

## Opening balances

Migration uses explicit `OPENING_BALANCE` entries for:
- supplier/customer balances;
- inventory;
- optionally cash/account balances.

Do not fabricate detailed historic transactions from incomplete books.

## Units

- Money persisted in integer Rupiah.
- Weight persisted in integer grams.
- UI may display kg with decimal fraction.

## SaaS plan catalog (Phase 7 M7)

The global platform catalog owns stable plan codes and immutable `(plan_id, version)`
commercial/entitlement snapshots. It is separate from tenant-owned operational
rows. Null price/period is unspecified; IDR price uses BIGINT and decimal-string
transport. Feature availability is independent of UNSPECIFIED/CAPPED/UNLIMITED
quantity limits for users, devices and explicit capacity units/windows.

Stored versions remain DRAFT; M8 projects PUBLISHED only with immutable publication
evidence from two different authenticated principals. ARCHIVED is not implemented.
One business-scoped initial subscription pins publication ID and exact
`(plan_id, version, snapshot_digest)`, server start/end and immutable operation/audit.
Later drafts never rewrite its price or limits. Status is derived from server time;
no effective entitlement or operational enforcement is created by M7 or M8.
See [PLATFORM_PLANS.md](PLATFORM_PLANS.md).
M8 commercial validation, UTC period rules and independent scope contracts:
[PLATFORM_SUBSCRIPTIONS.md](PLATFORM_SUBSCRIPTIONS.md).

## Platform SaaS billing (Phase 7 M9)

One explicit immutable invoice per tenant subscription assignment pins published
plan/version/hash, integer IDR price and original server interval. Tenant-composite
identities bind invoice, assignment, operation and manual payments. Reference uses
a globally unique technical UUID, not a legal tax-invoice number. Payment effects
are append-only positive amounts with server acceptance time, method, external
proof identity and authenticated recorder. A platform-wide case-insensitive proof
key prevents duplicate allocation. Paid/outstanding/status derive from accepted
payment effects; no mutable balance. Zero-price invoices have zero payments.
SaaS billing is separate from supplier payable/customer receivable and grants no
operational permission. See [PLATFORM_BILLING.md](PLATFORM_BILLING.md).

## Entitlement preview (Phase 7 M10)

Read-only resolution pins M8's published version/hash, not the latest draft or
trial/billing status. Configured features and user/device/capacity limits remain
catalog facts. RESOLVED verifies the source; it is never an access decision.
Missing/uncertain evidence is UNKNOWN, not unlimited or active. No real SaaS usage
counter is implemented, so used/remaining/exceeded stay null and UI says “Belum
diukur”. Trial, subscription interval, invoice and payment summary are separate
facts from one PostgreSQL snapshot. No effective-entitlement table, mutable balance,
tenant gate or Android behavior changes. Contract/pending policies:
[PLATFORM_ENTITLEMENTS.md](PLATFORM_ENTITLEMENTS.md).
