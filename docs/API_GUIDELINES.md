# API Guidelines

The additive M2 purchase routes and exact request payloads are documented in
[PURCHASE_API.md](PURCHASE_API.md). They use separate grant authorization,
operation receipts and error codes; the Phase 1A contracts below are unchanged.

## Implemented Phase 1A endpoints

All `/v1/weighing/` routes require `Authorization: Bearer <device credential>`.
The credential resolves a business, user membership and revocable device; a
caller-supplied business ID must match. There is no public provisioning endpoint.

| Method | Path | Result |
| --- | --- | --- |
| GET | `/v1/weighing/bootstrap` | Authorized `business_id`, `user_id`, `device_id` |
| GET | `/v1/weighing/catalog?after=<uuid>` | Catalog array, maximum 200 rows ordered by UUID |
| GET | `/v1/weighing/sessions?after=<uuid>` | Session array, maximum 100 rows ordered by UUID |
| GET | `/v1/weighing/sessions/{id}` | Session, immutable entries, corrections, effective integer totals |
| POST | `/v1/weighing/operations` | Accepted receipt, or explicit safe error |

Omit `after` for the first page. Continue with the last ID when the page reaches
its limit; an empty array ends pagination. Reads never return device token hashes.

Mutation envelope (UUID placeholders below must be replaced):

```json
{
  "operation_id": "<new UUID, retained for every retry>",
  "business_id": "<authorized business UUID>",
  "device_id": "<authorized device UUID>",
  "entity_id": "<new entity UUID, or existing session/catalog UUID>",
  "session_id": "<session UUID for session mutations>",
  "base_revision": 1,
  "kind": "entry.add",
  "occurred_at": "2026-10-08T02:00:00Z",
  "payload": {
    "sequence_number": 1,
    "commodity_id": "<commodity UUID>",
    "grade_id": "<grade UUID belonging to commodity>",
    "preset_id": null,
    "gross_weight_grams": 51400,
    "tare_weight_grams": 0,
    "net_weight_grams": 51400
  }
}
```

| Kind | Entity / revision | Payload |
| --- | --- | --- |
| `catalog.save` | Catalog ID; 0 for create, current catalog revision for update | `kind` SUPPLIER/COMMODITY/GRADE/PRESET, `name`, `active`, optional `parent_id` (grade's commodity), `code`, `phone`, `address`, `note`, `sort_order`, `tare_weight_grams` |
| `session.create` | New session ID, revision 0; empty `session_id` | `supplier_id`, optional `expected_count`, `notes` |
| `entry.add` | New entry ID; current session revision | Sequence, commodity, grade, optional preset, exact gross/tare/net grams |
| `entry.correct` | New correction ID; current session revision | `entry_id`, full category/preset/weight snapshot, `status` ACTIVE/CANCELED, nonblank `reason` |
| `session.review`, `session.resume`, `session.finalize`, `session.cancel` | Session ID; current session revision | Empty object |

Supply `active: true` when creating active catalog data. Entries capture the
applied tare, which does not change when the preset changes. Session mutations
are restricted to the device that created the session. Requests have a 32 KiB
limit and unknown fields are rejected. The maximum session size is 10,000
original entries; canceled sequence numbers are not reused.

Successful mutations return HTTP 200 with `operation_id`, `entity_id`, `revision`
and `state`. Data and receipt commit in the same PostgreSQL transaction. An
identical replay returns that receipt, including after finalization. Different
content reusing an operation ID, stale revisions, and missing dependencies return
409; invalid input returns 422; absent/revoked authentication 401; wrong scope
403; missing resources 404. Transient failures return a safe 500 response.
Clients retain conflicting operations for examination and do not change their
base revision or overwrite finalized weights automatically.

The command examples later in this document describe the broader product API
direction; only the versioned endpoints in this section are implemented now.

## General

- REST/JSON.
- Server is authoritative for authorization and final invariants.
- Use UUID identifiers.
- All tenant endpoints are business-scoped.
- Mutations that may retry accept an idempotency/operation ID.
- Return machine-readable error codes plus user-safe message where appropriate.

## Avoid unrestricted CRUD for core financial operations

Prefer domain commands:
- `POST /weighing-sessions`
- `POST /weighing-sessions/{id}/entries`
- `POST /weighing-sessions/{id}/finalize`
- `POST /purchases/{id}/payments`
- `POST /purchases/{id}/corrections`
- `POST /sales/{id}/finalize`

Do not expose endpoints that simply update arbitrary finalized columns.

## Idempotency

Mutation request should carry an operation ID/header/body field according to endpoint convention.

Server behavior:
- first accepted operation commits;
- duplicate identical operation returns prior result;
- conflicting reuse of same idempotency key is rejected.

## Money and weight

JSON API should represent persisted integer values explicitly, e.g.:
- `amount_rupiah: 2170200`
- `weight_grams: 51400`

Do not send financial floats.

UI-friendly formatted strings may be returned as derived convenience fields only if clearly non-authoritative.

## Pagination

List endpoints use cursor pagination where large growth is expected.

## Time

Use RFC 3339 timestamps including timezone/offset. Server stores normalized timezone-aware timestamps.

Business-local reporting uses business timezone.

## Errors

Example shape:

```json
{
  "error": {
    "code": "STALE_REVISION",
    "message": "Data berubah dan perlu diperiksa.",
    "details": {}
  }
}
```

Never expose SQL errors or stack traces.

## Versioning

Avoid premature version proliferation. Introduce explicit API versioning before shipping breaking changes to deployed mobile clients, because mobile upgrades are not instantaneous.

Backward compatibility is especially important for offline devices reconnecting after days.
