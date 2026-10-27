# Web Admin visual refresh — Phase 7 M2.5

Frontend presentation only, based on M1-M2 `93e5317`. The original Lame wordmark,
soft raised directory surface, inset controls, muted red actions and short Indonesian
copy form the desktop layout. Tablet/mobile use a modal navigation drawer; tenant
identity and lifecycle metadata use a scrollable native dialog with Escape, focus
restoration and an inert background. No additional UI dependency.

## Reference and boundaries

Read directly from `mbingsdk/lame-design-v2`:
- [src/index.css](https://github.com/mbingsdk/lame-design-v2/blob/main/src/index.css), blob `414c4875d6d46ba17a46f2d19cb6ec6ac90dc650`.
- [LAME_NEUMORPHIC_UX.md](https://github.com/mbingsdk/lame-design-v2/blob/main/LAME_NEUMORPHIC_UX.md), blob `b97824be2568f17b3488a85be8ecc9797b1d83ab`.

Only visual identity is adopted. Prototype transaction logic, browser storage,
mobile layout and new dependencies are not imported. [Web token aliases](DESIGN_TOKENS.md#web-admin-v2-extension-phase-7-m25)
leave Android/base tokens intact. Controls retain visible boundaries without shadows.

The [directory API](PLATFORM_TENANT_DIRECTORY.md) and [lifecycle policy](PLATFORM_TENANT_LIFECYCLE.md)
are unchanged. Counts describe only the returned page; no global totals, fake metrics,
transition buttons or fabricated statuses. `UNSET` is shown as **Belum ditetapkan**.
Memory-only bearer, no persistent identity cache, conservative expiry, visibility/offline
clearing, server authorization and cursor pagination remain in the existing session layer.
Details are derived from the current ready response and disappear during refresh/error/denial.
A refresh does not reopen a previously selected detail.

## Local verification — 2026-10-27

- Web TypeScript, ESLint, 17 Vitest tests and Vite production build PASS. Existing transport,
  session/expiry, response sanitization and lifecycle assertions remain; table/detail rendering
  assertions now check both surfaces. Contrast tests include the new action/text pairs.
- Real headless Chrome screenshots at **1440×1000**, **768×1024**, **390×844**;
  inspected for layout, overflow, search/filter, adaptive navigation, detail and error.
- Browser used Vite → existing Go API → an isolated Docker Compose PostgreSQL fixture with
  28 explicitly seeded test businesses and an explicitly provisioned/revoked pilot operator.
  Search, status filtering, 25/3-row cursor pagination, previous-page navigation, identity UUID,
  empty results, reload logout and real revocation passed. No development/pilot database used;
  fixture containers/volumes removed; transaction/effect counts stayed zero.
- Controlled HTTP 503 injection checks the error display and recovery, including data/detail
  removal during an open dialog. This error case is transport-controlled, not a server defect.
- Modal scroll, close button, Escape/focus restoration and keyboard traversal passed. Native
  modal traversal may visit browser chrome before returning; background controls stay inert.
  Mobile 160% font-size checks are additional to the requested viewport screenshots.
- Initial lint failure (shared formatter exported beside components) fixed by moving it to
  `tenants/format.ts`. Initial contrast failure fixed using primaryPressed text on primarySoft.
  Browser audit also caught a detail reopening after refresh; presentation selection now clears.

Screenshot artifacts are local/ignored in `.cache/web-admin-v2/`:
`directory-{1440,768,390}.png`, `detail-{1440,768,390}.png`,
`error-{1440,768,390}.png`, `empty-{1440,768,390}.png`,
`navigation-{768,390}.png`, `access-{1440,390}.png`, `denied-390.png`,
`large-text-390.png`, `large-text-detail-390.png`.
The local disposable browser runner is `.cache/web-admin-v2-smoke.mjs`; it uses the
existing ignored Go CLI/API binaries and local Playwright/Chrome installation.
Screenshots contain disposable fixture identities, never credentials.

Run the committed checks with `npm run check:web`. Browser evidence is local Chrome,
not cross-browser/device certification; no hosted CI was run or monitored. No backend,
migration, authorization policy, Android or `.gitignore` change belongs to this milestone.
