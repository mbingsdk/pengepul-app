//go:build integration && androidacceptance

package purchase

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

	"lame.local/backend/internal/inventoryapi"
	"lame.local/backend/internal/weighing"
)

// Uses the existing isolated PostgreSQL fixture and a disposable emulator only.
func TestAndroidInventoryAcceptance(t *testing.T) {
	adb, serial := os.Getenv("PURCHASE_TEST_ADB"), os.Getenv("ANDROID_SERIAL")
	if adb == "" || !strings.HasPrefix(serial, "emulator-") {
		t.Fatal("disposable emulator and PURCHASE_TEST_ADB required")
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
	f, _ := inventoryWriteFixture(t, 10000)
	c := inventoryWriter(t, f, ident(1), f.owner.UserID, "OWNER", []string{inventoryapi.Read, inventoryapi.Sort, inventoryapi.Shrinkage}, time.Hour/2)
	mux := http.NewServeMux()
	inventoryapi.Service{Pool: f.pool}.Register(mux)
	weighing.Service{Pool: f.pool}.Register(mux)
	var drop atomic.Bool
	drop.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && drop.Load() {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r)
			if rec.Code != 200 {
				t.Errorf("dropped request did not commit: %d %s", rec.Code, rec.Body.String())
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
	database := "inventory-acceptance-" + weighing.NewID() + ".db"
	input := map[string]string{"business": ident(1), "commodity": ident(6), "source": ident(7), "output": ident(800), "url": server.URL + "/", "token": c.Token, "database": database}
	encoded, _ := json.Marshal(input)
	device(encoded, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'mkdir -p files; cat > files/inventory-acceptance-input.json'")
	t.Cleanup(func() {
		if forwarded {
			device(nil, "reverse", "--remove", port)
		}
		device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
		device(nil, "shell", "run-as", "id.lame.app.debug", "rm", "-f", "files/inventory-acceptance-input.json", "files/inventory-acceptance-result.json", "databases/"+database, "databases/"+database+"-wal", "databases/"+database+"-shm", "shared_prefs/inventory_credentials.xml")
	})
	stage := func(name string) {
		t.Helper()
		out := device(nil, "shell", "am", "instrument", "-w", "-r", "-e", "class", "id.lame.app.inventory.InventoryAcceptanceTest", "-e", "inventoryStage", name, "id.lame.app.debug.test/androidx.test.runner.AndroidJUnitRunner")
		if !bytes.Contains(out, []byte("OK (1 test)")) {
			t.Fatalf("Android inventory %s: %s", name, out)
		}
		t.Log("Android inventory", name, "passed")
	}
	stage("import")
	device(nil, "reverse", "--remove", port)
	forwarded = false
	stage("prepare")
	ledgerCount(t, f, "inventory_operations", 0)
	device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
	device(nil, "reverse", port, port)
	forwarded = true
	stage("lost")
	ledgerCount(t, f, "inventory_operations", 1)
	device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
	drop.Store(false)
	stage("sync")
	stage("shrink")
	inventoryStock(t, f, ident(7), 2000)
	inventoryStock(t, f, ident(800), 6877)
	ledgerCount(t, f, "inventory_operations", 2)
	ledgerCount(t, f, "inventory_operation_audit", 2)
	ledgerCount(t, f, "inventory_movements", 4)
	ledgerCount(t, f, "supplier_ledger_entries", 0)
	var report struct {
		Operations []struct{ ID, Payload, Receipt string }
	}
	if e = json.Unmarshal(device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/inventory-acceptance-result.json"), &report); e != nil {
		t.Fatal(e)
	}
	if len(report.Operations) != 2 {
		t.Fatal("retained operation count", len(report.Operations))
	}
	for _, local := range report.Operations {
		var expected inventoryapi.Operation
		var receipt inventoryapi.Receipt
		if json.Unmarshal([]byte(local.Payload), &expected) != nil || json.Unmarshal([]byte(local.Receipt), &receipt) != nil {
			t.Fatal("invalid Android operation or receipt")
		}
		replay := inventorySend(t, f, c, expected, "")
		if !reflect.DeepEqual(replay, receipt) {
			t.Fatal("Android/server receipt mismatch")
		}
	}
	ledgerCount(t, f, "inventory_operations", 2)
	ledgerCount(t, f, "inventory_movements", 4)
}
