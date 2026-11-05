# AUTH V1 acceptance

Overall: **local AUTH-1/2/3 implementation verified; real delivery/deployment BLOCKED**.
This is not an unrestricted production AUTH V1 PASS. Branch `feature/lame-auth-onboarding`.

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

Real WhatsApp/email delivery, production HTTPS deployment, trusted proxy/rate-limit policy,
and supervised account/device recovery with lost contacts/Keystore remain unverified or blocked.
No existing development/pilot business was activated. AUTH-3 issued only explicit disposable
fixture devices, independently from login; no hosted CI was run or polled.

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

AUTH-2 is verified within this local delivery-fixture boundary.

Existing platformadmin PostgreSQL regression after migration 000025: PASS (86.515s).

## AUTH-3 evidence (2026-11-05)

| Boundary | Evidence and result |
| --- | --- |
| Native identity and own memberships | `AuthHttpAcceptanceTest.nativeInviteEmailAndApplicationToBrowserApproval`: production `AuthApp`, ViewModel, repository and Keystore on emulator-5580, real Go HTTP/PostgreSQL. Web creates invitation; APK phone proof activates OWNER; verified email/password logs into the **same account ID**. PASS. |
| Native application to Web approval | Same native test submits through Compose, Web reviews/approves, APK refreshes the real membership. The fixture drops the POST response **after commit**; transport replays the original operation and receives its original receipt. PASS. This is real Compose-to-API evidence, not a repository-only claim. |
| Exact effects | `TestAuthAndroidBrowserHarness` final PASS (35.227s): 2 businesses, 2 memberships, 1 invitation activation, 1 application, 1 decision, 3 onboarding receipts (one each CREATE_TENANT/APPLY/DECIDE), 1 explicit FIELD enrollment/device; zero supplier financial, inventory and customer receivable effects. No cutover. |
| No login super-grant | Native membership tap first returns MODULE_ACCESS_REQUIRED and no Room workspace. A test-only operator control then calls the real privileged provisioner; subsequent tap verifies the field bootstrap, stores the original credential and Room workspace. Repeating preserves both. No bearer is pasted in the UI. |
| Independent scopes, tenant and role | `TestEnrollmentIndependentRecoveryIsolationAndRevocation`: five separately issued modules; wrong proof/tenant refused or empty; financial modules cannot authenticate as Field; every non-FIELD enrollment cannot write weighing; duplicate provisioning rolls back the extra device. Revoked finance is not recovered, account disable revokes mapped devices. PASS. |
| Expiry, audit and migration | `TestEnrollmentFieldRoleExpiryAndMigration`: FIELD_WORKER finance denial, real server-clock expiry, original Field receipt replay before expiry and refusal afterward; 000026 down/up revokes mapped devices without losing account/session. Immutable enrollment/proof rows and truncate rejection covered. Combined 000024–26 migration test preserves old business. PASS. |
| Concurrency and exact identity | Concurrent DeviceAccess returns identical IDs/tokens; Go race enrollment tests PASS (5.909s). Android `AuthRepositoryTest` proves stable proof across repository restart, foreign grant/actor denial, original application receipt recovery on concurrent retry, revoked-session refusal and logout preserving intent. Five tests PASS. |
| Old local data and navigation | 44 instrumentation tests PASS (32.584s): AuthUiTest, OwnerUiTest, WeighingPersistenceTest, PurchasePersistenceTest, FinancePersistenceTest, InventoryPersistenceTest, SalesPersistenceTest, OwnerPersistenceTest. Includes old schema migration/preservation, outbox/recovery and the new account-bound Owner navigation test. No Room schema change or old UID clearing. |
| Build and JVM | Managed Gradle debug/release assembly, all **52 JVM tests** (zero failures/errors/skips), lintDebug and instrumentation assembly PASS (118.269s). Release build is not a production deployment/signing claim. |
| Go regression | `go test -tags=integration -count=1 ./internal/identity ./internal/weighing`: PASS (43.165s/1.733s), disposable PostgreSQL. Identity/Weighing unit tests, vet, API/bootstrap/device-provision command builds PASS. Native JSON Content-Type regression includes invalid media/charset/unknown-field/trailing-body rejection. |
| Web regression | 81 tests/13 files, lint, typecheck and production build PASS. Reuse AUTH-1/2 real-browser 1440/768/390 evidence; AUTH-3 additionally runs real desktop Web create/approval paired with APK. No hosted CI. |
| Android responsive/IME | `AuthVisualTest.responsiveAuthStatesAndKeyboard` PASS separately at 360/393/420dp, font 160%. Controlled Compose home, phone input, registration scroll, Back-button navigation and UNKNOWN states; visible keyboard occupies more than 150dp and Send stays above it. Actual key rows and reachable controls inspected in all three keyboard screenshots. This is presentation evidence, separate from the real HTTP test. |
| Delivery adapters | `TestOfficialDeliveryConfigurationAndSanitization`: official Meta endpoint/template/destination, no implicit provider and sanitized upstream error; no real message was sent. SMTP requires authenticated STARTTLS but live SMTP is **unverified**. Both real delivery channels remain BLOCKED until configured and tested. |

