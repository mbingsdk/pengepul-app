//go:build integration && androidacceptance

package purchase

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lame.local/backend/internal/supplierfinance"
	"lame.local/backend/internal/supplierledger"
	"lame.local/backend/internal/weighing"
)

// Explicitly tagged disposable-emulator acceptance. No development/pilot cutover.
func TestAndroidFinanceAcceptance(t *testing.T) {
	testAndroidFinanceAcceptance(t, false)
}

func TestAndroidFinanceUIAcceptance(t *testing.T) {
	testAndroidFinanceAcceptance(t, true)
}

func testAndroidFinanceAcceptance(t *testing.T, ui bool) {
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
			t.Fatalf("adb %s failed: %v %s", args[0], e, out)
		}
		return out
	}
	root, e := filepath.Abs("../../..")
	if e != nil {
		t.Fatal(e)
	}
	device(nil, "install", "-r", filepath.Join(root, "android/app/build/outputs/apk/debug/app-debug.apk"))
	device(nil, "install", "-r", filepath.Join(root, "android/app/build/outputs/apk/androidTest/debug/app-debug-androidTest.apk"))
	f, c := activeFinance(t)
	_, base, segment := ledgerExample(t, f)
	var drop atomic.Bool
	drop.Store(true)
	mux := http.NewServeMux()
	supplierfinance.Service{Pool: f.pool}.Register(mux)
	weighing.Service{Pool: f.pool}.Register(mux)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && drop.Load() {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r)
			if rec.Code != 200 {
				t.Errorf("dropped request was not committed: %d %s", rec.Code, rec.Body.String())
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
	database := "finance-acceptance-" + weighing.NewID() + ".db"
	input := map[string]string{"business": ident(1), "supplier": ident(3), "url": server.URL + "/", "token": c.Token, "database": database}
	for _, label := range []string{"payment", "advance", "apply", "credit", "conflict", "revoked"} {
		input[label+"_op"] = weighing.NewID()
		input[label+"_source"] = weighing.NewID()
	}
	encoded, _ := json.Marshal(input)
	device(encoded, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'mkdir -p files; cat > files/finance-acceptance-input.json'")
	t.Cleanup(func() {
		if forwarded {
			device(nil, "reverse", "--remove", port)
		}
		device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
		device(nil, "shell", "run-as", "id.lame.app.debug", "rm", "-f", "files/finance-acceptance-input.json", "files/finance-acceptance-result.json", "databases/"+database, "databases/"+database+"-wal", "databases/"+database+"-shm", "shared_prefs/finance_credentials.xml")
	})
	stage := func(name string) {
		t.Helper()
		class := "id.lame.app.finance.FinanceAcceptanceTest"
		if ui {
			class = "id.lame.app.finance.FinanceUiAcceptanceTest"
		}
		out := device(nil, "shell", "am", "instrument", "-w", "-r", "-e", "class", class, "-e", "financeStage", name, "id.lame.app.debug.test/androidx.test.runner.AndroidJUnitRunner")
		if !bytes.Contains(out, []byte("OK (1 test)")) {
			t.Fatalf("Android finance %s: %s", name, out)
		}
		t.Log("Android finance", name, "passed")
	}
	stage("import")
	device(nil, "reverse", "--remove", port)
	forwarded = false
	stage("prepare")
	if ui {
		var prepared struct {
			Operations []struct{ Kind, Source string }
		}
		if err := json.Unmarshal(device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/finance-acceptance-result.json"), &prepared); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, op := range prepared.Operations {
			if op.Kind == "ADVANCE" {
				input["advance_source"] = op.Source
				found = true
			}
		}
		if !found {
			t.Fatal("UI did not create advance intent")
		}
		encoded, _ = json.Marshal(input)
		device(encoded, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'cat > files/finance-acceptance-input.json'")
	}
	ledgerCount(t, f, "supplier_finance_operations", 0)
	device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
	device(nil, "reverse", port, port)
	forwarded = true
	stage("lost")
	ledgerCount(t, f, "supplier_finance_operations", 1)
	device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
	drop.Store(false)
	stage("sync")
	stage("sync")
	ledgerCount(t, f, "supplier_finance_operations", 2)
	stage("apply")
	stage("credit")
	ledgerPosition(t, f, supplierledger.Position{Payable: -940300, AvailableAdvance: 400000, Net: -1340300})
	ledgerPriceAdjustment(t, f, base, segment, 9000)
	stage("prepare-conflict")
	other := financeGrant(t, f, f.owner.UserID, "OWNER", financeScopes, time.Hour/2)
	op := financeOp(other, supplierledger.AdvanceApplication, 142100)
	op.AdvanceKind = supplierledger.Advance
	op.AdvanceSourceID = input["advance_source"]
	financeSend(t, f, other, op, "")
	stage("conflict")
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE supplier_finance_device_grants SET revoked_at=clock_timestamp() WHERE business_id='%s' AND device_id='%s'`, ident(1), c.DeviceID))
	stage("revoked")
	ledgerCount(t, f, "supplier_finance_operations", 5)
	ledgerPosition(t, f, supplierledger.Position{Payable: 0, AvailableAdvance: 257900, Net: -257900})
	var report struct {
		Operations []struct{ ID, Hash, Receipt string }
	}
	raw := device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/finance-acceptance-result.json")
	if e = json.Unmarshal(raw, &report); e != nil {
		t.Fatal(e)
	}
	if len(report.Operations) != 6 {
		t.Fatal("retained intents", len(report.Operations))
	}
	accepted := 0
	for _, operation := range report.Operations {
		if operation.Receipt == "" {
			continue
		}
		accepted++
		var hash, receipt []byte
		if e = f.pool.QueryRow(context.Background(), `SELECT request_hash,result FROM supplier_finance_operations WHERE business_id=$1 AND operation_id=$2`, ident(1), operation.ID).Scan(&hash, &receipt); e != nil {
			t.Fatal(e)
		}
		if hex.EncodeToString(hash) != operation.Hash {
			t.Fatal("Go/Kotlin request bytes differ", operation.ID)
		}
		var serverReceipt, localReceipt supplierfinance.Receipt
		if json.Unmarshal(receipt, &serverReceipt) != nil || json.Unmarshal([]byte(operation.Receipt), &localReceipt) != nil || serverReceipt != localReceipt {
			t.Fatal("server/local receipt mismatch")
		}
	}
	if accepted != 4 {
		t.Fatal("matched receipts", accepted)
	}
}
