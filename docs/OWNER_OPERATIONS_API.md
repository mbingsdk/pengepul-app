# Owner/admin operations API — Phase 5 M2

Daily server-event reporting uses the same independent credentials and snapshot boundary; see [OWNER_DAILY_REPORTS.md](OWNER_DAILY_REPORTS.md).

`GET /v1/owner/overview` exposes the [M1 projection](OWNER_OPERATIONS_FOUNDATION.md).
The [HTTP adapter](../backend/internal/ownerops/http.go) uses `Store.Read` as its
only projection path. No write, cutover, cache, new grant, migration or Android work.

The [Android M3 adapter](OWNER_OPERATIONS_ANDROID.md) adds a grant-bound local
overview cache and native owner/admin Beranda using this unchanged contract.

## Authentication and source composition

Exactly one `Authorization: Bearer <credential>` is required. It must identify a
non-revoked device, current OWNER/ADMIN membership and one valid Purchase, Finance,
Inventory or Sales grant. Tenant and actor are resolved from PostgreSQL, never from
client `business_id`, `actor_id` or role claims. Devices with no valid module grant,
FIELD_WORKER credentials and ambiguous multi-module primary identities are denied.

The primary credential also supplies its own module's source access. Optional
additional credentials use these headers, with the same Bearer syntax:

| Header | Independently required read authority |
| --- | --- |
| `X-Lame-Purchase-Authorization` | Purchase grant; also gates owner weighing-source activity. |
| `X-Lame-Finance-Authorization` | `finance.read` |
| `X-Lame-Inventory-Authorization` | `inventory.read` |
| `X-Lame-Sales-Authorization` | `sales.read` for commercial activity; independently `receivable.read` for customer balances. |

Omit the additional header for the primary credential's module. Supplying both
is ambiguous and rejected, even if their values are identical. Credentials cannot
be merged to expand the same module's scopes. Every additional bearer must belong
to the **same actor and tenant** as the primary. Missing, invalid, foreign, revoked,
expired or insufficient additional authority yields ACCESS_REQUIRED for that source;
it does not disclose whether that source has records or is activated.

A valid write-only module grant may identify the caller, but confers no read scope.
For example, a `customer.payment` primary can produce six ACCESS_REQUIRED sections;
an independently authorized Purchase header can then reveal only weighing/purchase
activity. There is no master credential or role-only financial fallback.

Headers allow one Bearer value, one ASCII space, and a 32–256-character token
using bearer-token characters (letters, digits, `-._~+/` and optional trailing `=`).
Scheme matching is case-insensitive. Duplicate fields, comma-joined credentials,
empty values, extra whitespace and oversized credential headers are rejected.
Each field is bounded to 263 bytes including the scheme. The server's existing
16 KiB total header bound remains. Credentials are never URL/query/body parameters,
stored, echoed or logged. Reverse proxies must redact these headers as well.

Identity lookup is preliminary: `Store.Read` revalidates the primary under M1's
business → membership → device/grant locks, including write-only primaries, and
checks expiry again before commit. Revocation between lookup and snapshot fails
the entire request. Source credentials still undergo M1's independent checks.
If a grant used by the read expires before completion, the entire response fails;
there is no partial data fallback. No data is sent before projection commit.

## Request and response

Optional query fields are `source=PURCHASE|SALE` and one M1 `code`:
`PURCHASE_SOURCE_CHANGED`, `PURCHASE_UNFINALIZED`, `SALE_REVIEW_STALE` or
`SALE_UNFINALIZED`. Both filters combine with AND and affect needs-attention only.
Activity/balance sections retain their full authorized contents. Values are case
sensitive. Empty, unknown, duplicate or malformed parameters and request bodies
are rejected. Query length is limited to 1024 bytes. Only GET is supported.

All JSON keys are snake_case. Money/grams are exact signed 64-bit integer JSON
numbers, never decimal currency/kg or floating point. Android must decode them
directly to `Long`. Timestamps use RFC3339 with optional fractional seconds.
Every success and handler error has `Cache-Control: no-store` and JSON content type.

Illustrative response with Purchase access and inactive Finance read access:

```json
{
  "business_id": "00000000-0000-4000-8000-000000000001",
  "snapshot_id": "100:100:",
  "observed_at": "2026-10-16T03:00:00Z",
  "weighing": {"status": "AVAILABLE", "observed_at": "2026-10-16T03:00:00Z", "data": []},
  "purchases": {"status": "AVAILABLE", "observed_at": "2026-10-16T03:00:00Z", "data": []},
  "sales": {"status": "ACCESS_REQUIRED", "observed_at": null, "data": null},
  "supplier_finance": {"status": "INACTIVE", "observed_at": "2026-10-16T03:00:00Z", "data": null},
  "inventory": {"status": "ACCESS_REQUIRED", "observed_at": null, "data": null},
  "customer_receivables": {"status": "ACCESS_REQUIRED", "observed_at": null, "data": null},
  "needs_attention": []
}
```

