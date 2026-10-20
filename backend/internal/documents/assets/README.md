# Embedded document assets

- `lame-wordmark.png`: byte-for-byte copy of
  [the official web wordmark](../../../../admin-web/public/brand/lame-wordmark.png),
  following [BRAND.md](../../../../docs/BRAND.md). Original 1138 × 396 aspect ratio.
- `Go-Regular.ttf`, `Go-Bold.ttf`: unchanged
  [Go fonts](https://go.googlesource.com/image/+/refs/tags/v0.32.0/font/gofont/ttfs/)
  from `golang.org/x/image v0.32.0`, commit
  `8c4e1c85f1cf8c1730eeb0d0c2bf7777a39ac108`. This module is **not** a runtime
  dependency. Bigelow & Holmes copyright and BSD license are reproduced in
  `FONT-LICENSE.txt`, embedded in each PDF's Subject metadata, and shipped in the
  backend image at `/licenses/documents/`.
- `THIRD-PARTY-NOTICES.txt`: original notices for GoPDF and its new transitive
  dependencies; also shipped in the backend image. Include both notice files
  when distributing a standalone backend binary.

SHA-256 of the unchanged binary assets:

| Asset | SHA-256 |
| --- | --- |
| Go-Regular.ttf | `197d9f3703b4c00af609178876a8d73e396f64fe438b2c871778566632374be3` |
| Go-Bold.ttf | `c18494baa7ea35b8dbfac3861787d360b9c0ab91232562371a09e6fbf09aaa40` |
| lame-wordmark.png | `d4d741be8659e86ccda2861a7f4725bfdf6be441d96d01cc2e8db82c6367b4d0` |
