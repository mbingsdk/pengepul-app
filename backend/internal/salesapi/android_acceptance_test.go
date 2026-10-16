//go:build integration && androidacceptance

package salesapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lame.local/backend/internal/weighing"
)

func TestAndroidSalesAcceptance(t *testing.T) {
	adb, serial := os.Getenv("PURCHASE_TEST_ADB"), os.Getenv("ANDROID_SERIAL")
	if adb == "" || !strings.HasPrefix(serial, "emulator-") {
		t.Fatal("disposable emulator required")
	}
	device := func(input []byte, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, adb, append([]string{"-s", serial}, args...)...)
		cmd.Stdin = bytes.NewReader(input)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("adb %s: %v %s", args[0], e, out)
		}
		return out
	}
	root, e := filepath.Abs("../../..")
	if e != nil {
		t.Fatal(e)
	}
	device(nil, "install", "-r", filepath.Join(root, "android/app/build/outputs/apk/debug/app-debug.apk"))
	device(nil, "install", "-r", filepath.Join(root, "android/app/build/outputs/apk/androidTest/debug/app-debug-androidTest.apk"))
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	customer := command(c)
	customer.Customer = &Customer{ID: testID(2), Revision: ptr(int64(0)), Name: "Android customer", Active: ptr(true)}
	f.expect("POST", "customers/commands", c, customer, "")
	f.activate(10000, 700)
	mux := http.NewServeMux()
	Service{f.pool}.Register(mux)
	weighing.Service{Pool: f.pool}.Register(mux)
	var drop atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && drop.Load() {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r)
			if rec.Code != 200 {
				t.Errorf("dropped request failed: %d %s", rec.Code, rec.Body.String())
			}
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close()
			}
			return
		}
		mux.ServeHTTP(w, r)
	}))
	defer server.Close()
	parsed, _ := url.Parse(server.URL)
	port := "tcp:" + parsed.Port()
	device(nil, "reverse", port, port)
	forwarded := true
	database := "sales-acceptance-" + weighing.NewID() + ".db"
	input := map[string]string{"business": testID(1), "customer": testID(2), "sale": testID(3), "commodity": testID(4), "grade": testID(5), "commodity2": testID(6), "grade2": testID(7), "url": server.URL + "/", "token": c.Token, "database": database}
	encoded, _ := json.Marshal(input)
	device(encoded, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'mkdir -p files; cat > files/sales-acceptance-input.json'")
	t.Cleanup(func() {
		if forwarded {
			device(nil, "reverse", "--remove", port)
		}
		device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
		device(nil, "shell", "run-as", "id.lame.app.debug", "rm", "-f", "files/sales-acceptance-input.json", "files/sales-acceptance-result.json", "databases/"+database, "databases/"+database+"-wal", "databases/"+database+"-shm", "shared_prefs/sales_credentials.xml")
	})
	stage := func(name string) {
		t.Helper()
		out := device(nil, "shell", "am", "instrument", "-w", "-r", "-e", "class", "id.lame.app.sales.SalesAcceptanceTest", "-e", "salesStage", name, "id.lame.app.debug.test/androidx.test.runner.AndroidJUnitRunner")
		if !bytes.Contains(out, []byte("OK (1 test)")) {
			t.Fatalf("Android Sales %s: %s", name, out)
		}
		t.Log("Android Sales", name, "passed")
	}
	stage("import")
	stage("draftReview")
	device(nil, "reverse", "--remove", port)
	forwarded = false
	stage("prepare")
	f.count("SELECT count(*) FROM sales_finals", 0)
	device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
	device(nil, "reverse", port, port)
	forwarded = true
	drop.Store(true)
	stage("lost")
	f.count("SELECT count(*) FROM sales_finals", 1)
	device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
	drop.Store(false)
	stage("recover")
	stage("payments")
	f.balance(c, 0)
	f.count("SELECT count(*) FROM customer_payment_operations", 2)
	f.count("SELECT count(*) FROM customer_receivable_effects", 4)
	f.count("SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE source_id=$1", -1003, testID(3))
	f.count("SELECT count(*) FROM inventory_movements WHERE source_id=$1", 2, testID(3))
	var report struct {
		Operations []struct{ ID, Kind, Payload, Receipt string }
	}
	if e = json.Unmarshal(device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/sales-acceptance-result.json"), &report); e != nil {
		t.Fatal(e)
	}
	if len(report.Operations) != 5 {
		t.Fatal("operation count", len(report.Operations))
	}
	for _, op := range report.Operations {
		var command Command
		var expected, actual any
		if json.Unmarshal([]byte(op.Payload), &command) != nil || json.Unmarshal([]byte(op.Receipt), &expected) != nil {
			t.Fatal("invalid Android report")
		}
		raw, e := (Service{f.pool}).Apply(testContext, c.Token, op.Kind, command)
		if e != nil {
			t.Fatal(e)
		}
		encoded, _ := json.Marshal(raw)
		if json.Unmarshal(encoded, &actual) != nil || !reflect.DeepEqual(expected, actual) {
			t.Fatal("receipt mismatch")
		}
	}
	f.balance(c, 0)
	f.count("SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE source_id=$1", -1003, testID(3))
	f.count("SELECT count(*) FROM customer_payment_operations", 2)
}
