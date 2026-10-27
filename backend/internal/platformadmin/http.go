package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Directory interface {
	List(context.Context, string, Query) (Page, error)
	History(context.Context, string, HistoryQuery) (HistoryPage, error)
}
type Service struct{ Store Directory }

func (s Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("/v1/platform/tenants", s.list)
	mux.HandleFunc("/v1/platform/tenants/{business}/lifecycle-history", s.history)
}
func (s Service) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": code})
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		fail(405, "METHOD_NOT_ALLOWED")
		return
	}
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") || !validToken(strings.TrimPrefix(auth[0], "Bearer ")) {
		fail(401, "PLATFORM_ACCESS_REQUIRED")
		return
	}
	if r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
		fail(400, "INVALID_REQUEST")
		return
	}
	values, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(r.URL.RawQuery) > 2048 {
		fail(400, "INVALID_REQUEST")
		return
	}
	for k, v := range values {
		if (k != "q" && k != "cursor" && k != "limit" && k != "status") || len(v) != 1 {
			fail(400, "INVALID_REQUEST")
			return
		}
	}
	q := Query{Search: strings.TrimSpace(values.Get("q")), Cursor: values.Get("cursor"), Limit: 25}
	q.Status = LifecycleStatus(values.Get("status"))
	if values.Has("status") && q.Status == "" {
		fail(400, "INVALID_REQUEST")
		return
	}
	if values.Has("limit") {
		q.Limit, e = strconv.Atoi(values.Get("limit"))
		if e != nil {
			fail(400, "INVALID_REQUEST")
			return
		}
	}
	if _, e = q.validate(); e != nil {
		fail(400, "INVALID_REQUEST")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	page, e := s.Store.List(ctx, strings.TrimPrefix(auth[0], "Bearer "), q)
	if errors.Is(e, ErrAccess) {
		fail(403, "PLATFORM_ACCESS_REQUIRED")
		return
	}
	if errors.Is(e, ErrRequest) {
		fail(400, "INVALID_REQUEST")
		return
	}
	if e != nil {
		fail(503, "DIRECTORY_UNAVAILABLE")
		return
	}
	_ = json.NewEncoder(w).Encode(page)
}
