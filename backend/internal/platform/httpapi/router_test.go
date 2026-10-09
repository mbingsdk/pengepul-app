package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubDatabase struct {
	err   error
	calls int
}

func (s *stubDatabase) Ping(ctx context.Context) error {
	s.calls++
	if _, ok := ctx.Deadline(); !ok {
		panic("missing health timeout")
	}
	return s.err
}

func TestHealth(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		body   string
	}{
		{"available", nil, 200, "ok"},
		{"unavailable", errors.New("secret connection details"), 503, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &stubDatabase{err: tc.err}
			handler := New(db, slog.New(slog.NewJSONHandler(io.Discard, nil)))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
			if response.Code != tc.status || response.Body.String() != "{\"status\":\""+tc.body+"\"}\n" {
				t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
			}
			if db.calls != 1 || response.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing database check or request ID")
			}
			if strings.Contains(response.Body.String(), "secret") {
				t.Fatal("leaked database error")
			}
		})
	}
}

func TestLivenessAndRoutes(t *testing.T) {
	db := &stubDatabase{err: errors.New("offline")}
	handler := New(db, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/livez", 200}, {"POST", "/healthz", 405}, {"GET", "/purchases", 404},
		{"GET", "/v1/purchases", 404}, {"POST", "/v1/purchases/operations", 404},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Fatalf("%s %s: %d", tc.method, tc.path, w.Code)
		}
	}
	if db.calls != 0 {
		t.Fatal("liveness must not depend on database")
	}
}
