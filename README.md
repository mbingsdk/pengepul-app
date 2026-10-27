# Lame

Lame adalah aplikasi operasional Android-first untuk usaha pengumpulan hasil pertanian. Produk dimulai dari kebutuhan pengelolaan sayuran di Enrekang, Sulawesi Selatan, dengan fokus mengganti buku administrasi manual tanpa membuat pekerjaan lapangan menjadi lebih rumit.

## Product principles

1. **Sekali catat, dipakai ke mana-mana.** Data timbang tidak boleh diketik ulang untuk pembelian, stok, utang, laporan, atau nota.
2. **Offline-first.** Penimbangan tetap berjalan ketika jaringan buruk atau tidak tersedia.
3. **Auditability over convenience.** Transaksi final tidak diedit diam-diam. Koreksi harus meninggalkan jejak.
4. **Bahasa bisnis sehari-hari.** UI menggunakan istilah seperti "Belum Dibayar", "Saya Masih Utang", "Timbang", dan "Koreksi", bukan jargon akuntansi.
5. **Boring technology wins.** Pilih teknologi stabil dan terawat; hindari kompleksitas yang belum dibutuhkan.
6. **Field workflow first.** Untuk proses timbang rutin, target UX adalah satu input angka dan satu aksi utama per kemasan.

## Repository layout

```text
android/        Android app for owner/admin/field workers
backend/        Go modular monolith API
admin-web/      Web panel for platform operator
docs/           Product and engineering documentation
infra/          Local/prod infrastructure assets
```

## Start here

AI agents and contributors must read, in order:

1. [AGENTS.md](./AGENTS.md)
2. [docs/PRD.md](./docs/PRD.md)
3. [docs/DOMAIN_MODEL.md](./docs/DOMAIN_MODEL.md)
4. [docs/ARCHITECTURE.md](./docs/ARCHITECTURE.md)
5. [docs/OFFLINE_SYNC.md](./docs/OFFLINE_SYNC.md)
6. [docs/DESIGN.md](./docs/DESIGN.md)
7. [docs/DESIGN_TOKENS.md](./docs/DESIGN_TOKENS.md)
8. [docs/TECH_STACK.md](./docs/TECH_STACK.md)
9. [docs/SECURITY.md](./docs/SECURITY.md)
10. [docs/ROADMAP.md](./docs/ROADMAP.md)

Brand identity and source-asset rules: [docs/BRAND.md](./docs/BRAND.md).

## First vertical slice

The first production slice is:

```text
weighing session
→ categorized weighing entries
→ purchase totals
→ partial payment
→ supplier ledger balance
→ inventory movement
→ offline sync
```

Do not start with dashboards, analytics, or microservices.

## Local development

The foundation includes Go health endpoints, PostgreSQL, Android, admin-web, and
CI. Phase 1A adds offline Android field weighing with auditable corrections and
device synchronization. See [the Phase 1A contract](./docs/PHASE1_WEIGHING.md).

Web Admin now includes [Daftar Usaha](./docs/PLATFORM_TENANT_DIRECTORY.md) (Phase 7 M1),
connected to PostgreSQL through a read-only API with separately provisioned platform
operator access. Tenant credentials do not authorize this directory.

The [Phase 1B.1 M1 foundation](./docs/PHASE1_PURCHASE.md) adds database/domain rules
and shared Go/Kotlin golden tests. Purchase APIs/UI, payments, ledger and inventory
are not part of M1. [M2 now exposes the authorized Go Purchase API](./docs/PURCHASE_API.md)
with supervised pilot enrollment. [M3 adds offline Android purchase persistence
and sync](./docs/PURCHASE_ANDROID.md), including a repository acceptance harness.
[M4 adds Android purchase screens](./docs/PURCHASE_ANDROID.md#m4-purchase-ui),
separate owner/admin enrollment, explicit review/finalization and adjustment history.
[M5 acceptance](./docs/PURCHASE_ACCEPTANCE.md) covers the full UI workflow, failure
recovery, reconciliation and realistic session volumes.
[Phase 1B.2 M1](./docs/SUPPLIER_LEDGER.md) adds the supplier ledger foundation with
default-disabled activation and audited cutover tests.
[Phase 1B.2 M2](./docs/SUPPLIER_FINANCE_API.md) adds supplier finance reads,
explicit payment/advance records and idempotent receipts with separate scoped
grants. Real cutover activation, financial Android UI and inventory remain deferred.
[Phase 1B.2 M3](./docs/SUPPLIER_FINANCE_ANDROID.md) adds separate finance enrollment,
Room persistence, durable outbox/receipt recovery and a disposable Android/API
acceptance harness without financial UI.
[Phase 1B.2 M4](./docs/SUPPLIER_FINANCE_ANDROID.md#m4-native-supplier-finance-ui)
adds native supplier finance screens, durable review/confirmation forms, explicit
payment/kasbon actions and receipt/status history with separate finance access.
[Phase 1B.2 M5 acceptance](./docs/SUPPLIER_FINANCE_ACCEPTANCE.md) consolidates
the existing finance assertions, execution evidence, reconciliation and pilot limits.
[Phase 3 M1](./docs/INVENTORY_FOUNDATION.md) adds immutable inventory movements
and an independently disabled opening cutover, without stock UI or transaction API.
[Phase 3 M2](./docs/INVENTORY_API.md) exposes stock and movement-history reads
through separate `inventory.read` grants, without changing inventory posting rules.
[Phase 3 M3](./docs/INVENTORY_OPERATIONS.md) adds explicitly granted sorting and
shrinkage operations with exact mass balance, immutable receipts and replay protection.
[Phase 3 M4](./docs/INVENTORY_ANDROID.md) adds native Android stock, sorting and
shrinkage screens with Room drafts/outbox, separate grants and receipt recovery.
[Phase 3 M5 acceptance](./docs/INVENTORY_ACCEPTANCE.md) consolidates reused Inventory
M1–M4 evidence, stock reconciliation and remaining pilot limits.
[Phase 4 M1](./docs/SALES_FOUNDATION.md) adds separate customer master data and
audited sales draft/review foundations. [Phase 4 M2](./docs/SALES_POSTING.md) adds
internal atomic finalization, SALE_OUT and separate customer receivables; both
cutovers must be explicitly approved and no public Sales API is exposed.

[Phase 4 M3](./docs/SALES_API.md) adds independently granted Sales/customer reads
and commands, atomic finalization, and explicit customer payments bounded by
outstanding receivables. No cutover or bank-transfer endpoint is provided.

See [docs/DEVELOPMENT.md](./docs/DEVELOPMENT.md) for prerequisites, local setup,
Android builds, migrations, and all verification commands.

```sh
npm ci
npm run setup
npm run db:up
npm run db:migrate
npm run dev:backend
```

Run `npm run dev:web` in another terminal. Use `npm run check` for all builds and
unit checks, and `npm run test:integration` against the local migrated database.
Use `npm run verify:phase0` for a clean npm install, the complete local build/check
suite, source/code-generation checks, and fresh isolated PostgreSQL verification.
Use `npm run verify:phase1-weighing` with a running Android emulator to add Room,
migration, offline persistence, and sync instrumentation tests to that full suite.
