package documents

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"lame.local/backend/internal/purchase"
)

const ContentDigestHeader = "X-Lame-Document-SHA256"

var errUnauthorized = errors.New("UNAUTHORIZED")
var bearerCharacters = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+={0,2}$`)

type Service struct{ Store Store }

func (s Service) Register(mux *http.ServeMux) {
	h := pdfHandler{identify: s.Store.identify, read: s.Store.Read, render: RenderPDF, confirm: s.Store.confirm}
	mux.HandleFunc("/v1/documents/{kind}/{source_id}/pdf", h.serve)
}

// Private function seams permit fault injection without exposing client-supplied
// documents or alternate source providers in the production service.
type pdfHandler struct {
	identify func(context.Context, Request) (Request, error)
	read     func(context.Context, Request) (Document, error)
	render   func(context.Context, Document) ([]byte, error)
	confirm  func(context.Context, Request) error
}

func (h pdfHandler) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		pdfFailure(w, 405, "METHOD_NOT_ALLOWED")
		return
	}
	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		pdfFailure(w, 400, "INVALID_REQUEST")
		return
	}
	q, e := pdfRequest(r)
	if e != nil {
		pdfError(w, e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	q, e = h.identify(ctx, q)
	if e != nil {
		pdfError(w, e)
		return
	}
	d, e := h.read(ctx, q)
	if e != nil {
		pdfError(w, e)
		return
	}
	raw, e := h.render(ctx, d)
	if e != nil {
		pdfError(w, e)
		return
	}
	if len(raw) > MaxPDFBytes {
		pdfError(w, ErrPDFLimit)
		return
	}
	if len(raw) == 0 || !strings.HasPrefix(string(raw[:min(len(raw), 8)]), "%PDF-") {
		pdfError(w, ErrPDFRender)
		return
	}
	// Rendering is outside the read transaction. Recheck the same bound actor and
	// source grant before response, including expiry/revocation during rendering.
	if e = h.confirm(ctx, q); e != nil {
		pdfError(w, e)
		return
	}
	name := "lame-" + strings.ToLower(string(q.Kind)) + "-" + q.SourceID
	if q.VersionID != "" {
		name += "-" + q.VersionID
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pdf"`, name))
	w.Header().Set(ContentDigestHeader, d.Digest())
	w.Header().Set("Content-Length", fmt.Sprint(len(raw)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func pdfRequest(r *http.Request) (Request, error) {
	q := Request{Kind: Kind(r.PathValue("kind")), SourceID: r.PathValue("source_id")}
	if !validID(q.SourceID) || len(r.URL.RawQuery) > 128 {
		return q, ErrInvalid
	}
	if _, ok := titles[q.Kind]; !ok {
		return q, ErrInvalid
	}
	values, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return q, ErrInvalid
	}
	if q.Kind == PurchaseFinal {
		if len(values) != 1 || len(values["version_id"]) != 1 || !validID(values.Get("version_id")) {
			return q, ErrInvalid
		}
		q.VersionID = values.Get("version_id")
	} else if r.URL.RawQuery != "" {
		return q, ErrInvalid
	}
	var credentials []string
	for k, v := range r.Header {
		if strings.EqualFold(k, "Authorization") {
			credentials = append(credentials, v...)
		}
		// This endpoint takes one source credential only; no module-header union.
		if strings.HasPrefix(strings.ToLower(k), "x-lame-") && strings.HasSuffix(strings.ToLower(k), "-authorization") {
			return q, ErrInvalid
		}
	}
	if len(credentials) == 0 {
		return q, errUnauthorized
	}
	if len(credentials) != 1 || len(credentials[0]) > 263 {
		return q, ErrInvalid
	}
	scheme, token, ok := strings.Cut(credentials[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(token) < 32 || len(token) > 256 || !bearerCharacters.MatchString(token) {
		return q, ErrInvalid
	}
	q.Token = token
	return q, nil
}

// Identity lookup is not authorization. Store.Read repeats all M1 grant checks
// under locks. No tenant/actor/role field can be supplied by the HTTP caller.
func (s Store) identify(ctx context.Context, r Request) (Request, error) {
	h := sha256.Sum256([]byte(r.Token))
	e := s.Pool.QueryRow(ctx, `SELECT business_id::text,user_id::text FROM weighing_devices WHERE token_hash=$1 AND NOT revoked`, h[:]).Scan(&r.BusinessID, &r.TrustedActorID)
	if errors.Is(e, pgx.ErrNoRows) {
		return Request{}, errUnauthorized
	}
	if e != nil {
		return Request{}, e
	}
	return r, nil
}
func (s Store) confirm(ctx context.Context, r Request) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	expiry, e := authorize(ctx, tx, r)
	if e != nil {
		return e
	}
	var valid bool
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()<$1`, expiry).Scan(&valid); e != nil {
		return e
	}
	if !valid {
		return ErrForbidden
	}
	return tx.Commit(ctx)
}
func pdfError(w http.ResponseWriter, e error) {
	status, code := 503, "UNAVAILABLE"
	var pg *pgconn.PgError
	switch {
	case errors.Is(e, errUnauthorized):
		status, code = 401, "UNAUTHORIZED"
	case errors.Is(e, ErrForbidden):
		status, code = 403, "FORBIDDEN"
	case errors.Is(e, ErrNotFound):
		status, code = 404, "NOT_FOUND"
	case errors.Is(e, ErrInvalid):
		status, code = 400, "INVALID_REQUEST"
	case errors.Is(e, ErrPDFLimit):
		status, code = 422, "DOCUMENT_PDF_LIMIT_EXCEEDED"
	case errors.Is(e, ErrPDFText):
		status, code = 422, "DOCUMENT_TEXT_UNSUPPORTED"
	case errors.Is(e, purchase.ErrOverflow):
		status, code = 422, "AMOUNT_OVERFLOW"
	case errors.Is(e, ErrIncomplete), errors.Is(e, purchase.ErrAmount):
		status, code = 422, "DOCUMENT_SOURCE_INCOMPLETE"
	case errors.Is(e, ErrPDFRender):
		status, code = 500, "DOCUMENT_RENDER_FAILED"
	case errors.As(e, &pg):
		if pg.Code == "40001" || pg.Code == "40P01" {
			status, code = 409, "RETRY_REQUIRED"
		} else if pg.Code == "22003" {
			status, code = 422, "AMOUNT_OVERFLOW"
		}
	}
	pdfFailure(w, status, code)
}
func pdfFailure(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if status == 401 {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	// Static messages only; do not echo SQL, credentials, source IDs or raw errors.
	b, _ := json.Marshal(map[string]any{"error": map[string]string{"code": code, "message": "Dokumen belum dapat dibuat. Periksa akses, sumber, atau batas dokumen."}})
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
