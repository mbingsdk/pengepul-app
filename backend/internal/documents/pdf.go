package documents

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/signintech/gopdf"
)

// Bounds apply before successful HTTP headers; exceeding any bound discards the
// entire result. Coordinates alone use floats; money and weight never do.
const (
	MaxPDFPages       = 50
	MaxPDFBytes       = 8 << 20
	MaxPDFSourceBytes = 2 << 20
	pageMargin        = 40.0
	bodyTop           = 116.0
	bodyBottom        = 780.0
	bodyWidth         = 515.28
	lineHeight        = 16.0
)

var (
	ErrPDFLimit  = errors.New("DOCUMENT_PDF_LIMIT_EXCEEDED")
	ErrPDFText   = errors.New("DOCUMENT_TEXT_UNSUPPORTED")
	ErrPDFRender = errors.New("DOCUMENT_RENDER_FAILED")
)

//go:embed assets/Go-Regular.ttf
var regularFont []byte

//go:embed assets/Go-Bold.ttf
var boldFont []byte

//go:embed assets/FONT-LICENSE.txt
var fontLicense string

//go:embed assets/lame-wordmark.png
var wordmark []byte

var titles = map[Kind]string{
	PurchaseFinal: "Nota Pembelian", SaleFinal: "Nota Penjualan",
	SupplierPayment: "Bukti Pencatatan Pembayaran Pemasok", CustomerPayment: "Bukti Pencatatan Pembayaran Pelanggan",
}

