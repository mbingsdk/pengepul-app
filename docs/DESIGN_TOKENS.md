# Design Tokens

This file is the cross-platform visual contract for Android Compose and admin web.

Raw values may evolve. Semantic names should remain stable.

## Color tokens

### Base

| Token | Value | Use |
| --- | --- | --- |
| `color.canvas` | `#F4F6F8` | app/page background |
| `color.surface` | `#FFFFFF` | primary surfaces |
| `color.surfaceSoft` | `#EEF1F5` | subdued surface |
| `color.textPrimary` | `#2C2C2C` | main text |
| `color.textSecondary` | `#5F6670` | supporting text |
| `color.textMuted` | `#7C8591` | metadata |
| `color.border` | `#DDE3EA` | normal border |
| `color.shadowSoft` | `#D1D9E6` | restrained soft depth |
| `color.highlight` | `#FFFFFF` | light side of neumorphic depth |

### Brand/action

| Token | Value |
| --- | --- |
| `color.brand` | `#BF3D3D` |
| `color.accent` | `#EB5757` |
| `color.brandPressed` | `#AD3535` |
| `color.brandSoft` | `#F9E6E6` |

V1 aligns native and Web actions with local Design v2; Web `primary` aliases
these brand values. See [UX_REBASELINE.md](UX_REBASELINE.md). Native controls use
16dp radius and cards 20dp; Web control/card aliases use 16/20px. Existing compact
Web chips retain 10px radius. V1.2 keypad keys use 12dp radius; critical weight display is flat, 66/74sp tabular
(`weighingDisplay`), and supports editable text plus a 48dp native keypad.
`workspaceTitle` is 23/30sp and `amount` is 32/40sp tabular. Catalog pickers use
the shared bounded sheet with keyboard dismissal. These are presentation tokens, not changes
to weight/money precision or transaction semantics. See [V12_DESIGN_REVIEW.md](V12_DESIGN_REVIEW.md).

### Semantic

Semantic states must include text/icon cues and must not rely on color alone.

| Token | Suggested value |
| --- | --- |
| `color.success` | `#2E7D5B` |
| `color.successSoft` | `#E8F5EF` |
| `color.warning` | `#9A6700` |
| `color.warningSoft` | `#FFF4D6` |
| `color.danger` | `#B42318` |
| `color.dangerSoft` | `#FDECEA` |
| `color.info` | `#315E9E` |
| `color.infoSoft` | `#EAF1FB` |

## Typography roles

Use platform-native rendering with Roboto-compatible typography.

- `type.display`: major marketing/overview heading only
- `type.titleLarge`: screen title
- `type.titleMedium`: section title
- `type.body`: normal content
- `type.label`: controls/navigation
- `type.caption`: metadata
- `type.numericHero`: weight/balance/primary amount
- `type.numericTable`: aligned transaction values
- `type.monoMeta`: IDs/technical metadata only

Numeric roles should use tabular numerals where supported.

## Spacing

Base rhythm: 4px with primary 8px cadence.

- `space.1` = 4
- `space.2` = 8
- `space.3` = 12
- `space.4` = 16
- `space.5` = 20
- `space.6` = 24
- `space.8` = 32
- `space.10` = 40
- `space.12` = 48

Do not invent arbitrary spacing unless layout genuinely requires it.

## Radius

- `radius.sm` = 10
- `radius.md` = 14
- `radius.lg` = 20
- `radius.pill` = fully rounded

Use pill only for status/filter/tag controls.

## Elevation roles

- `elevation.none`: flat/bordered
- `elevation.low`: subtle standard card
- `elevation.soft`: restrained neumorphic surface
- `elevation.overlay`: modal/sheet/menu

Do not expose raw shadow recipes throughout feature code.

## Motion

- `motion.fast` = 120ms
- `motion.normal` = 180ms
- `motion.slow` = 220ms

Use standard ease-out for most state changes.

## Touch targets

Interactive controls must remain comfortably tappable in field use.

Do not shrink controls solely to make a screen look denser.

## Android mapping

Compose theme should expose semantic equivalents such as:

```text
AppColors.canvas
AppColors.surface
AppColors.textPrimary
AppColors.brand
AppColors.success
AppColors.warning
AppColors.danger

AppSpacing.*
AppRadius.*
AppTypography.*
AppElevation.*
```

