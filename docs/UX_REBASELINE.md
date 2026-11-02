# Lame V1 — visual rebaseline

Branch: `revamp/lame-design-v2`, base `13d4672`. Status: implementation verified
locally; **visual acceptance requires user review**.
This is a presentation change, not a replacement for the accepted domain model.

## Reference audit

The sole visual source is the local, unmodified `Lame Design v2/` directory.
All 27 files under `src/` (TS/TSX/CSS), its seven UX/roadmap documents and local agent guidance were
reviewed. The local Vite render excludes the Figma editor helper plugins; it
uses the original React, CSS, assets and demo store. Reference screenshots
contain prototype data and must not be mistaken for server transactions.

| Reference | Existing implementation / difference | V1 treatment |
| --- | --- | --- |
| `Field.tsx`, `ui.tsx`: compact brand bar, primary weighing surface, summary and unified history rows | `FieldApp`, `FieldHome`: functional navigation, form-like hierarchy and repeated actions | Native brand bar, clear weighing entry point, restrained depth, history heading with direct action; no fabricated operator/business identity |
| `WeighWorkspace.tsx`: locked supplier, paired commodity/grade selectors, large weight, keypad, tally and save | `FieldSetup`, `ActiveWeighingScreen`: system-keyboard-led field form | Separate inset selectors, native numeric keypad, prominent editable weight, compact tally/Undo/Review, pinned save; system keyboard remains available |
| Supplier selection and session setup inside reference workspace | Explicit supplier/setup routes with persistent domain context | Keep the explicit routes and fixed supplier; simplify rows and reuse inset selector sheets |
| Review bottom overlay and `WeighNoteScreen.tsx` full-screen note | `FieldReview`: audited corrections, review/finalization, accepted-vs-pending status | Strong total, aligned grade totals; retain full review route and existing confirmation for auditability and large text |
| Reference local history and printable session note | Room-backed `FieldHistory`, separate authenticated document module | Unified real session rows; no fake printable weighing note or disabled placeholder print action |
| `Owner.tsx`, `Reports.tsx`, `FinanceTools.tsx`, `Payments.tsx`, `Manage.tsx` | Owner/purchase/finance/inventory/sales native screens | Audited as follow-up composition references; V1 vertical slice does not rebuild these modules |
| `OperationalFlows`, `CorrectionTools`, `PurchaseVersionReview`, `InventoryMovementView`, `FieldSyncPanel`, `SourceStatusDemo` | Existing transactional workflows and access states | Preserve their production implementations; reference browser-local state is not an API contract |
| `DocumentDesignView`, `WeighNoteScreen`, `printing`, `printWeigh` | Existing immutable transaction PDFs | V3 separates session notes from transaction documents and financial authorization |
| `AccountSettings.tsx`: login/settings/consent prototype | Explicit pilot provisioning and independent module grants | V2 contract below; no role-switch login or demo credentials copied |
| `App.tsx` desktop marketing aside and phone preview | Platform Web Admin directory, approvals, plans, invoices | Adapt visual primitives into a desktop shell; **there is no platform directory reference for pixel parity** |
| `AdminWorkspace.tsx` (not mounted by reference `App`) | Platform operator authorization | Demo tenant roles are not platform permissions; keep all current platform API/grant boundaries |
| `store`, `operations`, `data` | PostgreSQL/Room/ledger | Do not port mutable balances, numeric rounding, sample prices, deleting Undo, role switching, or automatic demo effects |

Reference composition uses a small context area, dominant numeric workspace,
then controls near the hand. It does not imply a dashboard of identical cards.
The Web adaptation groups navigation into Usaha and Layanan SaaS, uses a calm
topbar and scan-friendly table, and separates identity from expandable trial,
subscription and administrative history in the existing scrollable detail panel.
Disclosure contents remain mounted: presentation does not reset grants/forms.

Priority: **P0** is the completed field composition, stable scroll/IME controls
and platform shell, pending visual review. **P1** is approved identity/consent
and recovery policy before V2 authentication. **P2** is the authorized price
source/session-note contract (V3), followed by an actual scale protocol and
physical-device matrix (V4). Owner reference parity beyond the field slice
requires a separate reviewed UI change; it is not silently declared complete.

## Deliberate visual and behavioral differences

- Local CSS uses primary `#bf3d3d`, accent `#eb5757`, matte `#f4f6f8`, restrained
  raised/inset surfaces, 16–20px controls and a roughly 66px weighing display.
  Earlier DESIGN/TOKENS described `#eb5757` actions with dark labels and smaller
  radii. V1 aligns Web brand with the already selected native primary and white
  action labels; keeps contrast tests. Native weighing display uses 60sp and
  tabular numerals; other modules keep their existing type scale.
- Reference's final hero gradient/rings conflict with the explicit V1 request.
  The implementation uses a solid red surface. Operational lists/tables remain
  flat; shadows are optional cues, not input boundaries or status information.
