//go:build integration

package purchase

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"lame.local/backend/internal/ownerops"
	"lame.local/backend/internal/supplierledger"
	"lame.local/backend/internal/weighing"
)

// Reuse the accepted Purchase fixture, provisioning and disposable schema harness.
// No production/development business is used or activated here.
func ownerFixture(t *testing.T) (*apiFixture, ownerops.Request) {
	t.Helper()
	f := newAPI(t)
	for _, m := range []string{"000012_sales_foundation.up.sql", "000013_sales_posting.up.sql", "000014_sales_api.up.sql"} {
		migration(t, f.pool, m)
	}
	return f, ownerops.Request{BusinessID: ident(1), TrustedActorID: f.owner.UserID, PurchaseToken: f.token}
}
func ownerRead(t *testing.T, f *apiFixture, r ownerops.Request) ownerops.Overview {
	t.Helper()
	o, e := (ownerops.Store{Pool: f.pool}).Read(context.Background(), r)
	if e != nil {
		t.Fatal(e)
	}
	return o
}
func TestOwnerOperationsAttentionAndSourceFreshness(t *testing.T) {
	f, r := ownerFixture(t)
	o := ownerRead(t, f, r)
	if len(o.NeedsAttention) != 0 || len(*o.Weighing.Data) != 1 || len(*o.Purchases.Data) != 0 || o.Sales.Status != ownerops.AccessRequired {
		t.Fatal(o)
	}
	// A locally constructed command is not known by the server until delivered.
	unseen := f.op("purchase.create", Payload{SessionID: ident(2), SourceHash: f.hash})
	_ = unseen
	if len(ownerRead(t, f, r).NeedsAttention) != 0 {
		t.Fatal("offline command invented")
	}
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "8000", "FINAL")
	o = ownerRead(t, f, r)
	if len(o.NeedsAttention) != 1 || o.NeedsAttention[0].Code != "PURCHASE_UNFINALIZED" || (*o.Purchases.Data)[0].State != "DRAFT" {
		t.Fatal(o)
	}
	review := f.review()
	if (*ownerRead(t, f, r).Purchases.Data)[0].State != "REVIEW" {
		t.Fatal("missing purchase review")
	}
	_, final := f.finalize(review)
	accepted := (*ownerRead(t, f, r).Purchases.Data)[0]
	if accepted.AcceptedVersionID != final.VersionID || accepted.FinalRupiah == nil || *accepted.FinalRupiah != *final.Total {
		t.Fatal("missing accepted version reference", accepted)
	}
	if len(ownerRead(t, f, r).NeedsAttention) != 0 {
		t.Fatal("finalized purchase alerted")
	}
	f.correction(50200, false)
	o = ownerRead(t, f, r)
	if len(o.NeedsAttention) != 1 || o.NeedsAttention[0].Code != "PURCHASE_SOURCE_CHANGED" {
		t.Fatal(o.NeedsAttention)
	}
	r.Filter = ownerops.Filter{Source: "SALE"}
	if len(ownerRead(t, f, r).NeedsAttention) != 0 {
		t.Fatal("source filter ignored")
	}
}

