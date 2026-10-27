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

func (s Service) history(w http.ResponseWriter, r *http.Request) {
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
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(r.URL.RawQuery) > 2048 {
		fail(400, "INVALID_REQUEST")
		return
	}
	for key, v := range values {
		if (key != "limit" && key != "cursor") || len(v) != 1 {
			fail(400, "INVALID_REQUEST")
			return
		}
	}
	q := HistoryQuery{BusinessID: r.PathValue("business"), Limit: 25, Cursor: values.Get("cursor")}
	if values.Has("limit") {
		q.Limit, err = strconv.Atoi(values.Get("limit"))
		if err != nil {
			fail(400, "INVALID_REQUEST")
			return
		}
	}
	if _, err = q.validate(); err != nil {
		fail(400, "INVALID_REQUEST")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	page, err := s.Store.History(ctx, strings.TrimPrefix(auth[0], "Bearer "), q)
	switch {
	case errors.Is(err, ErrAccess):
		fail(403, "PLATFORM_ACCESS_REQUIRED")
	case errors.Is(err, ErrRequest):
		fail(400, "INVALID_REQUEST")
	case errors.Is(err, ErrNotFound):
		fail(404, "TENANT_NOT_FOUND")
	case err != nil:
		fail(503, "LIFECYCLE_HISTORY_UNAVAILABLE")
	default:
		_ = json.NewEncoder(w).Encode(page)
	}
}