// RenderPDF consumes only an accepted M1 document. It cannot query master data,
// fetch assets, post effects, issue documents or persist a file.
func RenderPDF(ctx context.Context, d Document) ([]byte, error) {
	return renderPDF(ctx, d, MaxPDFPages, MaxPDFBytes)
}
func renderPDF(ctx context.Context, d Document, maxPages, maxBytes int) (out []byte, err error) {
	// A library failure must not escape as a partial financial document.
	defer func() {
		if recover() != nil {
			out = nil
			err = ErrPDFRender
		}
	}()
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if d.Canonical() == "" || d.Digest() != hash(d.Canonical()) {
		return nil, ErrIncomplete
	}
	if len(d.Canonical()) > MaxPDFSourceBytes {
		return nil, ErrPDFLimit
	}
	c := d.Content()
	title, ok := titles[c.Kind]
	if !ok {
		return nil, ErrIncomplete
	}
	p := &pdfLayout{ctx: ctx, title: title, source: c.Source.ID, maxPages: maxPages}
	p.pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4, Unit: gopdf.UnitPT})
	if e := p.pdf.AddTTFFontData("body", regularFont); e != nil {
		return nil, ErrPDFRender
	}
	if e := p.pdf.AddTTFFontData("strong", boldFont); e != nil {
		return nil, ErrPDFRender
	}
	// Static metadata only; no current clock, path, host, credential or raw source.
	// Keep the embedded font's redistribution notice with each exported PDF.
	p.pdf.SetInfo(gopdf.PdfInfo{Title: "Lame - Dokumen transaksi", Creator: "Lame", Subject: fontLicense})
	var e error
	p.logo, e = gopdf.ImageHolderByBytes(wordmark)
	if e != nil {
		return nil, ErrPDFRender
	}
	p.page()
	if c.Source.AdjustmentID != "" {
		p.paragraph("VERSI PENGGANTI - PENYESUAIAN "+c.Source.AdjustmentKind, true, 12)
		p.field("Versi sebelumnya", c.Source.PriorVersionID)
		p.field("ID penyesuaian", c.Source.AdjustmentID)
	}
	party := "Pemasok"
	if c.Party.Kind == "CUSTOMER" {
		party = "Pelanggan"
	}
	if c.Party.Name != nil {
		p.paragraph(party+": "+*c.Party.Name, true, 12)
	}
	p.field("ID "+strings.ToLower(party), c.Party.ID)
	if c.Party.Phone != nil {
		p.field("Telepon historis", *c.Party.Phone)
	}
	if c.Party.Address != nil && *c.Party.Address != "" {
		p.field("Alamat historis", *c.Party.Address)
	}
	if c.Party.Revision > 0 {
		p.field("Revisi pihak", strconv.FormatInt(c.Party.Revision, 10))
	}
	p.field("ID usaha", c.BusinessID)
	p.field("Sumber transaksi", c.Source.ID)
	if c.Source.VersionID != "" {
		p.field("Versi / review", c.Source.VersionID)
	}
	if c.Source.OperationID != "" {
		p.field("ID operasi", c.Source.OperationID)
	}
	p.field("Aktor pencatatan", c.ActorID)
	timeLabel := "Diterima server (UTC)"
	if c.TimeBasis == "SERVER_VERSION_CREATED" {
		timeLabel = "Versi dibuat server (UTC; sebelum API)"
	}
	p.field(timeLabel, c.AcceptedAt)
	if c.OccurredAt != "" {
		p.field("Waktu dilaporkan perangkat (metadata audit)", c.OccurredAt)
	}
	if c.Reason != "" {
		p.field("Alasan pencatatan", c.Reason)
	}
	p.space(12)
	if c.Commercial != nil {
		v := c.Commercial
		p.paragraph("Rincian barang", true, 14)
		p.table = true
		if len(v.Items) == 0 {
			p.paragraph("Tidak ada barang aktif pada versi pengganti ini.", false, 11)
		}
		for n, i := range v.Items {
			p.ensure(80)
			label := func(name *string, id string) string {
				if name != nil && *name != "" {
					return *name
				}
				return "ID " + id
			}
			p.paragraph(fmt.Sprintf("%d. %s / %s", n+1, label(i.CommodityName, i.CommodityID), label(i.GradeName, i.GradeID)), true, 11)
			p.field("Segmen", i.SegmentID)
			if i.CommodityName != nil {
				p.field("ID komoditas", i.CommodityID)
			}
			if i.GradeName != nil {
				p.field("ID grade", i.GradeID)
			}
			if i.PriceVersionID != "" {
				p.field("Versi harga", i.PriceVersionID)
			}
			p.numericRow(kg(i.Grams), rupiah(i.RupiahPerKg), rupiah(i.SubtotalRupiah))
			if i.RupiahPerKg == 0 {
				p.paragraph("Harga nol dikonfirmasi: "+i.PriceReason, false, 11)
			} else if i.PriceReason != "" {
				p.field("Alasan harga", i.PriceReason)
			}
			p.space(8)
			p.rule()
			p.space(8)
		}
		p.table = false
		p.ensure(100)
		p.field("Berat total", kg(v.TotalGrams)+" kg")
		p.paragraph("Total: "+rupiah(v.GrandTotalRupiah), true, 18)
		if v.DeltaRupiah != nil {
			p.paragraph("Perubahan nilai: "+signedRupiah(*v.DeltaRupiah), true, 12)
		}
		p.paragraph("Pembulatan half-up sekali per segmen; sisa 500/1.000 atau lebih dibulatkan naik. Total adalah jumlah subtotal segmen.", false, 10)
		p.field("Kebijakan pembulatan", v.RoundingPolicy)
		if c.Kind == SaleFinal {
			p.paragraph("Nota ini membuktikan penjualan tercatat, bukan bahwa seluruh piutang telah lunas.", false, 11)
		}
	} else if c.PaymentRupiah != nil {
		p.paragraph("Jumlah pembayaran dicatat", true, 12)
		p.paragraph(rupiah(*c.PaymentRupiah), true, 22)
		p.paragraph("Bukti pencatatan transaksi dalam Lame. Bukan konfirmasi transfer bank, saldo akhir, atau pelunasan seluruh utang/piutang.", false, 11)
	} else {
		return nil, ErrIncomplete
	}
	p.space(12)
	// Keep the short audit reference block together, including its disclaimer,
	// instead of leaving a single trailing line on an otherwise empty page.
	p.ensure(160)
	p.paragraph("Referensi dokumen", true, 12)
	if c.Source.SessionID != "" {
		p.field("Sesi timbang", c.Source.SessionID)
	}
	if c.Source.WeighingVersionID != "" {
		p.field("Versi sumber timbang", c.Source.WeighingVersionID)
	}
	p.field("Canonical", CanonicalVersion)
	p.field("SHA-256 konten sumber", d.Digest())
	p.paragraph("Checksum konten, bukan tanda tangan digital. Dokumen dibuat sesuai versi sumber; tidak merupakan penerbitan invoice legal.", false, 10)
	if p.err != nil {
		return nil, p.err
	}
	for n := 1; n <= p.pdf.GetNumberOfPages(); n++ {
		if e := p.pdf.SetPage(n); e != nil {
			return nil, ErrPDFRender
		}
		p.font(false, 9)
		p.draw(pageMargin, 807, "Lame | Dokumen transaksi")
		p.draw(440, 807, fmt.Sprintf("Halaman %d / %d", n, p.pdf.GetNumberOfPages()))
	}
	if p.err != nil {
		return nil, p.err
	}
	b := &pdfBuffer{ctx: ctx, max: maxBytes}
	_, e = p.pdf.WriteTo(b)
	// GoPDF's writer can ignore an inner writer error; inspect our bounded sink.
	if b.err != nil {
		return nil, b.err
	}
	if e != nil {
		return nil, ErrPDFRender
	}
	return b.Bytes(), nil
}

// Semantic brand/text/border tokens from DESIGN_TOKENS.md; only geometry uses
// float64. Fonts and logo are embedded, never searched on a host filesystem.
type pdfLayout struct {
	pdf           gopdf.GoPdf
	ctx           context.Context
	logo          gopdf.ImageHolder
	title, source string
	y             float64
	maxPages      int
	table         bool
	err           error
}

