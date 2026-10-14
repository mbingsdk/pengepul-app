//go:build integration

package purchase

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"lame.local/backend/internal/inventory"
	"lame.local/backend/internal/inventoryapi"
	"lame.local/backend/internal/weighing"
)

func stockGrant(t *testing.T, f *apiFixture, b, user, role string, ttl time.Duration) inventoryapi.Credential {
	t.Helper()
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	c, e := inventoryapi.Provision(ctx, tx, inventoryapi.GrantRequest{BusinessID: b, UserID: user, Role: role, Action: "issue", Capabilities: []string{inventoryapi.Read}, ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour, Operator: "test-operator", Approval: "test-owner-approval", Reason: "disposable read fixture"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	return c
}
func stockGet(t *testing.T, f *apiFixture, token, path, code string) []byte {
	t.Helper()
	s, raw := f.request("GET", "/v1/inventory/"+path, token, nil)
	if code == "INVENTORY_INACTIVE" {
		if s != 409 || !bytes.Contains(raw, []byte(`"code":"INVENTORY_INACTIVE"`)) {
			t.Fatal(s, string(raw))
		}
	} else {
		expectFinance(t, s, raw, code)
	}
	return raw
}
func stockRead(t *testing.T, f *apiFixture, token string) inventoryapi.Stocks {
	t.Helper()
	var out inventoryapi.Stocks
	if e := json.Unmarshal(stockGet(t, f, token, "stocks", ""), &out); e != nil {
		t.Fatal(e)
	}
	return out
}
func TestInventoryAPIExplicitAccessAndInactive(t *testing.T) {
	f := newAPI(t)
	c := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Minute)
	finance := financeGrant(t, f, f.owner.UserID, "OWNER", financeScopes, time.Minute)
	for _, token := range []string{f.fieldToken, f.token, finance.Token} {
		for _, route := range []string{"capabilities", "stocks", "movements"} {
			stockGet(t, f, token, route, "FORBIDDEN")
		}
	}
	stockGet(t, f, "", "stocks", "UNAUTHORIZED")
	raw := stockGet(t, f, c.Token, "capabilities", "")
	if !bytes.Contains(raw, []byte(`"cutover_state":"DISABLED"`)) || !bytes.Contains(raw, []byte(`"inventory.read"`)) {
		t.Fatal(string(raw))
	}
	stockGet(t, f, c.Token, "stocks", "INVENTORY_INACTIVE")
	stockGet(t, f, c.Token, "movements", "INVENTORY_INACTIVE")
	for _, route := range []string{"cutover"} {
		s, _ := f.request("POST", "/v1/inventory/"+route, c.Token, map[string]any{})
		if s != 404 {
			t.Fatal(s)
		}
	}
	ledgerCount(t, f, "inventory_cutovers", 0)
	ledgerCount(t, f, "inventory_sources", 0)
	for _, device := range []string{f.owner.DeviceID, finance.DeviceID, ident(20)} {
		expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO inventory_device_grants(business_id,device_id,user_id,issued_role,capabilities,expires_at,operator_reference,approval_reference) SELECT business_id,id,user_id,'OWNER',ARRAY['inventory.read'],now()+interval '1 hour','test','test' FROM weighing_devices WHERE id='%s'`, device))
	}
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	_, e = inventoryapi.Provision(ctx, tx, inventoryapi.GrantRequest{BusinessID: ident(1), UserID: ident(21), Role: "OWNER", Action: "issue", Capabilities: []string{inventoryapi.Read}, ExpiresAt: time.Now().Add(time.Minute), MaximumDuration: time.Hour, Operator: "test", Approval: "test", Reason: "test"})
	if e == nil {
		t.Fatal("field worker elevated")
	}
	for _, scopes := range [][]string{nil, {"finance.read"}, {inventoryapi.Read, inventoryapi.Read}} {
		_, e = inventoryapi.Provision(ctx, tx, inventoryapi.GrantRequest{BusinessID: ident(1), UserID: f.owner.UserID, Role: "OWNER", Action: "issue", Capabilities: scopes, ExpiresAt: time.Now().Add(time.Minute), MaximumDuration: time.Hour, Operator: "test", Approval: "test", Reason: "test"})
		if e == nil {
			t.Fatal("invalid explicit scope accepted", scopes)
		}
	}
}

func TestInventoryAPIExactStocksAdjustmentAndImmutableHistory(t *testing.T) {
	f := newAPI(t)
	inventoryActivate(t, f, 0)
	c := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Minute)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	original := stockGet(t, f, c.Token, "movements", "")
	old := stockRead(t, f, c.Token)
	if len(old.Items) != 1 || old.Items[0].Grams != 50200 || old.ObservedAt.IsZero() || old.BusinessID != ident(1) {
		t.Fatal(old)
	}
	_, base = ledgerPriceAdjustment(t, f, base, ident(10), 2000)
	if got := stockRead(t, f, c.Token); !reflect.DeepEqual(got.Items, old.Items) {
		t.Fatal(got)
	}
	f.correction(48001, false)
	base = f.send(inventoryAdjustment(t, f, base, ""), "")
	got := stockRead(t, f, c.Token)
	if got.Items[0].Grams != 49001 {
		t.Fatal(got)
	}
	var before, after inventoryapi.Movements
	if e := json.Unmarshal(original, &before); e != nil {
		t.Fatal(e)
	}
	if e := json.Unmarshal(stockGet(t, f, c.Token, "movements", ""), &after); e != nil {
		t.Fatal(e)
	}
	if len(after.Items) != 2 || !reflect.DeepEqual(before.Items[0], after.Items[0]) || after.Items[1].Grams != -1199 || after.Items[1].PurchaseVersionID == nil || *after.Items[1].PurchaseVersionID != base.VersionID {
		t.Fatal(after)
	}
	inventoryReplay(t, f, base.VersionID, "ALREADY_POSTED")
	ledgerCount(t, f, "inventory_movements", 2)
	for _, table := range []string{"inventory_sources", "inventory_movements"} {
		expectConstraint(t, f.pool, "UPDATE "+table+" SET business_id=business_id")
		expectConstraint(t, f.pool, "DELETE FROM "+table)
	}
	request, e := http.NewRequest("GET", f.server.URL+"/v1/inventory/stocks", nil)
	if e != nil {
		t.Fatal(e)
	}
	request.Header.Set("Authorization", "Bearer "+c.Token)
	response, e := http.DefaultClient.Do(request)
	if e != nil {
		t.Fatal(e)
	}
	defer response.Body.Close()
	if response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("cacheable stock data")
	}
}

func TestInventoryAPIPaginationDimensionsAndFilters(t *testing.T) {
	f := newAPI(t)
	ctx := context.Background()
	c := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Minute)
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO weighing_catalog(business_id,id,kind,name,parent_id,revision,created_at,updated_at) VALUES('%s','%s','GRADE','Other grade','%s',1,now(),now())`, ident(1), ident(800), ident(6)))
	p, e := inventory.DryRun(ctx, f.pool, ident(1), []inventory.OpeningInput{{CommodityID: ident(6), GradeID: ident(7), Grams: 9007199254740993, Reason: "large exact count"}, {CommodityID: ident(6), GradeID: ident(800), Grams: 1, Reason: "second grade"}})
	if e != nil {
		t.Fatal(e)
	}
	a := inventory.Approval{BusinessID: ident(1), CutoverID: weighing.NewID(), OwnerID: f.owner.UserID, Operator: "test", Reference: "test", Reason: "test", Plan: p}
	if e = inventory.Activate(ctx, f.pool, a); e != nil {
		t.Fatal(e)
	}
	got := stockRead(t, f, c.Token)
	if len(got.Items) != 2 || got.Items[0].Grams != 9007199254740993 {
		t.Fatal(got)
	}
	var first, second inventoryapi.Movements
	if e = json.Unmarshal(stockGet(t, f, c.Token, "movements?limit=1", ""), &first); e != nil {
		t.Fatal(e)
	}
	if first.Next == "" || len(first.Items) != 1 {
		t.Fatal(first)
	}
	if e = json.Unmarshal(stockGet(t, f, c.Token, "movements?limit=1&after="+url.QueryEscape(first.Next), ""), &second); e != nil {
		t.Fatal(e)
	}
	if second.Next != "" || len(second.Items) != 1 || first.Items[0].GradeID == second.Items[0].GradeID || first.Items[0].SourceID != second.Items[0].SourceID || !first.Items[0].PostedAt.Equal(second.Items[0].PostedAt) {
		t.Fatal(first, second)
	}
	stockGet(t, f, c.Token, "movements?commodity_id="+ident(6)+"&after="+url.QueryEscape(first.Next), "INVALID_REQUEST")
	var filtered inventoryapi.Movements
	if e = json.Unmarshal(stockGet(t, f, c.Token, "movements?grade_id="+ident(800), ""), &filtered); e != nil || len(filtered.Items) != 1 || filtered.Items[0].Grams != 1 {
		t.Fatal(filtered, e)
	}
	for _, q := range []string{"commodity_id=" + ident(7), "grade_id=" + ident(6), "grade_id=" + ident(900)} {
		stockGet(t, f, c.Token, "movements?"+q, "NOT_FOUND")
	}
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO weighing_catalog(business_id,id,kind,name,revision,created_at,updated_at) VALUES('%s','%s','COMMODITY','Other commodity',1,now(),now())`, ident(1), ident(801)))
	stockGet(t, f, c.Token, "movements?commodity_id="+ident(801)+"&grade_id="+ident(7), "NOT_FOUND")
	for _, q := range []string{"limit=201", "after=bad", "grade_id=bad", "business_id=" + ident(1), "limit=1&limit=2"} {
		stockGet(t, f, c.Token, "movements?"+q, "INVALID_REQUEST")
	}
}

func TestInventoryAPITenantIsolation(t *testing.T) {
	f := newAPI(t)
	inventoryActivate(t, f, 10)
	owner := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Minute)
	ledgerExample(t, f)
	var page inventoryapi.Movements
	_ = json.Unmarshal(stockGet(t, f, owner.Token, "movements?limit=1", ""), &page)
	if page.Next == "" {
		t.Fatal(page)
	}
	b := ident(900)
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO businesses(id,name) VALUES('%s','foreign');INSERT INTO memberships(business_id,user_id,role) VALUES('%s','%s','OWNER')`, b, b, f.owner.UserID))
	foreign := stockGrant(t, f, b, f.owner.UserID, "OWNER", time.Minute)
	p, e := inventory.DryRun(context.Background(), f.pool, b, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = inventory.Activate(context.Background(), f.pool, inventory.Approval{BusinessID: b, CutoverID: weighing.NewID(), OwnerID: f.owner.UserID, Operator: "test", Reference: "test", Reason: "empty physical count", Plan: p}); e != nil {
		t.Fatal(e)
	}
	if got := stockRead(t, f, foreign.Token); got.BusinessID != b || len(got.Items) != 0 {
		t.Fatal(got)
	}
	stockGet(t, f, foreign.Token, "movements?commodity_id="+ident(6), "NOT_FOUND")
	stockGet(t, f, foreign.Token, "movements?after="+url.QueryEscape(page.Next), "INVALID_REQUEST")
	stockGet(t, f, foreign.Token, "stocks?business_id="+ident(1), "INVALID_REQUEST")
}

