//go:build integration

package purchase

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"lame.local/backend/internal/ownerops"
	"lame.local/backend/internal/platform/httpapi"
	"lame.local/backend/internal/supplierledger"
)

func ownerHTTP(t *testing.T, pool *pgxpool.Pool, token, query string, extra http.Header, want int) (ownerops.Overview, *httptest.ResponseRecorder) {
	t.Helper()
	var logs bytes.Buffer
	h := httpapi.New(pool, slog.New(slog.NewJSONHandler(&logs, nil)), ownerops.Service{Store: ownerops.Store{Pool: pool}}.Register)
	r := httptest.NewRequest("GET", "/v1/owner/overview"+query, nil)
	r.Header = extra.Clone()
	if r.Header == nil {
		r.Header = http.Header{}
	}
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("overview status %d expected %d: %s", w.Code, want, w.Body.String())
	}
	for _, values := range r.Header {
		for _, v := range values {
			if strings.HasPrefix(v, "Bearer ") && (strings.Contains(logs.String(), v[7:]) || strings.Contains(w.Body.String(), v[7:])) {
				t.Fatal("bearer exposed")
			}
		}
	}
	var out ownerops.Overview
	if want == 200 {
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
	} else {
		var doc map[string]json.RawMessage
		if e := json.Unmarshal(w.Body.Bytes(), &doc); e != nil || len(doc) != 1 || doc["error"] == nil {
			t.Fatal("partial error response", w.Body.String())
		}
	}
	return out, w
}

