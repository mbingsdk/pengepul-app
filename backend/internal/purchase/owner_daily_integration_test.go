//go:build integration

package purchase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"lame.local/backend/internal/ownerops"
	"lame.local/backend/internal/supplierledger"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func dailyHTTP(t *testing.T, f *apiFixture, token, date string, headers http.Header, want int) ownerops.DailyReport {
	t.Helper()
	mux := http.NewServeMux()
	ownerops.Service{Store: ownerops.Store{Pool: f.pool}}.Register(mux)
	r := httptest.NewRequest("GET", "/v1/owner/daily-report?date="+date, nil)
	r.Header = headers.Clone()
	if r.Header == nil {
		r.Header = http.Header{}
	}
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var out ownerops.DailyReport
	if want == 200 {
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
	} else {
		var doc map[string]any
		json.Unmarshal(w.Body.Bytes(), &doc)
		if len(doc) != 1 || doc["error"] == nil {
			t.Fatal("partial result", doc)
		}
	}
	return out
}
func dailyDate() string {
	loc, _ := time.LoadLocation("Asia/Makassar")
	return time.Now().In(loc).Format("2006-01-02")
}
func dailyTotal(t *testing.T, o ownerops.DailyReport, section, kind string) ownerops.DailyTotal {
	t.Helper()
	s := o.Sections[section]
	if s.Data == nil {
		t.Fatal(s)
	}
	for _, v := range s.Data.Totals {
		if v.EventKind == kind {
			return v
		}
	}
	t.Fatalf("missing %s/%s", section, kind)
	return ownerops.DailyTotal{}
}
func TestOwnerDailyServerBoundariesAndAttention(t *testing.T) {
	f, _ := ownerFixture(t)
	f.create()
	// Real receipt schema; deliberately old device/session timestamps do not select the day.
	for k, at := range []string{"2026-10-18T15:59:59.999999Z", "2026-10-18T16:00:00Z", "2026-10-19T15:59:59.999999Z", "2026-10-19T16:00:00Z"} {
		_, e := f.pool.Exec(context.Background(), `INSERT INTO weighing_operations(business_id,operation_id,device_id,request_hash,result,accepted_at) VALUES($1,$2,$3,decode(repeat('ab',32),'hex'),jsonb_build_object('entity_id',$4::text,'state','FINALIZED'),$5::timestamptz)`, ident(1), ident(700+k), ident(20), ident(2), at)
		if e != nil {
			t.Fatal(e)
		}
	}
	o := dailyHTTP(t, f, f.token, "2026-10-19", nil, 200)
	if len(o.Sections["weighing"].Data.Events) != 2 || o.Start.Format(time.RFC3339) != "2026-10-18T16:00:00Z" || len(o.NeedsAttention) != 1 {
		t.Fatal(o)
	}

	// Report attribution uses the original session/entry/correction actor, not mutable device metadata.
	if _, e := f.pool.Exec(context.Background(), `UPDATE weighing_devices SET user_id=$1 WHERE business_id=$2 AND id=$3`, f.owner.UserID, ident(1), ident(20)); e != nil {
		t.Fatal(e)
	}
	attributed := dailyHTTP(t, f, f.token, "2026-10-19", nil, 200)
	for _, event := range attributed.Sections["weighing"].Data.Events {
		if event.ActorID != ident(21) {
			t.Fatal("actor rewritten by device metadata", event)
		}
	}
	old := dailyHTTP(t, f, f.token, "2000-01-01", nil, 200)
	if len(old.Sections["purchases"].Data.Events) != 0 || len(old.NeedsAttention) != 1 {
		t.Fatal("attention must be current", old)
	}
	for _, d := range []string{"2026-02-30", "2026-10-19&source=SALE", "2026-10-19&date=2026-10-20"} {
		dailyHTTP(t, f, f.token, d, nil, 400)
	}
}
func TestOwnerDailyPurchaseFinanceStockNoDoubleCounting(t *testing.T) {
	f, _ := ownerFixture(t)
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.Backfill, nil))
	inventoryActivate(t, f, 0)
	fin := financeGrant(t, f, f.owner.UserID, "OWNER", financeScopes, time.Hour/2)
	inv := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Hour/2)
	_, base, segment := ledgerExample(t, f)
	ledgerPriceAdjustment(t, f, base, segment, 9000)
	payment := financeOp(fin, supplierledger.Payment, 2000000)
	payment.OccurredAt = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	financeSend(t, f, fin, payment, "")
	financeSend(t, f, fin, payment, "")
	adv := financeOp(fin, supplierledger.Advance, 1000000)
	financeSend(t, f, fin, adv, "")
	apply := financeOp(fin, supplierledger.AdvanceApplication, 600000)
	apply.AdvanceKind = supplierledger.Advance
	apply.AdvanceSourceID = adv.SourceID
	financeSend(t, f, fin, apply, "")
	headers := http.Header{"X-Lame-Finance-Authorization": {"Bearer " + fin.Token}, "X-Lame-Inventory-Authorization": {"Bearer " + inv.Token}}
	before := ownerFingerprint(t, f)
	o := dailyHTTP(t, f, f.token, dailyDate(), headers, 200)
	if ownerFingerprint(t, f) != before {
		t.Fatal("report wrote data")
	}
	for _, c := range []struct {
		s, k string
		n, v int64
	}{{"purchases", "BASE_FINAL", 1, 8659700}, {"purchases", "ADJUSTMENT_PRICE", 1, 1082400}, {"supplier_finance", "PAYMENT", 1, 2000000}, {"supplier_finance", "ADVANCE", 1, 1000000}, {"supplier_finance", "ADVANCE_APPLICATION", 1, 600000}} {
		v := dailyTotal(t, o, c.s, c.k)
		if v.Count != c.n || v.Rupiah == nil || *v.Rupiah != c.v {
			t.Fatal(c, v)
		}
	}
	v := dailyTotal(t, o, "inventory", "PURCHASE_IN")
	if *v.Grams != 1083400 || v.Rupiah != nil {
		t.Fatal(v)
	}
	for _, e := range o.Sections["inventory"].Data.Events {
		if e.EventKind == "PRICE_ONLY" {
			t.Fatal("price movement")
		}
	}
	for _, s := range o.Sections {
		if s.Status == ownerops.Available && !s.ObservedAt.Equal(o.ObservedAt) {
			t.Fatal("mixed observed times")
		}
	}
}
func TestOwnerDailyAuthorizationInactiveRevocationTenant(t *testing.T) {
	f, _ := ownerFixture(t)
	f.create()
	date := dailyDate()
	fin := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"finance.read"}, time.Hour/2)
	inv := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Hour/2)
	h := http.Header{"X-Lame-Finance-Authorization": {"Bearer " + fin.Token}, "X-Lame-Inventory-Authorization": {"Bearer " + inv.Token}}
	o := dailyHTTP(t, f, f.token, date, h, 200)
	for _, k := range []string{"supplier_finance", "inventory"} {
		if o.Sections[k].Status != ownerops.Inactive || o.Sections[k].Data != nil {
			t.Fatal(o)
		}
	}
	writer := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"payment.record"}, time.Hour/2)
	o = dailyHTTP(t, f, writer.Token, date, nil, 200)
	if len(o.NeedsAttention) != 0 {
		t.Fatal("hidden attention")
	}
	for _, s := range o.Sections {
		if s.Status != ownerops.AccessRequired || s.ObservedAt != nil || s.Data != nil {
			t.Fatal("scope leak", s)
		}
	}
	dailyHTTP(t, f, f.fieldToken, date, nil, 403)
	dailyHTTP(t, f, strings.Repeat("x", 64), date, nil, 401)
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO businesses(id,name) VALUES('%s','foreign');INSERT INTO memberships(business_id,user_id,role) VALUES('%s','%s','OWNER')`, ident(99), ident(99), f.owner.UserID))
	foreign := stockGrant(t, f, ident(99), f.owner.UserID, "OWNER", time.Hour/2)
	h.Set("X-Lame-Inventory-Authorization", "Bearer "+foreign.Token)
	o = dailyHTTP(t, f, f.token, date, h, 200)
	if o.Sections["inventory"].Status != ownerops.AccessRequired || o.Sections["inventory"].ObservedAt != nil {
		t.Fatal("tenant leak")
	}
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE supplier_finance_device_grants SET revoked_at=clock_timestamp() WHERE business_id='%s' AND device_id='%s'`, ident(1), fin.DeviceID))
	dailyHTTP(t, f, fin.Token, date, nil, 403)
	o = dailyHTTP(t, f, f.token, date, h, 200)
	if o.Sections["supplier_finance"].Status != ownerops.AccessRequired {
		t.Fatal("revoked additional read")
	}
}

