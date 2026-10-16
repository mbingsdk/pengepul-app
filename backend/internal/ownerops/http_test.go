package ownerops

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestOverviewStrictTransport(t *testing.T) {
	token := strings.Repeat("a", 64)
	for _, raw := range []string{"source=SALE&source=SALE", "code=SALE_UNFINALIZED&code=SALE_UNFINALIZED", "actor_id=owner", "business_id=tenant", "role=OWNER", "token=" + token, "source=", "source=OFFLINE", "code=OVERDUE", "source=%zz", "source=SALE;code=x", strings.Repeat("x", 1025)} {
		if _, e := parseFilter(raw); !errors.Is(e, ErrInvalid) {
			t.Fatal("accepted query", raw, e)
		}
	}
	if f, e := parseFilter("source=SALE&code=SALE_REVIEW_STALE"); e != nil || f.Source != "SALE" || f.Code != "SALE_REVIEW_STALE" {
		t.Fatal(f, e)
	}
	for _, h := range []http.Header{
		{"Authorization": {"Bearer " + token, "Bearer " + token}},
		{"Authorization": {"Bearer " + token}, "authorization": {"Bearer " + token}},
		{"Authorization": {"Bearer " + token + ", Bearer " + token}},
		{"Authorization": {"Bearer  " + token}}, {"Authorization": {"Bearer\t" + token}},
		{"Authorization": {"Bearer " + token + " "}}, {"Authorization": {"Bearer " + strings.Repeat("a", 257)}},
		{"Authorization": {"Basic " + token}}, {"Authorization": {""}}, {"Authorization": {"Bearer short"}},
	} {
		if _, e := credential(h, "Authorization", true); e == nil {
			t.Fatal("ambiguous credential accepted")
		}
	}
	if _, e := credential(http.Header{}, "Authorization", true); !errors.Is(e, errUnauthorized) {
		t.Fatal(e)
	}
	if v, e := credential(http.Header{}, "X-Lame-Sales-Authorization", false); e != nil || v != "" {
		t.Fatal(e)
	}
	if v, e := credential(http.Header{"Authorization": {"bearer " + token}}, "Authorization", true); e != nil || v != token {
		t.Fatal(e)
	}
	// Malformed transport must fail before opening a database connection.
	mux := http.NewServeMux()
	Service{}.Register(mux)
	for _, tc := range []struct {
		method, path string
		header       http.Header
		body         string
		status       int
	}{
		{"GET", "/v1/owner/overview", http.Header{}, "", 401},
		{"GET", "/v1/owner/overview?token=" + token, http.Header{}, "", 400},
		{"GET", "/v1/owner/overview", http.Header{"Authorization": {"Bearer " + token}, "X-Lame-Finance-Authorization": {"Bearer " + token, "Bearer " + token}}, "", 400},
		{"POST", "/v1/owner/overview", http.Header{}, "", 405},
		{"HEAD", "/v1/owner/overview", http.Header{}, "", 405},
		{"GET", "/v1/owner/overview", http.Header{}, "{}", 400},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header = tc.header
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), token) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestOverviewFailureNeverSerializesPartialData(t *testing.T) {
	partial := Overview{BusinessID: "private-tenant", Snapshot: "private-snapshot"}
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrLimit, 422, "OVERVIEW_LIMIT_EXCEEDED"}, {ErrOverflow, 422, "INTEGER_OVERFLOW"},
		{&pgconn.PgError{Code: "40001", Message: "private SQL"}, 409, "RETRY_REQUIRED"},
		{&pgconn.PgError{Code: "40P01"}, 409, "RETRY_REQUIRED"},
		{&pgconn.PgError{Code: "22003"}, 422, "INTEGER_OVERFLOW"},
		{context.DeadlineExceeded, 503, "UNAVAILABLE"}, {errors.New("secret-token"), 503, "UNAVAILABLE"}, {ErrForbidden, 403, "FORBIDDEN"},
	} {
		w := httptest.NewRecorder()
		writeResult(w, partial, tc.err)
		var body map[string]json.RawMessage
		if e := json.Unmarshal(w.Body.Bytes(), &body); e != nil || w.Code != tc.status || len(body) != 1 || body["error"] == nil || !strings.Contains(string(body["error"]), tc.code) || strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "secret-token") {
			t.Fatal(w.Code, w.Body.String(), e)
		}
	}
	partial.ObservedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) // JSON RFC3339 serialization failure.
	w := httptest.NewRecorder()
	writeResult(w, partial, nil)
	if w.Code != 500 || strings.Contains(w.Body.String(), "private") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestOverviewJSONExactIntegersAndUnavailableShape(t *testing.T) {
	at := time.Date(2026, 10, 16, 1, 2, 3, 123, time.UTC)
	positions := []SupplierPosition{{Reference: Reference{BusinessID: "b", Kind: "SUPPLIER_LEDGER", ID: "supplier"}, PayableRupiah: math.MinInt64, AdvanceRupiah: 0, NetRupiah: math.MinInt64}}
	stocks := []Stock{{Reference: Reference{BusinessID: "b", Kind: "INVENTORY_MOVEMENTS", ID: "commodity"}, GradeID: "grade", Grams: math.MaxInt64}}
	empty := []Activity{}
	o := Overview{BusinessID: "b", ObservedAt: at, Snapshot: "1:2:", Weighing: Section[[]Activity]{Status: Available, ObservedAt: &at, Data: &empty}, Purchases: Section[[]Activity]{Status: AccessRequired}, Sales: Section[[]Activity]{Status: AccessRequired}, SupplierFinance: Section[[]SupplierPosition]{Status: Available, ObservedAt: &at, Data: &positions}, Inventory: Section[[]Stock]{Status: Available, ObservedAt: &at, Data: &stocks}, CustomerReceivables: Section[[]Receivable]{Status: Inactive, ObservedAt: &at}, NeedsAttention: []Attention{}}
	w := httptest.NewRecorder()
	writeResult(w, o, nil)
	var doc map[string]any
	d := json.NewDecoder(w.Body)
	d.UseNumber()
	if e := d.Decode(&doc); e != nil {
		t.Fatal(e)
	}
	if w.Code != 200 || doc["snapshot_id"] != "1:2:" || doc["business_id"] != "b" || len(doc) != 10 {
		t.Fatal(doc)
	}
	if _, e := time.Parse(time.RFC3339Nano, doc["observed_at"].(string)); e != nil {
		t.Fatal(e)
	}
	if doc["purchases"].(map[string]any)["data"] != nil || doc["purchases"].(map[string]any)["observed_at"] != nil || len(doc["weighing"].(map[string]any)["data"].([]any)) != 0 {
		t.Fatal(doc)
	}
	if doc["inventory"].(map[string]any)["data"].([]any)[0].(map[string]any)["grams"].(json.Number).String() != "9223372036854775807" || doc["supplier_finance"].(map[string]any)["data"].([]any)[0].(map[string]any)["payable_rupiah"].(json.Number).String() != "-9223372036854775808" {
		t.Fatal(doc)
	}
}