Feature composables should consume theme tokens rather than raw literals.

## Web mapping

CSS variables should mirror semantic names, e.g.:

```css
--color-canvas
--color-surface
--color-text-primary
--color-brand
--color-success
--color-warning
--color-danger

--space-1
--space-2
...
--radius-sm
--radius-md
--radius-lg
```

React components should consume these variables through project-owned component styles.

## Accessible implementation aliases

These additions preserve the base palette while making control and status text
readable at normal sizes. They are part of the shared contract, not per-screen overrides.

| Token | Value | Use |
| --- | --- | --- |
| `onBrand` | `#FFFFFF` | Text on V1 `brand` and `brandPressed`; contrast tested |
| `controlBorder` | `#5F6670` | Input/secondary-button boundaries; `border` is for noncritical separators |
| `successText` | `#246447` | Text/icons on `successSoft` |
| `warningText` | `#805500` | Text/icons on `warningSoft`, including offline notices |

`textMuted` is decorative only, not normal-size text. Use `textSecondary` for
captions and supporting copy. `success` and `warning` remain the original palette
colors; their soft-background text pairs fall slightly below 4.5:1, so use the aliases.
Use `info` on `infoSoft`, `danger` on `dangerSoft`, and white on a solid danger button.
Normal text pairs must meet 4.5:1; critical boundaries and focus indicators 3:1.
These checks follow [WCAG contrast guidance](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum/).

### Concrete typography and sizing

Android uses sp; web uses rem relative to the default 16px and supports browser zoom.
Roboto is native on Android; web uses Roboto when installed, then Segoe UI/system
sans-serif without downloading fonts. No new font dependency is required.

| Role | Size / line-height | Weight |
| --- | --- | --- |
| titleLarge | 28 / 36 | 700 |
| titleMedium | 20 / 28 | 500 |
| body | 16 / 24 | 400 |
| label | 14 / 20 | 500 |
| caption | 12 / 18 | 400 |
| numericHero | 40 / 48 | 700, tabular |
| numericTable | 16 / 24 | 400, tabular |
| monoMeta | 12 / 18 | 400, monospace |

Minimum target: 48dp/48px. UI icon: 24dp/24px. Border: 1dp/1px, focus: 2dp/2px,
active navigation indicator: 3dp/3px. Brand width: 220dp/px; compact header: 104dp/px.
Content max width: Android 560dp, web 960px, web login form 560px.
Components may grow vertically; do not constrain text to fixed-height containers.
`none` is flat, `low` is 1dp, `soft` is 2dp, `overlay` is 6dp on Android.
Web shadow recipes are centralized in `tokens.css`; low elevation is the default
for optional cards. Critical controls always retain explicit boundaries.

## Theme scope

Initial production focus is light mode because:
- field readability is a priority;
- the chosen visual language is light-first;
- outdoor use is common.

Use semantic tokens now so dark mode can be added later without rewriting feature components.

Do not build a partial dark mode until the complete semantic palette has been designed and tested.

## Web Admin v2 extension (Phase 7 M2.5)

The platform directory adopts the [Lame v2 reference](https://github.com/mbingsdk/lame-design-v2/blob/main/src/index.css)
without changing the shared Android/base palette. Web-only aliases in
`admin-web/src/design-system/tokens.css` are `primary` (#bf3d3d),
`primaryPressed` (#ad3535), `primarySoft` (#f9e6e6), and `onPrimary` (white).
`brand` (#eb5757) remains the accent; `canvas` remains #f4f6f8.
Use primaryPressed for normal text on primarySoft: primary itself is below 4.5:1
on that background. White action labels on primary/primaryPressed pass 4.5:1.

Web Admin uses 16px control radii, 20px card radii, restrained `raised`/`control` shadows,
and `inset` inputs, with explicit input borders and focus indicators. Its content
maximum is 1280px, desktop sidebar 232px, detail panel 440px; the access form is
440px. These override earlier generic web sizing only. Mobile hides secondary table
columns; the full identity remains available in the scrollable detail panel.
See [visual verification and reference provenance](WEB_ADMIN_VISUAL.md).
