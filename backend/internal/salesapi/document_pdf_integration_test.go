//go:build integration

package salesapi

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/documents"
)

// Extend the existing four-source M1 scenarios, rather than duplicating their
// provisioning, transactions, adjustment, settlement or disposable DB harness.
// The HTTP transport deliberately has no caller-supplied actor/business.
func documentHTTPRead(t *testing.T, f *fixture, r documents.Request, d documents.Document, want error) {
	t.Helper()
	h := sha256.Sum256([]byte(r.Token))
	var business, actor string
	var revoked bool
	e := f.pool.QueryRow(testContext, `SELECT business_id::text,user_id::text,revoked FROM weighing_devices WHERE token_hash=$1`, h[:]).Scan(&business, &actor, &revoked)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal(e)
	}
	if e == nil && (business != r.BusinessID || actor != r.TrustedActorID) {
		// These are M1 trusted-caller binding tests, not representable via HTTP.
		return
	}
	status := http.StatusOK
	switch {
	case errors.Is(want, documents.ErrInvalid):
		status = 400
	case len(r.Token) < 32:
		status = 400
	case errors.Is(e, pgx.ErrNoRows) || revoked:
		status = 401
	case errors.Is(want, documents.ErrForbidden):
		status = 403
	case errors.Is(want, documents.ErrNotFound):
		status = 404
	case want != nil:
		t.Fatal("unmapped expected document error", want)
	}
	mux := http.NewServeMux()
	(documents.Service{Store: documents.Store{Pool: f.pool}}).Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	path := "/v1/documents/" + string(r.Kind) + "/" + r.SourceID + "/pdf"
	if r.VersionID != "" {
		path += "?version_id=" + r.VersionID
	}
	req, e := http.NewRequest(http.MethodGet, server.URL+path, nil)
	if e != nil {
		t.Fatal(e)
	}
	req.Header.Set("Authorization", "Bearer "+r.Token)
	resp, e := server.Client().Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	body, e := io.ReadAll(io.LimitReader(resp.Body, documents.MaxPDFBytes+1))
	if e != nil {
		t.Fatal(e)
	}
	if resp.StatusCode != status || resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("HTTP %s: want %d got %d", r.Kind, status, resp.StatusCode)
	}
	if status != 200 {
		if resp.Header.Get("Content-Type") != "application/json" || resp.Header.Get(documents.ContentDigestHeader) != "" || resp.Header.Get("Content-Disposition") != "" || bytes.Contains(body, []byte("%PDF-")) {
			t.Fatal("failure leaked PDF metadata/content")
		}
		return
	}
	expected, e := documents.RenderPDF(testContext, d)
	if e != nil {
		t.Fatal(e)
	}
	filename := "lame-" + strings.ToLower(string(r.Kind)) + "-" + r.SourceID
	if r.VersionID != "" {
		filename += "-" + r.VersionID
	}
	if resp.Header.Get("Content-Type") != "application/pdf" ||
		resp.Header.Get("Content-Disposition") != `attachment; filename="`+filename+`.pdf"` ||
		resp.Header.Get(documents.ContentDigestHeader) != d.Digest() ||
		resp.Header.Get("Content-Length") != strconv.Itoa(len(body)) ||
		!bytes.Equal(body, expected) {
		t.Fatal("HTTP PDF differs from the authorized historical M1 projection")
	}
}

func TestDocumentPDFHTTPFieldWorkerAndUnknownCredential(t *testing.T) {
	f := newFixture(t)
	token := strings.Repeat("field-fixture-", 4)
	h := sha256.Sum256([]byte(token))
	f.sql(`INSERT INTO weighing_devices(business_id,id,user_id,token_hash) VALUES($1,$2,$3,$4)`, testID(1), testID(700), testID(10), h[:])
	before := documentFingerprint(t, f)
	for _, kind := range []documents.Kind{documents.PurchaseFinal, documents.SaleFinal, documents.SupplierPayment, documents.CustomerPayment} {
		r := documents.Request{BusinessID: testID(1), TrustedActorID: testID(10), Kind: kind, SourceID: testID(3), Token: token}
		if kind == documents.PurchaseFinal {
			r.VersionID = testID(4)
		}
		documentRead(t, f, r, documents.ErrForbidden)
	}
	documentRead(t, f, documents.Request{BusinessID: testID(1), TrustedActorID: testID(8), Kind: documents.SaleFinal, SourceID: testID(3), Token: strings.Repeat("unknown-", 8)}, documents.ErrForbidden)
	if documentFingerprint(t, f) != before {
		t.Fatal("denial created business/audit effects")
	}
}