func TestOwnerOverviewHTTPPrimaryAndIndependentGrants(t *testing.T) {
	f, _ := ownerFixture(t)
	f.create()
	o, _ := ownerHTTP(t, f.pool, f.token, "", nil, 200)
	if o.BusinessID != ident(1) || o.ObservedAt.IsZero() || o.Snapshot == "" || o.Purchases.Status != ownerops.Available || len(o.NeedsAttention) != 1 || o.SupplierFinance.Status != ownerops.AccessRequired || o.SupplierFinance.Data != nil || o.SupplierFinance.ObservedAt != nil {
		t.Fatal(o)
	}
	ownerHTTP(t, f.pool, strings.Repeat("x", 64), "", nil, 401)
	ownerHTTP(t, f.pool, f.fieldToken, "", nil, 403)
	ownerHTTP(t, f.pool, f.token, "?actor_id="+f.owner.UserID, nil, 400)
	ownerHTTP(t, f.pool, f.token, "", http.Header{"X-Lame-Purchase-Authorization": {"Bearer " + f.token}}, 400)
	admin := f.grant("ADMIN", "")
	if a, _ := ownerHTTP(t, f.pool, admin.Token, "", nil, 200); a.Purchases.Status != ownerops.Available {
		t.Fatal(a)
	}
	write := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"payment.record"}, time.Hour/2)
	o, _ = ownerHTTP(t, f.pool, write.Token, "", nil, 200)
	if o.SupplierFinance.Status != ownerops.AccessRequired || o.Purchases.Status != ownerops.AccessRequired || len(o.NeedsAttention) != 0 {
		t.Fatal("write scope leaked", o)
	}
	fin := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"finance.read"}, time.Hour/2)
	stock := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Hour/2)
	headers := http.Header{"X-Lame-Finance-Authorization": {"Bearer " + fin.Token}, "X-Lame-Inventory-Authorization": {"Bearer " + stock.Token}}
	o, _ = ownerHTTP(t, f.pool, f.token, "", headers, 200)
	if o.SupplierFinance.Status != ownerops.Inactive || o.Inventory.Status != ownerops.Inactive || o.SupplierFinance.Data != nil || o.Inventory.Data != nil || o.CustomerReceivables.Status != ownerops.AccessRequired {
		t.Fatal(o)
	}
	// Every module can supply primary identity, without granting other reads.
	o, _ = ownerHTTP(t, f.pool, stock.Token, "", http.Header{"X-Lame-Purchase-Authorization": {"Bearer " + f.token}}, 200)
	if o.Inventory.Status != ownerops.Inactive || o.Purchases.Status != ownerops.Available || o.SupplierFinance.Status != ownerops.AccessRequired {
		t.Fatal(o)
	}
	other := financeGrant(t, f, admin.UserID, "ADMIN", []string{"finance.read"}, time.Hour/2)
	headers.Set("X-Lame-Finance-Authorization", "Bearer "+other.Token)
	o, _ = ownerHTTP(t, f.pool, f.token, "", headers, 200)
	if o.SupplierFinance.Status != ownerops.AccessRequired || o.SupplierFinance.Data != nil || o.SupplierFinance.ObservedAt != nil {
		t.Fatal("different actor exposed", o)
	}
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO businesses(id,name) VALUES('%s','foreign'); INSERT INTO memberships(business_id,user_id,role) VALUES('%s','%s','OWNER')`, ident(99), ident(99), f.owner.UserID))
	foreign := stockGrant(t, f, ident(99), f.owner.UserID, "OWNER", time.Hour/2)
	headers.Set("X-Lame-Inventory-Authorization", "Bearer "+foreign.Token)
	o, _ = ownerHTTP(t, f.pool, f.token, "", headers, 200)
	if o.Inventory.Status != ownerops.AccessRequired || o.Inventory.Data != nil || o.Inventory.ObservedAt != nil {
		t.Fatal("foreign cutover leaked", o)
	}
	headers.Set("X-Lame-Finance-Authorization", "Bearer "+strings.Repeat("z", 64))
	o, _ = ownerHTTP(t, f.pool, f.token, "", headers, 200)
	if o.SupplierFinance.Status != ownerops.AccessRequired {
		t.Fatal(o)
	}
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE supplier_finance_device_grants SET revoked_at=clock_timestamp() WHERE business_id='%s' AND device_id='%s'`, ident(1), fin.DeviceID))
	ownerHTTP(t, f.pool, fin.Token, "", nil, 403)
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE weighing_devices SET revoked=true WHERE business_id='%s' AND id='%s'`, ident(1), f.owner.DeviceID))
	ownerHTTP(t, f.pool, f.token, "", nil, 401)
}

func TestOwnerOverviewHTTPExactValuesReferencesAndFilter(t *testing.T) {
	f, _ := ownerFixture(t)
	fin := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"finance.read"}, time.Hour/2)
	stock := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Hour/2)
	const exact int64 = 9007199254740993
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.OpeningPolicy, []supplierledger.OpeningInput{{SupplierID: ident(3), Payable: -exact, Advance: 7, Reason: "fixture"}}))
	inventoryActivate(t, f, exact)
	f.create()
	f.correction(50200, false)
	headers := http.Header{"X-Lame-Purchase-Authorization": {"Bearer " + f.token}, "X-Lame-Inventory-Authorization": {"Bearer " + stock.Token}}
	o, w := ownerHTTP(t, f.pool, fin.Token, "?source=PURCHASE&code=PURCHASE_SOURCE_CHANGED", headers, 200)
	if (*o.SupplierFinance.Data)[0].NetRupiah != -exact-7 || (*o.Inventory.Data)[0].Grams != exact || len(o.NeedsAttention) != 1 || o.NeedsAttention[0].ID != f.purchaseID || o.NeedsAttention[0].SourceID != ident(2) || o.NeedsAttention[0].VersionID != f.sourceID {
		t.Fatal(o)
	}
	if !strings.Contains(w.Body.String(), `"grams":9007199254740993`) || !strings.Contains(w.Body.String(), `"payable_rupiah":-9007199254740993`) || strings.Contains(w.Body.String(), "ObservedAt") || !o.SupplierFinance.ObservedAt.Equal(*o.Inventory.ObservedAt) {
		t.Fatal(w.Body.String())
	}
	o, _ = ownerHTTP(t, f.pool, fin.Token, "?source=SALE", headers, 200)
	if len(o.NeedsAttention) != 0 || o.Purchases.Data == nil {
		t.Fatal("filter altered sections")
	}
	// Strict malformed and duplicate query/header failures contain no source data.
	for _, query := range []string{"?source=PURCHASE&source=SALE", "?code=PURCHASE_UNFINALIZED&code=PURCHASE_SOURCE_CHANGED", "?business_id=" + ident(99)} {
		ownerHTTP(t, f.pool, fin.Token, query, headers, 400)
	}
	headers.Add("X-Lame-Purchase-Authorization", "Bearer "+f.token)
	ownerHTTP(t, f.pool, fin.Token, "", headers, 400)
}

func TestOwnerOverviewHTTPResultLimitNoPartialResponse(t *testing.T) {
	f, _ := ownerFixture(t)
	_, e := f.pool.Exec(context.Background(), `INSERT INTO weighing_sessions(business_id,id,supplier_id,user_id,device_id,state,revision,started_at) SELECT $1,gen_random_uuid(),$2,$3,$4,'DRAFT',1,now() FROM generate_series(1,10000)`, ident(1), ident(3), ident(21), ident(20))
	if e != nil {
		t.Fatal(e)
	}
	_, w := ownerHTTP(t, f.pool, f.token, "", nil, 422)
	if !strings.Contains(w.Body.String(), "OVERVIEW_LIMIT_EXCEEDED") || strings.Contains(w.Body.String(), "10001") {
		t.Fatal(w.Body.String())
	}
}

func TestOwnerOverviewHTTPWriteOnlyPrimaryExpiry(t *testing.T) {
	f, _ := ownerFixture(t)
	primary := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"payment.record"}, 5*time.Second)
	tr := &ownerTrace{reached: make(chan struct{}), release: make(chan struct{})}
	cfg := f.pool.Config()
	cfg.ConnConfig.Tracer = tr
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	mux := http.NewServeMux()
	ownerops.Service{Store: ownerops.Store{Pool: pool}}.Register(mux)
	r := httptest.NewRequest("GET", "/v1/owner/overview", nil)
	r.Header.Set("Authorization", "Bearer "+primary.Token)
	r.Header.Set("X-Lame-Purchase-Authorization", "Bearer "+f.token)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { mux.ServeHTTP(w, r); close(done) }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	select {
	case <-tr.reached:
	case <-ctx.Done():
		close(tr.release)
		t.Fatal(ctx.Err())
	}
	_, e = f.pool.Exec(ctx, `SELECT pg_sleep(GREATEST(EXTRACT(EPOCH FROM ($1::timestamptz-clock_timestamp())),0)::double precision+0.02)`, primary.ExpiresAt)
	close(tr.release)
	if e != nil {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if w.Code != 403 || strings.Contains(w.Body.String(), "business_id") || strings.Contains(w.Body.String(), "purchases") {
		t.Fatal("expired primary returned data", w.Code, w.Body.String())
	}
	ownerHTTP(t, f.pool, primary.Token, "", nil, 403)
}

type ownerIdentityTrace struct{ reached, release chan struct{} }

func (tr *ownerIdentityTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(d.SQL, "SELECT id::text,statement_timestamp()") {
		close(tr.reached)
		select {
		case <-tr.release:
		case <-ctx.Done():
		}
	}
	return ctx
}
func (*ownerIdentityTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestOwnerOverviewHTTPRevocationBetweenIdentityAndSnapshot(t *testing.T) {
	f, _ := ownerFixture(t)
	tr := &ownerIdentityTrace{make(chan struct{}), make(chan struct{})}
	cfg := f.pool.Config()
	cfg.ConnConfig.Tracer = tr
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	mux := http.NewServeMux()
	ownerops.Service{Store: ownerops.Store{Pool: pool}}.Register(mux)
	r := httptest.NewRequest("GET", "/v1/owner/overview", nil)
	r.Header.Set("Authorization", "Bearer "+f.token)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { mux.ServeHTTP(w, r); close(done) }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	select {
	case <-tr.reached:
	case <-ctx.Done():
		close(tr.release)
		t.Fatal(ctx.Err())
	}
	_, e = f.pool.Exec(ctx, `UPDATE weighing_devices SET revoked=true WHERE business_id=$1 AND id=$2`, ident(1), f.owner.DeviceID)
	close(tr.release)
	if e != nil {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if w.Code != 403 || strings.Contains(w.Body.String(), "snapshot_id") {
		t.Fatal("lookup-to-read revocation escaped", w.Code, w.Body.String())
	}
}
