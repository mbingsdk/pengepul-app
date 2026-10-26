# Android printing and communication boundaries — Phase 6 M4

M4 adds user-initiated Android printing to [M3 document preview](DOCUMENT_ANDROID.md).
It reuses the [M2 PDF GET](DOCUMENT_PDF.md), independent module credentials and
accepted source identities. No backend, transaction, Room, schema, cutover,
dependency, document issuance or durable delivery-status changes are introduced.

## Print flow and authorization

`Cetak PDF` is available with the other actions only after an authorized preview.
It uses the same four kinds and explicit accepted purchase version as M3. Draft,
pending/UNKNOWN/conflicted records do not acquire a document entry point. The
server remains authoritative if a local record is stale.

1. `DocumentViewModel.export(PRINT)` obtains a fresh authorized PDF using
   `DocumentRepository`, with M3 MIME/digest/no-store/native PDF/8 MiB validation.
2. `prepareDocumentPrint` checks the grant again and reads native page count. The
   adapter retains only validated source identity, grant binding, canonical digest
   and page count. The preparatory file is deleted by the existing export owner.
3. `PrintManager.print` opens Android's system print dialog with a safe name from
   kind/source/version and A4 portrait attributes. `PrintDocumentInfo` declares
   document content and the actual 1–50 page count. Android's adapter contract
   accepts PDF; no PDF is reconstructed or recalculated on the device.
4. **Every `onWrite`, including system preview/repeated writes, downloads again.**
   Local grant checks precede GET; the server authorizes the read. The adapter
   verifies the same grant binding, canonical digest and page count before copying
   the original bytes. A long dialog pause cannot enable offline reuse. Network
   failure or changed authorization fails the write; no old preview fallback.
5. Copy runs on IO with a 32 KiB buffer and the same 8 MiB bound, with cancellation
   and access checks between chunks and after copying. A write has a 30-second
   overall deadline in addition to the transport's 20-second HTTP timeout.

Print metadata contains no bearer, credential metadata or private path. Internal
grant binding never enters `PrintDocumentInfo`, job names or the spooler. Digest
remains canonical source SHA-256, not PDF-byte SHA-256 or a signature.

## PageRange, attributes and lifecycle

M4 supports **all pages only**: `ALL_PAGES` or the exact `0..pageCount-1` range.
Empty, partial or multiple ranges fail with an explicit instruction to select all
pages, before GET/copy. They never silently produce the full document instead of
the requested subset. A4 portrait is required; another paper size fails layout.
There is no on-device reflow, page extraction, second PDF or thermal layout.

The adapter's coroutine lifetime starts from framework callbacks and ends at
`onFinish`. Activity destruction also finishes its adapters; cancellation never
automatically restarts a print. A signal cancels the current task and closes its
destination descriptor. Write-owned source files are removed in `finally` after
IO exits, not prematurely by Activity cleanup. No source file is kept while the
dialog is idle. M3 private-file cleanup covers abandoned files after process death.

Known revocation, expiry or actor/tenant/grant changes fail closed. Local access is
watched while the adapter is active. The framework receives one success, failed or
cancelled callback per request; failed/partial writes are not announced as complete.
Unavailable print infrastructure produces a safe message. Android owns printer
discovery/service selection; Lame does not query hidden service APIs or infer that
an installed service means a physical printer is reachable. The UI explains how to
select/enable a service; system Save as PDF may still be available without a printer.

Once bytes have reached the spooler, a print service or an external printer, Lame
cannot retract them or certify deletion. Cancelling the adapter prevents further
app writes, but cannot guarantee withdrawal of bytes already handed off. Printer
unavailability, cancelling the dialog and spool errors never change transactions.

## Handoff is not delivery

| Action | What Lame can truthfully report |
| --- | --- |
| Save | “Penyimpanan selesai” only after the authorized copy closes successfully |
| Share/Open | “PDF diserahkan ke aplikasi pilihan”; no recipient-delivery claim |
| Print | “Permintaan cetak diteruskan ke sistem Android”; physical output unconfirmed |