`snapshot_id` is the PostgreSQL MVCC visibility identifier, not a receipt, reusable
pagination cursor or globally unique request ID. All available/inactive observations
share M1's single snapshot and statement-start `observed_at`. An empty available
list is valid; `data:null` is unavailable, never zero. A represented customer's
observed zero is an available record with `rupiah:0`. Server M2 never emits
LAST_KNOWN. Failed reads represent UNKNOWN knowledge through a whole-request error,
not a partially populated overview. An empty attention list says nothing about
inaccessible sources or device-local operations not received by the server.

Item shapes are defined by the [tagged Go contract](../backend/internal/ownerops/model.go):
all include `business_id`, `kind`, `id`; applicable original `source_id`, `version_id`
and `operation_id` remain traceable. Purchase `accepted_version_id` identifies the
commercial value behind `final_rupiah`. Activity carries state, revisions, change
flags and `recorded_at`; supplier positions carry `payable_rupiah`, `advance_rupiah`,
`net_rupiah`; stock carries commodity `id`, `grade_id`, `grams`; receivables carry
customer `id`, `rupiah`. Attention carries the original reference, code, priority
and recorded time in M1's deterministic order. No hidden counts/totals are returned.

## Errors and bounds

Errors contain only `{"error":{"code":"...","message":"..."}}`; the Indonesian
message is generic. Clients should branch on code, not parse the text. No source
data, raw SQL, credential, tenant identifier or hidden item count is included.

| HTTP | Code | Meaning |
| --- | --- | --- |
| 400 | INVALID_REQUEST | Malformed/duplicate headers or query, conflicting credential slot, body or invalid filter. |
| 401 | UNAUTHORIZED | Missing primary, unknown device token or revoked primary device; includes `WWW-Authenticate: Bearer`. |
| 403 | FORBIDDEN | Primary membership/grant invalid, revoked or expired; identity changed before locked read, or expiry during read. |
| 405 | METHOD_NOT_ALLOWED | GET only; includes `Allow: GET`. |
| 409 | RETRY_REQUIRED | PostgreSQL serialization/deadlock conflict; retry a fresh GET. |
| 422 | INTEGER_OVERFLOW | Exact source aggregation cannot fit int64. No wrapped/partial result. |
| 422 | OVERVIEW_LIMIT_EXCEEDED | More than 10000 rows in an authorized section. No truncation/count disclosure. Attention filters do not reduce section size. |
| 503 | UNAVAILABLE | Database/read failure or request deadline/cancellation. |
| 500 | UNAVAILABLE | JSON encoding failed before any success headers/body were written. |

The request database work has an eight-second deadline, inside the existing
ten-second server write timeout. JSON is fully marshaled before writing HTTP 200.
There is no server cache or automatic retry. Pilot query size/contention still
requires measurement before broad rollout; limit failures require a future bounded
read contract, not silently missing rows. No combined cash, profit, overdue,
minimum-stock or cross-domain net position is defined.

## Targeted evidence

M1's domain/read-only/snapshot evidence is reused; no full domain suites repeated.
New [unit HTTP tests](../backend/internal/ownerops/http_test.go) cover strict transport,
exact MinInt64/MaxInt64 JSON, null versus empty, RFC3339, safe error mapping and
injected SQL serialization/overflow/JSON encoding failures without partial output.
These injected error tests do not claim to generate corrupt financial data in SQL.

[Purchase-hosted HTTP integration tests](../backend/internal/purchase/owner_operations_http_integration_test.go)
reuse disposable fixtures for OWNER/ADMIN/FIELD_WORKER, independent grants,
actor/tenant isolation, inactive state, exact values above 2^53, source references,
filters, no-store, credential-safe middleware logs, a real 10001-session limit,
primary expiry during projection and revocation between identity lookup and snapshot.
[Sales-hosted HTTP integration](../backend/internal/salesapi/owner_operations_http_integration_test.go)
proves ordered/filterable stale-review attention, write-only/commercial/receivable
separation, inactive versus paid-to-zero and common observation metadata.

Using the existing disposable PostgreSQL procedure in [DEVELOPMENT.md](DEVELOPMENT.md):

```sh
cd backend
go test ./internal/ownerops ./internal/platform/httpapi
go test -tags=integration -count=1 -run '^TestOwnerOverviewHTTP' ./internal/purchase ./internal/salesapi
go test -race -tags=integration -count=1 -run '^TestOwnerOverviewHTTP(WriteOnlyPrimaryExpiry|RevocationBetweenIdentityAndSnapshot)$' ./internal/purchase
```

Only fixture businesses are activated in tests. No Android, real cutover, migration,
new dependency or hosted-CI polling. Production HTTPS, protected credential delivery,
supervised device recovery and all accepted domain pilot limits continue to apply.

Local M2 verification passed: three new HTTP unit tests and two existing M1 unit
tests; six new HTTP integration tests on disposable PostgreSQL; both primary
expiry/revocation integration cases under the race detector; integration-tagged
`go vet` for ownerops, both integration host packages and cmd/api; and the API
build. The unchanged platform HTTP unit package returned its cached passing result.
No full backend or Android regression was rerun for this adapter.
