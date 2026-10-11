# Offline Sync

The implemented Phase 1A protocol is documented in
[PHASE1_WEIGHING.md](./PHASE1_WEIGHING.md) and
[API_GUIDELINES.md](./API_GUIDELINES.md). It uses an immutable Room outbox,
server receipts, per-aggregate revisions, and explicit conflicts. Sessions are
owned by one provisioned device in this slice; shared-device takeover and
automatic conflict resolution are not implemented.

## Goal

Field weighing must continue safely without internet. The Android local database is the immediate source of truth for field interaction; the server becomes authoritative after accepted synchronization.

Offline support is a product requirement, not an enhancement.

## Core rules

- Create IDs on device.
- Every mutation has a unique `operation_id`.
- Replaying the same operation must be safe.
- UI writes to Room first for supported offline workflows.
- Sync runs separately and never blocks the weighing screen.
- Server validates tenant membership, state transitions, and invariants.
- Final financial/inventory effects must be created exactly once.

## Local record metadata

Offline-capable entities should include enough metadata to sync safely:

- id
- business_id
- local revision/version
- sync_state
- created_at / updated_at
- created_by
- device_id where relevant

Suggested sync states:
- LOCAL_ONLY
- PENDING
- SYNCING
- SYNCED
- FAILED
- CONFLICT

## Mutation envelope

Conceptually:

```json
{
  "operation_id": "uuid",
  "device_id": "uuid",
  "business_id": "uuid",
  "entity_id": "uuid",
  "base_revision": 3,
  "occurred_at": "...",
  "payload": {}
}
```

Do not rely on timestamps alone for conflict detection.

## Idempotency

Server stores processed operation IDs or equivalent unique constraints.

Duplicate requests caused by:
- double tap;
- WorkManager retry;
- connection loss after server commit;
- app restart;
must return the already accepted result and must not re-apply domain effects.

Critical unique/idempotent boundaries:
- finalizing purchase;
- ledger entry creation;
- payment application;
- inventory movement creation;
- sale finalization;
- correction application;
- notification outbox creation.

## Ordering

Do not assume network delivery order equals user action order.

Operations that require predecessor state must declare/reference it and server must reject or defer invalid ordering.

Example:
- session must exist before entry can attach;
- purchase finalization must reference accepted session data.

## Conflicts

Use domain-specific conflict handling, not generic last-write-wins.

### Safe last-write examples
Potentially non-financial draft metadata such as optional notes may use controlled last-write behavior.

### Never last-write-wins
- finalized weight corrections;
- final prices;
- payments;
- ledger;
- inventory movements;
- finalized purchase/sale state.

These require explicit adjustment/correction flows.

## Weighing sync strategy

During active session:
1. save entry to Room;
2. mark pending;
3. UI immediately proceeds to next entry;
4. WorkManager syncs when possible;
5. server accepts idempotently;
6. local state updates to SYNCED.

Finalization:
- allowed offline if required domain data is available locally;
- local UI clearly indicates pending server sync;
- server finalization command is idempotent;
- if server finds a true conflict, transaction becomes "Perlu diperiksa", never silently rewritten.

## Retry strategy

- exponential backoff;
- network constraint for upload work;
- bounded attempts per run but durable future retry;
- distinguish transient errors from validation/business conflicts.

Do not retry permanent validation failures forever.

## Deletion

Avoid hard deletion for synced business records.

Draft-only local artifacts may be removed before sync when they have never produced domain effects. Synced/final records use canceled/corrected states.

## Attachments

Photos/receipts upload independently from the core transaction where possible.

A failed image upload must not invalidate a valid weight/purchase. Store attachment status and retry.

## User-facing states

Preferred:
- "Data sudah aman di HP."
- "3 data belum terkirim."
- "Semua data sudah tersinkron."
- "1 transaksi perlu diperiksa."

Avoid:
- HTTP status codes;
- API timeout;
- serialization error;
- database error.

## Testing requirements

M3 purchase persistence and synchronization are implemented in the separate
[purchase Android data layer](PURCHASE_ANDROID.md). Its immutable operation
envelopes, exact weighing dependency receipts, complete-source import and local
versus accepted finalization states do not change Phase 1A queues or credentials.

Must cover:
- app killed after local save before sync;
- duplicate delivery;
- network loss after server commit before response;
- two devices editing related draft data;
- stale revision;
- correction after finalization;
- large queue;
- clock differences;
- server rejects one item among many;
- attachment failure independent of transaction sync.
