package platformadmin

import (
	"math"
	"testing"
)

func TestBillingExactAmountAndConfirmation(t *testing.T) {
	for _, v := range []struct {
		total, paid, want int64
		bad               bool
	}{{math.MaxInt64, math.MaxInt64 - 1, 1, false}, {0, 0, 0, false}, {1005, 705, 300, false}, {1, 2, 0, true}, {-1, 0, 0, true}, {1, -1, 0, true}} {
		got, e := invoiceRemainder(v.total, v.paid)
		if (e != nil) != v.bad || got != v.want {
			t.Fatal(v, got, e)
		}
	}
	r := InvoicePaymentRequest{newID(), newID(), "9223372036854775807", "BANK_TRANSFER", "bank:unique-evidence", true, "Actual payment recorded"}
	if !r.valid() {
		t.Fatal("exact max amount rejected")
	}
	for _, bad := range []string{"0", "-1", "1.5", "1e3", "01", "9223372036854775808"} {
		r.AmountRupiah = bad
		if r.valid() {
			t.Fatal("accepted", bad)
		}
	}
	r.AmountRupiah = "1"
	r.PaymentReceivedConfirmed = false
	if r.valid() {
		t.Fatal("unconfirmed payment")
	}
	r.PaymentReceivedConfirmed = true
	r.EvidenceReference = " bank:id "
	if r.valid() {
		t.Fatal("ambiguous proof")
	}
}
