# AGENTS.md

This file is binding guidance for AI coding agents working in this repository.

## Read before coding

Read `docs/PRD.md`, `docs/DOMAIN_MODEL.md`, `docs/ARCHITECTURE.md`, `docs/OFFLINE_SYNC.md`, `docs/DESIGN.md`, `docs/DESIGN_TOKENS.md`, `docs/TECH_STACK.md`, and `docs/SECURITY.md` before making architectural or user-facing changes.

## Non-negotiable domain rules

- Never use floating point for money. Store Indonesian Rupiah as integer `BIGINT`.
- Never use floating point as the persistence source of truth for weight. Store weight in grams as integer `BIGINT`; format kg only at the UI boundary.
- Every tenant-owned row must be scoped by `business_id`.
- Every offline/sync write must be idempotent. Duplicate delivery must not duplicate purchases, ledger entries, inventory, payments, or notifications.
- Finalized financial/business transactions are immutable. Use adjustment/reversal records instead of destructive edits.
- Financial balances are derived from ledger entries. Do not maintain a mutable `current_debt` column as the source of truth.
- A notification failure must never roll back a valid business transaction.
- Price changes never retroactively mutate finalized transactions.
- A weighing session may contain multiple commodities, grades, and price segments.
- A grade/category is configurable per commodity; never hard-code "besar/sedang/kecil" as universal categories.
- Field operations must remain usable offline.

## UX rules

- Field worker screens must be simpler than owner/admin screens.
- A routine weighing entry should require at most one numeric entry plus one main action after session context is selected.
- Prefer selection over typing.
- Do not expose accounting jargon to field workers.
- Do not require WhatsApp, email, printer, Bluetooth scale, or network availability to complete a weighing transaction.
- Corrections must be easy for users but auditable in data.
- UI must remain usable in bright outdoor conditions and on mid-range Android devices.

## Visual design rules

The visual direction is **Neumorphic Schematic Lite**, as defined in `docs/DESIGN.md`.

Agents must:
- use semantic tokens from `docs/DESIGN_TOKENS.md`;
- prefer light matte surfaces, restrained depth, and clear hierarchy;
- keep neumorphic effects optional and subtle;
- keep critical inputs/actions readable without shadows;
- use one coherent icon system;
- avoid emojis as UI icons;
- avoid raw hex colors in feature components when a semantic token exists;
- avoid arbitrary spacing/radius values when tokens exist;
- avoid decorative gradients on operational screens;
- avoid card-wall dashboards;
- avoid generic AI/SaaS visual clichés;
- preserve numeric prominence for weight, money, and balances.

Do not translate landing-page-specific patterns (hero, testimonials, pricing tiers, large decorative hubs) directly into operational Android screens.

Schematic/hub-and-spoke motifs are mainly for:
- onboarding;
- empty states;
- system summaries;
- platform web;
- marketing surfaces.

## Architecture rules

- Start as a modular monolith.
- REST/JSON is the default API style.
- PostgreSQL is the system of record on the server.
- Room is the Android local source of truth.
- Use a transactional outbox for external side effects.
- Do not add Redis, Kafka, RabbitMQ, Elasticsearch, Kubernetes, GraphQL, or microservices without an ADR documenting the concrete problem they solve.
- Keep domain logic out of Android composables and HTTP handlers.
- Prefer explicit SQL with `pgx` + `sqlc` over an opaque ORM.

## Code quality

- Add tests for monetary calculations, ledger effects, idempotency, sync conflict behavior, and transaction state transitions.
- Database constraints are part of the domain model, not optional validation.
- Prefer small packages with clear ownership.
- Every migration must be reviewable and reversible when practical.
- No secrets in git.
- New dependencies require a clear reason and should be stable, maintained, and minimal.
- Reusable UI primitives should live in the design-system/component layer, not be reimplemented per feature.

## Change discipline

If implementation requires changing a documented domain or design rule, update the relevant document in the same pull request and explicitly call out the change.
