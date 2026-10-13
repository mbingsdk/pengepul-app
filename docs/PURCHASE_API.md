# M2 Go Purchase API

Supplier finance records have a separate API and explicit grants described in
[SUPPLIER_FINANCE_API.md](SUPPLIER_FINANCE_API.md). Purchase credentials grant no
payment/advance permission. Existing purchase commands and receipts are unchanged.

M2 implements the purchase contract in PHASE1_PURCHASE.md using M1 domain rules,
immutable SQL snapshots and golden vectors. M3's Android data layer is documented
in [PURCHASE_ANDROID.md](PURCHASE_ANDROID.md). No purchase UI, payment,
payable balance, ledger, stock, sale, billing, notification or document is added.

Phase 1B.2 M1 adds the [default-disabled supplier ledger](SUPPLIER_LEDGER.md).
No route or capability below changes. With explicit future activation only, a
deferred database trigger posts accepted commercial versions in the same transaction;
financial overflow rejects the entire operation using existing `AMOUNT_OVERFLOW`.
Receipt replay remains unchanged and never activates or backfills financial history.

## Routes and identity

Every route requires `Authorization: Bearer <provisioned device credential>` and
a current matching OWNER/ADMIN purchase grant. Legacy FIELD_WORKER tokens receive
403 even if their membership is subsequently promoted. A revoked/invalid bearer
receives 401; a missing/expired/revoked/mismatched grant receives 403. No public
provisioning or role endpoint exists. All queries are scoped to the authenticated
business; foreign IDs return 404 and conflicting body scope returns 403.

| Route | Response |
| --- | --- |
| `GET /v1/purchases/capabilities` | Business/user/device, role, allowed commands, `purchase-pilot-v1`, fetched time, grant expiry, single-writer limitation. |
| `GET /v1/purchases/sources/{session_id}` | Complete finalized weighing manifest before purchase creation, including canceled entries; current purchase grant required. Added in M3. |
| `GET /v1/purchases?after=<uuid>&limit=100` | UUID-ordered array, maximum 100; source/current revisions and `source_changed`. Empty array ends traversal. |
| `GET /v1/purchases/{id}` | Header, source hash/revision, supplier snapshot, stable segments, price history, draft assignments/selections and adjustment proposals. No balance. |
| `GET /v1/purchases/{id}/versions/{version_id}` | Immutable commercial header and lines with snapshotted prices, totals, source hash/revision and predecessor. |
| `GET /v1/purchases/{id}/versions/{version_id}/entries?after_sequence=0&limit=200` | Immutable priced entry membership ordered by sequence; maximum 200. Continue using the last sequence. |
| `POST /v1/purchases/operations` | Atomic receipt, HTTP 200; identical retry returns the same accepted JSON values. |

Responses preserve integer JSON tokens, including values above JavaScript's safe
integer range. Consumers must decode money/grams as exact int64/BigInt, not float.

### Complete source manifest (M3 addition)

The existing purchase-version entries route requires an already-created purchase
and contains only priced membership. It cannot prove completeness before offline
creation, especially when a weighing entry was canceled. The new read-only route
returns `business_id`, `session_id`, `supplier_id`, `revision`, `entry_count`,
`source_hash`, `hash_version: weighing-source-v1`, `entries`, and `names`.
Each entry has `entry_id`, nullable `correction_id`, `sequence`, `commodity_id`,
`grade_id`, nullable `preset_id`, `gross`, `tare`, `net`, and `status`.
Names are `{id,name}` for referenced catalog items. Every original entry appears
once with its effective correction; canceled entries remain in the count and hash.
The existing 10,000-entry domain limit bounds the complete response. This route
does not paginate or create a purchase. The business lock fences corrections
during the read; tenant/grant checks are the same as other purchase reads.
Android validates the full count and M1 canonical hash before atomic publication.
Tests cover pre-purchase import, canceled membership, FIELD_WORKER denial and
foreign-tenant 404. Existing M2 commands, responses and migrations are unchanged.

## Commands

The envelope is `operation_id`, `business_id`, `device_id`, `purchase_id`,
`base_revision`, `kind`, `occurred_at` (RFC3339), `payload`. UUIDs are normalized to
lowercase. A create has base revision 0; every later command uses the last accepted
purchase revision. Request limit stays 32 KiB; unknown fields/kinds, extra JSON
values, decimal/exponent/quoted monetary values and out-of-range values are rejected.
Money is calculated on the server; there is no client total input.