func TestOwnerOperationsAccessTenantAndInactive(t *testing.T) {
	f, r := ownerFixture(t)
	f.create()
	o := ownerRead(t, f, r)
	if o.SupplierFinance.Status != ownerops.AccessRequired || o.Inventory.Status != ownerops.AccessRequired || o.CustomerReceivables.Status != ownerops.AccessRequired || o.Sales.Status != ownerops.AccessRequired {
		t.Fatal(o)
	}
	// A Purchase token cannot authorize the other source sections.
	r.FinanceToken = f.token
	r.InventoryToken = f.token
	r.SalesToken = f.token
	o = ownerRead(t, f, r)
	if o.SupplierFinance.Data != nil || o.Inventory.Data != nil || o.Sales.Data != nil || o.CustomerReceivables.Data != nil {
		t.Fatal("cross-module leak")
	}
	r.FinanceToken = financeGrant(t, f, f.owner.UserID, "OWNER", []string{"payment.record"}, time.Hour/2).Token
	o = ownerRead(t, f, r)
	if o.SupplierFinance.Status != ownerops.AccessRequired || o.Sales.Status != ownerops.AccessRequired || o.CustomerReceivables.Status != ownerops.AccessRequired {
		t.Fatal("write implies read")
	}
	fin := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"finance.read"}, time.Hour/2)
	r.FinanceToken = fin.Token
	r.InventoryToken = stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Hour/2).Token
	o = ownerRead(t, f, r)
	if o.SupplierFinance.Status != ownerops.Inactive || o.Inventory.Status != ownerops.Inactive || o.CustomerReceivables.Status != ownerops.AccessRequired || o.Sales.Status != ownerops.AccessRequired || o.SupplierFinance.Data != nil || o.Inventory.Data != nil || o.CustomerReceivables.Data != nil {
		t.Fatal(o)
	}
	for _, bad := range []ownerops.Request{{BusinessID: ident(1), TrustedActorID: ident(21), PurchaseToken: f.fieldToken}, {BusinessID: ident(99), TrustedActorID: f.owner.UserID, PurchaseToken: f.token}, {BusinessID: ident(1), TrustedActorID: weighing.NewID(), PurchaseToken: f.token}} {
		if out, e := (ownerops.Store{Pool: f.pool}).Read(context.Background(), bad); !errors.Is(e, ownerops.ErrForbidden) || out.Purchases.Data != nil {
			t.Fatal(out, e)
		}
	}
	// Existing tenant membership does not make a bearer from another tenant valid.
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO businesses(id,name) VALUES('%s','foreign'); INSERT INTO memberships(business_id,user_id,role) VALUES('%s','%s','OWNER')`, ident(99), ident(99), f.owner.UserID))
	foreign := r
	foreign.BusinessID = ident(99)
	o = ownerRead(t, f, foreign)
	if o.Purchases.Status != ownerops.AccessRequired || o.SupplierFinance.Data != nil || o.NeedsAttention == nil || len(o.NeedsAttention) != 0 {
		t.Fatal(o)
	}
	// Real ADMIN access with its own fresh grant, not the owner's token.
	admin := f.grant("ADMIN", "")
	ar := ownerops.Request{BusinessID: ident(1), TrustedActorID: admin.UserID, PurchaseToken: admin.Token}
	if ownerRead(t, f, ar).Purchases.Status != ownerops.Available {
		t.Fatal("admin denied")
	}
	ar.PurchaseToken = f.token
	if ownerRead(t, f, ar).Purchases.Status != ownerops.AccessRequired {
		t.Fatal("actor mismatch")
	}
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE supplier_finance_device_grants SET revoked_at=clock_timestamp() WHERE business_id='%s' AND device_id='%s'`, ident(1), fin.DeviceID))
	if ownerRead(t, f, r).SupplierFinance.Status != ownerops.AccessRequired {
		t.Fatal("revoked read")
	}
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE weighing_devices SET revoked=true WHERE business_id='%s' AND id='%s'`, ident(1), f.owner.DeviceID))
	if ownerRead(t, f, r).Purchases.Status != ownerops.AccessRequired {
		t.Fatal("revoked device")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	o, e := (ownerops.Store{Pool: f.pool}).Read(ctx, r)
	if e == nil || o.Inventory.Status != ownerops.Unknown || o.Inventory.Data != nil {
		t.Fatal(o, e)
	}
}

func TestOwnerOperationsExactSourceBalancesAndReadOnly(t *testing.T) {
	f, r := ownerFixture(t)
	r.FinanceToken = financeGrant(t, f, f.owner.UserID, "OWNER", []string{"finance.read"}, time.Hour/2).Token
	r.InventoryToken = stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Hour/2).Token
	const exact int64 = 9007199254740993
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.OpeningPolicy, []supplierledger.OpeningInput{{SupplierID: ident(3), Payable: -exact, Advance: 7, Reason: "fixture credit"}}))
	inventoryActivate(t, f, exact)

	// Capture every source table, including audit/receipts, before projection.
	before := ownerFingerprint(t, f)
	o := ownerRead(t, f, r)
	p := (*o.SupplierFinance.Data)[0]
	if p.PayableRupiah != -exact || p.AdvanceRupiah != 7 || p.NetRupiah != -exact-7 {
		t.Fatal(p)
	}
	if (*o.Inventory.Data)[0].Grams != exact || o.CustomerReceivables.Data != nil || len(o.NeedsAttention) != 0 {
		t.Fatal(o)
	}
	for _, at := range []*time.Time{o.Weighing.ObservedAt, o.Purchases.ObservedAt, o.SupplierFinance.ObservedAt, o.Inventory.ObservedAt} {
		if at == nil || !at.Equal(o.ObservedAt) || o.Snapshot == "" {
			t.Fatal("mixed observations")
		}
	}
	if after := ownerFingerprint(t, f); after != before {
		t.Fatal("projection mutated source data")
	}
	// PostgreSQL numeric aggregate must reject narrowing overflow, never wrap.
	var n int64
	e := f.pool.QueryRow(context.Background(), `SELECT sum(n)::bigint FROM (VALUES(9223372036854775807::bigint),(1::bigint)) q(n)`).Scan(&n)
	if e == nil {
		t.Fatal("overflow accepted")
	}
}

func ownerFingerprint(t *testing.T, f *apiFixture) string {
	t.Helper()
	ctx := context.Background()
	rows, e := f.pool.Query(ctx, `SELECT tablename FROM pg_tables WHERE schemaname=current_schema() ORDER BY tablename`)
	if e != nil {
		t.Fatal(e)
	}
	var tables []string
	for rows.Next() {
		var name string
		if e = rows.Scan(&name); e != nil {
			t.Fatal(e)
		}
		tables = append(tables, name)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		t.Fatal(e)
	}
	var out strings.Builder
	for _, table := range tables {
		var hash string
		if e = f.pool.QueryRow(ctx, `SELECT md5(coalesce(string_agg(to_jsonb(t)::text,',' ORDER BY to_jsonb(t)::text),'')) FROM `+pgx.Identifier{table}.Sanitize()+` t`).Scan(&hash); e != nil {
			t.Fatal(e)
		}
		out.WriteString(table + hash)
	}
	return out.String()
}

// A trace barrier observes a real statement boundary; no timing-based sleeps and
// no production hooks. Phase 1A can update a session without the business lock.
type ownerTrace struct {
	once             sync.Once
	reached, release chan struct{}
}

func (tr *ownerTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if strings.Contains(d.SQL, "FROM weighing_sessions WHERE business_id=$1 ORDER BY id") {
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
func (*ownerTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestOwnerOperationsConsistentSnapshotDuringSourceChange(t *testing.T) {
	f, r := ownerFixture(t)
	f.create()
	tr := &ownerTrace{reached: make(chan struct{}), release: make(chan struct{})}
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
		o ownerops.Overview
		e error
	}
	done := make(chan result, 1)
	go func() { o, e := (ownerops.Store{Pool: pool}).Read(ctx, r); done <- result{o, e} }()
	select {
	case <-tr.reached:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	_, e = f.pool.Exec(ctx, `UPDATE weighing_sessions SET revision=revision+1 WHERE business_id=$1 AND id=$2`, ident(1), ident(2))
	close(tr.release)
	if e != nil {
		t.Fatal(e)
	}
	got := <-done
	if got.e != nil {
		t.Fatal(got.e)
	}
	if (*got.o.Weighing.Data)[0].Revision != 7 || (*got.o.Purchases.Data)[0].SourceChanged {
		t.Fatal("mixed snapshots", got.o)
	}
	next := ownerRead(t, f, r)
	if (*next.Weighing.Data)[0].Revision != 8 || !(*next.Purchases.Data)[0].SourceChanged || reflect.DeepEqual(next.NeedsAttention, got.o.NeedsAttention) {
		t.Fatal("new snapshot missed committed correction")
	}
}

func TestOwnerOperationsExpiryDuringRead(t *testing.T) {
	f, r := ownerFixture(t)
	grant := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"finance.read"}, 5*time.Second)
	r.FinanceToken = grant.Token
	tr := &ownerTrace{reached: make(chan struct{}), release: make(chan struct{})}
	cfg := f.pool.Config()
	cfg.ConnConfig.Tracer = tr
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	type result struct {
		o ownerops.Overview
		e error
	}
	done := make(chan result, 1)
	go func() { o, e := (ownerops.Store{Pool: pool}).Read(ctx, r); done <- result{o, e} }()
	select {
	case <-tr.reached:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// Database clock determines expiry; the read has already checked the grant.
	_, e = f.pool.Exec(ctx, `SELECT pg_sleep(GREATEST(EXTRACT(EPOCH FROM ($1::timestamptz-clock_timestamp())),0)::double precision+0.02)`, grant.ExpiresAt)
	close(tr.release)
	if e != nil {
		t.Fatal(e)
	}
	got := <-done
	if !errors.Is(got.e, ownerops.ErrForbidden) || got.o.SupplierFinance.Status != ownerops.Unknown || got.o.Purchases.Data != nil {
		t.Fatal("expired partial response", got)
	}
	if ownerRead(t, f, r).SupplierFinance.Status != ownerops.AccessRequired {
		t.Fatal("expired grant accepted")
	}
	for _, table := range []string{"supplier_financial_cutovers", "inventory_cutovers", "customer_receivable_cutovers"} {
		ledgerCount(t, f, table, 0)
	}
}
