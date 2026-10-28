# Entitlement Preview — Phase 7 M10

M10 resolves the **configured offer**, not permission to operate. All operational
enforcement remains OFF. It changes no trial/subscription/invoice/payment history,
tenant lifecycle, Android grant, module access, offline queue or cutover. There is
no apply, suspend, renewal, refund, gateway or usage-write route.

## Source and resolution

`GET /v1/platform/tenants/{business_id}/entitlement-preview` reads only platform SaaS
facts and the business identity. One PostgreSQL repeatable-read transaction loads:

- M8 subscription assignment and original `[started_at, ends_at)` server interval;
- its exact published `(plan_id, version, snapshot_digest)` and publication ID;
- M6 trial period separately, without deriving a package from a trial;
- M9 immutable invoice and derived accepted-payment totals, separately.

The resolver verifies publication/hash identity and validates the canonical plan
snapshot. It does not select the latest draft. If an invoice exists, its tenant,
assignment, publication, snapshot, price and period must match that subscription.
Database/query/corruption failures suppress the response; no partially trusted
financial summary is released. Missing publication evidence yields UNKNOWN when
no conflicting invoice exists. No invoice/payment status is an entitlement input.

| Fact | Meaning |
| --- | --- |
| Subscription NOT_ASSIGNED | No accepted assignment; entitlement UNKNOWN |
| Subscription ACTIVE / EXPIRED | Server interval state at observation, not module activation/blocking |
| Subscription UNKNOWN | Invalid/unverifiable time; no resolved offer or inferred access |
| Trial NOT_STARTED / ACTIVE / EXPIRED / UNKNOWN | Independent trial fact; never a fallback package |
| Invoice NOT_ISSUED / UNPAID / PARTIAL / PAID | Actual billing fact; LUNAS never means operational permission |
| Payments NONE / RECORDED | Exact accepted amount/count/latest server time; not bank verification |
| Entitlement RESOLVED | Exact configured published offer verified, including after period expiry |
| Entitlement UNKNOWN | No subscription, unverified source or uncertain interval; no default offer/caps |

All period states use one `observed_at` captured after authorization, before source
reads. Final grant expiry is checked again after immutable read audit and before
commit. Data uses the transaction snapshot; this is not a linearizable real-time
balance or historical frozen close. A concurrent payment can require refresh; it
cannot appear in only one of the related invoice/payment fields.

`entitlement.access_decision` is always **NOT_EVALUATED** and
`enforcement_enabled` always **false**, even for ACTIVE + PAID. RESOLVED describes
source verification only. Included features and explicit unlimited caps are catalog
configuration, not effective authorization. Omitted feature/capacity codes remain
unspecified, never implicitly enabled or unlimited. Feature availability and limits
are independent; an explicit user cap `"0"` remains a real configured zero.

## Usage is not measured

No approved SaaS counters exist in M10. Do not count operational rows, assume all
Android credentials are billable devices, or infer consumption from payment data.
Every user/device/capacity limit reports:

```json
{
  "mode": "UNKNOWN",
  "value": null,
  "measurement_status": "NOT_MEASURED",
  "used": null,
  "remaining": null,
  "exceeded": null
}
```

Mode becomes CAPPED with the original canonical decimal-string value, or UNLIMITED
only when explicitly configured on the verified published version. Missing,
UNSPECIFIED or invalid limits map to UNKNOWN. Measurements, remaining capacity and
exceeded state stay null even with a known cap. UI says **“Belum diukur”**, never
zero consumption. Integer IDR/limits remain exact strings/int64; no floating point.
An empty configured capacity list means no definitions on that version, not a
blanket unlimited allowance.

## Independent read authorization

Migration **000023** adds only `platform_entitlement_grants` and immutable
`platform_entitlement_audit`, plus their integrity guards. No effective-entitlement,
counter, mutable balance or tenant-status table is added.

