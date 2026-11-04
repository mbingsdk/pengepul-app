# UI/UX Design

## Design direction

Lame uses a restrained **Neumorphic Schematic Lite** visual language.

V1 visual rebaseline: the local `Lame Design v2/` is the visual authority for
the field slice and platform shell. [UX_REBASELINE.md](UX_REBASELINE.md) records
the mapping and deliberate differences. Primary actions use `#BF3D3D` with
white labels; `#EB5757` remains an accent. Restrained inset selectors/keypads
are allowed, while the critical weight display stays flat and legible. This
supersedes the older action palette below, not the domain/access rules.

V1.1 applies the same local reference to both Petugas and Pemilik/Admin modules,
plus all existing platform pages. [V11_VISUAL_REVIEW.md](V11_VISUAL_REVIEW.md)
records the side-by-side evidence and unresolved visual/contract gaps. Shared
native bottom sheets keep heading/actions reachable with a scrollable, IME-safe
body; authoritative amounts and unavailable-data states take precedence over demo
cash or price values. V1.1 was subsequently **VISUAL REJECTED** by the user.

V1.2 rebuilds the active weighing workspace, Owner home and platform directory
first, with local screenshot comparisons before propagation. See
[V12_DESIGN_REVIEW.md](V12_DESIGN_REVIEW.md). Technical PASS, Design Fidelity and
Functional Gap are separate assessments. Only the user can approve the visual
result; V1.2 remains **USER REVIEW PENDING**.

The permanent product identity, canonical logo, and placement rules are defined
in [BRAND.md](BRAND.md). Phase 0 uses clearly labeled placeholders, never sample
transactions presented as real data. Login previews collect no credentials.

Use the accessibility text aliases in [DESIGN_TOKENS.md](DESIGN_TOKENS.md):
`onBrand` on red actions and `successText` / `warningText` on soft status backgrounds.
This explicitly supplements the base palette so normal-size text meets 4.5:1.
All interactive targets are at least 48dp on Android / 48px on web; layouts must
wrap or scroll at large font sizes. Inputs have persistent labels above the field
and accessible names; required/error instructions must not depend on color.

The product must feel:
- quiet;
- legible;
- fast;
- trustworthy;
- tactile without becoming decorative;
- professionally designed, not template-like.

The reference style contributes:
- matte light surfaces;
- soft depth;
- rounded geometry;
- restrained red accent;
- schematic/system cues;
- clean technical typography.

It does **not** mean every control becomes neumorphic. Operational clarity always wins.

## Design priority order

When visual style conflicts with usability, use this order:

1. task completion speed;
2. readability and contrast;
3. error prevention;
4. accessibility;
5. consistency;
6. brand expression;
7. decorative effect.

## Visual identity

### Core palette

Canonical base palette:

- Canvas: `#F4F6F8`
- Text primary: `#2C2C2C`
- Brand accent: `#EB5757`
- Surface/highlight: `#FFFFFF`
- Soft shadow: `#D1D9E6`

These are raw palette values. Product code should use semantic tokens from `DESIGN_TOKENS.md`, not raw hex values scattered through components.

### Accent usage

`#BF3D3D` is the primary action color; `#EB5757` is the secondary brand accent.
Neither is a generic "everything important" color.

Use it for:
- primary CTA;
- active navigation marker;
- selected state;
- focused brand emphasis;
- schematic flow accents;
- progress indicators where semantically appropriate.

Do not rely on it alone to communicate destructive/error state.

Danger/error must additionally use:
- explicit icon;
- clear text label;
- semantic error token;
- confirmation when destructive.

### Neumorphism rule

Neumorphism is a **surface language**, not an interaction requirement.

Allowed:
- top-level summary surfaces;
- non-critical overview cards;
- empty states;
- decorative hub/schematic visuals;
- selected device/status surfaces;
- subtle physical depth on large buttons.

Avoid on:
- dense transaction lists;
- numeric inputs;
- critical warnings;
- tables;
- destructive actions;
- text-heavy forms;
- field screens in bright outdoor conditions.

Critical controls must remain understandable with shadows removed.

## Depth and elevation

Depth should feel soft and matte.

Default surface:
- subtle border;
- minimal shadow;
- clear contrast against canvas.

Neumorphic feature surface:
- paired light/dark shadow;
- use sparingly;
- never stack multiple heavy shadows.

No:
- outer glow;
- glassmorphism;
- glossy 3D chrome;
- floating-card-on-everything layout.

## Shapes

Operational radius scale:

- small controls: 10px
- normal controls/cards: 14px
- prominent surfaces: 20px
- decorative/marketing shapes may exceed 20px

Do not use 40-60px rounding for routine transaction UI.

Pills are reserved for:
- status;
- filters;
- compact selectors;
- tags.

## Typography

Primary UI typeface: **Roboto** / platform-compatible Roboto.

Use:
- strong numeric hierarchy;
- tabular numerals where available;
- medium weight for labels;
- bold only for genuine hierarchy.

Monospace may be used for:
- transaction IDs;
- device IDs;
- technical metadata;
- debug/admin-only values.

Do not use monospace for normal money/weight reading unless a specific table benefits from it.

## Information hierarchy

Every operational screen must answer:

1. What am I working on?
2. What is the important state/number?
3. What is the main action?
4. What supporting detail do I need?
5. Is anything wrong or incomplete?

Do not make multiple cards compete equally for attention.

## Field worker mode

Field UI is the strictest environment.

Primary navigation should remain very small, e.g.:
- Beranda
- Timbang
- Riwayat

Routine session screen preserves context:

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
- clear only weight input;
- provide short undo;
- return focus to numeric entry;
- never navigate back to a menu.

Target after setup:
**one numeric entry + one primary action per package.**

### Field visual rules

