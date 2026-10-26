# Android transaction PDFs — Phase 6 M3

Android consumes the read-only [M2 PDF API](DOCUMENT_PDF.md). [M4](DOCUMENT_DELIVERY_PRINT.md)
adds system printing and action-specific handoff messages over this path. It never renders a
transaction into a PDF locally. Room remains version 8; there are no new database
tables, dependencies, financial operations or cutover paths.

## Sources and authorization

| Entry point | Source identity | Independent credential |
| --- | --- | --- |
| Accepted purchase version in local/remote history | Purchase ID and that explicit commercial version ID | Purchase Keystore grant |
| Final sale detail with matching FINALIZED receipt | Sale source ID | Sales Keystore, `sales.read` |
| Supplier payment history | PAYMENT effect's source ID, never its operation ID | Finance Keystore, `finance.read` |
| Customer payment history | PAYMENT effect's source ID, never its operation ID | Sales Keystore, `receivable.read` |

`DocumentButton` checks the module's OWNER/ADMIN enrollment, actor, business,
expiry and read scope. It does not combine Owner Overview credentials. A pending
local version, draft, review or unaccepted operation has no final-document entry
point. Original and adjusted purchase versions have separate buttons. Missing
source information must be loaded through the originating module; no ID is
invented. The server remains authoritative even when local metadata permits a GET.

`DocumentAccess` watches the relevant Room enrollment. Loss/change of grant,
actor, tenant or expiry cancels work and clears the preview. 401/403 block the
matching enrollment without overwriting a newer enrollment. 404 asks the user to
load source detail; 409 offers an explicit retry of the same source/version; 422
reports a document/source limit. No error exposes bearer or server response text.

## Download and native preview

`DocumentRepository` owns a dedicated `HttpDocumentTransport`: GET only, no HTTP
cache, redirects, authenticator or automatic retry; 20-second call timeout.
Responses require `application/pdf`, `Cache-Control: no-store`, and one 64-hex
`X-Lame-Document-SHA256` header. The digest identifies canonical source content,
**not PDF bytes or a digital signature**.

Streaming enforces 8 MiB even for chunked bodies, checks declared length when
available and rejects truncated/invalid envelopes. Native `PdfRenderer` then
validates 1–50 pages with bounded dimensions before a private `.part` file is
renamed atomically. Cancellation and errors remove partial/completed downloads.
An existing file is never an offline download fallback.

The non-exported `DocumentActivity` presents a full-screen Compose preview using
Lame tokens, insets and a scrollable layout. Rendering runs on IO; each descriptor,
renderer and page is closed in its call. Only the displayed bitmap is held in
screen state, bounded to 2 million pixels (8 MB), with 1–4× zoom. Replaced bitmaps
are released from state for Android collection rather than recycled while Compose
may still draw them. Weight/money are not recalculated by this module.

Page index is saved through `SavedStateHandle`; source/actor/business/version
travel as validated Activity extras, never bearer or file paths. Backgrounding
clears preview files/state; resuming obtains a fresh authorized PDF. Recreation
retains source context and reacquires content. A separate Activity preserves the
originating module's existing navigation state on ordinary Back. `FLAG_SECURE`
prevents preview screenshots/recents capture; it does not protect exported copies.

## Save, share, retention

- **Simpan PDF:** `ACTION_CREATE_DOCUMENT`, `CATEGORY_OPENABLE`, PDF MIME and a
  deterministic filename from validated kind/source/version. After the user's
  selection, a fresh authorized GET precedes writing via the content resolver.
  Access is checked during copying; failed writes request best-effort deletion.
- **Bagikan PDF:** Android Sharesheet wrapping `ACTION_SEND`; **Buka dengan
  aplikasi PDF:** `ACTION_VIEW`, with a safe message if no reader is installed.
  Each action downloads again and rechecks access before handing off.
- Both external intents use `content://`, ClipData and temporary **read-only**
  permission. The non-exported FileProvider exposes only `cache/document-shares/`,
  never the whole cache, private preview files or permit metadata.
- Every provider open checks the source grant binding and a strict 15-minute URI
  lifetime, including after process restart. Grant change/revocation/expiry denies
  subsequent opens. WorkManager and foreground cleanup remove expired/revoked
  shares and abandoned previews. Cleanup is best effort under OS scheduling and
  force-stop; files may remain privately on disk longer than 15 minutes, but the
  URI cannot open after expiry. A live share is not removed merely on preview Back.

After export, Lame **cannot revoke an external copy or bytes already read through
an open descriptor**. External storage providers may retain partial output if
deletion fails. These boundaries are stated in the UI. A nota is not confirmation
of a bank transfer, settlement of all debts, or an official legal invoice.

