# SaaS Invoice & Manual Payment — Phase 7 M9

M9 adds explicit internal SaaS invoices and append-only manual payment records.
It is independent of supplier/customer financial ledgers. **Enforcement stays OFF**:
trial, lifecycle, subscription interval, Android grants, module cutovers and tenant
operations do not change when an invoice is issued, paid or remains outstanding.
No commercial plan/price/limit or invoice is seeded by migration 000022.

## Invoice policy

- Exactly one initial invoice per M8 assignment, including after subscription
  expiry. Issuance is explicit; no scheduled billing, implicit renewal or proration.
- Invoice binds business, assignment, publication and exact `(plan_id, version,
  snapshot_digest)`. Amount is the published snapshot price, never the latest draft
  or an operator-entered override. The database supplies copied price, plan name/
  code/period, original subscription interval and business name at issue time.
- Amount is nonnegative BIGINT IDR. API amounts/versions are canonical decimal
  strings; Go uses checked int64 and Web uses strings/BigInt, never floating point.
  No discount, tax, due date, penalty or legal invoice policy is invented.
- Stable invoice UUID equals its ISSUE operation UUID. Reference is globally unique
  `LAME-INV-<UPPERCASE-UUID>`, a technical internal reference, **not tax numbering**.
  Invoice, original receipt and audit cannot be edited/deleted/truncated. Later plan
  drafts, tenant name changes or issuer expiry do not rewrite the original invoice.

## Recording money actually received

Manual payment requires a positive exact amount, explicit method BANK_TRANSFER,
CASH or OTHER, external evidence reference, reason and `payment_received_confirmed:
true`. No method is preselected. Operator identity and received/recorded time come
from authenticated server acceptance. M9 accepts no device date/backdating; this
timestamp is when the server accepted the manual record, not certified bank value
date. A bank transaction or gateway is never contacted/verified by this operation.

The operator must provide the **unique evidence identity with its issuer/account
namespace**, e.g. bank + receiving account + transaction reference, or a unique cash
receipt issuer/number. A global unique index on `lower(btrim(evidence_reference))`
prevents reuse across invoices, tenants and methods, even with a new operation ID.
Case variants conflict. The original reference remains immutable. No external proof
file is uploaded/fetched, and no URL is followed or rendered as trusted HTML.
Split allocation of one external receipt is deliberately unsupported. This prevents
duplicate identifiers; it cannot verify the truth of two differently named proofs.
Supervised evidence reconciliation and trustworthy operators remain necessary.

`paid = SUM(accepted immutable payments)` and `outstanding = invoice amount - paid`.
There is no mutable paid/current-balance column. Database aggregation uses exact
NUMERIC then checked int64 conversion in Go; remaining arithmetic checks
`0 <= paid <= amount` before subtraction. Status is derived, not written:

| Status | Indonesian label | Condition |
| --- | --- | --- |
| UNPAID | Belum dibayar | Positive invoice and paid = 0 |
| PARTIAL | Sebagian | 0 < paid < amount |
| PAID | Lunas | Outstanding = 0 |

A zero-price invoice is PAID with **zero payments**, visibly “Rp0, tanpa
pembayaran”. A positive payment on Rp0 or any overpayment is rejected. No fictitious
payment/ledger effect is created to settle zero. Refund, correction/reversal,
allocation, cancellation and credits require a future reviewed policy; M9 never
silently edits history to fix an operator mistake.

## Authorization and provisioning

`platform_billing_grants` / `lame_billing_` is separate from every tenant, directory,
plan, trial, lifecycle and subscription grant. Reuse the verified-person registry.

| Separate capability | Authority |
| --- | --- |
| `platform.invoices.read` | Invoice list/detail, payment history and uninvoiced assignment candidates |
| `platform.invoices.issue` | Explicit invoice issue and own-person ISSUE receipt recovery |
| `platform.invoice_payments.record` | Record received payments and own-person PAYMENT receipt recovery |

Each grant has one scope. Write scopes do not expose invoice lists/balances. Read
scope cannot issue, pay or use private write receipt recovery. Current expiry and
one-way revocation are checked under grant locks and before commit; successful
reads/writes/recovery are audited. Different people/scopes cannot recover a write
receipt. A renewed same-person/same-scope grant can GET it; old POST replay still
requires the original grant. Accepted historical records survive later revocation.

From `backend/`, with `DATABASE_URL` and an explicitly approved
`PLATFORM_PILOT_MAX_GRANT_HOURS` (1–8), provision each capability separately:

```text
go run ./cmd/provision-platform-billing --action issue --principal-id <verified-person-uuid> --scope <explicit-billing-scope> --expires-at <RFC3339> --output <new-private-file> --registered-by <custodian> --evidence <ticket>
go run ./cmd/provision-platform-billing --action revoke --grant-id <grant-uuid> --registered-by <custodian> --evidence <ticket>
```

Private output is written before commit; only bearer hashes persist. Uncertain
provisioning needs supervised reconciliation, not blind reissue. Grant issuance
does not create an invoice/payment. This pilot is not a production IdP/MFA system.

## Atomicity, concurrency and receipt recovery

Grant SHARE lock → operation advisory lock (namespace 709) → business UPDATE lock
→ invoice UPDATE lock for payment → immutable operation/effect/audit → final expiry
and deferred completion constraints → commit. ISSUE serializes on business and
uniquely references assignment. Payment checks remaining after lock acquisition;
database payment guards also lock invoice and independently reject overspending,
including concurrent SQL writers that bypass Go's balance check. Tenant-composite
foreign keys bind operation, invoice, subscription, payment and audit. Source fields
are copied/validated server-side. Audit/expiry failures roll back every new effect.

