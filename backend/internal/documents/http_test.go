package documents

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func pdfTestHandler(t *testing.T) pdfHandler {
	t.Helper()
	d, e := seal(paymentContent())
	if e != nil {
		t.Fatal(e)
	}
	return pdfHandler{
		identify: func(_ context.Context, r Request) (Request, error) {
			r.BusinessID = id(1)
			r.TrustedActorID = id(4)
			return r, nil
		},
		read:    func(context.Context, Request) (Document, error) { return d, nil },
		render:  RenderPDF,
		confirm: func(context.Context, Request) error { return nil },
	}
}
func pdfTestRequest(method, kind, query string) *http.Request {
	r := httptest.NewRequest(method, "/v1/documents/"+kind+"/"+id(2)+"/pdf"+query, nil)
	r.SetPathValue("kind", kind)
	r.SetPathValue("source_id", id(2))
	r.Header.Set("Authorization", "Bearer "+strings.Repeat("a", 64))
	return r
}
func TestPDFHTTPStrictTransport(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*http.Request)
		want   int
	}{
		{"post", func(r *http.Request) { r.Method = "POST" }, 405},
		{"head", func(r *http.Request) { r.Method = "HEAD" }, 405},
		{"body", func(r *http.Request) { r.ContentLength = 1 }, 400},
		{"missing token", func(r *http.Request) { r.Header.Del("Authorization") }, 401},
		{"duplicate header", func(r *http.Request) { r.Header["authorization"] = []string{"Bearer " + strings.Repeat("b", 64)} }, 400},
		{"unsafe header", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+strings.Repeat("a", 64)+",other") }, 400},
		{"oversized header", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+strings.Repeat("a", 300)) }, 400},
		{"module header", func(r *http.Request) { r.Header.Set("X-Lame-Finance-Authorization", "Bearer other") }, 400},
		{"bad kind", func(r *http.Request) { r.SetPathValue("kind", "ADVANCE") }, 400},
		{"bad ID", func(r *http.Request) { r.SetPathValue("source_id", "../evil") }, 400},
		{"actor query", func(r *http.Request) { r.URL.RawQuery = "actor_id=" + id(4) }, 400},
		{"business query", func(r *http.Request) { r.URL.RawQuery = "business_id=" + id(1) }, 400},
		{"role query", func(r *http.Request) { r.URL.RawQuery = "role=OWNER" }, 400},
		{"token query", func(r *http.Request) { r.URL.RawQuery = "token=secret" }, 400},
		{"sale version", func(r *http.Request) { r.URL.RawQuery = "version_id=" + id(5) }, 400},
		{"purchase no version", func(r *http.Request) { r.SetPathValue("kind", "PURCHASE_FINAL") }, 400},
		{"purchase duplicate version", func(r *http.Request) {
			r.SetPathValue("kind", "PURCHASE_FINAL")
			r.URL.RawQuery = "version_id=" + id(5) + "&version_id=" + id(6)
		}, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := pdfHandler{identify: func(context.Context, Request) (Request, error) {
				t.Fatal("invalid request reached DB")
				return Request{}, nil
			}}
			r := pdfTestRequest("GET", "SALE_FINAL", "")
			tc.mutate(r)
			w := httptest.NewRecorder()
			h.serve(w, r)
			if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get(ContentDigestHeader) != "" {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}
func TestPDFHTTPCompleteResponseAndFailClosed(t *testing.T) {
	h := pdfTestHandler(t)
	r := pdfTestRequest("GET", "SUPPLIER_PAYMENT", "")
	w := httptest.NewRecorder()
	h.serve(w, r)
	d, _ := seal(paymentContent())
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || w.Header().Get(ContentDigestHeader) != d.Digest() || w.Header().Get("Content-Disposition") != `attachment; filename="lame-supplier_payment-`+id(2)+`.pdf"` {
		t.Fatal(w.Code, w.Header())
	}
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"renderer", ErrPDFRender, 500}, {"limit", ErrPDFLimit, 422}, {"glyph", ErrPDFText, 422}, {"timeout", context.DeadlineExceeded, 503}, {"private error", errors.New("secret database credentials"), 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := pdfTestHandler(t)
			h.render = func(context.Context, Document) ([]byte, error) { return []byte("%PDF-partial"), tc.err }
			w := httptest.NewRecorder()
			h.serve(w, r)
			assertPDFError(t, w, tc.want)
		})
	}
	for _, phase := range []string{"read", "confirm"} {
		t.Run(phase, func(t *testing.T) {
			h := pdfTestHandler(t)
			if phase == "read" {
				h.read = func(context.Context, Request) (Document, error) { return Document{}, ErrForbidden }
			} else {
				h.confirm = func(context.Context, Request) error { return ErrForbidden }
			}
			w := httptest.NewRecorder()
			h.serve(w, r)
			assertPDFError(t, w, 403)
		})
	}
	h = pdfTestHandler(t)
	h.render = func(context.Context, Document) ([]byte, error) { return make([]byte, MaxPDFBytes+1), nil }
	w = httptest.NewRecorder()
	h.serve(w, r)
	assertPDFError(t, w, 422)
}
func assertPDFError(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	var b map[string]json.RawMessage
	if w.Code != status || json.Unmarshal(w.Body.Bytes(), &b) != nil || len(b) != 1 || b["error"] == nil || w.Header().Get(ContentDigestHeader) != "" || w.Header().Get("Content-Disposition") != "" || w.Header().Get("Content-Type") != "application/json" || strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "%PDF") {
		t.Fatal("partial/leaking error", w.Code, w.Header(), w.Body.String())
	}
}
