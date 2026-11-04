# Lame V1.1 — visual review

Review branch: `revamp/lame-design-v2`, base `b2ebc9b`. Evidence captured
2026-11-02–03. **VISUAL REJECTED** by the user. Technical evidence below is historical;
V1.2 is documented in [V12_DESIGN_REVIEW.md](V12_DESIGN_REVIEW.md).
No merge/push to main, authentication redesign, backend/schema change, or hosted CI.

Open [comparison.html](../.cache/lame-v11-review/comparison.html) locally.
It separates Petugas, Pemilik/Admin Operasional, and Web Admin Platform;
select 360/393/420dp or 360dp with 160% font for Android. Web captures are
1440/768/390px. Original PNGs and SHA-256 manifest accompany the gallery.
[Technical evidence](../android/V11_VERIFICATION.md) distinguishes rendering,
controlled transport, Room integration and tests reused from prior milestones.

## Reference and deliberate differences

The only visual reference is local `Lame Design v2/`: `Field.tsx`, `Owner.tsx`,
`WeighWorkspace.tsx`, `ui.tsx`, `index.css` and its UX documentation, following
the audit in [UX_REBASELINE](UX_REBASELINE.md). The reference folder is unchanged.
V1.1 extends that rebaseline to all existing owner modules and platform pages.

The owner prototype includes simulated cash, accounting shortcuts and local demo
transactions. Those are not production contracts. The new home summarizes the
complete authorized server snapshot: finalized purchases/sales, supplier payable,
available advance, customer receivable and grams. Totals are checked `Long`
additions; missing/unauthorized/overflow values remain unknown. Zero is displayed
only for a known empty section or a genuine zero. These are neither daily totals
nor cash. No supplier/customer netting, pending balance updates or new authority.

The Overview API does not supply business/actor display names or all catalog names.
The header retains the actual business reference and audit identity; it does not
invent a company, owner greeting or commodity name. Detail navigation still passes
the original IDs through the existing access checks in `OwnerApp`.

The reference has **no platform tenant-directory, approval, SaaS catalog or invoice
desktop specification**. Platform comparison uses its operational rows, forms,
surfaces and sheets as visual language, not its marketing page. `AdminWorkspace.tsx`
is a tenant-role simulation, not platform authority. Owner web remains a separate
product gap; no role or grant is combined with platform operator access.

## VISUAL GAP matrix

P0 = essential flow/data safety or missing domain contract. P1 = layout/content
parity needing review. P2 = polish/native-platform difference. “Implemented” means
code and evidence exist, **not user-approved visual PASS**.

| Screen | Implemented / evidence name | Remaining gap / priority |
| --- | --- | --- |
| Field home | Existing v2 shell, role-simple actions; `home` | P2: final proportions await review |
| Supplier/setup | Locked supplier, separate commodity/grade, long selector; `suppliers`, `setup`, `grade-sheet` | P2: native choices differ from React controls |
| Active weighing | Dominant grams-to-kg input, native keypad, last package, Undo, total, persistent Save, explicit gross/tare error; `weigh-keypad`, `weigh-keyboard`, `undo` | **P0 contract/V3:** no authorized reference price or estimated value feed; labeled unavailable |
| Quick review | Shared sheet, grouped exact totals, fixed confirmation actions; `review` | P2: native sheet motion/drag handle |
| Full audit | Explicit entry from quick review; original correction/finalization flow; `full-audit` | P1: dense audit intentionally remains scrollable |
| History | Actual local state and sync status; `history`, `restart` | P2: native row typography |
| Weighing note | Honest finalized-session explanation; `note-unavailable` | **P0 contract/V3:** no standalone weighing PDF/print endpoint; no fake action |
| Owner home | Snapshot summary, four compact shortcuts, recent activity, attention, notices; `owner-home` | P1: authorized display names absent; cash hero deliberately omitted |
| Transactions | Search by original ID, final/all filter, status/value, original navigation; `transactions` | P1: overview lacks party display names; shows at most 20 matching rows per section and a module link |
| Purchase list/detail | Supplier/ID search, final/all filter, leading total, receipt-style segments; `purchase-detail` | P1: some controlled sources have no names; missing names stay explicit |
| Purchase price/review | Shared sheets, exact price/kg and subtotal, zero/provisional safeguards; `purchase-price-zero`, `purchase-review` | P2: native selection controls; audit still available |
| Supplier balances | Separate payable/advance/net and signed credit; `balances`, `supplier-detail`, `signed-credit` | P1: extreme int64 fixture intentionally tests wrapping rather than realistic nominal lengths |
| Partial payment | Large numeric input, review/pending states, keyboard-safe sheet; `payment-keyboard`, `payment-review`, `payment-pending` | P2: native keyboard and switches |
| Advance/application | Same form/review sheet; preserved operation identity after dismissal; `advance-form`, `advance-review` | P1: advance-source selection remains an explicit list; application path covered by Finance UI regression |
| Customer receivable | Separate customer amount/history, no supplier balance; `customer-receivable` | P2: final spacing review |
| Stock/history | Exact signed weight, commodity/grade rows, movement history; `stock-list`, `stock-detail` | P1: audit IDs remain available; no fake item names |
| Sorting/shrinkage | Shared scrollable form/review sheet; `shrinkage-review` and Inventory UI tests | P1: multi-output sorting form can be long; no new workflow or stock calculation |
| Sales/customer/payment | Existing multi-segment/customer controls inside the shared form shell; `sales`, Sales UI tests | P1: compact catalog selection and dense multi-segment forms remain less polished than the prototype |
| Daily report/closing | Strong totals, separated effects, online-only, read-only closing; `daily`, `daily-offline`, `long-popup` | P1: actual report has more audited fields than the demo; no cash-close claim |
| Transaction PDF | Preview precedes page/zoom/export controls; `note-server-fixture`, page 2 | P1: server A4 layout is unchanged and needs zoom on phones; secure Activity is not screenshot-bypassed |
| Notices/filter | One bounded sheet with fixed heading/close and scrollable body; `notifications`, `popup`, `long-popup` | P2: references attention at observation time, not push notifications |
| Web shell/directory | Existing brand/sidebar/mobile navigation, compact table/detail; `web-tenants*` | P1: desktop composition is an adaptation, not a supplied desktop directory design |
| Web approvals | Same table rhythm, identity/evidence detail and decision form; `web-approvals*` | P2: audit identifiers intentionally retained |
| Web plans | Unified table, inset fields, flat grouped fieldsets, stable detail/form panel; `web-plans*` | P2: long entitlement form scrolls under fixed close controls |
| Web billing | Desktop table, mobile stacked rows, readable detail/payment form; `web-invoices*`, `web-payment-form*` | P2: invoice reference wraps; no fabricated commercial pricing |
| Loading/empty/error/denied | Existing scope-safe states preserved; new error/access screenshots, 74 web tests and Android regressions | P1: gallery is representative, not every state × every route permutation |

## Boundaries and next review

No technical P0 failure remains in the checks recorded. The two P0 **contract**
gaps above remain deliberately unavailable until V3; they are not visual placeholders
that pretend to work. Other P1/P2 differences require review of the actual gallery.
No production readiness, physical-device validation, new HTTP/PostgreSQL acceptance,
or screenshot-based pixel parity is claimed. Preserve the review branch until the
user decides the next visual iteration; do not merge to main or start V2 auth.
