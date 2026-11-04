# AUTH V1 acceptance

Overall: **IN PROGRESS**, not AUTH V1 PASS. Branch `feature/lame-auth-onboarding`.

## AUTH-1 evidence

- Disposable PostgreSQL: identity integration tests PASS, including bootstrap race/uniqueness,
  session rotation concurrency, expiry/revocation, wrong/single-use/expired OTP, reset,
  rate limiting, origin/CSRF/client isolation, immutable audit, permission revocation and
  migration 000024 down/up preserving an existing business.
- `go test -race -tags=integration -count=1 ./internal/identity`: PASS (7.191s) in the repository's
  pinned Go 1.26.8 Docker image. Native Windows attempt could not start because CGO/compiler
  was unavailable; the Linux run executed the same PostgreSQL tests, not a skipped substitute.
- Existing platformadmin PostgreSQL regression PASS (74.234s). Go unit tests for identity,
  platformadmin and platform packages, vet/build of identity/bootstrap/API PASS.
- Web: 78 tests in 12 files PASS; typecheck/lint and production build PASS.
- Real terminal bootstrap (password not echoed) ? real Chrome/Vite ? Go HTTP/PostgreSQL:
  login, profile phone/email verification, reset, logout and directory PASS at 1440/768/390px.
  This used isolated test delivery, **not** a real WhatsApp/email provider. Cookie HttpOnly/Strict,
  no browser token storage, no overflow or JavaScript errors asserted. HTTPS Secure attribute
  is covered by HTTP integration assertions; the browser fixture itself uses explicit localhost HTTP.
- Initial fixture failures (34-byte test key and expiry timestamp drift) were corrected, then
  affected tests passed. Initial browser helper fetched OTP before the response; it now waits
  for the challenge field, and a fresh full browser scenario passed. These were not hidden PASS runs.

Evidence: `.cache/lame-auth/browser-auth1.json`, `browser-fixture-result.txt`,
`go-integration.txt`, and login/platform/directory/profile screenshots for each width.
Screenshots were inspected locally; no user visual approval is claimed.

## Outstanding

AUTH-3 is not implemented or verified yet. Real delivery configuration, production
HTTPS deployment, proxy/rate-limit policy, account recovery with lost contacts, Android
preservation and real APK flows remain unverified. No existing development/pilot business was
activated, no module grants issued, and no hosted CI run or polling performed.

## AUTH-2 evidence

- `TestOnboardingCreateReplayActivationAndIsolation`: concurrent create returns one exact
  receipt; changed payload/contact duplicate rejected; no membership before proof; tenant cannot
  use platform routes; activation replay produces one membership; immutable receipt/invitation.
- `TestApplicationsApprovalReplayPermissionsAndTenantIsolation`: one application/account,
  own-only results, independent platform permission, concurrent identical approval, immutable
  decision, permission revocation. Both paths assert UNSET and no module devices/financial or
  inventory effects.
- `TestInvitationEmailProofExpiryAndWrongCodes`: five wrong attempts deny the correct code,
  mandatory email/password proof for that method, same account ID for phone/email login,
  original receipt recovery, foreign receipt denial and expired invitation refusal.
- `TestOnboardingHTTPOriginStepUpAndExpiry`: unverified operator, missing/stale step-up denied.
- `TestOnboardingMigrationPreservesIdentity` and AUTH-1 migration regression: 000025 down/up
  preserves identity/session; 000024/25 combined down/up preserves old businesses. PASS.
- Initial Windows targeted integration PASS (11.002s). Linux race run found Go time.Time location
  representation differed after JSON receipt replay. Receipt creation now explicitly normalizes
  server time to UTC. All three affected race tests passed (5.831s), retaining complete receipt
  equality and exact-effect assertions; remaining race tests had passed in the preceding run.
- Web 81 tests/13 files, lint, TypeScript/production build PASS. New command tests preserve ID
  and payload across double tap/lost response and recover without POST; only operation UUID is
  persisted. Vet/build identity/API/bootstrap PASS.
- Real Chrome ? Go HTTP ? PostgreSQL: Web creates business, POST response is dropped *after*
  commit, Web recovers the original receipt; invitation code delivery/activation; HTTP applicant
  submits, Web approves, HTTP membership read matches. PASS at 1440/768/390, no overflow or JS
  errors. Fixture asserts exactly 2 businesses, 2 memberships, 1 activation, 1 application,
  1 decision, 4 operation receipts and 0 module devices. Activation/submission used an HTTP
  client, **not Android/Compose**. No actual WhatsApp/email delivery is claimed.
- Evidence: `.cache/lame-auth/browser-auth2.json`, `auth2-*-{1440,768,390}.png` and browser
  fixture result. Screenshots inspected locally. No physical-device or production readiness claim.

AUTH-2 is verified within this local delivery-fixture boundary. Whole AUTH V1 remains IN PROGRESS.

Existing platformadmin PostgreSQL regression after migration 000025: PASS (86.515s).
