package identity

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"lame.local/backend/internal/platformadmin"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type HTTP struct {
	Store       Store
	Origin      string
	DevLoopback bool
	slots       chan struct{}
}

// Missing configuration leaves only the new auth surface unavailable; pilot APIs are unchanged.
func Configure(store Store, getenv func(string) string) (*HTTP, error) {
	origin := getenv("AUTH_PUBLIC_ORIGIN")
	if origin == "" {
		return &HTTP{Store: store, slots: make(chan struct{}, 4)}, nil
	}
	u, e := url.Parse(origin)
	dev := getenv("AUTH_DEV_LOOPBACK") == "true"
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" ||
		(u.Scheme != "https" && !(dev && u.Scheme == "http" && loopback(u.Hostname()))) {
		return nil, errors.New("invalid AUTH_PUBLIC_ORIGIN; HTTPS required")
	}
	if dev {
		host, _, e := net.SplitHostPort(getenv("HTTP_ADDR"))
		if e != nil || !loopback(host) {
			return nil, errors.New("AUTH_DEV_LOOPBACK requires explicit loopback HTTP_ADDR")
		}
	}
	key, e := base64.StdEncoding.DecodeString(getenv("AUTH_CHALLENGE_KEY"))
	if e != nil || len(key) != 32 {
		return nil, errors.New("AUTH_CHALLENGE_KEY must contain a private random 32-byte base64 key")
	}
	store.ChallengeKey = key
	if configured := getenv("AUTH_ENROLLMENT_KEY"); configured != "" {
		store.EnrollmentKey, e = base64.StdEncoding.DecodeString(configured)
		if e != nil || len(store.EnrollmentKey) != 32 {
			return nil, errors.New("AUTH_ENROLLMENT_KEY requires a separate random 32-byte base64 secret")
		}
	}
	if store.Provider == nil {
		store.Provider, e = ConfigureDelivery(getenv)
		if e != nil {
			return nil, e
		}
	}
	return &HTTP{Store: store, Origin: origin, DevLoopback: dev, slots: make(chan struct{}, 4)}, nil
}
func loopback(host string) bool {
	return host == "localhost" || net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback()
}
func (h *HTTP) Register(mux *http.ServeMux) { mux.HandleFunc("/v1/auth/", h.serve) }
func (h *HTTP) cookieName() string {
	if h.DevLoopback {
		return "lame_dev_session"
	}
	return "__Host-lame_session"
}
func (h *HTTP) credentials(r *http.Request) (token, client, csrf string) {
	client = "WEB"
	csrf = r.Header.Get("X-CSRF-Token")
	if r.Header.Get("X-Lame-Client") == "ANDROID" {
		client = "ANDROID"
		values := r.Header.Values("Authorization")
		if len(values) == 1 && strings.HasPrefix(values[0], "Bearer lame_session_") {
			token = strings.TrimPrefix(values[0], "Bearer lame_session_")
		}
		return
	}
	cookies := r.CookiesNamed(h.cookieName())
	if len(cookies) == 1 {
		token = cookies[0].Value
	}
	return
}
func (h *HTTP) setSession(w http.ResponseWriter, sess Session) {
	if sess.client == "WEB" {
		http.SetCookie(w, &http.Cookie{Name: h.cookieName(), Value: sess.Token, Path: "/", Secure: !h.DevLoopback, HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: sess.Expires})
	}
}
func send(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func failure(w http.ResponseWriter, e error) {
	status, code := 503, "AUTH_UNAVAILABLE"
	switch {
	case errors.Is(e, ErrNotFound):
		status, code = 404, "NOT_FOUND"
	case errors.Is(e, ErrStepUp):
		status, code = 403, "STEP_UP_REQUIRED"
	case errors.Is(e, ErrAccess):
		status, code = 401, "ACCESS_REQUIRED"
	case errors.Is(e, ErrInvalid):
		status, code = 400, "INVALID_REQUEST"
	case errors.Is(e, ErrConflict):
		status, code = 409, "CONFLICT"
	case errors.Is(e, ErrLimited):
		status, code = 429, "TRY_LATER"
		w.Header().Set("Retry-After", "600")
	case errors.Is(e, ErrDelivery):
		code = "DELIVERY_BLOCKED"
	}
	send(w, status, map[string]string{"code": code})
}
func decode(w http.ResponseWriter, r *http.Request, out any) error {
	media, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if len(r.Header.Values("Content-Type")) != 1 || e != nil || media != "application/json" || len(params) > 1 {
		return ErrInvalid
	}
	for name, value := range params {
		if name != "charset" || !strings.EqualFold(value, "utf-8") {
			return ErrInvalid
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		return ErrInvalid
	}
	return nil
}
func (h *HTTP) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	if h.Origin == "" {
		failure(w, ErrDelivery)
		return
	}
	ip, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		ip = "unknown"
	}
	if h.DevLoopback && !loopback(ip) {
		failure(w, ErrAccess)
		return
	}
	token, client, csrf := h.credentials(r)
	if r.Method != "GET" && r.Method != "POST" {
		send(w, 405, map[string]string{"code": "METHOD_NOT_ALLOWED"})
		return
	}
	if r.Method == "POST" && client == "WEB" && (r.Header.Get("Origin") != h.Origin || len(r.Header.Values("Origin")) != 1) {
		failure(w, ErrAccess)
		return
	}
	if r.URL.RawQuery != "" && r.URL.Path != "/v1/auth/platform/tenants" && r.URL.Path != "/v1/auth/platform/invitations" && r.URL.Path != "/v1/auth/platform/applications" && r.URL.Path != "/v1/auth/applications" && r.URL.Path != "/v1/auth/operations" {
		failure(w, ErrInvalid)
		return
	}
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		failure(w, ErrLimited)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if h.onboardingHTTP(ctx, w, r, token, client, csrf, ip) {
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/auth/platform/tenants":
		values, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(r.URL.RawQuery) > 2048 {
			failure(w, ErrInvalid)
			return
		}
		for k, v := range values {
			if len(v) != 1 || (k != "q" && k != "limit" && k != "cursor" && k != "status") {
				failure(w, ErrInvalid)
				return
			}
		}
		q := platformadmin.Query{Limit: 25, Search: strings.TrimSpace(values.Get("q")), Cursor: values.Get("cursor"), Status: platformadmin.LifecycleStatus(values.Get("status"))}
		if values.Has("limit") {
			q.Limit, err = strconv.Atoi(values.Get("limit"))
			if err != nil {
				failure(w, ErrInvalid)
				return
			}
		}
		page, err := h.Store.Directory(ctx, token, client, q)
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, page)
	case "GET /v1/auth/session":
		sess, e := h.Store.Current(ctx, token, client)
		if e != nil {
			failure(w, e)
			return
		}
		send(w, 200, sess)
	case "GET /v1/auth/providers":
		p := h.Store.Provider
		if p == nil {
			p = BlockedDelivery{}
		}
		send(w, 200, map[string]bool{"whatsapp": p.Available("WHATSAPP"), "email": p.Available("EMAIL")})
	case "POST /v1/auth/login":
		var in struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if e = decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		sess, e := h.Store.Login(ctx, in.Email, in.Password, client, ip)
		if e != nil {
			failure(w, e)
			return
		}
		h.respondSession(w, sess)
	case "POST /v1/auth/logout", "POST /v1/auth/sessions/revoke":
		var in struct{}
		if e = decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		if e = h.Store.End(ctx, token, client, csrf, r.URL.Path == "/v1/auth/sessions/revoke"); e != nil {
			failure(w, e)
			return
		}
		if client == "WEB" {
			http.SetCookie(w, &http.Cookie{Name: h.cookieName(), Path: "/", Secure: !h.DevLoopback, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		}
		send(w, 200, map[string]bool{"logged_out": true})
	case "POST /v1/auth/session/rotate":
		var in struct{}
		if e = decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		sess, e := h.Store.Rotate(ctx, token, client, csrf)
		if e != nil {
			failure(w, e)
			return
		}
		h.respondSession(w, sess)
	case "POST /v1/auth/challenges":
		var in ChallengeRequest
		if e = decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		out, e := h.Store.Challenge(ctx, in, token, client, csrf, ip)
		if e != nil {
			failure(w, e)
			return
		}
		send(w, 202, out)
	case "POST /v1/auth/challenges/verify":
		var in VerifyRequest
		if e = decode(w, r, &in); e != nil {
			failure(w, e)
			return
		}
		sess, e := h.Store.Verify(ctx, in, token, client, csrf, ip)
		if e != nil {
			failure(w, e)
			return
		}
		if sess != nil {
			h.respondSession(w, *sess)
		} else {
			send(w, 200, map[string]bool{"verified": true})
		}
	default:
		send(w, 404, map[string]string{"code": "NOT_FOUND"})
	}
}
func (h *HTTP) respondSession(w http.ResponseWriter, sess Session) {
	h.setSession(w, sess)
	if sess.client == "ANDROID" {
		send(w, 200, struct {
			Session
			AccessToken string `json:"access_token"`
		}{sess, "lame_session_" + sess.Token})
	} else {
		send(w, 200, sess)
	}
}
