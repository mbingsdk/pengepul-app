# Phase 1A: offline field weighing

Scope is supplier/catalog configuration, weighing sessions/entries, explicit
corrections, and device synchronization only. No financial or inventory effects.

## Persistence and state

Weights are signed 64-bit integer grams, validated nonnegative with tare <= gross.
UI accepts Indonesian decimal kilograms with at most three decimal places; it
never converts through floating point. Totals use checked integer addition.

Catalog records have a discriminant SUPPLIER, COMMODITY, GRADE, or PRESET.
Grades reference a commodity within the same business. This small shared storage
model carries explicit fields/constraints, not an unvalidated JSON entity store.
No commodity, grade, or container name is an enum or installed production seed.
Supplier recency and grade frequency are derived from real local sessions/entries.

Session transitions: DRAFT -> IN_PROGRESS -> REVIEW -> FINALIZED. REVIEW can
resume IN_PROGRESS; draft/in-progress/review can cancel. Empty sessions cannot
finalize. Expected count mismatch is a review warning, not a fabricated package.
Each accepted session mutation increments its revision. Entry sequence numbers
are allocated transactionally and never reused after cancellation.

Original entry weights, category, and applied tare are immutable. A correction
records a full replacement weight/category snapshot or cancellation, reason,
actor, device, capture time, and the session revision. Effective totals use the
latest correction per entry. Corrections to a finalized session preserve its
state, original entries, and finalized timestamp; revision advances for the
auditable correction only. History exposes original and corrected values.

## Synchronization

Each local mutation atomically writes Room data and an outbox record containing
an offline-generated UUID operation ID and immutable payload. Operations are sent
in local order; session commands carry the preceding session revision. A failed
dependency blocks its dependent session, while unrelated sessions can continue.
The server serializes mutations per business, validates scope, references and
revision, then commits data and an idempotency receipt together. Replaying the
same operation returns the stored result; reusing its ID for different content
is a conflict. Different entry IDs may legitimately have equal weights.

Transient network/server errors retry with WorkManager backoff. Validation/stale
revision conflicts stay visible as needing examination, never silently rebased
or overwritten. Pending local data is never replaced by a server download.
Catalog updates and session reads remain business-scoped. Single-device session
ownership is the initial operational default; concurrent changes are detected,
not merged by last-write-wins.

## Provisioning boundary

Phase 1A uses operator-provisioned, revocable device credentials bound to an
existing business/user membership. This is a development/pilot enrollment tool,
not OTP registration, account recovery, or a production identity service.
Tokens are random, hashed on the server, and stored with Android Keystore-backed
encryption on device. Caller-supplied business/user IDs never grant authority.
Initial enrollment requires the local API; all field data entry afterward works
without connectivity. This is distinct from requiring network to start each session.

Detailed endpoints, commands, and verification results are documented alongside
implementation in API_GUIDELINES.md and DEVELOPMENT.md.

## Current limits

- One business/workspace and one owning device per session. No device takeover,
  account recovery, or automatic merge. Server session snapshots can be inspected
  by the operator; Android downloads catalog data and uploads its own sessions.
- Initial enrollment is online. Preserve app data until pending work is sent;
  Android backup/export and restoration onto a replacement phone are not supplied.
- Conflicts retain the local history and outbox and show an examination message.
  Resolution is an operator task; the client never silently rebases an operation.
- Catalog creation is available in the field UI; revision-controlled updates and
  deactivation are supported by repository/API, with no catalog editor screen yet.
- Session limit: 10,000 original entries. Weight input accepts up to three kg
  decimals and checked signed 64-bit totals. Below 0.1 kg or above 200 kg prompts
  an advisory only; those bounds are not validation limits.
- Pending and acknowledged operations remain on the device. Retention, history
  pagination on Android, performance on very large catalogs, and physical outdoor
  testing need later validation. Server mutation locking is per business.
- No new dependency versions were introduced. Admin-web remains the Phase 0 shell.