New `platform.entitlements.read` uses the separate `lame_entitlement_` bearer/table
and verified platform-person registry. It explicitly authorizes a platform-wide,
tenant-addressed **SaaS summary**: configured offer, trial/subscription intervals,
invoice amount/remainder and payment total/count/latest acceptance time. It grants
no directory listing, complete billing history/proof, commercial write, tenant
transaction, module or Android capability. Existing directory, plan, billing,
subscription, trial and tenant credentials do not inherit preview authority.

Each request validates current scope/expiry/revocation under a grant SHARE lock,
uses business-scoped queries, appends read audit and rechecks expiry. A revocation
ordered before acceptance fails closed; a database serialization failure returns no
preview. No business UPDATE/advisory lock is needed for this read. Audit failure
or expiry releases no data. Tokens/hashes, enrollment evidence, payment proof,
private actor details and unrelated tenant transaction data are excluded.

Trusted provisioning from `backend/` follows the existing private-file pilot:

```text
go run ./cmd/provision-platform-entitlement --action issue --principal-id <verified-person-uuid> --scope platform.entitlements.read --expires-at <RFC3339> --output <new-private-file> --registered-by <custodian> --evidence <ticket>
go run ./cmd/provision-platform-entitlement --action revoke --grant-id <grant-uuid> --registered-by <custodian> --evidence <ticket>
```

Requires `DATABASE_URL` and explicitly approved `PLATFORM_PILOT_MAX_GRANT_HOURS`
(1–8). Only bearer hashes persist. Grant issuance never activates an entitlement.
Uncertain issuance requires private-file reconciliation; no hardcoded credential,
self-enrollment or production IdP/MFA claim. Rollback is allowed only before use;
recorded grants/audits require a forward fix.

## API and Web Admin

Only GET is supported, with one bearer, canonical business UUID, no query parameters
or body. Safe no-store responses/errors: 400 INVALID_REQUEST; 401/403
ENTITLEMENT_ACCESS_REQUIRED; 404 ENTITLEMENT_NOT_FOUND; 503 ENTITLEMENT_UNAVAILABLE.
No write receipt or subscription transition is created by preview replay; each
authorized read produces another immutable observation audit only.

Response contains `business_id`, `observed_at`, `access_expires_at`, `subscription`,
`trial`, `invoice`, `payments`, `entitlement`, `enforcement_enabled`. Source IDs and
exact offer/version/hash/period are exposed for review. Missing invoice amounts are
null, distinct from real Rp0 invoices; known absent payments have amount/count zero,
which is a billing fact and never a fabricated usage measurement.

Daftar Usaha detail adds **Entitlement & Langganan** using the existing Lame tokens
and components. A separately entered preview credential reveals actual commercial
facts and configured features/caps. Refresh, unknown, empty, loading, error, expiry,
revocation and offline clearing are explicit. Data/token are memory-only; changing
tenant or closing detail unmounts the preview, and no previous tenant's report is
reused. Preview denial does not log out independent directory authority. No new
browser cache/outbox or Android data path is introduced. The server observation
label remains visible; no optimistic balance or live operational entitlement.

## Policies awaiting separate approval — not implemented

| Policy | Decision required before any action |
| --- | --- |
| Payment correction | Append-only compensating effects, separate grant/approval, proof identity, overpayment and reconciliation rules; original payment remains immutable |
| Renewal | New period identity, anchor/timezone, price version/approval, invoice uniqueness and atomicity; no expiry job extends a period |
| Plan change | Effective date, independent approval, pinned version, price/limit carryover and proration policy; no latest-draft substitution |
| Trial expiry | Commercial precedence/grace policy and explicit communications; expiry alone never blocks operations or creates a plan |
| Entitlement enforcement | Feature-to-capability mapping, real counter definitions, UNKNOWN behavior, module locking, staged rollout/rollback and explicit authorization; no operational gate yet |
| Offline recovery | Preserve accepted/pending operation IDs and exact receipts across expiry/revocation; supervised device recovery, no outbox deletion or auto-resubmission under new IDs |

Renewal, change, correction, suspension and enforcement are not authorized by a read
preview or a paid invoice. Acceptance and evidence: [SAAS_ACCEPTANCE.md](SAAS_ACCEPTANCE.md).
