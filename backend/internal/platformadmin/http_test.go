package platformadmin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type directoryFunc func(context.Context, string, Query) (Page, error)

func (f directoryFunc) List(c context.Context, s string, q Query) (Page, error) { return f(c, s, q) }
func (f directoryFunc) History(context.Context, string, HistoryQuery) (HistoryPage, error) {
	return HistoryPage{}, errors.New("unexpected history request")
}
func TestStrictTransportAndSafeErrors(t *testing.T) {
	token := tokenPrefix + strings.Repeat("a", 64)
	called := 0
	mux := http.NewServeMux()
	Service{directoryFunc(func(_ context.Context, _ string, q Query) (Page, error) {
		called++
		if q.Limit != 25 {
			t.Fatal(q)
		}
		return Page{}, errors.New("private database credential")
	})}.Register(mux)
	for _, tc := range []struct {
		method, path, auth string
		status             int
	}{
		{"GET", "", "", 401}, {"GET", "", strings.Repeat("b", 64), 401},
		{"POST", "", token, 405}, {"HEAD", "", token, 405}, {"GET", "?limit=0", token, 400},
		{"GET", "?limit=101", token, 400}, {"GET", "?role=PLATFORM_ADMIN", token, 400},
		{"GET", "?q=a&q=b", token, 400}, {"GET", "?cursor=invalid", token, 400}, {"GET", "?q=%00", token, 400},
		{"GET", "?status=", token, 400}, {"GET", "?status=active", token, 400}, {"GET", "?status=UNKNOWN", token, 400}, {"GET", "?status=UNSET&status=ACTIVE", token, 400},
		{"GET", "", token, 503},
	} {
		r := httptest.NewRequest(tc.method, "/v1/platform/tenants"+tc.path, nil)
		if tc.auth != "" {
			r.Header.Set("Authorization", "Bearer "+tc.auth)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "private") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if called != 1 {
		t.Fatal("invalid request reached store", called)
	}
	for _, body := range []bool{false, true} {
		r := httptest.NewRequest("GET", "/v1/platform/tenants", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		if body {
			r.ContentLength = 1
		} else {
			r.Header.Add("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code < 400 {
			t.Fatal("ambiguous auth/body accepted")
		}
	}
	denied := http.NewServeMux()
	Service{directoryFunc(func(context.Context, string, Query) (Page, error) { return Page{}, ErrAccess })}.Register(denied)
	r := httptest.NewRequest("GET", "/v1/platform/tenants", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	denied.ServeHTTP(w, r)
	if w.Code != 403 || strings.Contains(w.Body.String(), "tenants") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestLifecycleFilterAndNoWriteRoutes(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000001"
	q := Query{Limit: 1, Search: "kebun", Status: Unset, Cursor: nextCursor(id, "kebun", Unset)}
	if _, e := q.validate(); e != nil {
		t.Fatal(e)
	}
	for _, s := range []LifecycleStatus{"", Active, Suspended, Closed} {
		q.Status = s
		if _, e := q.validate(); e == nil {
			t.Fatal("cursor crossed status filter", s)
		}
	}
	token := tokenPrefix + strings.Repeat("a", 64)
	mux := http.NewServeMux()
	calls := 0
	Service{directoryFunc(func(_ context.Context, _ string, q Query) (Page, error) {
		calls++
		if !q.Status.valid() {
			t.Fatal(q)
		}
		return Page{Tenants: []Tenant{}}, nil
	})}.Register(mux)
	for _, status := range []LifecycleStatus{Unset, Active, Suspended, Closed} {
		r := httptest.NewRequest("GET", "/v1/platform/tenants?status="+string(status), nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	for _, action := range []string{"activate", "suspend", "close"} {
		r := httptest.NewRequest("POST", "/v1/platform/tenants/"+id+"/"+action, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 404 {
			t.Fatal("write route exists", w.Code)
		}
	}
	if calls != 4 {
		t.Fatal(calls)
	}
}
func TestCursorBoundToSearchAndLimits(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000001"
	q := Query{Search: "Usaha %_", Limit: 1, Cursor: nextCursor(id, "Usaha %_", "")}
	after, e := q.validate()
	if e != nil || after != id {
		t.Fatal(after, e)
	}
	q.Search = "other"
	if _, e = q.validate(); e == nil {
		t.Fatal("cross-filter cursor accepted")
	}
	for _, q := range []Query{{Limit: 1, Search: strings.Repeat("x", 121)}, {Limit: -1}, {Limit: 1, Cursor: strings.Repeat("x", 513)}} {
		if _, e := q.validate(); e == nil {
			t.Fatal(q)
		}
	}
}
