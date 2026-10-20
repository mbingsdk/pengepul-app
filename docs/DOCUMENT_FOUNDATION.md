# Transaction document foundation - Phase 6 M1

`internal/documents` is an internal, read-only projection of committed source
transactions. It prepares structured content, not an issued or persisted document.
M1 introduced no HTTP route or renderer; [M2](DOCUMENT_PDF.md) adds on-demand
PDFs over this unchanged projection. Neither milestone adds Android, document
tables, storage, notification outbox, provider, QR, signature or legal invoice numbering.
Existing composite source identities suffice; no migration is needed.

## Four authoritative sources

| Kind | Required identity / immutable source | Evidence meaning |
| --- | --- | --- |
| `PURCHASE_FINAL` | Business + purchase ID + **explicit commercial version ID**. `purchase_versions`, `purchase_source_versions`, `purchase_version_lines`, immutable segment/price versions and matching acceptance audit. | That particular accepted commercial version, including an applied PRICE/WEIGHING replacement. Never silently replace the initial note with the latest version. |
| `SALE_FINAL` | Business + sale ID. `sales_finals`, its exact reviewed draft segments and customer revision. Recompute the original Sales review and verify canonical bytes/hash/total against the final. | Recorded sale; **not proof that the customer's receivable is fully paid**. |
| `SUPPLIER_PAYMENT` | Business + payment source ID, with original operation/device references from `supplier_finance_operations`, strictly `kind='PAYMENT'`. | Recorded supplier payment; **not confirmation of an external bank transfer**. ADVANCE and ADVANCE_APPLICATION are not payment documents. |
| `CUSTOMER_PAYMENT` | Business + payment source ID in `customer_payment_operations`, preserving original operation/device references. | Recorded customer payment; not external transfer verification or a statement that all receivables are settled. |

Only committed accepted rows are selected. Draft, review, unapplied adjustment,
pending/unknown operation and missing/foreign source cannot yield a final document.
An empty, zero-valued purchase replacement remains valid when an accepted
adjustment canceled all effective entries; it does not erase the original note.

Purchase supplier ID comes from the immutable identity on its purchase header;
names come from frozen source/line snapshots. No lookup joins the current catalog
to populate a historical name. Sale uses the customer revision fixed by its final,
not the latest revision. Subsequent payment, master edits or catalog edits leave
the same source/version projection unchanged while its historical data is complete.

## Canonical content v1

`Document.Canonical()` returns compact UTF-8 JSON in the declared Go `Content`,
`Source`, `Party`, `Commercial` and `Item` field order. Rules:

- `version` is `transaction-document-v1`. Item order is ascending canonical
  lowercase segment UUID, independent of SQL/input ordering; duplicate segments fail.
- Integer JSON tokens only, decoded as int64 by consumers. No float intermediates.
  UUIDs are lowercase, nonzero and validated; malformed request identities fail
  before database access. Empty optional fields are omitted, never fabricated.
- Timestamps normalize to UTC RFC3339Nano, preserving stored precision. No render,
  read-observation or issuance time enters the content. Reader identity/token does
  not enter it; the original transaction actor does.
- Standard Go JSON escaping applies, including HTML characters and U+2028/U+2029;
  no trailing newline or whitespace. Text is not Unicode-normalized; invalid UTF-8
  and NUL are rejected rather than silently replaced.
- `Digest()` is lowercase hex SHA-256 of exactly those canonical bytes. It is a
  content checksum, **not a digital signature or proof of legal issuance**.
- `Content()` returns a fresh copy; changing its nested fields/items cannot mutate
  the original document bytes or digest. Only `Store.Read` constructs an accepted
  `Document` outside the package; there is no exported draft-to-document constructor.

Illustrative payment structure (pretty-printed here, not canonical bytes):

```json
{
  "version": "transaction-document-v1",
  "business_id": "00000000-0000-4000-8000-000000000001",
  "kind": "SUPPLIER_PAYMENT",
  "source": {
    "id": "00000000-0000-4000-8000-000000000002",
    "operation_id": "00000000-0000-4000-8000-000000000003"
  },
  "actor_id": "00000000-0000-4000-8000-000000000004",
  "accepted_at": "2026-10-19T01:02:03.123456Z",
  "time_basis": "SERVER_ACCEPTED",
  "occurred_at": "2000-01-01T00:00:00Z",
  "party": {
    "kind": "SUPPLIER",
    "id": "00000000-0000-4000-8000-000000000005"
  },
  "reason": "Dicatat",
  "payment_rupiah": 9007199254740993
}
```

