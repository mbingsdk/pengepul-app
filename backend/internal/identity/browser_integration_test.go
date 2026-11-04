//go:build integration

package identity

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"lame.local/backend/internal/platform/privatefile"
)

// Opt-in real-browser fixture. No test mailbox or control route is linked into cmd/api.
func TestAuthBrowserHarness(t *testing.T) {
	if os.Getenv("AUTH_BROWSER_FIXTURE") != "true" {
		t.Skip("explicit disposable browser fixture only")
	}
	pool := authDB(t)
	m := &mailbox{}
	s := Store{Pool: pool, Provider: m, ChallengeKey: []byte("01234567890123456789012345678901")}
	h := &HTTP{Store: s, Origin: "http://127.0.0.1:5187", DevLoopback: true, slots: make(chan struct{}, 4)}
	mux := http.NewServeMux()
	h.Register(mux)
	nonce := secret()
	done := make(chan struct{}, 1)
	mux.HandleFunc("POST /__test__/code", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Key") != nonce {
			w.WriteHeader(403)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"code": m.last()})
	})
	mux.HandleFunc("POST /__test__/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Key") != nonce {
			w.WriteHeader(403)
			return
		}
		select {
		case done <- struct{}{}:
		default:
		}
		w.WriteHeader(204)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	uri, e := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	q := uri.Query()
	q.Set("search_path", pool.Config().ConnConfig.RuntimeParams["search_path"])
	uri.RawQuery = q.Encode()
	path := os.Getenv("AUTH_BROWSER_PRIVATE_FILE")
	file, e := privatefile.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	password := secret()
	if os.Getenv("AUTH_BROWSER_ONBOARDING") == "true" {
		if _, e = s.Bootstrap(context.Background(), "owner-auth2@example.test", "+628123456789", password); e != nil {
			t.Fatal(e)
		}
	}
	e = json.NewEncoder(file).Encode(map[string]string{"database_url": uri.String(), "api": server.URL, "test_key": nonce, "password": password})
	if e != nil {
		t.Fatal(e)
	}
	if e = file.Close(); e != nil {
		t.Fatal(e)
	}
	t.Log("Disposable browser fixture ready; private connection file created with owner-only ACL")
	select {
	case <-done:
	case <-time.After(20 * time.Minute):
		t.Fatal("browser fixture deadline")
	}
	var count int
	if e = pool.QueryRow(context.Background(), `SELECT count(*) FROM auth_accounts WHERE kind='PLATFORM_OWNER'`).Scan(&count); e != nil || count != 1 {
		t.Fatal("bootstrap count", count, e)
	}
	if e = pool.QueryRow(context.Background(), `SELECT count(*) FROM weighing_devices`).Scan(&count); e != nil || count != 0 {
		t.Fatal("AUTH-1 issued module devices", count, e)
	}
	if os.Getenv("AUTH_BROWSER_ONBOARDING") == "true" {
		for table, want := range map[string]int{"businesses": 2, "memberships": 2, "auth_invitation_activations": 1, "auth_business_applications": 1, "auth_application_decisions": 1, "auth_onboarding_operations": 4} {
			if e = pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&count); e != nil || count != want {
				t.Fatalf("%s count %d want %d: %v", table, count, want, e)
			}
		}
	}

}
