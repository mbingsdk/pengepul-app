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
| `color.brand` | `#EB5757` |
| `color.brandPressed` | `#D94B4B` |
| `color.brandSoft` | `#FDECEC` |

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

## Theme scope

Initial production focus is light mode because:
- field readability is a priority;
- the chosen visual language is light-first;
- outdoor use is common.

Use semantic tokens now so dark mode can be added later without rewriting feature components.

Do not build a partial dark mode until the complete semantic palette has been designed and tested.
