package documents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lame.local/backend/internal/purchase"
)

// Small source fixtures are generated in code; optional PDFs/expectations go to
// an ignored artifact directory, never the repository or production storage.
func pdfFixture(t *testing.T, name string, c Content, expected ...string) []byte {
	t.Helper()
	d, e := seal(c)
	if e != nil {
		t.Fatal(e)
	}
	b, e := RenderPDF(context.Background(), d)
	if e != nil {
		t.Fatal(name, e)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-1.7")) || !bytes.HasSuffix(bytes.TrimSpace(b), []byte("%%EOF")) || !bytes.Contains(b, []byte("/ToUnicode")) || !bytes.Contains(b, []byte("/FontFile2")) {
		t.Fatal("invalid/unsearchable PDF")
	}
	if len(b) > MaxPDFBytes {
		t.Fatal("unbounded PDF")
	}
	for _, s := range []string{"/JavaScript", "/OpenAction", "/Launch", "/URI", "/EmbeddedFiles", "/AcroForm"} {
		if bytes.Contains(b, []byte(s)) {
			t.Fatal("active content", s)
		}
	}
	if dir := os.Getenv("DOCUMENT_PDF_ARTIFACT_DIR"); dir != "" {
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".pdf"), b, 0600); e != nil {
			t.Fatal(e)
		}
		expected = append(expected, titles[c.Kind], c.Source.ID, d.Digest(), "Checksum konten, bukan tanda tangan digital")
		raw, _ := json.Marshal(struct {
			Expected []string `json:"expected"`
			Multi    bool     `json:"multi"`
		}{expected, name == "long"})
		if e = os.WriteFile(filepath.Join(dir, name+".json"), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	return b
}

func TestPDFFourKindsHistoricalValuesAndDeterminism(t *testing.T) {
	c := commercialContent()
	c.Party.Name = pointer("Pelanggan Café – Enrekang")
	c.Party.Address = pointer("Jalan Panjang\nEnrekang")
	c.Source.OperationID = id(20)
	sale := pdfFixture(t, "sale", c, "Pelanggan Café – Enrekang", "0,001", "Rp500", "Rp1.500", "Total: Rp3", "Harga nol dikonfirmasi: Sampel", "bukan bahwa seluruh piutang telah lunas", id(10), id(13))
	d, _ := seal(c)
	again, e := RenderPDF(context.Background(), d)
	if e != nil || !bytes.Equal(sale, again) {
		t.Fatal("same source PDF changed", e)
	}
	c.Kind = PurchaseFinal
	c.Party.Kind = "SUPPLIER"
	c.Party.Name = pointer("Pemasok Réza")
	c.Commercial.Items[0].CommodityName = pointer("Wortel historis")
	c.Commercial.Items[0].GradeName = pointer("Pilihan historis")
	c.Source.AdjustmentID = id(22)
	c.Source.PriorVersionID = id(23)
	c.Source.AdjustmentKind = "PRICE"
	c.Commercial.DeltaRupiah = pointer(int64(-2))
	pdfFixture(t, "purchase-adjustment", c, "VERSI PENGGANTI", "Wortel historis", "Pilihan historis", "Perubahan nilai: -Rp2", id(23))
	c.Source.AdjustmentID = ""
	c.Source.PriorVersionID = ""
	c.Source.AdjustmentKind = ""
	c.Commercial.DeltaRupiah = nil
	c.Source.OperationID = ""
	c.TimeBasis = "SERVER_VERSION_CREATED"
	pdfFixture(t, "purchase-original", c, "Versi dibuat server (UTC; sebelum API)", "Total: Rp3")
	c = paymentContent()
	c.Source.DeviceID = id(88)
	for _, kind := range []Kind{SupplierPayment, CustomerPayment} {
		c.Kind = kind
		if kind == CustomerPayment {
			c.Party.Kind = "CUSTOMER"
		}
		b := pdfFixture(t, strings.ToLower(string(kind)), c, "Rp9.007.199.254.740.993", "Waktu dilaporkan perangkat (metadata audit)", "2000-01-01T00:00:00Z", "Bukan konfirmasi transfer bank", c.ActorID, c.Source.OperationID)
		if bytes.Contains(b, []byte(c.Source.DeviceID)) {
			t.Fatal("access metadata leaked")
		}
	}
}

