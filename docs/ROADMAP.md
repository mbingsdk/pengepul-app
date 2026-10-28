# Product & Engineering Roadmap

This roadmap prioritizes proving the core operational loop before broad feature coverage.

Current delivery: Phase 1A, Phase 1B.1 M1–M5, Phase 1B.2 M1–M5,
[Phase 3 M1–M5](INVENTORY_ACCEPTANCE.md) and
[Phase 4 M1–M5](SALES_ACCEPTANCE.md) passed local acceptance within their pilot
boundaries. Sorting/shrinkage, Sales and customer payments are implemented through
native Android and Go/PostgreSQL. [Phase 5 M1-M5](OWNER_OPERATIONS_ACCEPTANCE.md)
passed local acceptance for the owner overview, Android dashboard and read-only
daily operational reports/closing review. [Phase 6 M1–M5](DOCUMENT_DELIVERY_ACCEPTANCE.md)
passed local pilot acceptance for canonical documents, secure PDF reads, Android
preview/save/share/open and system printing; automated communication remains deferred.
Hosted CI remains unverified because of the reported free-tier limit;
local acceptance does not imply CI success.
Real finance/inventory/receivable activation, returns/compensation, overdue policy
and visual redesign remain deferred; local acceptance is not production readiness.

## Phase 0 — Foundation

Deliverables:
- repository structure;
- PRD/domain/design/architecture docs;
- Android/backend/admin web scaffolds;
- CI;
- local PostgreSQL;
- migration framework;
- auth/tenant skeleton;
- design tokens;
- basic observability.

Exit criteria:
- developer can run stack locally;
- CI is green;
- tenant/user model exists;
- documented coding/architecture rules are enforced.

## Phase 1 — Field Weighing Vertical Slice

The delivered weighing scope is **Phase 1A: Offline-First Field Weighing**,
specified in [PHASE1_WEIGHING.md](./PHASE1_WEIGHING.md). Purchase and supplier-ledger
slices have subsequent explicit approvals; broader roadmap items remain separately
gated and are not implied by this completed weighing slice.

Build:
- supplier;
- commodity;
- configurable grades;
- weighing session;
- repeated weighing entries;
- tare;
- package sequence;
- draft/resume;
- local Room persistence;
- offline queue;
- sync/idempotency;
- review/finalize;
- basic audit.

Exit criteria:
- 20+ packages can be weighed offline without navigation friction;
- app restart does not lose saved entries;
- duplicate sync does not duplicate entries;
- final session can be reconstructed.

## Phase 2 — Purchase, Ledger, Payment

Build:
- grouped subtotals by commodity/grade/price segment;
- provisional/final price;
- purchase finalization;
- partial payment;
- kasbon/advance;
- supplier ledger;
- corrections/reversals;
- opening supplier balances.

Exit criteria:
- purchase total matches entries;
- partial payment produces correct remaining payable;
- finalized purchase cannot be silently edited.

## Phase 3 — Inventory & Sorting

Build:
- purchase inventory-in;
- stock by commodity/grade;
- movement history;
- sorting/regrading;
- shrinkage;
- opening stock.

Exit criteria:
- inventory can be explained entirely from movements;
- regrading preserves mass balance or explicitly records shrinkage.

## Phase 4 — Sales & Receivables

Build:
- customers;
- sales;
- outgoing stock;
- partial customer payment;
- receivable ledger;
- return/rejection/correction;
- receivable aging.

Exit criteria:
- one sale updates inventory, payment, and receivable exactly once.

## Phase 5 — Owner/Admin Operations

M1-M5 passed [local pilot acceptance](OWNER_OPERATIONS_ACCEPTANCE.md): one-snapshot
source-scoped overview and needs attention (M1-M2), an Android dashboard with
access-bound last-known cache (M3), and online-only daily reports with read-only
closing review (M4). M5 reuses existing evidence without repeating the suites.
Permanent daily close, physical cash reconciliation and broader reporting policies
remain deferred; the build list below is not a claim that those features shipped.

Build:
- home summary;
- needs-attention queue;
- transaction review;
- price control/history;
- balances;
- daily close;
- basic reports;
- employee activity/audit.

Exit criteria:
- owner can operate without daily manual recopying from field books.

## Phase 6 — Documents & Communication

M1–M5 passed [local pilot acceptance](DOCUMENT_DELIVERY_ACCEPTANCE.md) for the
delivered scope below. M5 audits existing evidence without repeating runtime QC.
This does not mark all Phase 6 communication features complete.

Delivered:

