package supplierfinance

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"lame.local/backend/internal/supplierledger"
)

func TestFinancialRequestCanonicalExactIntegers(t *testing.T) {
	id := "abcdefab-abcd-abcd-abcd-abcdefabcdef"
	a := Operation{BusinessID: id, DeviceID: id, OperationID: id, SourceID: id, SupplierID: id, Kind: supplierledger.Payment, Amount: 9007199254740993, Reason: "Pembayaran terkonfirmasi", OccurredAt: time.Date(2026, 10, 13, 12, 0, 0, 123, time.FixedZone("WITA", 8*3600))}
	raw, e := json.Marshal(a)
	if e != nil {
		t.Fatal(e)
	}
	var b Operation
	if e = json.Unmarshal(raw, &b); e != nil || b.Amount != 9007199254740993 {
		t.Fatal("money lost precision", e, b.Amount)
	}
	b.BusinessID = strings.ToUpper(id)
	b.OccurredAt = b.OccurredAt.UTC()
	if e = a.validate(); e != nil {
		t.Fatal(e)
	}
	if e = b.validate(); e != nil {
		t.Fatal(e)
	}
	x, _ := requestBytes(a)
	y, _ := requestBytes(b)
	if string(x) != string(y) {
		t.Fatal("equivalent UUID/time representation changed request identity")
	}
	b.Amount = math.MaxInt64
	x, _ = requestBytes(b)
	var roundTrip Operation
	if e = json.Unmarshal(x, &roundTrip); e != nil || roundTrip.Amount != math.MaxInt64 {
		t.Fatal(e, roundTrip.Amount)
	}
}

func TestFinancialRequestRejectsAmbiguousOrOutOfRangeMoney(t *testing.T) {
	for _, value := range []string{`1.0`, `1e3`, `"1000"`, `9223372036854775808`, `-9223372036854775809`} {
		var op Operation
		if e := json.Unmarshal([]byte(`{"amount_rupiah":`+value+`}`), &op); e == nil {
			t.Fatalf("accepted %s", value)
		}
	}
	if _, e := normalizeID("abcdefabxabcdyabcdzabcdwabcdefabcdef"); e == nil {
		t.Fatal("accepted malformed UUID separators")
	}
}