func TestPDFLongUnicodePagesAndInt64Formatting(t *testing.T) {
	c := commercialContent()
	c.Commercial.Items = nil
	c.Commercial.SubtotalRupiah = 0
	c.Commercial.GrandTotalRupiah = 0
	expected := []string{"SELESAI", "AKHIR", "UJUNG", "24,024 kg", "https://example.invalid", "/JavaScript (tidak aktif)", "Komoditas é à ñ – baris"}
	for n := 0; n < 24; n++ {
		label := "Komoditas é à ñ – baris " + strings.Repeat("panjang tanpa kehilangan detail ", 12) + "SELESAI"
		c.Commercial.Items = append(c.Commercial.Items, Item{SegmentID: id(100 + n), CommodityID: id(200), GradeID: id(201), CommodityName: &label, Grams: 1001, RupiahPerKg: 0, ZeroConfirmed: true, PriceReason: "Sampel dikonfirmasi " + strings.Repeat("alasan panjang ", 8) + "AKHIR"})
		expected = append(expected, id(100+n))
	}
	c.Reason = "Teks biasa https://example.invalid /JavaScript (tidak aktif). " + strings.Repeat("KATA_TANPA_SPASI_", 80) + "UJUNG"
	pdfFixture(t, "long", c, expected...)
	c = commercialContent()
	c.Commercial.Items = []Item{{SegmentID: id(7), CommodityID: id(10), GradeID: id(11), Grams: math.MaxInt64, RupiahPerKg: 1000, Remainder: 0, SubtotalRupiah: math.MaxInt64}}
	c.Commercial.SubtotalRupiah = math.MaxInt64
	c.Commercial.GrandTotalRupiah = math.MaxInt64
	pdfFixture(t, "int64", c, "9.223.372.036.854.775,807", "Rp9.223.372.036.854.775.807")
	if signedRupiah(math.MinInt64) != "-Rp9.223.372.036.854.775.808" || kg(1) != "0,001" || signedRupiah(0) != "+Rp0" {
		t.Fatal("integer formatting")
	}
}

func TestPDFBoundsMissingGlyphAndCancellation(t *testing.T) {
	c := commercialContent()
	d, e := seal(c)
	if e != nil {
		t.Fatal(e)
	}
	if b, e := renderPDF(context.Background(), d, MaxPDFPages, 1); !errors.Is(e, ErrPDFLimit) || b != nil {
		t.Fatal("byte limit", e)
	}
	c.Reason = strings.Repeat("Rincian panjang ", 1000)
	d, _ = seal(c)
	if b, e := renderPDF(context.Background(), d, 1, MaxPDFBytes); !errors.Is(e, ErrPDFLimit) || b != nil {
		t.Fatal("page limit", e)
	}
	c.Reason = strings.Repeat("a", MaxPDFSourceBytes)
	d, _ = seal(c)
	if b, e := RenderPDF(context.Background(), d); !errors.Is(e, ErrPDFLimit) || b != nil {
		t.Fatal("source limit", e)
	}
	for _, s := range []string{"\U0001f331", "hidden\u202ereordered"} {
		c = paymentContent()
		c.Reason = s
		d, _ = seal(c)
		if b, e := RenderPDF(context.Background(), d); !errors.Is(e, ErrPDFText) || b != nil {
			t.Fatal("silent glyph substitution", e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if b, e := RenderPDF(ctx, d); !errors.Is(e, context.Canceled) || b != nil {
		t.Fatal(e)
	}
	if b, e := RenderPDF(context.Background(), Document{}); !errors.Is(e, ErrIncomplete) || b != nil {
		t.Fatal(e)
	}
	// Dependency arithmetic remains M1's implementation, not a PDF calculator.
	if purchase.RoundingPolicy != "IDR_PER_SEGMENT_HALF_UP_V1" {
		t.Fatal("policy changed")
	}
}
