//go:build integration && androidacceptance

package salesapi

import (
	"bytes"
	"context"
	"encoding/json"
	"lame.local/backend/internal/documents"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// One transport/repository smoke. Compose interaction is deliberately tested separately.
func TestAndroidDocumentSmoke(t *testing.T) {
	adb, serial := os.Getenv("PURCHASE_TEST_ADB"), os.Getenv("ANDROID_SERIAL")
	if adb == "" || !strings.HasPrefix(serial, "emulator-") {
		t.Fatal("disposable emulator required")
	}
	device := func(input []byte, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, adb, append([]string{"-s", serial}, args...)...)
		cmd.Stdin = bytes.NewReader(input)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("adb %s failed: %v", args[0], e)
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
	f.prepare(c)
	review := f.review(c)
	f.activate(10000, 700)
	f.expect("POST", "finalizations", c, finalize(c, review), "")
	f.expect("POST", "payments", c, payment(c, 705), "")
	mux := http.NewServeMux()
	documents.Service{Store: documents.Store{Pool: f.pool}}.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port := "tcp:" + u.Port()
	device(nil, "reverse", port, port)
	t.Cleanup(func() {
		device(nil, "reverse", "--remove", port)
		device(nil, "shell", "run-as", "id.lame.app.debug", "rm", "-f", "files/document-input.json")
	})
	input, _ := json.Marshal(map[string]string{"url": server.URL + "/", "business": testID(1), "actor": testID(8), "device": c.DeviceID, "token": c.Token, "source": testID(3)})
	device(input, "shell", "run-as", "id.lame.app.debug", "sh", "-c", "'mkdir -p files; cat > files/document-input.json'")
	before := documentFingerprint(t, f)
	out := device(nil, "shell", "am", "instrument", "-w", "-r", "-e", "class", "id.lame.app.documents.DocumentSmokeTest", "-e", "documentSmoke", "true", "id.lame.app.debug.test/androidx.test.runner.AndroidJUnitRunner")
	if !bytes.Contains(out, []byte("OK (1 test)")) {
		t.Fatalf("document Android smoke: %s", out)
	}
	if documentFingerprint(t, f) != before {
		t.Fatal("PDF read mutated fixture")
	}
	f.count("SELECT count(*) FROM sales_finals", 1)
	f.count("SELECT count(*) FROM customer_payment_operations", 1)
	f.count("SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE source_id=$1", -1003, testID(3))
	t.Log("Android DocumentRepository/PdfRenderer -> real Go HTTP -> disposable PostgreSQL passed; no read side effects")
}
