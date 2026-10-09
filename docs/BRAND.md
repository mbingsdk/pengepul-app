# Lame brand

**Lame** is the permanent product name. In the local context, Lame means potato.
It is an operational platform for agricultural collectors, beginning
with vegetable collectors in Enrekang. Use a practical, calm, trustworthy, modern
tone: ordinary Indonesian, clear actions, and honest descriptions of availability.
Package/module identifiers use `lame`; visible product names use Lame.
Legacy identifiers remain only for installation/data compatibility and historical
repository links. See [BRAND_TRANSITION.md](BRAND_TRANSITION.md) before upgrading
an existing pilot installation or database.

## Canonical artwork

The repository-root [`logo.png`](../logo.png) is the canonical, unchanged raster
source (1254 × 1254 RGBA). Its SHA-256 is
`20f0660b0c9dfbf29189e40aa70122cf03a9e3a7db3637eb250118b6b5741c9e`.
The artwork contains a red potato/leaf mark and dark Lame wordmark. Existing
texture and shading belong to the supplied artwork; never add gradients to it.

Use the full mark + wordmark on login placeholders, About, and the admin header.
Use only the original mark on launchers, splash screens, favicons, and small app
identity placements. Do not recreate the wordmark with a font or trace a substitute
vector. Navigation icons are separate, project-owned outline UI symbols.

## Placement

- Use white or the light canvas from [DESIGN_TOKENS.md](DESIGN_TOKENS.md).
  Place a light backing surface behind the logo on other backgrounds. No dark
  or monochrome logo variant is approved.
- Keep clear space of at least one quarter of the displayed mark height around
  the full logo or standalone mark. Launcher masks use the dedicated padded assets.
- Preserve aspect ratio. Full logo: prefer at least 104 logical pixels wide;
  use the mark for smaller placements. Standalone mark: normally at least 24
  logical pixels; the 32px favicon is a separately reviewed small-size exception.
- Do not stretch, rotate, recolor, crop into the mark, replace the wordmark,
  add effects, excessive shadows, borders, ornaments, or new gradients.
- Do not enlarge raster artwork for large-format print. Obtain a designer-approved
  vector/master source if higher resolution or a monochrome treatment is needed.

## Palette and typography

The UI uses the semantic palette and accessibility additions in
[DESIGN_TOKENS.md](DESIGN_TOKENS.md): red `brand`, neutral `canvas` / `surface`,
`textPrimary` / `textSecondary`, and distinct success/warning/danger/info states.
The logo retains its original pixels; the UI accent is not a recoloring instruction.
Use Roboto on Android and the documented compatible system fallback on web.
The supplied wordmark remains an image, independent of UI typography.

## Derived assets and limitations

[`scripts/generate-brand-assets.py`](../scripts/generate-brand-assets.py) verifies
the canonical checksum, crops the complete artwork at `(68,438)-(1206,834)` and
the mark at `(68,438)-(399,834)`, and resamples with Lanczos. Coordinates use
exclusive right/bottom bounds. The transparent gap before the wordmark makes
extraction unambiguous. Distant nearly transparent alpha=1 specks outside the
artwork are omitted by cropping; pixels inside the crops are not repainted.

- Android: `drawable-nodpi/lame_wordmark.png`, `lame_mark.png`; density-specific
  legacy launcher icons and adaptive foregrounds; `mipmap-anydpi-v26/ic_launcher.xml`.
- Adaptive foreground: 108dp canvas, centered 50dp-tall mark. Its bounding-box
  diagonal is below 66dp, entirely within the circular safe zone. The background
  is the light canvas. Legacy icons have transparent padding and preserve silhouette.
- Android 12+ uses the system splash with the adaptive mark and light canvas.
  Earlier Android versions use a plain light startup window followed by the shell;
  no splash dependency or artificial startup delay is added.
- Web: `admin-web/public/brand/`, with wordmark, mark, 32px favicon, and 192px app icon.

The raster has subtle edge texture visible at high magnification. It is preserved,
not manually repaired. Tiny details naturally soften at favicon size. There is
no approved monochrome/themed launcher asset; automatic recoloring is not requested.
A clean vector master and any alternate treatments require human brand design work.

Adaptive sizing follows the [Android adaptive icon guidance](https://developer.android.com/develop/ui/compose/system/icon_design_adaptive).
See [DEVELOPMENT.md](DEVELOPMENT.md) for reproducible regeneration and verification.