**Every payload** includes `source_version_id` and `expected_source_revision`.
The latter is the expected current finalized weighing revision. For import it is
the new source; for ordinary draft edits/review/finalize it must also match the
stored source. The source must include all original entries, including cancellations.
Only the server constructs snapshots; a hash or client completeness flag cannot
substitute for source validation.
An optional weighing dependency must be accepted in the same business and belong
to this session at the expected revision; an unrelated receipt cannot satisfy it.

| Kind | Additional payload |
| --- | --- |
| `purchase.create` | `weighing_session_id`, new source-version UUID, `source_hash_version: weighing-source-v1`, `source_hash`, optional `depends_on_weighing_operation_id`. |
| `purchase.segment.create` | `segment_id`, `commodity_id`, `grade_id`, optional `label`. |
| `purchase.entries.assign` | `segment_id`, `entry_ids` (1–100 unique whole original entries). Reassignment changes only the draft map. |
| `purchase.price.set` | `segment_id`, new `price_version_id`, `status` PROVISIONAL/FINAL, `unit_price_rupiah_per_kg` (integer or null), nullable `predecessor_price_version_id`, `reason`, `zero_price_confirmed`. Price revisions require the selected predecessor and a reason; zero always requires a reason and affirmative confirmation. |
| `purchase.source.refresh` | New source UUID/revision/hash, hash version, `diff_acknowledged: true`, optional weighing dependency. All draft assignments are cleared for explicit re-selection; price history is retained. |
| `purchase.review` | Common source fields. Returns the M1 canonical digest, subtotal and grand total at the **post-review revision**. Provisional priced review is allowed; unpriced/incomplete review is rejected. |
| `purchase.finalize` | `review_digest`, `rounding_policy_version: IDR_PER_SEGMENT_HALF_UP_V1`, new `commercial_version_id`. Uses the post-review revision. Requires final prices and complete assignments. |
| `purchase.cancel`, `purchase.reopen` | Nonblank `reason`; never cancels a finalized purchase or creates a replacement purchase ID. |
| `purchase.adjustment.create` | New `adjustment_id`, `base_commercial_version_id`, `adjustment_kind` WEIGHING/PRICE, `reason`, latest source revision/hash/hash version. Reuse the existing source UUID when unchanged, otherwise supply a new UUID. |
| `purchase.adjustment.segment.create` | Adjustment ID plus the segment-create fields. |
| `purchase.adjustment.entries.assign` | Adjustment ID plus assignment fields. |
| `purchase.adjustment.price.set` | Adjustment ID plus price-set fields. |
| `purchase.adjustment.review` | Adjustment ID and `base_commercial_version_id`. |
| `purchase.adjustment.apply` | Adjustment ID/base version, returned `review_digest`, rounding policy and new commercial-version UUID. |
| `purchase.adjustment.cancel` | Adjustment ID and reason; only unapplied proposals. |

Cancellation/reopening can acknowledge a newer current weighing revision while
retaining the old source UUID. This permits abandoning a stale adjustment or
reopening a canceled draft; it does not refresh or price that source. Explicit
refresh/new adjustment and another review remain required for final acceptance.

An adjustment initially copies compatible active entry mappings and price selections
from the latest commercial version. Regraded entries need explicit assignment to
a matching segment. Only one pending adjustment exists. Edits invalidate its review;
apply freezes a full replacement with signed `replacement - previous` delta.
All-canceled sources can produce an empty, zero-valued replacement. A zero delta
is still an immutable version. No ledger or balance effect is emitted.
PRICE proposals require the currently accepted source revision; changed weighing
uses a WEIGHING proposal. If a canceled proposal already imported the new revision,
reuse its immutable source UUID/hash when starting another proposal for that revision.

Receipts include operation/purchase/entity IDs, revision, purchase lifecycle state,
accepted time and source revision. Review/final/apply include relevant digest,
integer totals, commercial-version ID and signed delta. HTTP errors follow the
codes in PHASE1_PURCHASE.md, with 409 `REVIEW_CHANGED` for a mismatched review digest.
There is no automatic conflict merge or operation rewriting.

## Transaction and persistence boundary