This is also the fixed unit golden vector, including an independently calculated
expected SHA-256 and a number above JavaScript's exact Number range. Real payment
projections also retain their source's device ID.

Commercial documents replace `payment_rupiah` with `commercial`: rounding policy,
items, total grams, subtotal and grand total. Items retain segment/commodity/grade,
grams, Rupiah/kg, remainder and rounded subtotal, plus explicit zero confirmation
and price reason. Purchase additionally retains price-version ID, package count
and frozen labels. Its source includes weighing session/version/hash, commercial
review hash and, for replacements, prior commercial version and adjustment ID/kind.
`delta_rupiah` is present only for adjustments; it is the signed replacement total
minus the prior total, not a new separately rounded weight difference.

Arithmetic reuses [Purchase money rules](../backend/internal/purchase/money.go):
wide integer multiplication, half-up once per segment, then checked int64 totals.
Persisted Purchase line remainder/subtotal and both commercial totals must match.
The existing SQL source/review canonical hashes also revalidate package membership
and zero-valued segments, which total-only checks could otherwise miss.
Sale projection also reconstructs its original immutable canonical review.
Overflow, missing data or inconsistency returns an error and an empty document,
never partial content. No discounts, taxes, freight or returns are inferred.

## Historical limits and time semantics

`accepted_at` is the original server acceptance time, not when this read occurs.
Purchase API versions use their matching finalize/apply audit; pre-API foundation
versions without that audit use immutable `purchase_versions.created_at`, explicitly
marked `time_basis: SERVER_VERSION_CREATED`, with no invented operation ID.
Sale and payment use their immutable `accepted_at` fields. These timestamps are
server acceptance/creation evidence, not claims about physical money transfer or
database commit time. Payment `occurred_at` is device-provided audit metadata only.

Historical detail gaps are explicit, not filled from current state:

- Purchase supplier/commodity/grade labels reflect source import/accepted line
  snapshots, not a newly queried master name at print time. Historical supplier
  phone/address are not available in these sources and are omitted.
- Sales retain the finalized customer revision/name/phone/address. Their immutable
  segments contain commodity/grade **IDs**, not historical catalog names; labels
  are omitted. Customer notes participate in validating the original review but
  are not emitted as document contact data.
- Neither payment source binds a party master revision/name/contact snapshot;
  payment documents use supplier/customer IDs only. Current names are not historical
  evidence and must not be silently substituted by a future renderer.
- Business and actor names/contact details are not historized by these source
  contracts; the document carries their IDs. Legal issuer identity, invoice/tax
  status, payment method, signatures and seals are not invented.

All four document kinds are safely readable with these bounded reference-only
fields; there is no access bypass for a missing historical detail. Richer historical
labels/issuer requirements are a GAP for future issuance policy, not a reason to
rewrite accepted source data. No current payable/advance/receivable, receipt
`position_after`, cash balance or inferred paid-in-full flag is included.

## Access and future API boundary

`Store.Read(ctx, Request)` accepts business, **trusted server actor**, kind, source,
optional purchase version, and one independent source token. It revalidates the
token against that same business/actor; a role claim alone grants nothing.

| Kind | Required existing authorization |
| --- | --- |
| PURCHASE_FINAL | Current OWNER/ADMIN Purchase device grant. |
| SALE_FINAL | Current OWNER/ADMIN Sales grant with `sales.read`. |
| SUPPLIER_PAYMENT | Current OWNER/ADMIN Finance grant with `finance.read`. |
| CUSTOMER_PAYMENT | Current OWNER/ADMIN Sales grant with `receivable.read`. |

Write-only receipt access is **not** generalized into document permission in M1.
An original-writer document exception needs a separate reviewed policy; it remains
disabled. FIELD_WORKER, another module's bearer, wrong tenant/actor, revoked device
or grant, role mismatch and expiry fail closed. There is no master document grant.

One REPEATABLE READ transaction performs SELECTs and authorization row locks in
the existing business -> membership -> device -> grant order. Final server-clock
expiry and commit must succeed before content leaves the store. Locks serialize
revocation with reads; errors return no document. No source or audit rows are
inserted/changed. Payment existence proves accepted posting; projection neither
activates nor backfills anything. A commercial purchase can be documented while
Finance/Inventory remain disabled.

