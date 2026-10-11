//go:build integration && androidacceptance

package purchase

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"lame.local/backend/internal/weighing"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Explicit opt-in build tag: normal integration runs do not silently skip an
// emulator test. verify:purchase-android runs this against disposable PostgreSQL.
func TestAndroidPurchaseAcceptance(t *testing.T) {
	adb := os.Getenv("PURCHASE_TEST_ADB")
	serial := os.Getenv("ANDROID_SERIAL")
	if adb == "" || serial == "" {
		t.Fatal("PURCHASE_TEST_ADB and ANDROID_SERIAL required; use a disposable emulator")
	}
	device := func(input []byte, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, adb, append([]string{"-s", serial}, args...)...)
		cmd.Stdin = bytes.NewReader(input)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("adb %s failed: %v %s", args[0], err, output)
		}
		return output
	}
	// Explicit emulator requirement prevents touching a real pilot installation.
	if !strings.HasPrefix(serial, "emulator-") {
		t.Fatal("disposable emulator serial required")
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	device(nil, "install", "-r", filepath.Join(root, "android/app/build/outputs/apk/debug/app-debug.apk"))
	device(nil, "install", "-r", filepath.Join(root, "android/app/build/outputs/apk/androidTest/debug/app-debug-androidTest.apk"))
	f := newAPI(t)
	session := weighing.NewID()
	revision := int64(0)
	send := func(kind, entity string, p weighing.Payload) {
		t.Helper()
		op := weighing.Operation{OperationID: weighing.NewID(), BusinessID: ident(1), DeviceID: ident(20), EntityID: entity, SessionID: session, BaseRevision: revision, Kind: kind, OccurredAt: time.Now().UTC(), Payload: p}
		status, raw := f.request("POST", "/v1/weighing/operations", f.fieldToken, op)
		if status != 200 {
			t.Fatalf("%s: %d %s", kind, status, raw)
		}
		var r weighing.Receipt
		if e := json.Unmarshal(raw, &r); e != nil {
			t.Fatal(e)
		}
		revision = r.Revision
	}
	count := int32(23)
	send("session.create", session, weighing.Payload{SupplierID: ident(3), ExpectedCount: &count})
	for n := int32(1); n <= 23; n++ {
		gross, tare := int64(51400), int64(2200)
		if n == 23 {
			gross, tare = 1000, 0
		}
		send("entry.add", weighing.NewID(), weighing.Payload{SequenceNumber: n, CommodityID: ident(6), GradeID: ident(7), GrossWeightGrams: gross, TareWeightGrams: tare, NetWeightGrams: gross - tare})
	}
	send("session.review", session, weighing.Payload{})
	send("session.finalize", session, weighing.Payload{})
	u, _ := url.Parse(f.server.URL)
	port := "tcp:" + u.Port()
	device(nil, "reverse", port, port)
	forwarded := true
	t.Cleanup(func() {
		if forwarded {
			device(nil, "reverse", "--remove", port)
		}
	})
	database := "purchase-acceptance-" + weighing.NewID() + ".db"
	input, _ := json.Marshal(map[string]string{"business": ident(1), "session": session, "url": f.server.URL + "/", "token": f.token, "database": database})
	t.Cleanup(func() {
		device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
		device(nil, "shell", "run-as", "id.lame.app.debug", "rm", "-f", "files/purchase-acceptance-input.json", "files/purchase-acceptance-result.json", "databases/"+database, "databases/"+database+"-wal", "databases/"+database+"-shm")
	})
	device(input, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'mkdir -p files; cat > files/purchase-acceptance-input.json'")
	stage := func(name string) {
		t.Helper()
		output := device(nil, "shell", "am", "instrument", "-w", "-r", "-e", "class", "id.lame.app.purchase.PurchaseAcceptanceTest", "-e", "purchaseStage", name, "id.lame.app.debug.test/androidx.test.runner.AndroidJUnitRunner")
		if !bytes.Contains(output, []byte("OK (1 test)")) {
			t.Fatalf("Android %s failed: %s", name, output)
		}
		t.Logf("Android %s passed", name)
	}
	stage("import")
	device(nil, "reverse", "--remove", port)
	forwarded = false
	stage("prepare")
	var before int
	if e := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM purchases").Scan(&before); e != nil || before != 0 {
		t.Fatalf("Offline preparation created server purchase: %v %d", e, before)
	}
	device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
	device(nil, "reverse", port, port)
	forwarded = true
	stage("sync")
	var report struct {
		Purchase   string
		Revision   int64
		State      string
		Operations []struct{ ID, Hash string }
	}
	raw := device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/purchase-acceptance-result.json")
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	check := func(expectedVersions int) {
		t.Helper()
		var purchases, versions, entries, operations int
		var total int64
		err := f.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM purchases),(SELECT count(*) FROM purchase_versions),(SELECT count(*) FROM purchase_version_entries),(SELECT count(*) FROM purchase_operations),(SELECT grand_total_rupiah FROM purchase_versions WHERE kind='BASE_FINAL')`).Scan(&purchases, &versions, &entries, &operations, &total)
		if err != nil || purchases != 1 || versions != expectedVersions || entries != 23*expectedVersions || operations != len(report.Operations) || total != 8659700 {
			t.Fatalf("Server acceptance: %v p=%d v=%d e=%d ops=%d total=%d", err, purchases, versions, entries, operations, total)
		}
		for _, op := range report.Operations {
			var hash []byte
			var result Receipt
			var data []byte
			if e := f.pool.QueryRow(context.Background(), "SELECT request_hash,result FROM purchase_operations WHERE business_id=$1 AND operation_id=$2", ident(1), op.ID).Scan(&hash, &data); e != nil {
				t.Fatal(e)
			}
			if hex.EncodeToString(hash) != op.Hash {
				t.Fatalf("Go/Kotlin canonical request hash differs for %s", op.ID)
			}
			if e := json.Unmarshal(data, &result); e != nil || result.PurchaseID != report.Purchase {
				t.Fatal("receipt mismatch", e)
			}
		}
	}
	check(1)
	device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
	stage("sync")
	check(1)
	t.Log(fmt.Sprintf("23 packages; Rp %d; %d stable receipts; force-stop/reopen/repeated sync; Go/Kotlin request hashes identical", 8659700, len(report.Operations)))
	stage("adjust")
	raw = device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/purchase-acceptance-result.json")
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	check(4)
	var deltas string
	if err := f.pool.QueryRow(context.Background(), `SELECT string_agg(delta_rupiah::text,',' ORDER BY reviewed_revision) FROM purchase_versions WHERE kind='ADJUSTMENT'`).Scan(&deltas); err != nil || deltas != "1082400,-1082400,0" {
		t.Fatal("adjustment deltas", deltas, err)
	}
	stage("sync")
	check(4)
	t.Log("Positive, negative and zero adjustments accepted; base version unchanged; repeated sync creates no versions or effects")
}