- canonical immutable-source transaction documents;
- secure purchase, sale, supplier-payment and customer-payment PDF API;
- native Android preview, SAF save and Share/Open handoff;
- Android system printing (A4/all-pages), without a physical-output guarantee.

DEFERRED:

- automatic WhatsApp/email providers and notification outbox;
- verified provider delivery receipts;
- QR verification;
- direct Bluetooth/thermal printer integration;
- legal invoice numbering, digital signatures and durable issuance/storage.

Exit criteria:
- transaction completion is independent from communication provider availability.

That independence is preserved by the delivered read/export/print paths. Physical
printers, OEM services, complex process-kill recovery and production performance
remain unvalidated; passing local acceptance does not certify delivery or legal issuance.

## Phase 7 — SaaS Platform

M1 delivers the [Platform Tenant Directory](PLATFORM_TENANT_DIRECTORY.md): separate
explicitly provisioned operator access, a read-only PostgreSQL identity API and
the native React Daftar Usaha page. Local targeted verification passed; hosted CI
is unverified. [M2 lifecycle foundation](PLATFORM_TENANT_LIFECYCLE.md) records an
immutable UNSET baseline for existing/new tenants and adds read-only status filters
and details. All transitions/enforcement/recovery remain proposals awaiting approval;
subscription, cutovers and tenant access are independent and unchanged.
[M2.5 visual refresh](WEB_ADMIN_VISUAL.md) adds the responsive desktop directory,
compact access screen and scrollable identity panel, preserving M1-M2 contracts.
M3 adds real per-tenant lifecycle history and a [policy gate](PLATFORM_TENANT_LIFECYCLE.md#m3-policy-gate-final-recommendation-awaiting-approval).
M4 adds [Secure Platform Approval Foundation](PLATFORM_APPROVALS.md): registered
independent identities, separate propose/decide grants, immutable proposals/decisions
and receipts, plus the working Web Admin approval flow. Approval does not apply a
tenant status. Transition writes and tenant enforcement remain blocked pending
explicit policy approval.
M5 adds [Lifecycle Preflight](PLATFORM_LIFECYCLE_PREFLIGHT.md): read-only approval
checks and Web Admin readiness details. All reports remain BLOCKED; unknown
policy/device/rollout readiness never becomes READY. Enforcement is not enabled.
M6 adds [SaaS Trial Foundation](PLATFORM_TRIALS.md): explicit separately authorized
trial start, immutable server period/history and real Web Admin controls. Existing
tenants have no automatic trial; expiry has no usage enforcement or lifecycle effect.
M7 adds [SaaS Plan Catalog & Entitlement Model](PLATFORM_PLANS.md): separate read/write
grants, real draft management, immutable versions and explicit feature/quantity
semantics. The empty catalog has no seeded commercial offer.
M8 adds [Plan Publication & Tenant Subscription](PLATFORM_SUBSCRIPTIONS.md): two
independently authenticated people approve an exact immutable offer, followed by
one explicit initial tenant assignment with server period and receipt recovery.
No operational enforcement, renewal, billing or automatic lifecycle/trial changes.
M9 adds [SaaS Invoice & Manual Payment](PLATFORM_BILLING.md): explicit initial
invoice per assignment, pinned published price, independent read/issue/payment
grants, append-only partial/full payments and an internal print view. It adds no
gateway, auto-charge, tax, renewal or tenant enforcement.
M10 adds [Entitlement Preview](PLATFORM_ENTITLEMENTS.md) and closes the scoped
[SaaS acceptance](SAAS_ACCEPTANCE.md): one read-only SaaS snapshot, explicit separate
preview grants, exact published-version configuration and unmeasured usage. Trial,
subscription, invoice and payment remain independent facts. Enforcement stays OFF;
pending correction/renewal/change/expiry/offline policies do not become authorized.
The broader features below remain future scope.

Build:
- platform admin web;
- tenant status;
- trial;
- subscription;
- billing/invoice;
- plan/limits;
- support tooling;
- feature flags;
- platform audit.

Exit criteria:
- a new business can register, trial, subscribe, and be administered without direct database intervention.

## Phase 8 — Hardware Enhancements

Only after manual-entry workflow is proven:
- Bluetooth scale integration;
- serial/RS232 bridge experiments;
- auto-capture when stable;
- package QR labels;
- load/unload scanning.

Hardware integration must be additive. Manual weighing input remains a supported fallback.

## MVP launch gate

Before real money operations:
- idempotency tests;
- ledger invariant tests;
- inventory invariant tests;
- offline recovery tests;
- backup/restore rehearsal;
- security review;
- field usability test with real workers;
- compare paper vs app time for realistic package counts.
