# Technology Stack

## Selection policy

Pengepul APP favors stable, widely used, well-supported technology with predictable maintenance.

Rules:
- prefer stable releases, not alpha/beta/RC for core infrastructure;
- minimize framework count;
- do not chase latest major versions without need;
- use latest patch within the chosen supported major/minor after compatibility checks;
- upgrade deliberately through dependency PRs and CI.

Exact versions should be pinned in build files/lockfiles at implementation time. This document defines the intended families, not a forever-frozen patch number.

## Android

- Kotlin
- Jetpack Compose
- AndroidX Navigation
- AndroidX Lifecycle/ViewModel
- Kotlin Coroutines + Flow
- Room / SQLite
- WorkManager
- DataStore for small preferences
- Retrofit + OkHttp for REST
- Kotlin serialization or Moshi, choose one and standardize
- Hilt only if DI complexity warrants it

### Android principles

- Room is local source of truth for offline-capable workflows.
- Compose state does not own business data.
- WorkManager handles durable sync/retry.
- App must perform well on common mid-range Android devices.
- Avoid unnecessary animation/image libraries.

## Backend

- Go, supported stable release
- modular monolith
- standard `net/http` plus a small mature router where useful
- PostgreSQL
- `pgx`
- `sqlc`
- explicit SQL migrations using a mature migration tool such as goose or golang-migrate
- REST/JSON
- structured logging
- OpenTelemetry-compatible instrumentation

### Backend principles

- no heavyweight ORM;
- explicit transactions;
- SQL constraints enforce invariants where practical;
- transactional outbox;
- background worker can run in same deployment initially;
- external providers behind interfaces/adapters.

## Database

- PostgreSQL on a currently supported stable major version.
- Prefer a mature supported major over a just-released major if operational tooling/provider support lags.
- Money: `BIGINT` Rupiah.
- Weight: `BIGINT` grams.
- Timestamps: timezone-aware server timestamps.
- UUID-compatible IDs.
- Migrations committed to repository.

## Admin web

- React
- TypeScript
- Vite
- TanStack Query
- React Router
- accessible component primitives
- project-owned design tokens/components

The admin web is for the Pengepul APP platform operator, not the primary field workflow.

Avoid duplicating business logic in the frontend.

## Object storage

S3-compatible private object storage for:
- receipt PDFs;
- transaction photos;
- label/document assets if needed.

## PDF generation

Generate canonical business PDFs server-side so output is consistent across devices.

Use HTML-to-PDF or a mature Go PDF approach selected after a small proof-of-concept. The PDF system must:
- render Indonesian currency/weights correctly;
- support black-and-white printing;
- create stable transaction snapshots;
- work independently of WhatsApp/email.

## Notifications

Provider abstraction:
- WhatsApp;
- email;
- push;
- SMS/OTP.

Early MVP may use Android share intent for WhatsApp while server notification abstractions are prepared.

Unofficial WhatsApp integration must not become a hard dependency for transaction completion. Official provider migration must be possible by replacing adapter/provider implementation.

## Infrastructure

Development:
- Docker Compose for PostgreSQL and local supporting services where helpful.

CI:
- GitHub Actions;
- format/lint;
- unit tests;
- migration checks;
- Android build/test;
- backend build/test;
- admin web build/test.

Production preference:
- managed PostgreSQL;
- S3-compatible managed storage;
- simple container/application hosting;
- managed secrets;
- backups.

## Technologies intentionally deferred

Do not add by default:
- Kubernetes
- Kafka
- RabbitMQ
- Redis
- Elasticsearch
- GraphQL
- microservices
- event sourcing framework
- service mesh

PostgreSQL plus Go workers should cover the first product stages.

## Version upgrade policy

- Patch upgrades: regular after CI passes.
- Minor upgrades: review release notes and compatibility.
- Major upgrades: ADR or explicit engineering decision when they affect architecture/data/build tooling.
- Database major upgrades require backup/restore rehearsal.
