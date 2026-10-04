# UI/UX Design

## Design direction

The product should feel like a professionally designed operational tool, not a generic SaaS dashboard and not an AI-generated collection of colorful cards.

Keywords: **quiet, legible, fast, trustworthy, practical**.

## Visual principles

- Neutral light surfaces as default.
- One primary brand color.
- Warning/error colors only for meaningful state.
- Minimal shadow.
- Moderate corner radius; avoid bubble-everything UI.
- Strong typography and numeric hierarchy.
- Use whitespace intentionally but preserve information density for owner/admin.
- Avoid decorative gradients, illustrations, confetti, glassmorphism, and dashboard clutter.
- Use one coherent icon family.

## Information hierarchy

Every screen should answer in this order:

1. What am I working on?
2. What is the important number/state?
3. What is the main action?
4. What supporting detail do I need?

## Field worker mode

Navigation should remain extremely small, e.g.:
- Home
- Weigh
- History

Routine session screen should preserve context:

```text
Pak Amir
Wortel · Besar

Karung #18

        51,4 kg

[ SIMPAN + CETAK ]

18 karung · 927,6 kg
```

After save:
- increment sequence automatically;
- keep supplier/commodity/grade/price context;
- clear only the weight input;
- provide short undo;
- return focus to numeric entry.

Target after session setup: **one numeric entry + one primary action per package**.

## Owner/admin mode

Primary navigation:
- Beranda
- Transaksi
- Saldo
- Stok
- Laporan

Home prioritizes action, not charts:
- cash position;
- purchases/sales today;
- payable;
- receivable;
- needs-attention list.

## Language

Use everyday Indonesian business language.

Preferred:
- Belum dibayar
- Harus dibayar
- Dia masih utang
- Bayar sebagian
- Kasbon
- Koreksi timbang
- Harga belum final
- Barang masuk / keluar

Avoid exposing:
- accounts receivable;
- debit/credit;
- journal entry;
- COGS;
- reconciliation jargon.

Technical/accounting concepts may exist internally.

## Numeric formatting

- Currency: `Rp 2.170.200`
- Weight: `51,4 kg`
- Unit price: `Rp 8.000/kg`
- Use tabular numerals where possible.
- Persist grams/rupiah integers; formatting is presentation only.

## Error prevention

- Number sequential weighing entries automatically.
- Show progress such as `18 / 25 kemasan` when expected count exists.
- Prevent double-tap duplicates at UI and API/idempotency layers.
- Warn, do not blindly reject, suspicious weights.
- If consecutive weight equals previous entry, allow it after a light confirmation because equal weights can be legitimate.
- Final review shows package count, canceled entries, gross/net weight, category subtotals, and final status.

## Corrections

Users must not fear mistakes.

Draft sessions:
- allow easy undo/edit;
- retain audit metadata when meaningful.

Final sessions:
- no silent overwrite;
- provide "Buat Koreksi";
- show old value, new value, reason, actor, time.

## Offline UX

Never show infrastructure language such as "API timeout".

Use:
- "Data sudah aman di HP."
- "3 data belum terkirim."
- "Akan dikirim otomatis saat ada jaringan."

Sync should not block weighing.

## Accessibility and field ergonomics

- Large tap targets.
- Numeric keyboard for weight/price.
- Do not rely on color alone.
- High contrast text.
- Avoid tiny secondary text for critical values.
- Important actions usable one-handed where practical.
- Design for bright outdoor conditions and mid-range Android devices.

## Design system

Create reusable tokens/components for:
- typography scale;
- 4/8-based spacing;
- radii;
- buttons;
- numeric inputs;
- search/select;
- status chips;
- list rows;
- transaction summary;
- empty/offline/error states.

Consistency is more important than visual novelty.