func (p *pdfLayout) font(bold bool, size int) {
	if p.err != nil {
		return
	}
	name := "body"
	if bold {
		name = "strong"
	}
	p.err = p.pdf.SetFont(name, "", size)
	p.pdf.SetTextColor(44, 44, 44)
}
func (p *pdfLayout) draw(x, y float64, s string) {
	if p.err != nil {
		return
	}
	p.pdf.SetXY(x, y)
	p.err = p.pdf.Text(s)
}
func (p *pdfLayout) page() {
	if p.err != nil {
		return
	}
	if p.pdf.GetNumberOfPages() >= p.maxPages {
		p.err = ErrPDFLimit
		return
	}
	if p.err = p.ctx.Err(); p.err != nil {
		return
	}
	p.pdf.AddPage()
	p.err = p.pdf.ImageByHolder(p.logo, pageMargin, 32, &gopdf.Rect{W: 104, H: 104.0 * 396 / 1138})
	p.font(true, 17)
	lines := p.wrap(p.title, 375)
	for i, s := range lines {
		p.draw(168, 48+float64(i)*22, s)
	}
	p.font(false, 9)
	p.draw(pageMargin, 94, "Sumber: "+p.source)
	p.pdf.SetStrokeColor(235, 87, 87)
	p.pdf.SetLineWidth(2)
	p.pdf.Line(pageMargin, 103, pageMargin+bodyWidth, 103)
	p.y = bodyTop
	if p.table {
		p.paragraph("Rincian barang (lanjutan)", true, 11)
	}
}
func (p *pdfLayout) ensure(h float64) {
	if p.err == nil && p.y+h > bodyBottom {
		p.page()
	}
}
func (p *pdfLayout) space(h float64) { p.y += h }
func (p *pdfLayout) rule() {
	if p.err != nil {
		return
	}
	p.pdf.SetStrokeColor(221, 227, 234)
	p.pdf.SetLineWidth(0.5)
	p.pdf.Line(pageMargin, p.y, pageMargin+bodyWidth, p.y)
}
func (p *pdfLayout) wrap(s string, width float64) []string {
	if p.err != nil {
		return nil
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\t", "    ")
	for _, r := range s {
		if r == '\n' {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			p.err = ErrPDFText
			return nil
		}
		ok, e := p.pdf.IsCurrFontContainGlyph(r)
		if e != nil || !ok {
			p.err = ErrPDFText
			return nil
		}
	}
	if s == "" {
		return []string{""}
	}
	lines, e := p.pdf.SplitTextWithWordWrap(s, width)
	if e != nil {
		p.err = ErrPDFRender
		return nil
	}
	return lines
}
func (p *pdfLayout) paragraph(s string, bold bool, size int) {
	p.font(bold, size)
	lines := p.wrap(s, bodyWidth)
	step := lineHeight
	if size > 12 {
		step = float64(size) + 6
	}
	for _, s := range lines {
		p.ensure(step)
		p.font(bold, size)
		p.draw(pageMargin, p.y+float64(size), s)
		p.y += step
		if p.err == nil {
			p.err = p.ctx.Err()
		}
	}
	p.space(4)
}
func (p *pdfLayout) field(k, v string) { p.paragraph(k+": "+v, false, 10) }
func (p *pdfLayout) numericRow(weight, price, total string) {
	p.ensure(44)
	p.font(false, 10)
	for j, s := range []string{"Berat (kg)", "Harga / kg", "Subtotal"} {
		p.draw(pageMargin+float64(j)*bodyWidth/3, p.y+10, s)
	}
	p.y += 18
	p.font(true, 11)
	for j, s := range []string{weight, price, total} {
		w, e := p.pdf.MeasureTextWidth(s)
		if e != nil {
			p.err = ErrPDFRender
			return
		}
		if w > bodyWidth/3-8 {
			p.err = ErrPDFLimit
			return
		}
		p.draw(pageMargin+float64(j)*bodyWidth/3, p.y+11, s)
	}
	p.y += 22
}

// Formatting never converts a quantity to floating point, including MinInt64.
func grouped(n int64) string {
	s := strconv.FormatInt(n, 10)
	sign := ""
	if s[0] == '-' {
		sign = "-"
		s = s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return sign + s
}
func rupiah(n int64) string { return "Rp" + grouped(n) }
func signedRupiah(n int64) string {
	if n >= 0 {
		return "+Rp" + grouped(n)
	}
	return "-Rp" + strings.TrimPrefix(grouped(n), "-")
}
func kg(n int64) string { return grouped(n/1000) + fmt.Sprintf(",%03d", n%1000) }

type pdfBuffer struct {
	buf bytes.Buffer
	ctx context.Context
	max int
	err error
}

func (b *pdfBuffer) Bytes() []byte { return b.buf.Bytes() }
func (b *pdfBuffer) Write(v []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	if b.err = b.ctx.Err(); b.err != nil {
		return 0, b.err
	}
	if len(v) > b.max-b.buf.Len() {
		b.err = ErrPDFLimit
		return 0, b.err
	}
	return b.buf.Write(v)
}