func TestInventoryAPIRevocationExpiryAndAudit(t *testing.T) {
	f := newAPI(t)
	inventoryActivate(t, f, 1)
	admin := f.grant("ADMIN", "")
	c := stockGrant(t, f, ident(1), admin.UserID, "ADMIN", time.Minute)
	stockRead(t, f, c.Token)
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	_, e = inventoryapi.Provision(ctx, tx, inventoryapi.GrantRequest{BusinessID: ident(1), DeviceID: c.DeviceID, Action: "revoke", Operator: "test", Approval: "test", Reason: "test revocation"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	stockGet(t, f, c.Token, "stocks", "FORBIDDEN")
	expectConstraint(t, f.pool, fmt.Sprintf(`UPDATE inventory_device_grants SET revoked_at=NULL WHERE device_id='%s'`, c.DeviceID))
	expectConstraint(t, f.pool, `UPDATE inventory_device_grants SET capabilities=ARRAY['finance.read']`)
	expectConstraint(t, f.pool, `UPDATE inventory_device_grants SET expires_at=expires_at+interval '1 hour'`)
	for _, statement := range []string{"UPDATE inventory_security_events SET reason='rewrite'", "DELETE FROM inventory_security_events", "TRUNCATE inventory_security_events CASCADE", "DELETE FROM inventory_device_grants"} {
		expectConstraint(t, f.pool, statement)
	}
	c = stockGrant(t, f, ident(1), admin.UserID, "ADMIN", time.Minute)
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE memberships SET role='FIELD_WORKER' WHERE user_id='%s'; UPDATE memberships SET role='ADMIN' WHERE user_id='%s'`, admin.UserID, admin.UserID))
	stockGet(t, f, c.Token, "capabilities", "FORBIDDEN")
	var events int
	if e = f.pool.QueryRow(ctx, `SELECT count(*) FROM inventory_security_events WHERE action='ROLE_CHANGED'`).Scan(&events); e != nil || events != 1 {
		t.Fatal(events, e)
	}
	c = stockGrant(t, f, ident(1), admin.UserID, "ADMIN", time.Minute)
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE weighing_devices SET revoked=true WHERE id='%s'`, c.DeviceID))
	stockGet(t, f, c.Token, "stocks", "UNAUTHORIZED")
	c = stockGrant(t, f, ident(1), admin.UserID, "ADMIN", 250*time.Millisecond)
	blocker, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer blocker.Rollback(ctx)
	if _, e = blocker.Exec(ctx, `SELECT id FROM businesses WHERE id=$1 FOR UPDATE`, ident(1)); e != nil {
		t.Fatal(e)
	}
	result := make(chan int, 1)
	go func() { s, _ := f.request("GET", "/v1/inventory/stocks", c.Token, nil); result <- s }()
	if _, e = blocker.Exec(ctx, `SELECT pg_sleep(0.3)`); e != nil {
		t.Fatal(e)
	}
	if e = blocker.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if s := <-result; s != 403 {
		t.Fatal("expired while waiting", s)
	}
}

