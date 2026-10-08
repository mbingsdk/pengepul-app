# Security Baseline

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
