# Decision Log

Use this file for concise accepted product/architecture decisions. Larger decisions may move into dedicated ADR files under `docs/adr/`.

## D-001 — Android-first field product
**Status:** Accepted

Primary operational client is native Android because field work requires reliable offline storage, device integration, Bluetooth/printer potential, and simple focused UX.

## D-002 — Go modular monolith
**Status:** Accepted

Backend starts as one deployable modular monolith. Microservices are deferred until a measured operational/team boundary requires them.

## D-003 — PostgreSQL system of record
**Status:** Accepted

Server financial, inventory, audit, and tenant data use PostgreSQL with explicit SQL.

## D-004 — Integer money and weight
**Status:** Accepted

Persist money as integer Rupiah and weight as integer grams. Floating point is not a source of truth.

## D-005 — Ledger-derived balances
**Status:** Accepted

Supplier/customer balances come from immutable ledger entries, not mutable balance columns.

## D-006 — Append-only inventory movements
**Status:** Accepted

Stock is explainable from movements. Corrections create movements rather than overwriting historical stock.

## D-007 — Finalized transactions are immutable
**Status:** Accepted

Final records use correction/reversal flows with audit history.

## D-008 — Offline-first weighing
**Status:** Accepted

Field weighing writes locally first and synchronizes idempotently.

## D-009 — Communication providers are optional side effects
**Status:** Accepted

WhatsApp/email/SMS/PDF delivery cannot determine transaction success. Use outbox/adapters.

## D-010 — Migration by opening position
**Status:** Accepted

Do not require users to recreate years of paper history. Capture opening balances/inventory at cutover, with optional import for cleaner historical data.

## D-011 — Simplicity over feature density
**Status:** Accepted

Field worker workflows optimize for minimum taps and cognitive load. Owner/admin workflows prioritize exceptions and decisions rather than decorative dashboards.
