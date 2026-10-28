# Plan Publication & Tenant Subscription — Phase 7 M8

M8 publishes real immutable offers through two authenticated people, then permits
one explicit initial assignment per tenant. It seeds no plan, price or quota.
**Enforcement is OFF**: subscription metadata changes no lifecycle, trial, Android
grant, Finance/Inventory/Sales cutover, usage permission or operational availability.

## Commercial policy M8_V1

- Price must be an explicitly entered nonnegative BIGINT IDR amount. API money,
  limits and versions use canonical decimal strings; no floating point or defaults.
- Rp0 requires `zero_price_confirmed: true` from **both** authenticated operators.
  A catalog price of zero alone is not consent to publish a free offer.
- Period must be explicit: DAYS 1–3660 or MONTHS 1–120. These are technical pilot
  validation bounds, not recommended prices, durations or production package limits.
- Users/devices must explicitly be CAPPED or UNLIMITED; UNSPECIFIED blocks
  publication. At least one feature must be explicitly configured. Every listed
  usage capacity must have a specified limit; an empty capacity list invents none.
  Feature availability remains separate from limits and confers no API scope.
- Proposal binds exact plan UUID, version, SHA-256 snapshot, policy, reason,
  zero-price consent and explicit deadline. Deadline cannot exceed proposer grant
  expiry. Approver binds the same snapshot/policy and supplies independent consent
  and reason. A lifecycle approval/reference string is never publication approval.

Period starts at PostgreSQL operation acceptance after the tenant lock, not device
time or a caller-supplied date. DAYS means exact 24-hour UTC days. MONTHS means UTC
calendar months, clamping the original day once into the target month: Jan 31 + one
month ends Feb 28/29; Jan 31 + two months ends Mar 31. End is exclusive. No local
timezone/DST conversion, renewal, proration or payment calculation is involved.

## Immutable evidence and atomic boundaries

Migration **000021** adds commercial grants/operations/audit, publication proposals,
publications and business-scoped subscriptions. Original 000020 catalog versions,
hashes and save receipts remain unchanged, including their stored DRAFT status.
Read projections derive PUBLISHED only from actual immutable publication evidence;
there is no status update that bypasses approval. Published version data cannot be
edited; saving a later draft neither unpublishes nor replaces an older offer.

Publication is unique per `(plan_id, version)` and binds the exact snapshot through
foreign keys. Principal identity must differ, even when one person owns multiple
grants. Both current grants, source proposal deadline and commercial validity are
checked under locks and deferred constraints through commit. Expiry/revocation
before acceptance blocks publication. Later issuer revocation does not erase an
accepted publication or subscription; emergency withdrawal needs a future policy.

Grant share lock → operation advisory lock (namespace 708) → plan row lock for
publication, or business row lock for assignment → immutable operation/evidence/
audit → expiry checks and deferred completion guards → commit. Assignment reads
immutable publication evidence and takes no plan row lock. No financial, inventory
or lifecycle transaction is posted. Audit failure rolls back the whole operation.
Database guards also reject raw SQL self-approval and incomplete accepted effects.

Subscription is permanently unique by `business_id`, including after expiry. It
pins publication ID plus `(plan_id, version, snapshot_digest)` and server interval.
History has zero or one accepted assignment in M8. No renewal, plan change, cancel,
refund, billing, invoicing or automatic assignment endpoint/job exists. Status is
NOT_ASSIGNED, ACTIVE, EXPIRED or fail-closed UNKNOWN from server observation; ACTIVE
describes only the stored commercial interval, never permission to operate.

## Independent authorization and provisioning

The `lame_commercial_` bearer namespace/table is separate from lifecycle approvals,
plan draft grants, trials, directory and every tenant credential. Trusted custodians
reuse the verified-person registry; no hardcoded credential or self-registration.

| Capability | Authority |
| --- | --- |
| `platform.plan_publication.propose` | Propose exact version publication |
| `platform.plan_publication.approve` | Independently approve and publish |
| `platform.subscriptions.assign` | Assign one published offer to a tenant |
| Existing `platform.plans.read` | Read published offers and proposal evidence |
| Existing M1 directory read grant | Read tenant subscription metadata/history |

Each commercial grant has exactly one scope. Writers do not inherit catalog or
directory read access. Own receipt recovery requires the same principal and scope;
another principal/scope cannot discover a receipt. Every request checks current
expiry/revocation. Successful reads and accepted writes are audited; responses are
no-store and contain no bearer hashes/enrollment evidence or transaction balances.

From `backend/`, provision each grant separately, selecting one scope above:

```text
go run ./cmd/provision-platform-commercial --action issue --principal-id <verified-person-uuid> --scope <explicit-commercial-scope> --expires-at <RFC3339> --output <new-private-file> --registered-by <custodian> --evidence <ticket>
go run ./cmd/provision-platform-commercial --action revoke --grant-id <grant-uuid> --registered-by <custodian> --evidence <ticket>
```

`DATABASE_URL` and explicit `PLATFORM_PILOT_MAX_GRANT_HOURS` (1–8) follow existing
pilot provisioning. Only token hashes persist. Private credential output precedes
commit; an uncertain result requires supervised reconciliation, not blind reissue.
Issuing credentials never publishes, assigns or changes tenant access.

## API