Opening Sharesheet is not proof the user chose a recipient. `onFinish` is resource
cleanup, not proof that paper printed. The UI's temporary printing flag prevents
duplicate handoff while the adapter is active; it is not a durable print receipt.
No action claims bank-transfer success, debt settlement, recipient acceptance,
legal invoice issuance or document signing. External copies cannot be revoked.

## Evidence boundaries

M1–M3 evidence is reused for accepted sources, independent scopes, redirect/MIME/
digest/stream limits, FileProvider and real Android–Go/PostgreSQL read-only smoke.
Backend production and the GET contract are unchanged; PostgreSQL is not rerun.

New targeted evidence:

- `DocumentPrintStreamTest`: exact 8 MiB byte copy, over-limit rejection, stream
  cancellation, spool exception and truthful handoff messages; M3 MockWebServer
  protocol tests exercise the shared GET path.
- `DocumentPrintDeviceTest`: all four kinds with exact source/version, fresh GET
  for each write and byte-for-byte original PDF, page count/A4, subset rejection,
  real read-only descriptor failure/closure, cancellation cleanup, server rejection,
  tenant/actor/role/scope/expiry denial and 50/51-page boundary.
- `DocumentPrintUiTest`: 360dp/font 160%, print loading/error/handoff and retained
  Save/Share/Open callbacks; actual Android print dialog invokes the adapter against
  controlled transport. One dialog cancels after spooling; another cancels during
  a gated download using the framework's real cancellation signal/callbacks, with
  partial-file cleanup. This is system
  print-framework evidence, **not real printer output or real HTTP end-to-end**.
- M3 `DocumentUiTest.nativePagesZoomFreshExportRestoredPageAndRevocationAtLargeFont`
  remains the adjacent preview/export/navigation regression.

Tests call the adapter's actual suspend layout/write methods with native file
descriptors. Android's framework callback constructors are package-private; the
system-dialog test covers the callback bridge without mocking hidden APIs or
adding a mocking dependency.

Run the targeted JVM document tests, debug/release/test-APK builds and `lintDebug`
using the repository Gradle setup; then the two new device test classes and that
one M3 regression on a disposable emulator. Do not count reused smoke as a new run.

Local verification on 2026-10-26 passed six JVM tests (two new print tests plus
four M3 MockWebServer/protocol tests), five new device tests and the one M3 UI
regression. Debug/release/test APKs and lint passed with no remaining diagnostics.
Device evidence is cumulative targeted results, not one full-suite run. Initial
failures were a fixture attempting to replace sealed Sales identity and a test
reading the system window before it was ready. The corrected fixture asserts
Room's rejection and tests mismatched request identity separately; the window
assertion waits for the actual spooler. Both affected tests passed on targeted
rerun. No assertions or production access constraints were removed. The added
second-dialog fixture also required an explicit non-null adapter reference when
captured by its callback; its test APK and cancellation scenario subsequently passed.

## Deferred communication and pilot limits

Sharesheet remains an explicit, user-controlled handoff. Future backend WhatsApp
or email requires reviewed consent, recipient identity, templates, bounded retry
and verifiable provider receipts. A notification outbox must be separate from
already-final transactions: sending failure cannot roll back the transaction, and
delivery retry cannot create another payment or sale. Finalization must not send
automatically without a separate approved policy and authorization.

No provider API, WhatsApp adapter, SMTP, push notification, outbox table, Bluetooth
driver, automatic sending or delivery reconciliation is implemented. Direct
Bluetooth and 58/80 mm thermal printing require their own hardware/layout tests.
The Android Print Framework does not certify physical printers, OEM services,
paper/margins, production volume or the security/retention of external spoolers.
Hosted CI remains **unverified due to the free-tier limit**, without trigger,
retry, waiting or polling.

Platform contract: [PrintDocumentAdapter](https://developer.android.com/reference/android/print/PrintDocumentAdapter)
and [PrintManager](https://developer.android.com/reference/android/print/PrintManager).
