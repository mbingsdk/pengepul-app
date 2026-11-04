# Lame V1.2 — design review

V1.1 (`ec5f1bb`) was **VISUAL REJECTED** by the user. V1.2 is **USER REVIEW PENDING**, not a visual approval or a production acceptance.

The source is the unmodified local `Lame Design v2/`: `WeighWorkspace.tsx`,
`Owner.tsx`, `ui.tsx`, field flows, and the final overrides in `index.css`.
The reference runs locally; screenshots are browser renders, not reconstructed mockups.
No WebView, external design repository, or new UI dependency is used.

## Three anchor screens

| Screen | Composition rebuilt | Native/operational adaptation |
| --- | --- | --- |
| Active weighing | Separate back/sync row, title, locked supplier, two selectors, prominent 66sp weight, session strip, 3-column keypad, fixed Save | Grams/tare and real outbox status retained. No invented reference price. Keyboard remains optional. Large text may scroll. |
| Owner home | Brand/role header, observation row, one red focal summary, four compact destinations, separate supplier/customer amounts, activity and attention | Published prototype cash is simulated; the implementation shows authorized final purchase/sale totals, explicitly not cash or daily revenue. No fabricated person/business names. |
| Platform directory | Compact desktop navigation, page identity, one searchable index, identity rows, status chips, separate audit/detail panel | No matching desktop directory exists in the reference. Uses its material/typography/control language; does not copy the marketing layout. |

Anchor screenshots were inspected before extending the components. The first native
iteration exposed an obscured final keypad row and a narrow column for long signed
balances. The next iteration reduced the vertical context stack and switched long
amounts to full-width panels. The reference role switch and simulation controls are
not product controls and are not reproduced.

## Applied across the product

- Field home, supplier selection, setup, quick review, full audit, history and the
  explicit unavailable weighing-note state use the same identity and controls.
- Owner transaction tabs separate weighing/purchases/sales. Balance tabs separate
  supplier payable/advance from customer receivables. Existing source navigation
  and grant checks remain in charge.
- Purchase/finance/receivable/stock detail surfaces promote the actual amount or
  weight. Refresh, source inspection and history are secondary actions.
- Sorting and sale segments use catalog sheets instead of persistent stacks of
  catalog buttons. An initial nested scrolling list failed at font 160% with the
  keyboard open; the corrected picker dismisses the keyboard and owns its scroll.
  Selection updates the existing ViewModel only.
- Reports retain online-only observation and read-only Closing Review. PDF preview
  has a module header, compact paging/zoom controls and expandable source identity.
- Web directory, approvals, catalog, billing, access forms, detail panels and error
  states share the rebuilt shell. Plan fields are grouped by identity and commercial
  terms; no plan, price or entitlement defaults were added.

## Local review

Open `.cache/lame-v12/comparison.html`. Screens are grouped by role, with viewport
selection and full-resolution image links. `screenshots.sha256.json` identifies
the captures. Fixture data is synthetic and does not describe a real business.
Reference and implementation amounts are deliberately not made to match with fake
production data. Technical execution is recorded in
[V12_VERIFICATION.md](../android/V12_VERIFICATION.md).

## Functional gaps and fidelity limits

Reference prices, weighing notes, production authentication and digital-scale
integration remain functional gaps. Existing authorized transaction PDFs remain
available; they are not weighing notes. Owner naming/location is limited by the
existing API. No cash balance, simulated transaction, fake button, or enforcement
has been introduced to imitate a prototype.

Large fonts, long signed amounts, system IME and native accessibility targets may
change the reference's density. Red panels use a solid semantic brand color;
decorative gradients/rings are omitted by the explicit V1.2 direction. Final
judgment of composition and interaction belongs to the user.