func TestInventoryAPIReadSnapshotDuringAdjustment(t *testing.T) {
	f := newAPI(t)
	inventoryActivate(t, f, 0)
	c := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Minute)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO weighing_catalog(business_id,id,kind,name,parent_id,revision,created_at,updated_at) VALUES('%s','%s','GRADE','New grade','%s',1,now(),now())`, ident(1), ident(800), ident(6)))
	inventoryCorrection(t, f, ident(4), ident(800), 48000, false)
	op := inventoryAdjustment(t, f, base, ident(800))
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		s, raw := f.request("POST", "/v1/purchases/operations", f.token, op)
		if s != 200 {
			t.Errorf("%d %s", s, raw)
		}
	}()
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got := stockRead(t, f, c.Token)
			m := map[string]int64{}
			for _, v := range got.Items {
				m[v.GradeID] = v.Grams
			}
			if !(m[ident(7)] == 50200 && m[ident(800)] == 0) && !(m[ident(7)] == 1000 && m[ident(800)] == 48000) {
				t.Errorf("mixed stock snapshot %v", got)
			}
		}()
	}
	close(start)
	wg.Wait()
	got := stockRead(t, f, c.Token)
	if len(got.Items) != 2 || got.Items[0].Grams != 1000 || got.Items[1].Grams != 48000 {
		t.Fatal(got)
	}
}

func TestInventoryAPIReadMigrationPreservesM1(t *testing.T) {
	f := newAPI(t)
	inventoryActivate(t, f, 100)
	_, base, _ := ledgerExample(t, f)
	before := canonicalVersion(t, f, base.VersionID)
	migration(t, f.pool, "000011_inventory_operations.down.sql")
	migration(t, f.pool, "000010_inventory_read_api.down.sql")
	migration(t, f.pool, "000010_inventory_read_api.up.sql")
	migration(t, f.pool, "000011_inventory_operations.up.sql")
	inventoryStock(t, f, ident(7), 1083500)
	if canonicalVersion(t, f, base.VersionID) != before {
		t.Fatal("migration changed source")
	}
	ledgerCount(t, f, "inventory_device_grants", 0)
	stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Minute)
	down, e := os.ReadFile("../../migrations/000010_inventory_read_api.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	expectConstraint(t, f.pool, string(down))
}