Exact POST replay compares original operation ID, principal, grant and request
digest **before** already-invoiced, duplicate-proof or remaining-balance checks.
It returns the original immutable receipt. Changed payload/tenant conflicts.
Receipt records one ISSUE/PAYMENT effect; it is never the current invoice balance.
After response loss use same-ID retry or authenticated GET recovery; never replace
an operation ID to guess its outcome. Unknown/conflicting receipts stay unresolved.
Migration rollback is permitted before use only; accepted evidence needs forward fix.

## API

| Route | Contract |
| --- | --- |
| `GET /v1/platform/invoices` | Read; `business_id`, `status`, `limit`, `cursor` |
| `POST /v1/platform/invoices` | Issue; `operation_id`, `business_id`, `subscription_id`, `reason` |
| `GET /v1/platform/invoice-candidates` | Read; uninvoiced assignments with pinned commercial metadata; `business_id`, `limit`, `cursor` |
| `GET /v1/platform/invoices/{invoice_id}` | Read; exact invoice/current totals and one page of immutable payments; `business_id`, `limit`, `cursor` |
| `POST /v1/platform/invoices/{invoice_id}/payments` | Payment; `operation_id`, `business_id`, `amount_rupiah`, `method`, `evidence_reference`, `payment_received_confirmed`, `reason` |
| `GET /v1/platform/invoice-operations/{operation_id}` | Same-person/same-scope current writer authority; original receipt |

Read limit is 1–100 (default 25), cursor bound to resource/tenant/status. Invoice
list orders UUID, candidates assignment UUID, payment history operation UUID.
Each page uses one repeatable-read snapshot and `observed_at`; subsequent pages are
not a frozen export. Refresh from page one for new IDs sorting earlier. Detail
totals cover all accepted payments, not only the visible history page. Receipt
contains original IDs, amount, actor/grant, reason, server time and request digest;
PAYMENT adds method/evidence. Envelopes report enforcement false. Reads never expose
bearer hashes or tenant operational balances/transactions.

Strict 8 KiB JSON, duplicate/unknown keys, ambiguous authorization, invalid decimal
amounts/UUIDs, GET bodies and unknown/repeated query keys fail closed. Safe errors:
401/403 BILLING_ACCESS_REQUIRED; 400 INVALID_REQUEST; 404 BILLING_NOT_FOUND;
409 BILLING_OPERATION_CONFLICT/BILLING_STATE_CONFLICT/BILLING_CONFLICT;
503 BILLING_UNAVAILABLE. Conflict does not disclose another tenant's proof/invoice.
All responses use no-store. Read permission is platform-wide billing metadata;
an explicit tenant ID is still required and validated on each financial write.

## Web and pilot boundaries

`/invoices` provides separate read login, status filter/pagination, explicit invoice
review, actual balances/history and separate payment credential/attestation/review.
Server remains authoritative after a stale balance check. No optimistic balance,
autofilled fictional price/proof, auto-charge or operational blocking. Failed,
expired or offline reads clear protected data. Tokens/intents are memory-only;
double tap and detail close/reopen preserve one captured operation/payload.
Logout or read denial forgets the writer bearer while retaining unresolved identity;
recovery then needs a newly entered same-person/same-scope grant. Tab
reload/navigation is not durable recovery: retain operation IDs and reconcile
before replacement. No background browser payment sync engine is introduced.

Internal print uses the exact loaded invoice and observed payment totals, labels
“Bukan faktur pajak” and unverified manual payments, and hides credentials/actions.
Printing is a browser print operation, not legal issuance, bank confirmation or a
new payment. Production tax/commercial compliance and physical printer behavior
are not certified. No payment gateway, automatic tax, refund, renewal or enforcement.

## Verification evidence

- `billing_test.go`: exact max-int64/remainder, overflow/zero/negative/fraction
  rejection and explicit received confirmation.
- `billing_integration_test.go`: real PostgreSQL authorization/scopes, tenant binding,
  pinned price after later draft, one invoice, partial/full/replayed payments,
  platform-wide proof duplication, exact max-int64 total, concurrent consumption/
  duplicate delivery, raw SQL overspending protection, immutable history, revoked
  reads/replays, commit-time expiry, audit rollback, migration up/down/reapply and
  refusal after use. M1–M9 affected platform regression passed on disposable DB.
- Nine new Web tests cover strict amount/status/tenant/receipt validation, zero
  invoices/print labels, separate grants, double tap, identical retry, response-loss
  recovery, mismatch/denial retention, read failure/expiry/late-response clearing
  and logout credential clearing. Typecheck/lint, all 66 web tests and production
  build passed.

- Real Chrome → Go HTTP → disposable PostgreSQL smoke passed explicit issuance,
  Rp705 + Rp300 = Rp1,005 with zero remainder, double tap, committed response loss
  and GET recovery for invoice/payment, pending detail reopening, overpayment
  rejection, zero invoice without a payment, print credential privacy, actual reader
  revocation and no operational effects. A separate read 503 used controlled
  transport. Real screenshots at 1440/768/390 are in `.cache/platform-billing/`
  (`invoices-*`, `invoice-detail-*`, `payment-form-*`, `error-390.png`), alongside a
  Chrome-generated internal print PDF. No physical printer was tested.

The initial concurrency fixture reused a catalog code; its unique-code repair
passed targeted rerun, then the complete affected platform regression passed.
Browser checks found and corrected select labeling, UTF-8 separators and a narrow
action column. Print layout excludes hidden forms and an extra blank page; the
generated A4 invoice is one page. No assertions or financial constraints were weakened.
Local source/generated checks supplement these tests. Hosted CI is intentionally
not run or monitored. No production-readiness claim.
