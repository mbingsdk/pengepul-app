"""Inspect optional Go PDF test artifacts; render samples for human review.

Usage: python scripts/verify-document-pdfs.py .cache/document-pdfs
Dependency: scripts/pdf-requirements.txt (QA only, never the backend runtime).
"""

import json
from pathlib import Path
import re
import sys

import pymupdf


def compact(text):
    return re.sub(r"\s+", "", text)


root = Path(sys.argv[1]).resolve()
fixtures = sorted(root.glob("*.json"))
assert len(fixtures) >= 7, "Generate the Go PDF fixtures first"
for manifest in fixtures:
    expected = json.loads(manifest.read_text(encoding="utf-8"))
    with pymupdf.open(manifest.with_suffix(".pdf")) as doc:
        assert not doc.is_repaired and not doc.needs_pass
        assert 1 <= len(doc) <= 50 and doc.embfile_count() == 0
        assert "Copyright (c) 2016 Bigelow & Holmes" in doc.metadata["subject"]
        text = "\n".join(page.get_text() for page in doc)
        for value in expected["expected"]:
            assert compact(value) in compact(text), (manifest.name, value)
        if expected["multi"]:
            assert len(doc) > 2
            assert text.count("SELESAI") == 24 and text.count("AKHIR") == 24
        for xref in range(1, doc.xref_length()):
            obj = doc.xref_object(xref)
            assert not re.search(
                r"/(JavaScript|JS|OpenAction|AA|Launch|URI|EmbeddedFiles|AcroForm)\b",
                obj,
            ), (manifest.name, xref, "active content")
        for i, page in enumerate(doc):
            assert abs(page.rect.width - 595.28) < 1
            assert abs(page.rect.height - 841.89) < 1
            assert not page.get_links() and not list(page.annots() or [])
            assert compact(f"Halaman {i + 1}/{len(doc)}") in compact(page.get_text())
            assert expected["expected"][-4] in page.get_text()  # repeated title
            for block in page.get_text("dict")["blocks"]:
                for line in block.get("lines", []):
                    for span in line["spans"]:
                        x0, y0, x1, y1 = span["bbox"]
                        assert 35 <= x0 <= x1 <= 561, (manifest.name, i, span)
                        assert 15 <= y0 <= y1 <= 830, (manifest.name, i, span)
            assert any(font[1] == "ttf" for font in page.get_fonts())
        for i in sorted({0, min(1, len(doc) - 1), len(doc) - 1}):
            doc[i].get_pixmap(matrix=pymupdf.Matrix(1.5, 1.5)).save(
                root / f"{manifest.stem}-page-{i + 1}.png"
            )
        print(f"PASS {manifest.stem}: {len(doc)} pages; text, bounds, fonts, safety")
print("Inspect the generated PNGs visually; automated checks do not replace layout review.")
