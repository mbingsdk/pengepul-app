# Security Baseline

Phase 7 M3 adds per-tenant lifecycle history under the same independent platform
read grant. Tenant-bound cursors are positions, never authority. Successful history
reads append business-scoped immutable security audit; no transition write grant,
Android enforcement, auto-revoke or cutover action is introduced. See the
[history contract and policy gate](PLATFORM_TENANT_LIFECYCLE.md#m3-read-only-history-contract).

Phase 7 M2 [tenant lifecycle](PLATFORM_TENANT_LIFECYCLE.md) is administrative read
metadata only. Migration 000016 records immutable UNSET baselines, not activation.
The read grant cannot transition lifecycle; the database baseline-only gate blocks
transitions pending an approved write policy. No auto-revoke, tenant access change,
subscription inference or financial/inventory/receivable activation is introduced.

Phase 7 M1 [Platform Tenant Directory](PLATFORM_TENANT_DIRECTORY.md) uses independent
platform operator identities and `platform.tenants.read` grants, never tenant
roles/devices. Explicit private-file provisioning requires independent approval,
reason and expiry (configured 1–8 hour ceiling, no default). Bearers are hashed
server-side and held only in browser tab memory. Every read checks scope,
revocation and expiry under grant locks, with immutable security audit and no
transaction/cutover data. There is no public enrollment or tenant impersonation.

Phase 5 M2 [Owner Operations API](OWNER_OPERATIONS_API.md) derives tenant/actor from
one valid existing module credential, then revalidates that primary under the M1
snapshot locks and final expiry check. Additional explicit source headers must
match the same actor/tenant and independently authorize each read. Write-only scopes
do not expose data; missing authority hides data, attention and cutover state.
No super-grant, client actor claims, credential logging or automatic activation.

Phase 4 M3 [Sales API](SALES_API.md) uses a separate fresh OWNER/ADMIN grant with
independent commercial/customer/receivable/payment scopes. Existing module grants
confer no Sales access. Every request and receipt replay reauthorizes under locks;
expiry is checked before commit. Write-only receipts expose no receivable balance.
Customer payments cannot exceed locked positive outstanding. No activation endpoint.

Phase 3 M4 [Android inventory](INVENTORY_ANDROID.md) stores its bearer in a separate
Keystore alias and fails closed on role/scope/expiry/revocation. Write-only grants
cannot expose cached stock/history; offline intent is never server authorization.

Phase 3 M2 adds the [Inventory Read API](INVENTORY_API.md) with its own explicit
`inventory.read` grant for a fresh OWNER/ADMIN device. Purchase, Finance and
FIELD_WORKER bearers gain no inventory permission. Provisioning uses the existing
private-file/hash pattern with independent approval, reason, explicit expiry and
`INVENTORY_PILOT_MAX_GRANT_HOURS` (1–720, no default). Role changes permanently revoke
grants with immutable audit. Every read checks server authorization and expiry
under locks; no endpoint or provisioning action activates inventory/backfill.

Phase 3 M3 [inventory operations](INVENTORY_OPERATIONS.md) require independently
selected `inventory.sort` or `inventory.shrinkage` scopes on a fresh grant. Existing
read grants gain no write access; write scopes do not imply `inventory.read`.
Every write/replay rechecks role, tenant, device, capability, expiry and revocation;
SQL repeats grant checks at posting. Original writers can retrieve their receipts
with the matching scope, while separate readers can reconcile after device loss.

Phase 1B.2 M1 adds an internal [supplier ledger foundation](SUPPLIER_LEDGER.md).
M2 exposes the [Supplier Finance API](SUPPLIER_FINANCE_API.md) only through separate,
explicitly scoped finance grants. Purchase and FIELD_WORKER credentials gain no
financial permission. No cutover endpoint exists. Migration and provisioning never
enable posting; real activation requires separately approved operator identity,
owner reconciliation and a cutover procedure. Only disposable tests invoke activation.

Finance issuance requires an existing OWNER/ADMIN, a fresh device bearer, explicit
capabilities and expiry, and independent operator/approval/reason evidence. The
approved maximum duration is separately configured with
`FINANCE_PILOT_MAX_GRANT_HOURS` (1–720); there is no default. Scope/expiry are
immutable, revocation is permanent, and role changes revoke grants with audit.
Every read, write and receipt replay checks current membership, device and grant
under transaction locks, including expiry again before commit. Old credentials
cannot receive a first finance grant. An independently provisioned `finance.read`
credential can reconcile receipts after device loss without inheriting write
permission. No Android storage/credential workflow is added in this milestone.

## Phase 1A pilot boundary

The current weighing slice uses operator-provisioned random device bearer tokens,
scoped to one business/user membership, stored as SHA-256 hashes on PostgreSQL and
encrypted with an Android Keystore AES-GCM key on device. Revocation is checked
on every API call. Credentials are not stored in Room, logs or saved-instance
state. Initial enrollment needs network; local weighing does not. The command
and its ignored private output file are described in DEVELOPMENT.md.

This explicitly approved pilot mechanism precedes the production identity model
below. It does not implement OTP, self-service registration/recovery, PIN or
biometric app unlock, credential expiration/rotation UI, or production TLS.
Run the API on loopback for local work; use HTTPS and production identity controls
before real deployments. Debug cleartext remains limited to emulator/loopback
hosts. Device lock and preservation of local app data are still necessary.

## Proposed Phase 1B.1 pilot boundary

M1 implements grant storage/constraints. M2 implements purchase authorization and
operator-only issuance/renewal/revocation, documented in [PURCHASE_API.md](PURCHASE_API.md).
No grant is automatically issued. FIELD_WORKER credentials remain ineligible.
The review proposal in [PHASE1_PURCHASE.md](PHASE1_PURCHASE.md#10-tenant-isolation-and-authorization)
and proposed decision D-018 in [DECISIONS.md](DECISIONS.md) requires independently
verified operator enrollment, owner delegation for ADMIN, a fresh device credential
and a separate expiring purchase grant in addition to current OWNER/ADMIN membership.
Existing FIELD_WORKER credentials receive no grant or financial capability, even
after a membership role change. Existing weighing provisioning remains unchanged.

Provisioning, grant renewal/revocation and identity evidence need an accountable
operator/audit trail; credentials use private delivery, server hashes and Keystore,
not chat/logs/git. Purchase authorization is checked on every request and again
inside write transactions. No public grant endpoint or automatic privilege backfill.
There is no grant-duration default: issuance/renewal requires explicit expiry and
an operator-configured maximum of 1–720 hours. The ceiling is a safety bound, not
an activated pilot policy. Owner-only credential file ACLs are set and verified on
Windows before writing; POSIX files use 0600. Membership role changes revoke grants
and append a security event, even when the old role is later restored. First grants
require devices inserted in the same transaction; old weighing tokens cannot gain
purchase access. Application mutations lock business, membership, device and grant
before purchase writes; receipt replay also rechecks current authorization.

Incomplete source caches block new purchase operations. Lost-writer purchases remain
read-only pending separately approved recovery; see the supervised procedure in the
proposal. Offline revocation cannot erase data already cached on a disconnected
phone. Locked controlled devices and HTTPS are prerequisites for a remote pilot;
this proposal does not waive the production identity/security requirements below.

## Security goals

Protect business data, financial history, identities, and platform administration without making field workflows unusable.

## Authentication

### Owner/admin
- primary identity: verified phone number;
- OTP for initial verification and sensitive recovery;
- optional/recommended email for recovery, billing, reports, and security alerts;
- after initial auth, support secure PIN/biometric re-entry on trusted device.

### Field worker
- phone-based membership/invite;
- avoid requiring email;
- PIN/biometric allowed for daily use.

OTP secrets/codes must:
- expire quickly;
- be rate limited;
- never be logged;
- never be stored in plaintext beyond what is technically necessary;
- have attempt limits.

## Authorization

Server-side authorization is mandatory.

Tenant roles:
- OWNER
- ADMIN
- FIELD_WORKER

Platform role:
- PLATFORM_ADMIN

Do not trust UI hiding as authorization.

All tenant reads/writes require:
- authenticated user;
- active business membership;
- permission for requested action;
- business-scoped query.

## Tenant isolation

Every business-owned table includes `business_id` where applicable.

Use repository/query patterns that require business scope. Add database constraints/indexes supporting scoped uniqueness.

Never allow an ID-only fetch for tenant-owned resources without checking business membership.

## Sensitive operations

Examples that may require elevated permission or approval:
- changing finalized transaction price;
- large correction;
- manual ledger adjustment;
- role/permission changes;
- ownership transfer;
- billing changes;
- exporting broad business data.

## Audit

Audit:
- login/security events;
- role changes;
- finalized transaction creation;
- correction/reversal;
- price changes;
- payment changes;
- platform-admin support access;
- billing changes.

Audit events should record actor, business, action, target, time, reason where required, and safe before/after metadata.

Audit logs themselves should not leak OTP, tokens, or payment secrets.

## Platform support access

Platform administrators should not casually browse tenant operational data.

If support impersonation/data access is introduced:
- require explicit permission;
- make it time-bounded where practical;
- show reason/ticket;
- write immutable audit event.

## API

- TLS only in production.
- Short-lived access tokens/session strategy with secure refresh handling.
- Rate limit auth/OTP and sensitive endpoints.
- Validate request sizes.
- Validate file MIME/type and size.
- Do not expose stack traces.
- Use secure headers for admin web.
- CORS restricted to actual origins.

## Android

- Store auth secrets using Android secure storage/Keystore-backed mechanism.
- Do not store raw credentials.
- Local database contains business data: minimize unnecessary sensitive data.
- Clear/revoke local access on logout/member revocation when appropriate.
- Screenshots/clipboard restrictions may be considered only for genuinely sensitive surfaces; do not harm usability by default.

## Documents and public verification

Receipt verification links/QR must use opaque, revocable or appropriately scoped identifiers.

Public verification must expose only minimal fields needed to verify authenticity, never full business/customer history.

## Object storage

- private buckets by default;
- signed URLs for temporary access;
- validate ownership before issuing access;
- random/non-guessable object keys;
- checksum metadata where useful.

## Secrets

- environment/secret manager in deployments;
- no secrets committed;
- separate dev/staging/prod credentials;
- rotate leaked credentials immediately.

## Dependency/security hygiene

- pin/lock dependency versions appropriately;
- enable automated dependency/security scanning;
- keep supported stable releases;
- review new dependencies for maintenance health and necessity.

## Backups and recovery

Production PostgreSQL requires:
- automated backups;
- tested restore process;
- point-in-time recovery if supported by provider;
- documented retention.

Financial/audit data recovery matters more than raw attachment recovery; both should be backed up according to product requirements.

## Platform approval identities (Phase 7 M4)

Lifecycle approval uses a separate verified-person registry and random bearer
namespace, never tenant grants or M1 directory tokens. Propose and decide scopes
are issued separately; the approver must be a different stable principal. Current
authority, original proposer grant, expected revision and deadline are checked
server-side and by PostgreSQL constraints. Decisions and audits are immutable;
no approved receipt authorizes a tenant transition in M4.

Trusted custodians must verify unique personnel subjects and privately deliver
short-lived credentials. This is a supervised pilot bearer system, not MFA/IdP or
proof against a malicious identity administrator. Recover receipts with renewed
authority for the same principal/scope; never mint a replacement operation to guess
an uncertain outcome. Memory-only Web Admin has no durable outbox. Full contract:
[PLATFORM_APPROVALS.md](PLATFORM_APPROVALS.md).

## Platform trial authorization (Phase 7 M6)

`platform.trials.start` uses separately issued short-lived `lame_trial_` bearers
and the existing verified-person registry. Directory/approval/tenant tokens cannot
start trials. M1 directory readers may inspect only trial metadata/history; trial
writers gain only start and own-principal receipt recovery. Authority is checked
under locks through audit/commit; event/receipt and audit are immutable and atomic.
Issuer revocation/expiry affects future API access, not the recorded trial period.
No trial is operational permission, paid subscription, lifecycle activation or
module cutover. Supervised provisioning and recovery limits are documented in
[PLATFORM_TRIALS.md](PLATFORM_TRIALS.md).

## SaaS plan catalog (Phase 7 M7)

Plan read/write grants are separately provisioned `lame_plan_` credentials for
registered platform principals. Directory, approval, trial and tenant grants
confer no catalog capability. Write-only scope permits saves and own-principal
receipt recovery; read scope permits catalog/version reads, never mutation.
All success paths audit and check current expiry/revocation; version/audit writes
commit atomically under locks. Plan read/write grants cannot publish; M8 adds
separate immutable publication evidence while retaining DRAFT-only stored versions.
Catalog fields are not tenant operational permission or usage
enforcement. [PLATFORM_PLANS.md](PLATFORM_PLANS.md) records pilot provisioning,
memory-only recovery and the publication approval boundary.

## Plan publication and subscription (Phase 7 M8)

Separate `lame_commercial_` grants confer exactly one of
`platform.plan_publication.propose`, `platform.plan_publication.approve` or
`platform.subscriptions.assign`. Verified principal identity, not token count,
enforces independent approval. Both publication actors explicitly approve Rp0.
Exact version/hash, source deadline and current source/approver grants are checked
under locks and deferred database guards. Lifecycle approvals never authorize offers.

Existing plan read grants inspect publication evidence; M1 directory read grants
inspect tenant subscription metadata. Write-only grants inherit neither read scope;
receipt recovery is limited to the same principal and commercial capability.
Accepted immutable publication/assignment survives later issuer revocation, while
future requests fail closed. One lifetime assignment cannot be replaced by retries,
expiry or a new grant. All enforcement remains OFF. Provisioning, safe response-loss
recovery and supervised pilot limits: [PLATFORM_SUBSCRIPTIONS.md](PLATFORM_SUBSCRIPTIONS.md).

## SaaS invoice and manual payment (Phase 7 M9)

Separate `lame_billing_` credentials confer exactly one of `platform.invoices.read`,
`platform.invoices.issue` or `platform.invoice_payments.record`. Existing platform
and tenant grants inherit none. Writers gain no list/balance reads; only their own
same-person/same-scope receipt recovery. Reads, issuance and payment acceptance
check current expiry/revocation under locks; all accepted effects and audit commit
atomically. Business/invoice locks and database guards prevent concurrent
overpayment; one invoice per assignment and global external-proof uniqueness hold
at PostgreSQL. Conflicts disclose no other tenant's proof or invoice identity.

Payment is a manual assertion that funds were received, not bank verification.
External evidence references must be namespaced and unique; M9 never fetches or
trusts supplied URLs/files. A dishonest operator inventing a different proof cannot
be detected without external reconciliation. No tenant enforcement, bank transfer,
payment gateway or automatic tax is introduced. Private supervised provisioning,
immutable recovery and browser memory limits: [PLATFORM_BILLING.md](PLATFORM_BILLING.md).

## Entitlement preview (Phase 7 M10)

New `platform.entitlements.read` / `lame_entitlement_` grants explicitly authorize
platform SaaS summary observations only: pinned configuration, subscription/trial
intervals, invoice amount/remainder and accepted payment amount/count/latest time.
They confer no directory listing, complete payment proof/history, billing write,
tenant/module/Android permission. Existing grants inherit no preview access.
One repeatable-read transaction validates the grant under lock, binds tenant/source
identities, verifies publication/hash and audits the read before final expiry check.
Query/audit/authorization failure returns no partial report. No operational module
tables or usage counters are consulted. Active/paid facts never authorize access;
enforcement is false and access decision is NOT_EVALUATED. See
[PLATFORM_ENTITLEMENTS.md](PLATFORM_ENTITLEMENTS.md) and [SAAS_ACCEPTANCE.md](SAAS_ACCEPTANCE.md).
