# API Guidelines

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