Native E2E used fresh test UIDs `id.lame.app.auth.debug` and `id.lame.app.auth4.debug`; the
first successful native run exposed an incorrect final fixture count, so its workspace was
preserved and the corrected run used a new UID. No physical phone, pilot enrollment, historical
transactions or development database was used. Repository-instance restart/concurrent recovery
is tested; no new claim of process-force-stop during a live auth HTTP request is made.

### Failures and limits retained in the record

- Initial Gradle execution was blocked by the old cache ACL. The user explicitly authorized
  writing the existing cache; it was not relocated. Managed builds then passed.
- One controlled Compose test initially selected both label and editable input; the selector
  now requires `hasSetTextAction`, and all three AuthUiTest cases passed.
- Windows rejected loopback port 8080. Only the isolated fixture/APK test port changed to 18087.
- The real APK exposed an API defect: JSON with `charset=utf-8` was rejected. A focused Go test
  first reproduced it, then passed after MIME parsing was corrected. Invalid JSON constraints
  remain intact. Fresh real APK/Web acceptance then passed.
- The first successful APK flow failed final SQL reconciliation because its harness expected
  the AUTH-2 count of four receipts (including resend). This scenario has no resend. The final
  fixture asserts **three total and one per actual operation kind**, and all tables reconcile.
- Initial keyboard screenshots did not prove visible IME. The visual test was strengthened to
  require visible window IME insets larger than 150dp, completed render frames and the send button above
  its top. Fixture repairs use the stable accessibility label rather than a disappearing input
  placeholder. One test-only Kotlin chaining error was corrected and recompiled. These tests
  are separate from real HTTP acceptance. Test-only ADJUST_RESIZE uses a deprecated constant;
  this is a compile warning, not a disabled lint rule or failed production build.
- The emulator initially reported a visible IME with zero height; restarting Gboard produced
  only its navigation strip, which was also insufficient evidence. The stricter 150dp check
  rejects that false positive. A cold boot without data wipe restored actual key rows. The final
  three profile runs passed with screenshots inspected; earlier loose runs are superseded.
  Display size, density, font scale and hardware-keyboard settings were restored afterward.

Evidence lives under `.cache/lame-auth/`: `auth3-native-result.json`,
`auth3-instrumentation.txt`, `auth3-native-postgres.txt`, `native/files/auth-*.png`,
`auth3-web-*.png`, `visual/files/auth-*-font160-*.png`, and `visual-{360,393,420}.txt`.
Only sanitized screenshots/status traces are evidence; owner-only fixture secrets are outside
that evidence directory and must never be published. Screenshots are inspected locally; no
user visual approval or physical-device PASS is claimed.

Production limits: module grants stay independent from account sessions; logout/reset does not
revoke existing offline grants. Account disable revokes only mapped new devices. Lost proof,
expired grants, cross-device queue adoption and grant renewal remain supervised/blocked rather
than automatic. Release API host is still intentionally unconfigured. Real providers, HTTPS,
proxy policy, physical devices and production load need deployment-specific verification.

### Managed Gradle verification record

All commands used `gradle-run.py` around the repository wrapper; no raw Gradle log was read.
The existing cache remained in place after explicit user authorization. Questions and bounded
answers for workflow `6e8802cdc5ab4dda97c081ab42258217`:

| Verification question | Bounded answer |
| --- | --- |
| “Does native account authentication compile with the approved existing cache?” | compileDebugKotlin PASS, 71.129s. |
| “Do auth repository recovery tests pass and does the isolated Compose test APK compile?” | Four initial auth JVM tests and debug/test APK assembly PASS, 50.89s. |
| “Does the independent account enrollment adapter compile and do auth recovery tests pass?” | Targeted auth JVM/debug/test APK tasks PASS, 19.144s. |
| “Does the native real-HTTP auth acceptance APK compile?” | Instrumentation APK PASS, 52.081s. |
| “Do the isolated native auth APKs build using the available test port 18087?” | Debug/test APK PASS, 21.682s. |
| “Do account-bound navigation and sanitized native acceptance diagnostics compile?” | Debug/test APK PASS, 23.194s. |
| “Do final AUTH-3 debug/release APKs, JVM regression, lint and instrumentation compilation pass?” | All requested tasks PASS, 118.269s; 52 JVM tests, zero failures/errors/skips. |
| “Does the strengthened visible-keyboard acceptance test compile?” | PASS, 4.176s; test-only ADJUST_RESIZE deprecation warning. |
| “Does the corrected keyboard focus-order test compile?” | Initially FAIL: text replacement returns Unit, so a chained click had no valid receiver. Source inspected, calls separated; targeted rebuild PASS, 10.311s. |
| “Does the keyboard test compile with a stable input accessibility selector?” | PASS, 5.453s; same test-only deprecation warning. |
| “Does the rendered-frame keyboard evidence test compile?” | PASS, 5.632s; same test-only deprecation warning. |
| “Does the keyboard test compile while rejecting an IME navigation-strip-only false positive?” | PASS, 6.256s; same test-only deprecation warning. |

Incremental recompilation after these results was confined to the changed instrumentation test;
the passing production build/JVM/lint and unrelated regression suites were not repeated.
The managed workflow was finished after verification; finish removed only wrapper-owned logs.
