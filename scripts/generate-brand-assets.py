"""Derive Lame assets by cropping/resampling the canonical raster, never redrawing it.

Run from any directory with Python and scripts/brand-requirements.txt installed.
"""
from hashlib import sha256
from pathlib import Path
from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
SOURCE_HASH = "20f0660b0c9dfbf29189e40aa70122cf03a9e3a7db3637eb250118b6b5741c9e"
source = ROOT / "logo.png"
if sha256(source.read_bytes()).hexdigest() != SOURCE_HASH:
    raise SystemExit("Source logo changed: review crop coordinates before regenerating assets.")
original = Image.open(source).convert("RGBA")
# Visually reviewed bounds. Ignore distant alpha=1 specks outside the artwork;
# pixels INSIDE each crop are untouched. Transparent gap separates the mark.
wordmark = original.crop((68, 438, 1206, 834))
mark = original.crop((68, 438, 399, 834))
res = ROOT / "android/app/src/main/res"
web = ROOT / "admin-web/public/brand"


def save(image, path):
    path.parent.mkdir(parents=True, exist_ok=True)
    image.save(path, optimize=True)


def centered(size, longest, background=(0, 0, 0, 0)):
    result = Image.new("RGBA", (size, size), background)
    copy = mark.copy()
    copy.thumbnail((longest, longest), Image.Resampling.LANCZOS)
    result.alpha_composite(copy, ((size - copy.width) // 2, (size - copy.height) // 2))
    return result


save(wordmark, res / "drawable-nodpi/lame_wordmark.png")
save(mark, res / "drawable-nodpi/lame_mark.png")
save(wordmark, web / "lame-wordmark.png")
save(mark, web / "lame-mark.png")
for density, scale in [("mdpi", 1), ("hdpi", 1.5), ("xhdpi", 2), ("xxhdpi", 3), ("xxxhdpi", 4)]:
    # A 50dp-tall mark has a diagonal <66dp, inside the circular safe zone.
    save(centered(round(108 * scale), round(50 * scale)),
         res / f"mipmap-{density}/ic_launcher_foreground.png")
    save(centered(round(48 * scale), round(34 * scale)),
         res / f"mipmap-{density}/ic_launcher.png")
for size in (32, 192):
    save(centered(size, round(size * 0.8), (244, 246, 248, 255)), web / f"icon-{size}.png")
print("Lame assets regenerated; canonical logo.png unchanged.")