Errors: `INVALID_DOCUMENT_REQUEST`, `DOCUMENT_ACCESS_REQUIRED`,
`ACCEPTED_DOCUMENT_SOURCE_NOT_FOUND`, `DOCUMENT_SOURCE_INCOMPLETE`, existing
`AMOUNT_OVERFLOW`/`INVALID_AMOUNT`, or database errors. M1 defines no public HTTP
status mapping. A future adapter must resolve trusted identity from authentication,
not accept client `actor_id`, and retain these per-kind scope checks. Source-ID
lookup is tenant-scoped; missing and foreign sources are indistinguishable to an
otherwise authorized caller. Tokens must never enter documents, logs or URLs.

## Delivery and decisions still open

Business acceptance commits before document preparation. A future renderer,
storage/share/send/print job consumes this projection in a separate operation;
its failure must not roll back, repost or otherwise alter the accepted source.
There is no delivery guarantee or durable document issuance identity in M1.

The stable projection key is `(canonical version, business, kind, source ID,
purchase commercial version if applicable)`. No random ID is allocated on replay.
Future decisions include legal numbering/issuer details, durable issuance and
retention, correction/supersession labels, and presentation of an original note
versus its explicit replacement/delta. A canonical contract change needs a new
encoding version, not a silent rewrite of v1. Sales/payment corrections still
require their own reviewed business contracts; documents cannot create them.

## Targeted verification and pilot boundary

[Unit tests](../backend/internal/documents/model_test.go) prove fixed canonical
bytes/SHA-256, defensive copies, deterministic ordering, exact multi-segment
rounding and zero-price evidence, empty accepted replacement representation,
malformed identities/incomplete data, and line/gram/total overflow rejection.

[PostgreSQL tests](../backend/internal/salesapi/documents_integration_test.go) reuse
the existing disposable Sales API fixture and real Purchase/Finance/Sales services:

- `TestDocumentsSalePaymentHistoryAndAuthorization`: draft/review denial; sale
  Rp1,005 from 1,003 g; original customer revision after master edits; payment Rp705
  then Rp1,000 with unchanged sale/payment documents and SALE_OUT -1,003 g;
  independent/write-only scopes, OWNER/ADMIN/FIELD_WORKER, tenant/actor, missing
  and malformed sources, unknown token and revocation.
- `TestDocumentsPurchaseVersionsAndSupplierPayment`: original total Rp1 then
  applied PRICE replacement Rp2/delta +Rp1; explicit zero price/reason and frozen
  labels; original note unchanged, unapplied version denied; disabled cutovers
  stay disabled during reads. Explicit fixture-only activation enables one Rp1
  supplier payment; replay creates no duplicate, ADVANCE is not a payment note,
  and later finance events do not rewrite it. Purchase/Finance grants are separate.
- `TestDocumentsExpiredGrant`: server-clock expiry rejects before source lookup.
- Both lifecycle cases compare fingerprints of **every fixture table** around
  projection, proving no new ledger/inventory/payment/audit/security effects.

Local verification on 2026-10-19: three new unit cases (with validation/overflow
subcases) and three PostgreSQL integration cases passed; existing Purchase/Sales
domain unit tests passed once. Go 1.26.8 formatting, affected integration-tagged
vet and document package build passed. The final Purchase source/review hash
check passed a targeted rerun of only its affected integration case. PostgreSQL
17.11 was disposable and its
container/volume were removed. The sandbox initially could not access Docker;
the authorized isolated run then passed. No test assertions were weakened.

Reproduction from `backend`, with a **disposable** `TEST_DATABASE_URL`:

```sh
go test ./internal/documents ./internal/purchase ./internal/sales
go test -tags=integration -count=1 -run '^TestDocuments' ./internal/salesapi
go vet -tags=integration ./internal/documents ./internal/salesapi
go build ./internal/documents
```

No shared production code, dependency, migration or cutover policy changed; no
full regression, migration round trip, emulator or PDF test was needed. This does
not certify legal issuance, physical-device rendering, production performance or
real-business activation/recovery. Hosted CI is **unverified** due to the reported
free-tier limit; no CI run was requested, retried, awaited or polled.