## Verification and reproduction

| Evidence | Boundary/assertions |
| --- | --- |
| [DocumentProtocolTest](../android/app/src/test/java/id/lame/app/documents/DocumentProtocolTest.kt) | Four exact requests, explicit purchase version, distinct payment source/operation identity, independent read scope/module/actor/tenant, overflow-safe expiry; MIME/digest/no-store, redirect denial, error codes, truncated and over-limit streams, exactly 8 MiB chunked |
| [DocumentDeviceTest](../android/app/src/androidTest/java/id/lame/app/documents/DocumentDeviceTest.kt) | Controlled transport + real Room/native PDF: four kinds, three-page parsing/rendering, memory bound, atomic visibility, cleanup, grant race/denial, invalid PDF; actual FileProvider read-only path, expiry/revocation and intent contracts |
| [DocumentUiTest](../android/app/src/androidTest/java/id/lame/app/documents/DocumentUiTest.kt) | Compose + controlled transport at 360dp/font 160%, paging/zoom, fresh export per action, loading and grant change; restored ViewModel page; actual Activity recreation and return to origin; actual system SAF picker, byte-for-byte save and irreversibility of exported copy |
| [DocumentSmokeTest](../android/app/src/androidTest/java/id/lame/app/documents/DocumentSmokeTest.kt), [Go fixture](../backend/internal/salesapi/android_document_test.go) | Real Android repository/Keystore/native renderer → Go HTTP → disposable PostgreSQL, SALE_FINAL fetched twice with identical bytes/digest, no persisted read effects |
| Existing `SalesUiTest.partialPaymentKeyboardLargeFontDoubleTapAndLostResponse` | Adjacent payment/navigation regression; existing financial assertions retained |

The real HTTP smoke uses repository stages, **not Compose clicks end-to-end**.
Other document kinds use controlled transport on Android plus the existing M2
real-HTTP/PostgreSQL evidence. External intent flags/provider access are tested;
delivery into a third-party reader or share recipient is not certified. Saved-page
restoration is a fresh ViewModel test; Activity recreation/back uses a denied grant
and verifies source context. These do not claim an OS process-kill end-to-end test.

Local verification on 2026-10-26 passed four JVM protocol tests, seven PDF device
tests (three native/provider plus four UI/SAF/lifecycle tests), the one existing
Sales navigation regression, and one real HTTP/PostgreSQL smoke. Debug/release
builds, test APK and lint passed; lint reports no issues. These are cumulative
targeted results, not a claim of one complete device-suite run. Initial test
failures exposed a fake grant racing the startup recovery worker, a LazyColumn
scroll helper used on Column, a system-UI dialog covering SAF, and Activity test
launch/lifecycle timing. The fixture and test synchronization were corrected;
affected tests alone were rerun. Assertions and production authorization were
retained. The lint KTX bitmap-construction finding was fixed without suppression.
The smoke used the host Node 24.22.0 for orchestration (package tooling still
declares Node 22); no dependency or runtime policy was changed.

Build with the repository's Gradle/JDK setup: `:app:testDebugUnitTest --tests
'id.lame.app.documents.*' :app:assembleDebug :app:assembleDebugAndroidTest
:app:assembleRelease :app:lintDebug`. Run `DocumentDeviceTest`, `DocumentUiTest` and
the single Sales regression through the instrumentation runner on a disposable
emulator. For the real smoke, use the already-built APKs:

```powershell
$env:ANDROID_SERIAL = 'emulator-5556' # choose your disposable emulator
$env:ANDROID_HOME = Join-Path $PWD '.tools/android-sdk' # or your installed SDK
node scripts/verify-purchase-android.mjs --documents
```

The harness creates/removes its own PostgreSQL Compose project; only its fixture
activates financial/inventory state. It does not build again, run the M1–M2 backend
suite, or touch development/pilot cutover. The smoke test is explicitly skipped
without its harness argument so an ordinary device run cannot claim real HTTP.

## Pilot boundaries

No offline document library, permanent issuance/storage, WhatsApp/email provider,
notification outbox, direct Bluetooth printing, QR verification, signature or invoice numbering.
No domain, ledger, stock, payment, PostgreSQL migration or Room schema changes.
API 35 emulator evidence does not certify physical devices/OEM readers, minimum-API
hardware, production load or external-copy security. Hosted CI remains **unverified
because of the free limit**; no dispatch, retry, polling or waiting is performed.

Native mechanisms follow [PdfRenderer](https://developer.android.com/reference/android/graphics/pdf/PdfRenderer),
[secure file sharing](https://developer.android.com/training/secure-file-sharing),
and [Storage Access Framework](https://developer.android.com/training/data-storage/shared/documents-files).