Lock order is business, membership, device, grant, purchase. Authorization is
rechecked inside each transaction; SHARE locks fence bearer/grant revocation and
role changes. Weighing and purchase mutations share the existing business lock.
Receipts are checked before source freshness, allowing lost-response retries after
a later correction. A changed canonical typed payload under an existing operation
UUID is rejected. Distinct create UUIDs cannot bypass permanent session uniqueness.
Writes, audit and receipt commit together; errors leave no partial accepted command.
Grant expiry is checked again before commit after potentially long source copying.

Migration `000006_purchase_api` adds draft price selections, entry assignments,
adjustment headers/selections/assignments, immutable operation/audit/security events,
fresh-device grant and role-revocation guards. Existing migrations 000001–000005
remain unchanged. M1 deferred checks still verify complete source membership,
canonical hashes, exact rounding, version chains and immutable final history.
Rollback 000006 removes M2 draft/transport/security history and restores the M1
grant trigger; it preserves M1 commercial snapshots and all weighing tables.
Rollback belongs only in disposable tests, not in a deployed history revision.

## Supervised pilot access

An accountable operator verifies business control for OWNER and explicit owner
delegation for ADMIN through an independent channel. Record the verification
reference and reason; CLI flags are evidence references, not identity verification.
Use controlled database access, HTTPS for remote pilots and locked devices.

Configure an explicitly approved `PURCHASE_PILOT_MAX_GRANT_HOURS` in the operator's
environment or ignored `.env`. No default is supplied. Allowed configuration is
1–720 hours; 720 is a hard safety ceiling, not a silently approved 30-day policy.
Every issue/renew also requires a concrete future `--expires-at` within that limit.

```sh
npm run dev:provision-purchase -- --action issue --business-id <uuid> --role OWNER --operator <operator-reference> --approval <verified-owner-reference> --reason "Pilot enrollment" --expires-at <RFC3339-expiry> --output ../.cache/purchase-device.json
```

Omitting `--user-id` explicitly enrolls a separate new user/membership. Supplying it
requires an existing membership with exactly the requested OWNER/ADMIN role.
FIELD_WORKER memberships are never promoted. Issuance always creates a fresh device
and a random 32-byte bearer. The server stores only its SHA-256 hash. The first
grant cannot be attached to a previously issued weighing device, even using SQL.
The enrollment timestamp is immutable; updating an old device's revocation flag
cannot make it eligible for a first grant. Existing bearer revocation still works.

Credential output must be a new file; no overwrite or token in stdout/arguments.
POSIX mode is 0600. Windows inherited access is removed and an owner-only ACL is
set and verified **before** writing credentials. Output is flushed before DB commit.
Precommit failures roll back and remove the unfinished file. An ambiguous commit
retains the private file and asks the operator to reconcile the recorded device/grant
before retrying, so an output filename cannot silently issue a second device.

```sh
npm run dev:provision-purchase -- --action renew --business-id <uuid> --device-id <previously-granted-device> --role OWNER --operator <operator-reference> --approval <renewed-owner-approval> --reason "Supervised renewal" --expires-at <RFC3339-expiry>
npm run dev:provision-purchase -- --action revoke --business-id <uuid> --device-id <uuid> --operator <operator-reference> --approval <revocation-reference> --reason "Access revoked"
```

Renewal never issues a token or grants a weighing-only device. Role changes revoke
existing grants persistently, including if the original role is later restored;
supervised renewal/re-enrollment is then required. The original weighing bearer
revocation command remains effective. Purchase grant revocation alone does not
disable Phase 1A weighing. Operator events contain references, never tokens/hashes.

One purchase writer device remains enforced; other authorized devices may read.
No recovery/takeover/cloning protocol is added. Lost-writer purchases remain blocked
for writes pending separately reviewed recovery. M3 provides separate encrypted
purchase credentials/cache/outbox; purchase UI remains M4. The field application
does not expose pricing.

## Verification

Run `npm run verify:phase1-weighing` on a disposable emulator for the full existing
suite plus Phase 1A/branding device tests. `npm run verify:infra` includes real
PostgreSQL M2 HTTP tests, migration rollback/reapply and source-copy rehearsal.
Run Go race checks in the pinned Linux Go container when Windows CGO is unavailable.
Shared Go/Kotlin golden fixtures are unchanged. No new dependency is required.
