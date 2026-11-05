//go:build integration

package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lame.local/backend/internal/platform/privatefile"
	"lame.local/backend/internal/weighing"
)

// Test-only mailbox/control routes. They are never linked into cmd/api. Every
// invocation creates an isolated schema; there is no cutover or transaction data.
func TestAuthAndroidBrowserHarness(t *testing.T) {
	if os.Getenv("AUTH_ANDROID_FIXTURE") != "true" {
		t.Skip("explicit disposable APK/browser fixture only")
	}
	ctx := context.Background()
	s, m, _ := authFixture(t)
	s.EnrollmentKey = []byte("01234567890123456789012345678901")
	nonce := secret()
	done := make(chan struct{}, 1)
	var stage atomic.Value
	stage.Store("READY")
	h := &HTTP{Store: s, Origin: "http://127.0.0.1:5187", DevLoopback: true, slots: make(chan struct{}, 4)}
	mux := http.NewServeMux()
	h.Register(mux)
	weighing.Service{Pool: s.Pool}.Register(mux)
	mux.HandleFunc("POST /__test__/{action}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Key") != nonce {
			w.WriteHeader(403)
			return
		}
		switch r.PathValue("action") {
		case "code":
			send(w, 200, map[string]string{"code": m.last()})
		case "stage":
			send(w, 200, map[string]any{"stage": stage.Load()})
		case "pending":
			stage.Store("PENDING")
			send(w, 200, map[string]bool{"ok": true})
		case "approved":
			stage.Store("APPROVED")
			send(w, 200, map[string]bool{"ok": true})
		case "provision":
			var account, business, installation string
			e := s.Pool.QueryRow(ctx, `SELECT a.id::text,m.business_id::text,i.id::text FROM auth_accounts a JOIN memberships m ON m.user_id=a.id JOIN auth_client_installations i ON i.account_id=a.id WHERE a.phone='+628111110032'`).Scan(&account, &business, &installation)
			if e != nil {
				failure(w, e)
				return
			}
			_, e = s.ProvisionAccountDevice(ctx, EnrollmentGrant{BusinessID: business, AccountID: account, InstallationID: installation, Module: "FIELD", Role: "OWNER", Operator: "disposable AUTH3 fixture", Approval: "explicit fixture acceptance", Reason: "No business effects or cutover", Capabilities: []string{"weighing.write"}, ExpiresAt: time.Now().Add(time.Hour), MaximumDuration: 2 * time.Hour})
			if e != nil {
				failure(w, e)
				return
			}
			send(w, 200, map[string]bool{"ok": true})
		case "complete":
			stage.Store("COMPLETE")
			send(w, 200, map[string]bool{"ok": true})
		case "stop":
			select {
			case done <- struct{}{}:
			default:
			}
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	})
	var lost atomic.Bool
	var traceMu sync.Mutex
	var trace []string
	defer func() { t.Log("Android request/status trace (no bodies):", trace) }()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/v1/auth/applications" && !lost.Load() {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r)
			if rec.Code == 200 {
				lost.Store(true)
				conn, _, e := w.(http.Hijacker).Hijack()
				if e == nil {
					_ = conn.Close()
				}
				return
			}
			for k, v := range rec.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return
		}
		if r.Header.Get("X-Lame-Client") == "ANDROID" {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r)
			traceMu.Lock()
			trace = append(trace, fmt.Sprintf("%s %s %d", r.Method, r.URL.Path, rec.Code))
			traceMu.Unlock()
			for k, v := range rec.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return
		}
		mux.ServeHTTP(w, r)
	})
	listener, e := net.Listen("tcp", "127.0.0.1:18087")
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	defer server.Close()
	f, e := privatefile.Create(os.Getenv("AUTH_BROWSER_PRIVATE_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.NewEncoder(f).Encode(map[string]string{"api": server.URL, "test_key": nonce, "password": testPassword}); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	t.Log("Disposable native/browser fixture ready; owner-only configuration created")
	select {
	case <-done:
	case <-time.After(20 * time.Minute):
		t.Fatal("native/browser fixture deadline")
	}
	if stage.Load() != "COMPLETE" || !lost.Load() {
		t.Fatal("native acceptance incomplete or no committed response loss")
	}
	for table, want := range map[string]int{"businesses": 2, "memberships": 2, "auth_invitation_activations": 1, "auth_business_applications": 1, "auth_application_decisions": 1, "auth_onboarding_operations": 3, "auth_device_enrollments": 1, "weighing_devices": 1, "supplier_financial_effects": 0, "inventory_movements": 0, "customer_receivable_effects": 0} {
		var n int
		if e = s.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); e != nil || n != want {
			t.Errorf("%s count %d want %d: %v", table, n, want, e)
		}
	}
	for _, kind := range []string{"CREATE_TENANT", "APPLY", "DECIDE"} {
		var n int
		if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_onboarding_operations WHERE kind=$1`, kind).Scan(&n); e != nil || n != 1 {
			t.Errorf("%s receipts=%d: %v", kind, n, e)
		}
	}
	t.Log("Reconciled: two businesses/memberships, one activation/application/decision/enrollment, three onboarding receipts (create/apply/decide); zero financial/inventory/receivable effects")
}