type dailyTrace struct {
	once             sync.Once
	reached, release chan struct{}
}

func (tr *dailyTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if strings.Contains(d.SQL, "FROM weighing_operations o") {
		tr.once.Do(func() {
			close(tr.reached)
			select {
			case <-tr.release:
			case <-ctx.Done():
			}
		})
	}
	return ctx
}
func (*dailyTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}
func TestOwnerDailySnapshotAndFinalExpiry(t *testing.T) {
	for _, expire := range []bool{false, true} {
		t.Run(fmt.Sprint(expire), func(t *testing.T) {
			f, r := ownerFixture(t)
			f.create()
			var expiry time.Time
			if expire {
				g := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"finance.read"}, 3*time.Second)
				r.FinanceToken = g.Token
				expiry = g.ExpiresAt
			}
			tr := &dailyTrace{reached: make(chan struct{}), release: make(chan struct{})}
			cfg := f.pool.Config()
			cfg.ConnConfig.Tracer = tr
			pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
			if e != nil {
				t.Fatal(e)
			}
			defer pool.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			type result struct {
				o ownerops.DailyReport
				e error
			}
			done := make(chan result, 1)
			go func() { o, e := (ownerops.Store{Pool: pool}).ReadDaily(ctx, r, dailyDate()); done <- result{o, e} }()
			select {
			case <-tr.reached:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if expire {
				_, e = f.pool.Exec(ctx, `SELECT pg_sleep(GREATEST(EXTRACT(EPOCH FROM ($1::timestamptz-clock_timestamp())),0)::double precision+0.02)`, expiry)
			} else {
				_, e = f.pool.Exec(ctx, `UPDATE weighing_sessions SET revision=revision+1 WHERE business_id=$1 AND id=$2`, ident(1), ident(2))
			}
			close(tr.release)
			if e != nil {
				t.Fatal(e)
			}
			got := <-done
			if expire {
				if !errors.Is(got.e, ownerops.ErrForbidden) || got.o.Sections != nil {
					t.Fatal("partial expiry", got)
				}
				return
			}
			if got.e != nil || len(got.o.NeedsAttention) != 1 || got.o.NeedsAttention[0].Code != "PURCHASE_UNFINALIZED" {
				t.Fatal(got)
			}
			next, e := (ownerops.Store{Pool: f.pool}).ReadDaily(ctx, r, dailyDate())
			if e != nil || next.NeedsAttention[0].Code != "PURCHASE_SOURCE_CHANGED" {
				t.Fatal(next, e)
			}
		})
	}
}
func TestOwnerDailyAggregateOverflowNoPartial(t *testing.T) {
	f, _ := ownerFixture(t)
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.OpeningPolicy, []supplierledger.OpeningInput{{SupplierID: ident(3), Payable: math.MaxInt64, Reason: "disposable"}}))
	fin := financeGrant(t, f, f.owner.UserID, "OWNER", financeScopes, time.Hour/2)
	financeSend(t, f, fin, financeOp(fin, supplierledger.Payment, math.MaxInt64), "")
	ledgerExample(t, f)
	financeSend(t, f, fin, financeOp(fin, supplierledger.Payment, 1), "")
	dailyHTTP(t, f, fin.Token, dailyDate(), nil, 422)
}
