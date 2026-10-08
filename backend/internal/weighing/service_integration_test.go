//go:build integration

package weighing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testService(t *testing.T) (Service, Scope, string) {
	t.Helper()
	ctx := context.Background()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL required")
	}
	root, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "weighing_test_" + strings.ReplaceAll(NewID(), "-", "")
	if _, err = root.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, err := root.Exec(ctx, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
		if err != nil {
			t.Error(err)
		}
		root.Close()
	})
	for _, file := range []string{"000001_identity.up.sql", "000002_weighing.up.sql", "000003_weighing_insert_guards.up.sql"} {
		data, err := os.ReadFile("../../migrations/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(data)); err != nil {
			t.Fatal(err)
		}
	}
	scope := Scope{NewID(), NewID(), NewID()}
	token := NewID() + NewID()
	hash := sha256.Sum256([]byte(token))
	for _, query := range []string{fmt.Sprintf("INSERT INTO users(id) VALUES('%s')", scope.UserID), fmt.Sprintf("INSERT INTO businesses(id,name) VALUES('%s','Integration test')", scope.BusinessID), fmt.Sprintf("INSERT INTO memberships(business_id,user_id,role) VALUES('%s','%s','FIELD_WORKER')", scope.BusinessID, scope.UserID)} {
		if _, err = pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, "INSERT INTO weighing_devices(business_id,id,user_id,token_hash) VALUES($1,$2,$3,$4)", scope.BusinessID, scope.DeviceID, scope.UserID, hash[:]); err != nil {
		t.Fatal(err)
	}
	return Service{pool}, scope, token
}
func TestOfflineOperationsAndIsolation(t *testing.T) {
	service, scope, token := testService(t)
	ctx := context.Background()
	op := func(kind, id, session string, revision int64, p Payload) Operation {
		return Operation{NewID(), scope.BusinessID, scope.DeviceID, id, session, revision, kind, time.Now().UTC().Truncate(time.Millisecond), p}
	}
	apply := func(o Operation) Receipt {
		t.Helper()
		r, err := service.Apply(ctx, scope, o)
		if err != nil {
			t.Fatal(o.Kind, err)
		}
		return r
	}
	supplier, commodity, grade, preset := NewID(), NewID(), NewID(), NewID()
	for _, item := range []struct {
		id, kind, name string
		parent         *string
		tare           int64
	}{{supplier, "SUPPLIER", "Pak Amir", nil, 0}, {commodity, "COMMODITY", "Wortel", nil, 0}, {grade, "GRADE", "Besar", &commodity, 0}, {preset, "PRESET", "Keranjang", nil, 2200}} {
		apply(op("catalog.save", item.id, "", 0, Payload{Kind: item.kind, Name: item.name, ParentID: item.parent, Active: true, TareWeightGrams: item.tare}))
	}
	session := NewID()
	create := op("session.create", session, "", 0, Payload{SupplierID: supplier})
	apply(create)
	first := op("entry.add", NewID(), session, 1, Payload{SequenceNumber: 1, CommodityID: commodity, GradeID: grade, PresetID: &preset, GrossWeightGrams: 51400, TareWeightGrams: 2200, NetWeightGrams: 49200})
	accepted := apply(first)
	// Response may be lost after commit. Identical retry returns the committed receipt.
	if retry := apply(first); retry != accepted {
		t.Fatal("replay changed receipt")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got, err := service.Apply(ctx, scope, first); err != nil || got != accepted {
				t.Errorf("concurrent replay: %+v %v", got, err)
			}
		}()
	}
	wg.Wait()
	changed := first
	changed.Payload.GrossWeightGrams++
	changed.Payload.NetWeightGrams++
	if _, err := service.Apply(ctx, scope, changed); err == nil {
		t.Fatal("different payload reused operation")
	}
	duplicate := first
	duplicate.OperationID = NewID()
	duplicate.BaseRevision = 2
	duplicate.Payload.SequenceNumber = 2
	if _, err := service.Apply(ctx, scope, duplicate); err == nil {
		t.Fatal("duplicate entity accepted")
	}
	second := first
	second.OperationID = NewID()
	second.EntityID = NewID()
	second.BaseRevision = 2
	second.Payload.SequenceNumber = 2
	apply(second)
	stale := second
	stale.OperationID = NewID()
	stale.EntityID = NewID()
	if _, err := service.Apply(ctx, scope, stale); err == nil {
		t.Fatal("stale revision accepted")
	}
	wrongGrade := second
	wrongGrade.OperationID = NewID()
	wrongGrade.EntityID = NewID()
	wrongGrade.BaseRevision = 3
	wrongGrade.Payload.SequenceNumber = 3
	wrongGrade.Payload.CommodityID = NewID()
	apply(op("catalog.save", wrongGrade.Payload.CommodityID, "", 0, Payload{Kind: "COMMODITY", Name: "Kentang", Active: true}))
	if _, err := service.Apply(ctx, scope, wrongGrade); err == nil {
		t.Fatal("grade mismatch accepted")
	}
	undo := op("entry.correct", NewID(), session, 3, first.Payload)
	undo.Payload.EntryID = first.EntityID
	undo.Payload.Status = "CANCELED"
	undo.Payload.Reason = "Salah catat"
	apply(undo)
	snapshot, err := service.Snapshot(ctx, scope, session)
	if err != nil || snapshot.Totals.Count != 1 || snapshot.Totals.Net != 49200 || len(snapshot.Entries) != 2 {
		t.Fatalf("undo %+v %v", snapshot, err)
	}
	apply(op("session.review", session, session, 4, Payload{}))
	final := op("session.finalize", session, session, 5, Payload{})
	apply(final)
	apply(final)
	illegal := second
	illegal.OperationID = NewID()
	illegal.EntityID = NewID()
	illegal.BaseRevision = 6
	illegal.Payload.SequenceNumber = 3
	if _, err = service.Apply(ctx, scope, illegal); err == nil {
		t.Fatal("finalized entry mutation accepted")
	}
	correction := op("entry.correct", NewID(), session, 6, second.Payload)
	correction.Payload.EntryID = second.EntityID
	correction.Payload.Status = "ACTIVE"
	correction.Payload.Reason = "Berat diperiksa ulang"
	correction.Payload.GrossWeightGrams = 50000
	correction.Payload.NetWeightGrams = 47800
	apply(correction)
	apply(correction)
	snapshot, err = service.Snapshot(ctx, scope, session)
	if err != nil || snapshot.Session.State != "FINALIZED" || snapshot.Totals.Net != 47800 || snapshot.Entries[1].GrossWeightGrams != 51400 {
		t.Fatal("final correction lost original", err)
	}
	// Editing the preset cannot retroactively alter either original or corrected tare.
	apply(op("catalog.save", preset, "", 1, Payload{Kind: "PRESET", Name: "Keranjang", Active: true, TareWeightGrams: 3000}))
	snapshot, _ = service.Snapshot(ctx, scope, session)
	if snapshot.Entries[1].TareWeightGrams != 2200 {
		t.Fatal("preset changed historical tare")
	}
	for _, sql := range []string{"UPDATE weighing_entries SET gross_weight_grams=0", "DELETE FROM weighing_entries", "UPDATE weighing_corrections SET reason='rewrite'", "UPDATE weighing_sessions SET state='IN_PROGRESS',finalized_at=NULL"} {
		if _, err = service.Pool.Exec(ctx, sql); err == nil {
			t.Fatal("immutable DB record changed", sql)
		}
	}
	// A direct INSERT cannot bypass finalized-session protection.
	if _, err = service.Pool.Exec(ctx, `INSERT INTO weighing_entries
        (business_id,id,session_id,sequence_number,commodity_id,grade_id,preset_id,gross_weight_grams,tare_weight_grams,net_weight_grams,user_id,device_id,captured_at,revision)
        SELECT business_id,$1,session_id,3,commodity_id,grade_id,preset_id,gross_weight_grams,tare_weight_grams,net_weight_grams,user_id,device_id,captured_at,8
        FROM weighing_entries LIMIT 1`, UUID(NewID())); err == nil {
		t.Fatal("direct insert into finalized session accepted")
	}
	other := scope
	other.BusinessID = NewID()
	if _, err = service.Snapshot(ctx, other, session); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("cross-tenant read")
	}
	foreign := create
	foreign.BusinessID = other.BusinessID
	if _, err = service.Apply(ctx, scope, foreign); err == nil {
		t.Fatal("cross-tenant write")
	}
	mux := http.NewServeMux()
	service.Register(mux)
	for _, auth := range []string{"", "Bearer invalid"} {
		r := httptest.NewRequest("GET", "/v1/weighing/bootstrap", nil)
		r.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatal("unauthenticated API", w.Code)
		}
	}
	body, _ := json.Marshal(first)
	r := httptest.NewRequest("POST", "/v1/weighing/operations", bytes.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal("HTTP retry", w.Code, w.Body.String())
	}
	if _, err = service.Pool.Exec(ctx, "UPDATE weighing_devices SET revoked=true"); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Authenticate(ctx, token); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("revoked credential accepted")
	}
}
