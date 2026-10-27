package platformadmin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type historyFunc func(context.Context, string, HistoryQuery) (HistoryPage, error)

func (f historyFunc) History(ctx context.Context, token string, q HistoryQuery) (HistoryPage, error) {
	return f(ctx, token, q)
}
func (f historyFunc) List(context.Context, string, Query) (Page, error) {
	return Page{}, errors.New("unexpected directory read")
}

func TestHistoryTransport(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000001"
	token := tokenPrefix + strings.Repeat("a", 64)
	tests := []struct {
		name, method, suffix, token string
		err                         error
		status                      int
		called                      bool
	}{
		{"missing token", "GET", "", "", nil, 401, false},
		{"tenant token", "GET", "", strings.Repeat("a", 64), nil, 401, false},
		{"write rejected", "POST", "", token, nil, 405, false},
		{"head rejected", "HEAD", "", token, nil, 405, false},
		{"unknown filter", "GET", "?business_id=other", token, nil, 400, false},
		{"duplicate limit", "GET", "?limit=1&limit=2", token, nil, 400, false},
		{"zero limit", "GET", "?limit=0", token, nil, 400, false},
		{"large limit", "GET", "?limit=101", token, nil, 400, false},
		{"malformed cursor", "GET", "?cursor=invalid", token, nil, 400, false},
		{"success", "GET", "?limit=1", token, nil, 200, true},
		{"denied", "GET", "", token, ErrAccess, 403, true},
		{"missing tenant", "GET", "", token, ErrNotFound, 404, true},
		{"private error", "GET", "", token, errors.New("private credential sql"), 503, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			mux := http.NewServeMux()
			Service{historyFunc(func(_ context.Context, bearer string, q HistoryQuery) (HistoryPage, error) {
				called = true
				if bearer != token || q.BusinessID != id {
					t.Fatal("identity mismatch")
				}
				return HistoryPage{BusinessID: id, Events: []Lifecycle{}}, tc.err
			})}.Register(mux)
			r := httptest.NewRequest(tc.method, "/v1/platform/tenants/"+id+"/lifecycle-history"+tc.suffix, nil)
			if tc.token != "" {
				r.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.status || called != tc.called || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "private") {
				t.Fatal(w.Code, w.Body.String(), called)
			}
			if tc.status != 200 && strings.Contains(w.Body.String(), id) {
				t.Fatal("error leaked identity")
			}
		})
	}
}

func TestHistoryCursorIsolation(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000001"
	other := "00000000-0000-4000-8000-000000000002"
	for _, revision := range []int64{1, 9223372036854775807} {
		q := HistoryQuery{BusinessID: id, Limit: 1, Cursor: nextHistoryCursor(id, revision)}
		got, err := q.validate()
		if err != nil || got != revision {
			t.Fatal(got, err)
		}
	}
	tests := []struct {
		name string
		q    HistoryQuery
	}{
		{"foreign tenant", HistoryQuery{other, nextHistoryCursor(id, 1), 25}},
		{"directory cursor", HistoryQuery{id, nextCursor(id, "", ""), 25}},
		{"negative revision", HistoryQuery{id, nextHistoryCursor(id, -1), 25}},
		{"zero revision", HistoryQuery{id, nextHistoryCursor(id, 0), 25}},
		{"oversized cursor", HistoryQuery{id, strings.Repeat("a", 513), 25}},
		{"invalid tenant", HistoryQuery{"not-uuid", "", 25}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.q.validate(); !errors.Is(err, ErrRequest) {
				t.Fatal(err)
			}
		})
	}
}
