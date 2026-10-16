package salesapi

import (
	"fmt"
	"testing"
)

func TestStrictPaymentJSON(t *testing.T) {
	for _, amount := range []string{"null", "0", "-1", "1.0", "1e3", `"100"`, "9223372036854775808"} {
		var c Command
		raw := []byte(fmt.Sprintf(`{"business_id":"00000000-0000-4000-8000-000000000001","device_id":"00000000-0000-4000-8000-000000000002","operation_id":"00000000-0000-4000-8000-000000000003","reason":"received","payment":{"source_id":"00000000-0000-4000-8000-000000000004","customer_id":"00000000-0000-4000-8000-000000000005","amount_rupiah":%s,"occurred_at":"2026-10-16T00:00:00Z"}}`, amount))
		if decode(raw, &c) == nil && c.validate("PAYMENT") == nil {
			t.Fatalf("accepted %s", amount)
		}
	}
	for _, raw := range []string{`{"reason":"a","reason":"b"}`, `{"unknown":1}`, `{} {}`, `null`, `{"payment":null}`, `{"reason":null}`} {
		var c Command
		if decode([]byte(raw), &c) == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	var p Payment
	if e := decode([]byte(`{"source_id":"a","customer_id":"b","amount_rupiah":9007199254740993,"occurred_at":"2026-10-16T00:00:00Z"}`), &p); e != nil || p.Amount != 9007199254740993 {
		t.Fatal(p, e)
	}
}
