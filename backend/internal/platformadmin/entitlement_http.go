package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type EntitlementBackend interface {
	EntitlementPreview(context.Context, string, string) (EntitlementPreview, error)
}
type EntitlementService struct{ Store EntitlementBackend }

func (s EntitlementService) Register(m *http.ServeMux) {
	m.HandleFunc("/v1/platform/tenants/{business}/entitlement-preview", s.serve)
}
func (s EntitlementService) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(n int, code string) {
		w.WriteHeader(n)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": code})
	}
	if r.Method != "GET" {
		w.Header().Set("Allow", "GET")
		fail(405, "METHOD_NOT_ALLOWED")
		return
	}
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") || !entitlementToken(strings.TrimPrefix(auth[0], "Bearer ")) {
		fail(401, "ENTITLEMENT_ACCESS_REQUIRED")
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength != 0 || len(r.TransferEncoding) > 0 || !canonicalID(r.PathValue("business")) {
		fail(400, "INVALID_REQUEST")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	out, e := s.Store.EntitlementPreview(ctx, strings.TrimPrefix(auth[0], "Bearer "), r.PathValue("business"))
	switch {
	case errors.Is(e, ErrAccess):
		fail(403, "ENTITLEMENT_ACCESS_REQUIRED")
	case errors.Is(e, ErrNotFound):
		fail(404, "ENTITLEMENT_NOT_FOUND")
	case errors.Is(e, ErrRequest):
		fail(400, "INVALID_REQUEST")
	case e != nil:
		fail(503, "ENTITLEMENT_UNAVAILABLE")
	default:
		_ = json.NewEncoder(w).Encode(out)
	}
}
