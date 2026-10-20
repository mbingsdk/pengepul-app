# Transaction PDFs — Phase 6 M2

On-demand, read-only PDFs over [M1 canonical documents](DOCUMENT_FOUNDATION.md).
`documents.Store.Read` remains the only production content constructor. No schema,
issuance record, stored PDF, notification, business write or cutover is added.
Canonical `transaction-document-v1` and all accepted source transactions are unchanged.

## HTTP contract

`GET /v1/documents/{kind}/{source_id}/pdf`

| Kind | Source ID | Credential | Query |
| --- | --- | --- | --- |
| `PURCHASE_FINAL` | Purchase UUID | Valid Purchase grant | Exactly one valid `version_id` commercial UUID, required |
| `SALE_FINAL` | Sale UUID | `sales.read` | None |
| `SUPPLIER_PAYMENT` | Supplier PAYMENT source UUID | `finance.read` | None |
| `CUSTOMER_PAYMENT` | Customer payment source UUID | `receivable.read` | None |

IDs are lowercase, nonzero UUIDs. Only GET is supported, including no implicit
HEAD rendering. Supply one `Authorization: Bearer <source credential>`. Body,
extra query keys, duplicate version parameters, version parameters on other
kinds, duplicate authorization and `X-Lame-*-Authorization` headers are rejected.
There is no client actor, tenant, role or bearer query/body field.

The backend derives actor/tenant from the hashed device credential; this lookup
does **not** authorize a document. M1 independently rechecks current OWNER/ADMIN
membership, device, source grant, scope, expiry and revocation under its existing
locks and snapshot. After rendering, the same actor/tenant/source authorization
is checked again before releasing bytes. FIELD_WORKER, a different module's
credential and write-only scopes cannot substitute for read access. Revocation
after the final authorization decision cannot retract bytes already sent.

Success:

```http
Content-Type: application/pdf
Cache-Control: no-store
X-Content-Type-Options: nosniff
Content-Disposition: attachment; filename="lame-<lowercase-kind>-<source>[-<version>].pdf"
X-Lame-Document-SHA256: <64 lowercase hex characters>
Content-Length: <complete PDF byte count>
```

The digest is SHA-256 of **M1 canonical content**, not PDF bytes, a digital
signature or issuance proof. PDF layout/library changes may change PDF bytes
without changing this digest. Filenames use validated UUIDs and a fixed kind
allowlist, never customer text. No bearer, reader-device access data or system
secrets enter the PDF. Shared request logging excludes headers, query and raw paths.

Errors are JSON `{ "error": { "code": "...", "message": "..." } }`, no-store,
without PDF content, filename or digest. Raw database/renderer errors are not echoed.

| HTTP | Codes / meaning |
| --- | --- |
| 400 | `INVALID_REQUEST`: malformed identity/query/credential transport |
| 401 | `UNAUTHORIZED`: missing, unknown or revoked device bearer |
| 403 | `FORBIDDEN`: denied membership/module/scope, expired or revoked grant |
| 404 | `NOT_FOUND`: absent, foreign-tenant, draft/review/unaccepted source or non-PAYMENT finance source |
| 405 | `METHOD_NOT_ALLOWED`, `Allow: GET` |
| 409 | `RETRY_REQUIRED`: concurrent serialization/deadlock; retry the same read |
| 422 | `DOCUMENT_SOURCE_INCOMPLETE`, `AMOUNT_OVERFLOW`, `DOCUMENT_PDF_LIMIT_EXCEEDED`, `DOCUMENT_TEXT_UNSUPPORTED` |
| 500 / 503 | `DOCUMENT_RENDER_FAILED` / `UNAVAILABLE` |

The source projection, render and authorization check complete before successful
headers. Failure discards the entire buffer; it cannot roll back or duplicate the
original transaction. A later transport disconnect can still interrupt delivery;
the client may repeat the same GET and explicit version.

## Content and layout

A4 with the official Lame wordmark, semantic coral/text/border colors, embedded
regular/bold fonts, repeated title/source header and `Halaman n / total` footer.
Segments have wrapped commodity/grade labels, original IDs, price-version reference
when available, and aligned kg / Rupiah per kg / subtotal columns. Long details
continue across pages; no ellipsis silently removes source text.

- Money stays int64 Rupiah; grams format as exact kg with three decimal places.
  No float conversion is used for quantities. Floating-point coordinates are
  limited to PDF geometry. M1 supplies the verified per-segment half-up subtotal
  and grand total; the renderer does not create another money calculator.
- Zero prices retain their confirmed reason. No discounts, tax, freight,
  invented signatures or legal invoice numbers.
- Purchase requires its explicit commercial version. A replacement is visibly
  marked, with prior version, adjustment ID/kind and signed delta. The original
  note remains independently readable; no automatic latest-version substitution.
- Sales uses the final customer revision and says a recorded sale does not
  establish that all receivables are paid. It never reads today's paid status.
- Payment includes original source/operation, actor, amount, reason, accepted time
  and separately labeled device-reported `occurred_at`. It proves a Lame record,
  not bank transfer completion, final balance or full settlement.
  ADVANCE and ADVANCE_APPLICATION are not supplier payment documents.
- Original server timestamps are UTC RFC3339Nano. A pre-API purchase foundation
  version is explicitly labeled as server version creation, not fabricated API
  acceptance. The render time is not presented as transaction time.
- Missing historical names/contacts stay missing; IDs remain visible. No current
  master joins supplement historical identity, prices or balances. Canonical
  source SHA-256 and source version references remain visible.