- high contrast;
- large numeric value;
- large tap targets;
- very limited shadow;
- no decorative gradients behind data;
- no schematic background lines behind weight entry;
- primary action must remain clear in sunlight;
- offline/sync status is visible but secondary.

## Owner/admin mode

Primary navigation:
- Beranda
- Transaksi
- Saldo
- Stok
- Laporan

Owner/admin may use slightly richer surfaces than field worker screens.

Home prioritizes:
- cash position;
- purchases/sales today;
- payable;
- receivable;
- needs-attention list.

Charts are secondary, never the first source of truth.

## Platform admin web

The platform web may express more of the schematic language:
- subtle grid/flow lines;
- soft hub-and-spoke diagrams;
- wider content canvas;
- asymmetrical layouts;
- more whitespace.

Still avoid generic SaaS card walls.

## Schematic motifs

Allowed motifs:
- thin connector lines;
- small node markers;
- flow direction;
- restrained technical grid;
- hub-and-spoke overview;
- process diagrams.

Rules:
- decorative opacity must remain low;
- never cross body text;
- never obscure controls;
- do not place schematic decoration on every screen.

Use schematic motifs primarily for:
- onboarding;
- empty states;
- system status;
- architecture-like summaries;
- landing/marketing pages.

## Gradient policy

Gradients are allowed only for:
- schematic flow lines;
- subtle decorative visualizations;
- non-critical marketing visuals.

Do not use gradient backgrounds for:
- transaction cards;
- forms;
- numeric entry;
- primary operational screens.

## Motion

Motion must explain state, not entertain.

Guideline:
- common interaction: 160-220ms;
- page/screen transition: ~200ms;
- list insertion/status acknowledgement: subtle fade/translate;
- animate transform/opacity where possible.

No:
- confetti;
- springy novelty motion;
- looping decorative animations in operational screens.

Respect reduced-motion preferences where supported.

## Components

### Primary button

- brand accent fill;
- clear text contrast;
- medium radius;
- optional subtle depth;
- pressed state must feel tactile;
- no glow.

### Secondary button

- neutral surface;
- border or tonal fill;
- clearly lower hierarchy than primary.

### Danger button

- semantic danger styling;
- icon + text;
- never visually identical to primary brand CTA.

### Cards

Default:
- neutral/light surface;
- 1px subtle border;
- restrained shadow;
- 14-20px radius.

Neumorphic shadow is optional, not default.

### Inputs

- label above;
- explicit boundary;
- clear focus ring;
- error below;
- no floating labels;
- numeric keyboard for weight/price.

### Lists

Transactions should prefer:
- structured rows;
- separators;
- hierarchy through typography and spacing;
rather than one card per row.

### Navigation

- clear active state;
- accent indicator;
- avoid oversized pill navigation.

### Skeleton/loading

Prefer shape-matched skeletons.
Avoid full-screen spinners for normal data loading.

### Empty state

- minimalist icon;
- concise explanation;
- one clear next action.

No decorative mascot required.

## Iconography

Use one consistent outline icon system.

No emojis as product UI icons.

Icons never replace important text labels where ambiguity is possible.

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
- Barang masuk
- Barang keluar

Avoid exposing:
- accounts receivable;
- debit/credit;
- journal entry;
- COGS;
- reconciliation jargon.

## Numeric formatting

- Currency: `Rp 2.170.200`
- Weight: `51,4 kg`
- Unit price: `Rp 8.000/kg`

Persist grams/rupiah as integers. Formatting is presentation only.

Use tabular numerals where practical.

## Error prevention

- number sequential weighing entries automatically;
- show `18 / 25 kemasan` when expected count exists;
- prevent duplicate taps at UI and API layers;
- suspicious values trigger warnings, not arbitrary rejection;
- identical consecutive weights remain valid after light confirmation when needed;
- final review shows count, canceled entries, gross/net weight, category subtotals, and final status.

## Corrections

Draft:
- easy undo/edit;
- preserve meaningful audit metadata.

Final:
- no silent overwrite;
- show `Buat Koreksi`;
- show old value, new value, reason, actor, and time.

## Offline UX

Never show infrastructure language such as:
- API timeout;
- HTTP 500;
- serialization error.

Use:
- `Data sudah aman di HP.`
- `3 data belum terkirim.`
- `Akan dikirim otomatis saat ada jaringan.`
- `Semua data sudah tersinkron.`

Sync never blocks weighing.

## Accessibility and field ergonomics

- minimum comfortable tap targets;
- numeric keyboard for weight/price;
- do not rely on color alone;
- high contrast;
- important secondary text must remain readable;
- important actions usable one-handed where practical;
- design for bright outdoor conditions;
- design for mid-range Android devices;
- critical state must remain understandable without shadows.

## Responsive behavior

### Android/mobile
Prioritize vertical flow and one-handed interaction.

### Tablet
Use additional width for supporting context, not simply enlarged cards.

### Web
Use max-width containment and asymmetric composition where useful.
Avoid equal-width three-card grids as a default pattern.

## Anti-AI-slop rules

Do not:
- create a wall of colorful KPI cards;
- use random gradients;
- use excessive 3D illustrations;
- add meaningless badges;
- add icons to every text row;
- use giant hero typography inside operational screens;
- use generic copy such as "Elevate", "Seamless", "Unleash", or "Next-Gen";
- add a decorative element unless it improves hierarchy, orientation, or brand expression.

## Design implementation contract

All Android Compose and admin-web code must use shared semantic token names from `docs/DESIGN_TOKENS.md`.

A new component should reuse:
- color tokens;
- spacing tokens;
- radius tokens;
- typography roles;
- elevation roles;
before inventing a local value.

If a visual exception is necessary, document why in code or update the design docs when it becomes a reusable pattern.

Consistency is more important than novelty.
