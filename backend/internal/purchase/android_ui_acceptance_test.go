//go:build integration && androidacceptance

package purchase

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"lame.local/backend/internal/weighing"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A separate UI suite retains the M3 repository acceptance unchanged. Only the
// emulator's disposable debug installation and this test's isolated schema reset.
func TestAndroidPurchaseUIAcceptance(t *testing.T) {
	if os.Getenv("PURCHASE_VOLUME") == "1" {
		for _, count := range []int32{100, 500, 1000} {
			t.Run(fmt.Sprint(count), func(t *testing.T) { androidPurchaseUI(t, count) })
		}
		return
	}
	androidPurchaseUI(t, 23)
}

func androidPurchaseUI(t *testing.T, count int32) {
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
	secrets := []string{f.token, f.fieldToken}
	t.Cleanup(func() {
		logs := device(nil, "logcat", "-d", "-t", "5000")
		for _, secret := range secrets {
			if bytes.Contains(logs, []byte(secret)) {
				t.Error("A test credential appeared in Android logs")
			}
		}
	})
	reliability := os.Getenv("PURCHASE_RELIABILITY") == "1"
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
	seedStart := time.Now()
	if !reliability {
		send("session.create", session, weighing.Payload{SupplierID: ident(3), ExpectedCount: &count})
		for n := int32(1); n <= count; n++ {
			gross, tare := int64(51400), int64(2200)
			if n == count {
				gross, tare = 1000, 0
			}
			send("entry.add", weighing.NewID(), weighing.Payload{SequenceNumber: n, CommodityID: ident(6), GradeID: ident(7), GrossWeightGrams: gross, TareWeightGrams: tare, NetWeightGrams: gross - tare})
		}
		send("session.review", session, weighing.Payload{})
		send("session.finalize", session, weighing.Payload{})
	}
	seedDuration := time.Since(seedStart)
	u, _ := url.Parse(f.server.URL)
	var proxy *http.Server
	var loseFinal atomic.Bool
	var dropped atomic.Int32
	start := func() {
		t.Helper()
		listener, err := net.Listen("tcp", "127.0.0.1:"+port)
		if err != nil {
			t.Fatal(err)
		}
		reverse := httputil.NewSingleHostReverseProxy(u)
		reverse.ErrorLog = log.New(io.Discard, "", 0)
		reverse.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) {
			// Close the real socket without any HTTP response. The upstream
			// transaction has already committed when ModifyResponse calls this.
			connection, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = connection.Close()
			}
		}
		reverse.ModifyResponse = func(response *http.Response) error {
			if !loseFinal.Load() || response.Request.URL.Path != "/v1/purchases/operations" || response.StatusCode != 200 {
				return nil
			}
			raw, err := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if err != nil {
				return err
			}
			response.Body = io.NopCloser(bytes.NewReader(raw))
			var receipt Receipt
			if err := json.Unmarshal(raw, &receipt); err != nil {
				return err
			}
			if receipt.VersionID != "" {
				dropped.Add(1)
				return errors.New("injected loss after committed finalization")
			}
			return nil
		}
		proxy = &http.Server{Handler: reverse, ReadHeaderTimeout: 5 * time.Second}
		go func(server *http.Server) { _ = server.Serve(listener) }(proxy)
	}
	start()
	t.Cleanup(func() { _ = proxy.Close() })
	mode := "0"
	if reliability {
		mode = "1"
	}
	input, _ := json.Marshal(map[string]string{"business": ident(1), "session": session, "token": f.token, "field_token": f.fieldToken, "reliability": mode, "count": fmt.Sprint(count)})
	device(input, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'mkdir -p files; cat > files/purchase-ui-input.json'")
	artifacts := filepath.Join(root, ".cache", "purchase-ui-evidence")
	if err := os.MkdirAll(artifacts, 0700); err != nil {
		t.Fatal(err)
	}
	stage := func(name string) {
		t.Helper()
		device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
		output := device(nil, "shell", "am", "instrument", "-w", "-r", "-e", "class", "id.lame.app.purchase.PurchaseUiAcceptanceTest", "-e", "purchaseUiStage", name, "id.lame.app.debug.test/androidx.test.runner.AndroidJUnitRunner")
		for _, secret := range secrets {
			output = bytes.ReplaceAll(output, []byte(secret), []byte("[redacted credential]"))
		}
		if !bytes.Contains(output, []byte("OK (1 test)")) {
			t.Fatalf("UI stage %s failed: %s", name, output)
		}
		t.Logf("Real UI and ViewModel %s passed", name)
	}
	if count != 23 {
		stage("volume")
		var report struct {
			Purchase   string
			Operations []struct{ ID, Hash string }
			Versions   []struct {
				ID, Digest, Canonical string
				Total, Delta          int64
			}
			Metrics map[string]int64
		}
		if err := json.Unmarshal(device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/purchase-ui-result.json"), &report); err != nil {
			t.Fatal(err)
		}
		var versions, members, operations int
		var total int64
		queryStart := time.Now()
		if err := f.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM purchase_versions),(SELECT count(*) FROM purchase_version_entries),(SELECT count(*) FROM purchase_operations),(SELECT grand_total_rupiah FROM purchase_versions)`).Scan(&versions, &members, &operations, &total); err != nil || versions != 1 || members != int(count) || operations != len(report.Operations) || total != int64(count-1)*49200+1000 {
			t.Fatalf("Volume reconciliation failed: %v %d %d %d %d", err, versions, members, operations, total)
		}
		queryDuration := time.Since(queryStart)
		for _, op := range report.Operations {
			var hash []byte
			if err := f.pool.QueryRow(context.Background(), "SELECT request_hash FROM purchase_operations WHERE business_id=$1 AND operation_id=$2", ident(1), op.ID).Scan(&hash); err != nil || hex.EncodeToString(hash) != op.Hash {
				t.Fatal("Volume receipt/hash mismatch", err)
			}
		}
		if len(report.Versions) != 1 {
			t.Fatal("Missing Room versions")
		}
		for _, v := range report.Versions {
			var total, delta int64
			var digest, canonical string
			if err := f.pool.QueryRow(context.Background(), `SELECT grand_total_rupiah,delta_rupiah,review_hash,purchase_review_canonical(business_id,id) FROM purchase_versions WHERE business_id=$1 AND id=$2`, ident(1), v.ID).Scan(&total, &delta, &digest, &canonical); err != nil || total != v.Total || delta != v.Delta || digest != v.Digest || canonical != v.Canonical {
				t.Fatalf("Room/PostgreSQL immutable version mismatch: %v", err)
			}
		}
		t.Logf("VOLUME packages=%d seed_ms=%d reconcile_query_us=%d android_metrics=%v versions=%d receipts=%d", count, seedDuration.Milliseconds(), queryDuration.Microseconds(), report.Metrics, versions, operations)
		return
	}
	if reliability {
		stage("field-enroll")
		_ = proxy.Close()
		stage("field-offline")
		var report struct {
			Session string
			Entries []struct {
				ID               string
				Gross, Tare, Net int64
			}
			Operations []string
		}
		if err := json.Unmarshal(device(nil, "exec-out", "run-as", "id.lame.app.debug", "cat", "files/weighing-ui-result.json"), &report); err != nil {
			t.Fatal(err)
		}
		session = report.Session
		var stored int
		if err := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM weighing_sessions WHERE id=$1", session).Scan(&stored); err != nil || stored != 0 {
			t.Fatal("Offline session reached server", err, stored)
		}
		start()
		stage("field-sync")
		for _, entry := range report.Entries {
			var gross, tare, net int64
			if err := f.pool.QueryRow(context.Background(), "SELECT gross_weight_grams,tare_weight_grams,net_weight_grams FROM weighing_entries WHERE business_id=$1 AND session_id=$2 AND id=$3", ident(1), session, entry.ID).Scan(&gross, &tare, &net); err != nil || gross != entry.Gross || tare != entry.Tare || net != entry.Net {
				t.Fatalf("Room/server original mismatch: %v", err)
			}
		}
		for _, id := range report.Operations {
			if err := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM weighing_operations WHERE business_id=$1 AND operation_id=$2", ident(1), id).Scan(&stored); err != nil || stored != 1 {
				t.Fatal("Weighing receipt mismatch", err, stored)
			}
		}
		if err := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM weighing_corrections WHERE business_id=$1 AND session_id=$2", ident(1), session).Scan(&stored); err != nil || stored != 1 {
			t.Fatal("Correction lost", err, stored)
		}
		t.Logf("UI offline weighing reconciled: %d originals, one append-only correction, %d receipts", len(report.Entries), len(report.Operations))
		input, _ = json.Marshal(map[string]string{"business": ident(1), "session": session, "token": f.token, "field_token": f.fieldToken, "reliability": mode})
		device(input, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'cat > files/purchase-ui-input.json'")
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
	if reliability {
		loseFinal.Store(true)
		stage("sync-lost")
		deadline := time.Now().Add(30 * time.Second)
		for dropped.Load() == 0 && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if dropped.Load() == 0 {
			t.Fatal("No committed finalization response was dropped")
		}
		device(nil, "shell", "am", "force-stop", "id.lame.app.debug")
		if err := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM purchase_versions").Scan(&versions); err != nil || versions != 1 {
			t.Fatal("Missing committed finalization", err, versions)
		}
		loseFinal.Store(false)
		t.Log("Server committed finalization; response lost; process stopped before Room acknowledgement")
	}
	stage("sync")
	check := func(expectedVersions int) {
		t.Helper()
		var report struct {
			Purchase   string
			Operations []struct{ ID, Hash string }
			Versions   []struct {
				ID, Digest, Canonical string
				Total, Delta          int64
			}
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
		if len(report.Versions) != expectedVersions {
			t.Fatal("Missing Room versions")
		}
		for _, v := range report.Versions {
			var total, delta int64
			var digest, canonical string
			if err := f.pool.QueryRow(context.Background(), `SELECT grand_total_rupiah,delta_rupiah,review_hash,purchase_review_canonical(business_id,id) FROM purchase_versions WHERE business_id=$1 AND id=$2`, ident(1), v.ID).Scan(&total, &delta, &digest, &canonical); err != nil || total != v.Total || delta != v.Delta || digest != v.Digest || canonical != v.Canonical {
				t.Fatalf("Room/PostgreSQL immutable version mismatch: %v", err)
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
	secrets = append(secrets, reader.Token)
	device(nil, "shell", "pm", "clear", "id.lame.app.debug")
	input, _ = json.Marshal(map[string]string{"business": ident(1), "session": session, "purchase": purchaseID, "token": reader.Token, "reliability": mode})
	device(input, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'mkdir -p files; cat > files/purchase-ui-input.json'")
	stage("remote")
}
