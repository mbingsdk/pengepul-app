package weighing

import (
	"crypto/rand"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

const MaxEntries = 10000

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func ValidID(id string) bool { return uuidPattern.MatchString(id) }
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

type Fault struct {
	Code    string
	Message string
}

func (f *Fault) Error() string     { return f.Code }
func invalid(message string) error { return &Fault{"INVALID", message} }
func conflict() error {
	return &Fault{"CONFLICT", "Data berubah. Perlu diperiksa sebelum dikirim kembali."}
}

type Operation struct {
	OperationID  string    `json:"operation_id"`
	BusinessID   string    `json:"business_id"`
	DeviceID     string    `json:"device_id"`
	EntityID     string    `json:"entity_id"`
	SessionID    string    `json:"session_id"`
	BaseRevision int64     `json:"base_revision"`
	Kind         string    `json:"kind"`
	OccurredAt   time.Time `json:"occurred_at"`
	Payload      Payload   `json:"payload"`
}
type Payload struct {
	Kind             string  `json:"kind"`
	ParentID         *string `json:"parent_id"`
	Name             string  `json:"name"`
	Code             string  `json:"code"`
	Phone            string  `json:"phone"`
	Address          string  `json:"address"`
	Note             string  `json:"note"`
	Active           bool    `json:"active"`
	SortOrder        int32   `json:"sort_order"`
	SupplierID       string  `json:"supplier_id"`
	ExpectedCount    *int32  `json:"expected_count"`
	Notes            string  `json:"notes"`
	SequenceNumber   int32   `json:"sequence_number"`
	CommodityID      string  `json:"commodity_id"`
	GradeID          string  `json:"grade_id"`
	PresetID         *string `json:"preset_id"`
	GrossWeightGrams int64   `json:"gross_weight_grams"`
	TareWeightGrams  int64   `json:"tare_weight_grams"`
	NetWeightGrams   int64   `json:"net_weight_grams"`
	EntryID          string  `json:"entry_id"`
	Status           string  `json:"status"`
	Reason           string  `json:"reason"`
}
type Receipt struct {
	OperationID string `json:"operation_id"`
	EntityID    string `json:"entity_id"`
	Revision    int64  `json:"revision"`
	State       string `json:"state"`
}

func (o Operation) Validate() error {
	for _, id := range []string{o.OperationID, o.BusinessID, o.DeviceID, o.EntityID} {
		if !ValidID(id) {
			return invalid("Identitas data tidak valid.")
		}
	}
	if o.BaseRevision < 0 || o.BaseRevision == math.MaxInt64 || o.OccurredAt.IsZero() {
		return invalid("Versi atau waktu data tidak valid.")
	}
	if o.Kind != "catalog.save" && o.Kind != "session.create" && !ValidID(o.SessionID) {
		return invalid("Sesi tidak valid.")
	}
	return nil
}
func Net(gross, tare int64) (int64, error) {
	if gross < 0 || tare < 0 || tare > gross {
		return 0, invalid("Berat harus positif atau nol, dan tara tidak boleh melebihi bruto.")
	}
	return gross - tare, nil
}

type Weight struct {
	Gross, Tare, Net int64
	Canceled         bool
}
type Totals struct {
	Count int   `json:"count"`
	Gross int64 `json:"gross_weight_grams"`
	Tare  int64 `json:"tare_weight_grams"`
	Net   int64 `json:"net_weight_grams"`
}

func Sum(weights []Weight) (Totals, error) {
	var t Totals
	for _, w := range weights {
		n, err := Net(w.Gross, w.Tare)
		if err != nil || n != w.Net {
			return t, invalid("Berat tidak valid.")
		}
		if w.Canceled {
			continue
		}
		if t.Gross > math.MaxInt64-w.Gross || t.Tare > math.MaxInt64-w.Tare || t.Net > math.MaxInt64-w.Net {
			return t, invalid("Total berat terlalu besar.")
		}
		t.Count++
		t.Gross += w.Gross
		t.Tare += w.Tare
		t.Net += w.Net
	}
	return t, nil
}
func Transition(state, command string, count int) (string, error) {
	switch command {
	case "entry.add":
		if state == "DRAFT" || state == "IN_PROGRESS" {
			return "IN_PROGRESS", nil
		}
	case "entry.correct":
		if state == "FINALIZED" {
			return state, nil
		}
		if state == "DRAFT" || state == "IN_PROGRESS" || state == "REVIEW" {
			return "IN_PROGRESS", nil
		}
	case "session.review":
		if state == "IN_PROGRESS" && count > 0 {
			return "REVIEW", nil
		}
	case "session.resume":
		if state == "REVIEW" {
			return "IN_PROGRESS", nil
		}
	case "session.finalize":
		if state == "REVIEW" && count > 0 {
			return "FINALIZED", nil
		}
	case "session.cancel":
		if state == "DRAFT" || state == "IN_PROGRESS" || state == "REVIEW" {
			return "CANCELED", nil
		}
	}
	return "", &Fault{"CONFLICT", "Status sesi tidak mengizinkan perubahan ini."}
}
func validateCatalog(p Payload) error {
	if strings.TrimSpace(p.Name) == "" || len(p.Name) > 160 || len(p.Code) > 40 || len(p.Phone) > 40 || len(p.Address) > 500 || len(p.Note) > 1000 {
		return invalid("Nama wajib diisi; isian terlalu panjang.")
	}
	switch p.Kind {
	case "SUPPLIER", "COMMODITY", "PRESET":
		if p.ParentID != nil {
			return invalid("Kategori induk tidak valid.")
		}
	case "GRADE":
		if p.ParentID == nil || !ValidID(*p.ParentID) {
			return invalid("Pilih komoditas untuk kategori.")
		}
	default:
		return invalid("Jenis data tidak valid.")
	}
	if p.TareWeightGrams < 0 || (p.Kind != "PRESET" && p.TareWeightGrams != 0) {
		return invalid("Tara tidak valid.")
	}
	return nil
}
