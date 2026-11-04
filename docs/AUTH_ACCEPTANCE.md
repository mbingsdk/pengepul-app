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

AUTH-2 and AUTH-3 are not implemented or verified yet. Real delivery configuration, production
HTTPS deployment, proxy/rate-limit policy, account recovery with lost contacts, Android
preservation and real APK flows remain unverified. No existing development/pilot business was
activated, no module grants issued, and no hosted CI run or polling performed.
