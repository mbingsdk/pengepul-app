# Product Requirements Document

## 1. Product summary

Pengepul APP is an Android-first operational system for agricultural collectors. It replaces fragmented paper books used for weighing, purchasing, debts, receivables, payments, inventory, selling, and daily reconciliation.

The product must fit real field work rather than forcing users to adopt formal accounting workflows.

## 2. Primary users

### Owner
Controls money, pricing, balances, inventory, sales, approvals, reporting, staff access, and subscription.

### Admin
Represents the owner in daily administration: validates field results, records payments, manages sales, resolves incomplete transactions, and prepares closing reports.

### Field worker
Works at supplier locations. Core tasks are selecting supplier/commodity/grade, recording repeated weights, printing/attaching labels when needed, correcting mistakes, and finalizing a weighing session.

### Platform admin
Operates the SaaS via web: tenant management, trials, subscriptions, billing, support, feature flags, and system health. Platform admin is not a normal tenant role.

## 3. Core problems

- Weights are written manually and later recopied.
- Duplicate or missing weighing records are hard to detect.
- Prices change quickly and old history can become ambiguous.
- One supplier/customer may have ongoing debt, advances, partial payments, and offsets.
- Profit and cash availability are often confused.
- Inventory varies by commodity and grade.
- Connectivity in field locations is unreliable.
- Users may have limited experience with business software.
- Historical books are difficult to migrate fully.

## 4. MVP scope

### Identity and tenancy
- Phone-first registration for owner.
- OTP verification.
- Business/workspace creation.
- Invite/add employees with roles.
- PIN/biometric re-entry after initial verification.
- Trial and subscription status attached to business.

### Supplier/customer master data
- Supplier/farmer profiles.
- Customer profiles.
- Phone, address/location text, notes.
- Opening balance migration.

### Commodity and grade
- Configurable commodities.
- Configurable grade/category scheme per commodity.
- Active/inactive grades.
- Optional default buy/sell price per grade.

### Weighing
- One weighing session per field visit/business context.
- Multiple commodities and grades per session.
- Repeated numbered weighing entries.
- Expected package count optionally provided.
- Tare support by package/container type.
- Draft/resume session.
- Undo/correction with audit trail.
- Review before finalization.
- Optional label print.
- Offline operation.

### Purchase
- Grouped subtotal by commodity + grade + price segment.
- Grand total.
- Price may be provisional or final.
- Price adjustments retained historically.
- Partial payment.
- Supplier advance/kasbon offset.
- Remaining payable becomes supplier ledger balance.

### Ledger and payments
- Supplier payable.
- Customer receivable.
- Advances/kasbon.
- Partial payment.
- Cash/bank payment method.
- Running balance derived from ledger entries.
- Aging for receivables/payables.

### Inventory
- Inventory increases from finalized purchase.
- Inventory tracked by commodity and grade.
- Regrading/sorting can transform mixed stock into grade outputs plus shrinkage.
- Inventory decreases from finalized sale.
- Every stock change is an inventory movement.

### Sales
- Customer.
- Commodity/grade/weight/package quantity.
- Sale price snapshot.
- Partial payment and receivable.
- Return/rejection/correction with audit trail.

### Daily operations
- Owner/admin "Needs Attention" list.
- Unfinalized prices.
- Unpaid suppliers.
- overdue receivables.
- pending corrections.
- unsynced devices.
- Daily close summary.

### Documents and communication
- Purchase receipt PDF.
- Payment receipt PDF.
- Sales invoice/receipt PDF.
- Share via Android intent/WhatsApp.
- Notification abstraction for WhatsApp, email, push, and OTP/SMS.
- External notification failures must not fail transactions.

## 5. Explicit non-goals for first release

- Marketplace connecting arbitrary farmers and buyers.
- Complex ERP/general ledger accounting.
- Automatic AI grading of vegetables.
- Mandatory Bluetooth scale integration.
- Mandatory QR per package.
- Route optimization.
- Multi-warehouse optimization.
- Microservices.
- Predictive pricing.

## 6. Critical workflows

### Field purchase
```text
select/create supplier
→ choose commodity
→ choose grade
→ start session
→ record repeated weights
→ optional label
→ switch grade when needed
→ review grouped totals
→ assign/finalize prices
→ finalize purchase
→ record payment/advance offset
→ create ledger + inventory effects
→ sync when online
```

### Sale
```text
select customer
→ choose stock lines
→ enter outgoing weight/quantity
→ snapshot sell price
→ finalize
→ reduce inventory
→ record payment
→ create receivable for remainder
```

### Opening migration
```text
create business
→ optionally import suppliers/customers
→ enter opening cash/balances/inventory
→ mark entries as OPENING_BALANCE
→ start digital operations from cutover date
```

## 7. Success criteria

- A trained field worker can enter repeated package weights without navigating away after each save.
- The same weighing data never needs to be manually re-entered for purchase totals.
- Double sync cannot create duplicate financial or inventory effects.
- Owner can answer "who owes me?", "who do I owe?", "what stock do I have?", and "what changed today?" without opening paper books.
- A finalized transaction can be reconstructed from audit history.
- Weighing works without network access.
