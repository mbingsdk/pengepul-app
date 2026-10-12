//go:build integration && androidacceptance

package purchase

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"lame.local/backend/internal/weighing"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A separate UI suite retains the M3 repository acceptance unchanged. Only the
// emulator's disposable debug installation and this test's isolated schema reset.
func TestAndroidPurchaseUIAcceptance(t *testing.T) {
	adb, serial, port := os.Getenv("PURCHASE_TEST_ADB"), os.Getenv("ANDROID_SERIAL"), os.Getenv("PURCHASE_UI_API_PORT")
	if adb == "" || !strings.HasPrefix(serial, "emulator-") || port == "" {
		t.Fatal("Use verify:purchase-ui with a disposable emulator")
	}
	device := func(input []byte, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, adb, append([]string{"-s", serial}, args...)...)
		cmd.Stdin = bytes.NewReader(input)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("adb %s failed: %v %s", args[0], err, output)
		}
		return output
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	device(nil, "install", "-r", filepath.Join(root, "android/app/build/outputs/apk/debug/app-debug.apk"))
	device(nil, "install", "-r", filepath.Join(root, "android/app/build/outputs/apk/androidTest/debug/app-debug-androidTest.apk"))
	device(nil, "shell", "pm", "clear", "id.lame.app.debug")
	t.Cleanup(func() {
		device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
		device(nil, "shell", "pm", "clear", "id.lame.app.debug")
	})
	f := newAPI(t)
	session := weighing.NewID()
	revision := int64(0)
	send := func(kind, entity string, payload weighing.Payload) {
		t.Helper()
		op := weighing.Operation{OperationID: weighing.NewID(), BusinessID: ident(1), DeviceID: ident(20), EntityID: entity, SessionID: session, BaseRevision: revision, Kind: kind, OccurredAt: time.Now().UTC(), Payload: payload}
		status, raw := f.request("POST", "/v1/weighing/operations", f.fieldToken, op)
		if status != 200 {
			t.Fatalf("%s: %d %s", kind, status, raw)
		}
		var receipt weighing.Receipt
		if err := json.Unmarshal(raw, &receipt); err != nil {
			t.Fatal(err)
		}
		revision = receipt.Revision
	}
	count := int32(23)
	send("session.create", session, weighing.Payload{SupplierID: ident(3), ExpectedCount: &count})
	for n := int32(1); n <= count; n++ {
		gross, tare := int64(51400), int64(2200)
		if n == 23 {
			gross, tare = 1000, 0
		}
		send("entry.add", weighing.NewID(), weighing.Payload{SequenceNumber: n, CommodityID: ident(6), GradeID: ident(7), GrossWeightGrams: gross, TareWeightGrams: tare, NetWeightGrams: gross - tare})
	}
	send("session.review", session, weighing.Payload{})
	send("session.finalize", session, weighing.Payload{})
	u, _ := url.Parse(f.server.URL)
	var proxy *http.Server
	start := func() {
		t.Helper()
		listener, err := net.Listen("tcp", "127.0.0.1:"+port)
		if err != nil {
			t.Fatal(err)
		}
		proxy = &http.Server{Handler: httputil.NewSingleHostReverseProxy(u), ReadHeaderTimeout: 5 * time.Second}
		go func(server *http.Server) { _ = server.Serve(listener) }(proxy)
	}
	start()
	t.Cleanup(func() { _ = proxy.Close() })
	input, _ := json.Marshal(map[string]string{"business": ident(1), "session": session, "token": f.token, "field_token": f.fieldToken})
	device(input, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'mkdir -p files; cat > files/purchase-ui-input.json'")
	artifacts := filepath.Join(root, ".cache", "purchase-ui-evidence")
	if err := os.MkdirAll(artifacts, 0700); err != nil {
		t.Fatal(err)
	}
	stage := func(name string) {
		t.Helper()
		device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
		output := device(nil, "shell", "am", "instrument", "-w", "-r", "-e", "class", "id.lame.app.purchase.PurchaseUiAcceptanceTest", "-e", "purchaseUiStage", name, "id.lame.app.debug.test/androidx.test.runner.AndroidJUnitRunner")
		if !bytes.Contains(output, []byte("OK (1 test)")) {
			t.Fatalf("UI stage %s failed: %s", name, output)
		}
		t.Logf("Real UI and ViewModel %s passed", name)
	}
	stage("prepare")
	_ = proxy.Close() // Real connection refusal, not a mocked repository or sync result.
	stage("offline-final")
	stage("restart-offline")
	var versions int
	if err := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM purchase_versions").Scan(&versions); err != nil || versions != 0 {
		t.Fatalf("Offline UI finalization reached server: %v %d", err, versions)
	}
	start()
	stage("sync")
	check := func(expectedVersions int) {
		t.Helper()
		var report struct {
			Purchase   string
			Operations []struct{ ID, Hash string }
		}
		if err := json.Unmarshal(device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/purchase-ui-result.json"), &report); err != nil {
			t.Fatal(err)
		}
		var purchases, versions, members, operations int
		var original int64
		err := f.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM purchases),(SELECT count(*) FROM purchase_versions),(SELECT count(*) FROM purchase_version_entries),(SELECT count(*) FROM purchase_operations),(SELECT grand_total_rupiah FROM purchase_versions WHERE kind='BASE_FINAL')`).Scan(&purchases, &versions, &members, &operations, &original)
		if err != nil || purchases != 1 || versions != expectedVersions || members != expectedVersions*23 || operations != len(report.Operations) || original != 8659700 {
			t.Fatalf("UI server state: %v purchases=%d versions=%d members=%d ops=%d original=%d", err, purchases, versions, members, operations, original)
		}
		for _, op := range report.Operations {
			var hash []byte
			if err := f.pool.QueryRow(context.Background(), "SELECT request_hash FROM purchase_operations WHERE business_id=$1 AND operation_id=$2", ident(1), op.ID).Scan(&hash); err != nil || hex.EncodeToString(hash) != op.Hash {
				t.Fatalf("UI operation receipt/hash: %v", err)
			}
		}
	}
	check(1)
	stage("sync") // Another process restart and retry must not create another effect.
	check(1)
	stage("adjust")
	check(2)
	var replacement, delta int64
	if err := f.pool.QueryRow(context.Background(), "SELECT grand_total_rupiah,delta_rupiah FROM purchase_versions WHERE kind='ADJUSTMENT'").Scan(&replacement, &delta); err != nil || replacement != 9742100 || delta != 1082400 {
		t.Fatalf("UI adjustment: %v %d %d", err, replacement, delta)
	}
	for _, name := range []string{"purchase", "price", "review", "history", "history-offline", "history-adjustment"} {
		data := device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/purchase-ui-"+name+".png")
		if err := os.WriteFile(filepath.Join(artifacts, name+".png"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("UI screenshots saved in .cache/purchase-ui-evidence; original and adjustment versions immutable, duplicate retry verified")
	// Another freshly authorized device can inspect history but must not acquire
	// the original writer's local aggregate or offer another create operation.
	var purchaseID string
	if err := f.pool.QueryRow(context.Background(), "SELECT id FROM purchases").Scan(&purchaseID); err != nil {
		t.Fatal(err)
	}
	reader := f.grant("ADMIN", "")
	device(nil, "shell", "pm", "clear", "id.lame.app.debug")
	input, _ = json.Marshal(map[string]string{"business": ident(1), "session": session, "purchase": purchaseID, "token": reader.Token})
	device(input, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'mkdir -p files; cat > files/purchase-ui-input.json'")
	stage("remote")
}
