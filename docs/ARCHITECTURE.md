# Architecture

## High-level architecture

```text
Android App
  ├─ Room local database
  ├─ sync queue
  └─ WorkManager
        │
        │ REST/JSON
        ▼
Go Modular Monolith
  ├─ auth
  ├─ business/membership
  ├─ catalog/pricing
  ├─ weighing/purchase
  ├─ ledger/payment
  ├─ inventory
  ├─ sales
  ├─ documents
  ├─ notifications
  ├─ billing
  └─ audit/sync
        │
        ├─ PostgreSQL
        ├─ S3-compatible object storage
        └─ transactional outbox
              ├─ WhatsApp provider
              ├─ Email provider
              └─ OTP/SMS provider

Admin Web
        │
        └─ same Go API, platform-admin endpoints
```

## Architectural style

Use a **modular monolith**. One deployable backend is preferred until real scale or organizational boundaries justify extraction.

Modules own domain behavior and database access patterns but may share a PostgreSQL database initially.

## Layers

Backend modules should generally separate:
- transport/HTTP;
- application/use-case;
- domain;
- persistence;
- external adapters.

Do not place business rules directly in HTTP handlers.

Android should separate:
- Compose UI;
- ViewModel/state;
- repositories/use cases;
- Room/local data;
- network/sync adapters.

## Multi-tenancy

Business/workspace is the tenant boundary.

Every tenant-owned entity must carry `business_id`. Queries and writes must scope by business membership. Never trust client-provided role/tenant claims without server authorization.

Platform-admin data is separate in authorization semantics from tenant owner/admin.

## Transaction boundaries

Operations such as finalizing a purchase should commit atomically:
- purchase header/items;
- relevant price snapshots;
- ledger effects;
- inventory movements;
- audit event;
- outbox records.

External network calls are never made inside the database transaction.

## IDs

Use UUID/UUIDv7-style identifiers where practical for client-created offline entities. IDs must be creatable offline without server coordination.

Each mutation also carries an `operation_id`/idempotency key independent from entity IDs.

## Outbox

External effects are written to `notification_outbox` in the same DB transaction as the business event. Background workers deliver and retry.

Potential channels:
- in-app/push;
- WhatsApp;
- email;
- SMS/OTP.

## Files

PDF receipts and photos live in object storage. Database stores metadata, checksum, relation, and object key.

Never use object storage as the source of truth for financial data.

## API

REST/JSON first. Version public/mobile API paths when breaking compatibility becomes necessary.

Prefer task-oriented mutation endpoints where business rules matter, e.g.:
- finalize session;
- apply payment;
- create correction;
rather than exposing unrestricted CRUD on financial tables.

## Observability

- structured JSON logs;
- request/correlation ID;
- operation/idempotency ID;
- tenant ID in logs where safe;
- OpenTelemetry-ready traces/metrics;
- no secrets or OTP codes in logs.

## Deferred infrastructure

Do not introduce Redis, Kafka, RabbitMQ, Elasticsearch, Kubernetes, or microservices by default. Add only through an ADR with a measured need.