| Route | Scope and result |
| --- | --- |
| `POST /v1/platform/publication-proposals` | Propose scope; immutable PROPOSE receipt |
| `POST /v1/platform/publication-proposals/{proposal_id}/approve` | Approve scope; immutable PUBLISH receipt |
| `GET /v1/platform/plans/{plan_id}/versions/{version}/publication-proposals` | Plan read; actual proposal states/evidence |
| `GET /v1/platform/published-plans` | Plan read; all published versions, including older offers |
| `GET /v1/platform/tenants/{business_id}/subscription` | Directory read; observed status, pinned offer/history |
| `POST /v1/platform/tenants/{business_id}/subscription` | Assign scope; immutable ASSIGN receipt |
| `GET /v1/platform/commercial-operations/{operation_id}` | Current same-person/same-scope commercial grant; original receipt |

Propose body: `operation_id`, `plan_id`, `version`, `snapshot_digest`, `policy`
(`M8_V1`), `zero_price_confirmed`, `expires_at`, `reason`.
Approve body: `operation_id`, `snapshot_digest`, `policy`, `zero_price_confirmed`,
`reason`; proposal identity is in the path.
Assignment body: `operation_id`, `plan_id`, `version`, `publication_id`,
`snapshot_digest`, `reason`; tenant identity is in the path. No client time/status.

Receipt identifies kind, stable operation, exact version/digest, principal/grant,
request digest and server acceptance time; assignment adds tenant/publication and
interval. All envelopes explicitly report `enforcement_enabled: false` where
applicable. M7 `publication_enabled: false` remains on old read/save envelopes:
those credentials cannot publish, and old immutable receipts are not rewritten.
The separate M8 API and actual `publication` reference provide publication proof.

Proposal and offer lists accept limit 1–100 (default 25) and resource-bound cursor;
order is proposal/publication operation UUID. Each read uses repeatable read, audit
and final expiry checks. Different pages are not a frozen export: refresh from
page one for newly accepted IDs sorting earlier. Subscription history needs no
pagination because one lifetime assignment is allowed.

Writes accept strict JSON up to 8 KiB; duplicate/unknown keys, ambiguous bearer,
invalid UUID/digest/version, GET bodies and unsupported query keys are rejected.
Errors expose safe codes: 401/403 COMMERCIAL_ACCESS_REQUIRED; 403
INDEPENDENT_OPERATOR_REQUIRED; 400 INVALID_REQUEST/COMMERCIAL_VALIDATION_REQUIRED;
404 COMMERCIAL_NOT_FOUND; 409 COMMERCIAL_OPERATION_CONFLICT,
COMMERCIAL_STATE_CONFLICT or COMMERCIAL_CONFLICT; 503 COMMERCIAL_UNAVAILABLE.

Replay binds original operation ID, canonical request, principal **and grant**.
Identical delivery returns the original receipt, including after response loss.
Changed content conflicts; a new grant cannot substitute into an old write. A
renewed same-person/same-scope grant can GET the original receipt instead. Do not
create a replacement operation when the original server outcome is unknown.

## Web Admin and pilot limits

Paket SaaS shows exact version review, real proposal history, explicit zero-price
consent and separate propose/approve credentials. Daftar Usaha shows actual
subscription status/history, separately authenticated published-offer selection,
then assignment review/confirmation with its own grant. New drafts never silently
retarget the selected published version. Failed/expired reads clear evidence.

Tokens and captured intents stay in memory; double tap retains one ID/payload and
detail close/reopen retains pending recovery. No local/sessionStorage credential or
new browser offline engine. Tab loss/reload/navigation is not durable recovery:
retain the operation ID and reconcile with supervised tooling before replacement.
No rejection/archive/offer-withdrawal or assignment-correction workflow is supplied.
No production identity provider/MFA, commercial/legal approval, physical-device
validation or production-scale performance claim follows from this pilot.
Migration down is safe before use only; accepted evidence requires a forward fix.

[M9](PLATFORM_BILLING.md) adds explicit initial invoicing and manually attested
payments against this immutable assignment. It does not change M8 period, trial,
lifecycle, entitlement or enforcement semantics.

## Actual local evidence

- `commercial_test.go`: explicit commercial policy, exact integer boundaries and
  UTC month/day arithmetic. `commercial_integration_test.go`: independent actors,
  both Rp0 consents, foreign scopes, replay/recovery, concurrent publication and
  assignment, source-grant revocation while approval waits, commit-time expiry,
  audit rollback, raw SQL self-approval denial, immutable evidence, tenant binding,
  unchanged old save receipts, published older versions, no automatic effects,
  preserved trial, expired subscription and migration up/down/reapply/refusal.
- Targeted M8 PostgreSQL tests and one complete affected platform M1–M8 regression
  passed using disposable PostgreSQL. Go vet and API/provisioning builds passed.
- `admin-web/src/commercial/commercial.test.tsx`: eight new tests for strict
  evidence, scope/read clearing, pinned tuples, double tap, response loss/recovery,
  self-approval errors and retained intent after revocation/mismatched receipts.
  Web typecheck/lint, all 57 tests and production build passed.
- Real Chrome → Go HTTP → disposable PostgreSQL smoke exercised publication by
  two provisioned people, self-denial, both zero-price confirmations, committed
  POST responses deliberately dropped and GET receipt recovery for all three
  operations, exact older published-version assignment after a new draft and
  issuer revocation, detail reopening, real directory revocation and desktop/mobile
  navigation. A separate 503 read failure was controlled transport. It asserted one
  publication/assignment and no lifecycle/trial/module/cutover effects. Screenshots:
  `.cache/platform-subscriptions/{publication,subscription}-{1440,390}.png` and
  `subscription-error-390.png`. These disposable fixtures were removed afterward.

No Android or hosted CI was run for M8. Subscription enforcement, renewal, billing,
withdrawal/recovery policies and production rollout require a later reviewed scope.