- Reference identity/location, daily metrics and prices come from demo data.
  Production shows only locally available, correctly labeled facts. A session
  remains attached to its supplier even after Undo removes its last effective
  package. Undo appends a correction; originals are retained.
- Reference displays one decimal kg and performs browser number arithmetic.
  Native input retains exact three-decimal gram parsing and domain overflow
  checks. Keypad edits text only; it neither rounds nor creates transactions.
- Reference supplier/setup is inline; native routes preserve validated setup,
  configurable tare, optional expected count, and existing navigation. Review
  remains a full page to accommodate corrections, status and accessibility.
- Reference mobile role toggle and desktop marketing panel are demo controls,
  not production navigation/authentication. Web remains platform-only.

## Missing contracts and next milestones — design only

### V2 authentication

Separate account authentication from tenant membership, device enrollment and
module grants. Proposed identity: immutable account ID, verified normalized
phone (mandatory), optional verified email, credential method, consent revision,
timestamp and channel preferences. Never treat choosing a role as authorization.
OWNER/ADMIN/FIELD_WORKER membership and independent capabilities remain checked
by the server; platform operators stay a separate trust boundary.

Proposed endpoints/contracts, not implemented: create OTP challenge, verify
challenge, password login, session renewal/revocation, and authorized enrollment.
An OTP challenge binds purpose, normalized phone, expiry, attempt budget and
one-time consumption. Responses must not enumerate accounts. Rate limiting,
recovery, abuse controls, password hashing policy and device recovery require a
security review before rollout. Enrollment still requires server authorization;
an authenticated phone alone cannot grant financial access.

Use a provider interface for send/challenge delivery state with correlation IDs;
never log OTP or bearer. WhatsApp can deliver OTP with explicit user consent,
but consent for operational notifications must remain independently recorded
and revocable. Email/password does not remove the mandatory phone requirement.
Unofficial WhatsApp bots risk bans, session loss, privacy exposure and unreliable
delivery; they must not be the sole production login dependency. Decide a
supported provider, alternate recovery channel, consent wording, session expiry
and supervised offline-device recovery before implementation. No provider SDK,
authentication endpoint or new dependency is added by V1.

### V3 indicative prices and notes

Propose an immutable price reference: tenant, commodity/grade, price-version ID,
integer IDR/kg, effective/observed timestamps, provenance and access scope.
Device cache must identify its version and staleness. Weighing may reference an
authorized indicative snapshot; missing price stays unknown, not zero. A later
price update must not rewrite earlier snapshots. The accepted purchase review
still chooses final price segments explicitly with existing integer rounding
and review digest. Indicative weighing input creates no purchase, inventory or
ledger effect and must never be presented as final payable.

Propose a separate weighing-note contract: session ID/version, supplier identity,
original/correction references, effective commodity/grade/tare/gram totals,
local/pending/accepted status, optional indicative snapshots, generation time
and note-format version. A local note must say it is local and not a final bill.
Transaction notes continue to reference immutable accepted purchase/sale/payment
versions through existing document grants. Do not infer price by dividing a
rounded transaction total by weight. New notes must explicitly separate preview,
print and share; offline uses a version-bound local artifact and preserves
revocation/access behavior. Decide numbering, correction notation, mandatory
identity fields, authorized indicative-price source and offline access policy
before adding a session PDF endpoint or UI action.

### V4 scale input

Propose a presentation-facing `WeightInput` port with manual, simulator,
Bluetooth and USB adapters. A reading includes integer grams, unit conversion
result, device/protocol identity, captured timestamp, stability state and raw
source provenance. Connection state (disconnected/connecting/connected/error)
is separate from reading stability (unknown/unstable/stable). Explicit user
confirmation captures a reading; connection or stability alone never saves a
package. Existing tare selection remains auditable; device tare and app tare
must not be applied twice. Reject unsupported units/precision and overflow.

Preserve manual entry when hardware is absent; permission denial/disconnect
must not lose typed values or outbox intents. Record adapter version, stable
reading reference, tare provenance and any manual override in a future approved
domain extension. No protocol/driver is assumed: obtain actual scale model,
transport, framing, unit/stability specification and sample captures first.
Validate the port with a deterministic simulator (fragmented frames, bad data,
reconnect, unit change, unstable samples), then a physical driver matrix. V1
adds neither Bluetooth permissions nor USB drivers nor automatic saving.

## Verification and review

Evidence root: `.cache/lame-v1-redesign/` (local, ignored). Reference renders,
native captures and Web screenshots are distinct; only native captures exercise
Room/outbox. Web smoke uses a disposable PostgreSQL directory and real Go API,
with injected 503 errors only for the error-state check. No real tenant cutover,
financial fixture, phone installation, or hosted CI is needed for V1.

See [V1_VERIFICATION.md](../android/V1_VERIFICATION.md) for executed checks,
screen sizes, remaining disparities and the comparison index. Compile/test
success does not constitute visual acceptance. Review is required before any
merge/push to `main`.