Hard limits: **50 pages, 8 MiB PDF, 2 MiB canonical source**, plus an 8-second
handler context within the existing server timeout. The PDF writer checks the
byte limit even when the library ignores a sink error. Context cancellation,
page/byte limits and render failures return no partial PDF.

The embedded Go fonts cover Indonesian Latin text, including accented Latin and
common punctuation. Unsupported glyphs (for example emoji or unsupported scripts),
controls and bidi formatting controls fail explicitly with 422, rather than
substituting an invisible character. CRLF/newline/tab handling affects presentation
only; canonical text is unchanged. There are no active URLs, annotations, scripts,
attachments, remote assets, imported PDFs, HTML rendering or host-font lookup.

## Dependencies and redistribution

[GoPDF v0.38.2](https://github.com/signintech/gopdf) is pinned for pure-Go PDF
generation, embedded UTF-8 TrueType fonts, measured wrapping and memory output.
It avoids a browser/native rendering service and runtime font installation.
Its new transitive modules are `github.com/phpdave11/gofpdi`
`v1.0.14-0.20211212211723-1f10f9844311` and `github.com/pkg/errors v0.8.1`;
the PDF import capability is not used. No existing dependency was upgraded.
Font/logo provenance, hashes and notices are in
[assets/README.md](../backend/internal/documents/assets/README.md).
Font redistribution notice travels in PDF metadata; image and standalone binary
distribution must retain the supplied notices.

Optional **test-only** PyMuPDF 1.26.7 extracts text and renders PNGs. It is not
linked, shipped or invoked by the Go backend (PyMuPDF uses AGPL/commercial licensing).

## Verification evidence (2026-10-20)

| Evidence | What was checked |
| --- | --- |
| [PDF unit tests](../backend/internal/documents/pdf_test.go): `TestPDFFourKindsHistoricalValuesAndDeterminism` | Four kinds, exact huge Rupiah, Unicode, explicit purchase original/replacement with negative delta, historical labels, zero reason, source time, deterministic same-input bytes |
| `TestPDFLongUnicodePagesAndInt64Formatting` | 24 long segments / 10 pages, every segment retained, unbroken long text, inert URL/script-like literal, exact MaxInt64 weight/money and MinInt64 signed formatting |
| `TestPDFBoundsMissingGlyphAndCancellation` | Page/byte/source limits, unsupported glyph/control, cancellation and empty source fail without bytes |
| [HTTP unit tests](../backend/internal/documents/http_test.go): `TestPDFHTTPStrictTransport`, `TestPDFHTTPCompleteResponseAndFailClosed` | Strict request contract, headers, renderer/limit/timeout failure, access denial during read or final recheck, no partial response or secret error |
| [Real HTTP assertions](../backend/internal/salesapi/document_pdf_integration_test.go) added to [existing M1 source scenarios](../backend/internal/salesapi/documents_integration_test.go) | Real TCP HTTP + disposable PostgreSQL 17.11, four accepted sources; draft/review denial; original/PRICE replacement; immutable sale after customer/catalog edits and partial/full payment/replay; module/write-only isolation, ADMIN, foreign tenant, expiry/revocation; HTTP bytes equal renderer of authorized canonical projection; existing all-table fingerprints prove no read side effects |
| `TestDocumentPDFHTTPFieldWorkerAndUnknownCredential` | Real FIELD_WORKER credential denied for all four kinds; unknown bearer denied; all-table fingerprint unchanged |
| [PDF inspection script](../scripts/verify-document-pdfs.py) | Seven reproducible fixtures: parse without repair, extract expected Unicode/IDs/numbers/digest, embedded fonts/license, A4/text bounds, every-page headers/footers, no active PDF objects/links/attachments. PNGs inspected for first, continuation, long-text and int64 pages |

Passed `go test -count=1 -v ./internal/documents ./internal/platform/httpapi`,
`go vet -tags=integration ./internal/documents ./internal/salesapi ./internal/platform/httpapi ./cmd/api`,
and `go build` for `./cmd/api`. The disposable integration run passed the three
`TestDocuments*` source scenarios plus `TestDocumentPDFHTTPFieldWorkerAndUnknownCredential`;
fixtures alone activate finance/inventory as required for source transactions.
No development/pilot cutover, Android, full domain regression or migration
round-trip was run. M1 canonical tests were retained, not replaced.

Reproduce PDF inspection from the repository root (PowerShell):

```powershell
$env:DOCUMENT_PDF_ARTIFACT_DIR = Join-Path $PWD '.cache/document-pdfs'
Push-Location backend
go test -count=1 -run '^TestPDF' ./internal/documents
Pop-Location
python -m venv .cache/pdf-tools
.cache/pdf-tools/Scripts/python.exe -m pip install -r scripts/pdf-requirements.txt
.cache/pdf-tools/Scripts/python.exe scripts/verify-document-pdfs.py .cache/document-pdfs
```

Inspect generated PNGs; do not commit generated PDFs. For the HTTP tests, set
`TEST_DATABASE_URL` to a **disposable** PostgreSQL instance and, from `backend`, run
`go test -tags=integration -count=1 -v -run '^TestDocuments|^TestDocumentPDF' ./internal/salesapi`.
The existing fixture creates/removes its own isolated schema and uses the current
migrations; the M2 run used a fresh uniquely named Compose project, removed afterward.

## Remaining boundaries

No Android preview/share/FileProvider, printer, QR verification, notification
provider/outbox, permanent PDF retention/issuance, legal numbering or digital
signature. Pilot source completeness/access restrictions from M1 still apply.
Physical printing, physical-device PDF readers and production volume/performance
are unverified. Hosted CI is **unverified due to the free limit**; no dispatch,
retry, polling or waiting was performed.
