package ownerops

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Service struct{ Store Store }

// All module/table/header identifiers are server-owned constants.
var grantTables = map[string]string{
	"purchase": "purchase_device_grants", "finance": "supplier_finance_device_grants",
	"inventory": "inventory_device_grants", "sales": "sales_device_grants",
}
var sourceHeaders = map[string]string{
	"purchase": "X-Lame-Purchase-Authorization", "finance": "X-Lame-Finance-Authorization",
	"inventory": "X-Lame-Inventory-Authorization", "sales": "X-Lame-Sales-Authorization",
}
var tokenCharacters = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+={0,2}$`)
var errUnauthorized = errors.New("UNAUTHORIZED")

func (s Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("/v1/owner/overview", s.overview)
	mux.HandleFunc("/v1/owner/daily-report", s.dailyReport)
}

func (s Service) overview(w http.ResponseWriter, r *http.Request)    { s.serve(w, r, false) }
func (s Service) dailyReport(w http.ResponseWriter, r *http.Request) { s.serve(w, r, true) }
func (s Service) serve(w http.ResponseWriter, r *http.Request, daily bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeFailure(w, 405, "METHOD_NOT_ALLOWED")
		return
	}
	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		writeFailure(w, 400, "INVALID_REQUEST")
		return
	}
	var f Filter
	var date string
	var e error
	if daily {
		date, e = parseReportDate(r.URL.RawQuery)
	} else {
		f, e = parseFilter(r.URL.RawQuery)
	}
	if e != nil {
		writeResult(w, Overview{}, e)
		return
	}
	primary, e := credential(r.Header, "Authorization", true)
	if e != nil {
		writeResult(w, Overview{}, e)
		return
	}
	tokens := map[string]string{}
	for module, header := range sourceHeaders {
		token, err := credential(r.Header, header, false)
		if err != nil {
			writeResult(w, Overview{}, err)
			return
		}
		tokens[module] = token
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	req, e := s.Store.identify(ctx, primary)
	if e != nil {
		writeResult(w, Overview{}, e)
		return
	}
	// Two credentials for one source are ambiguous, even when identical. There is
	// no fallback/union of a primary token with an additional token for that module.
	if tokens[req.PrimaryModule] != "" {
		writeResult(w, Overview{}, ErrInvalid)
		return
	}
	tokens[req.PrimaryModule] = primary
	req.Filter = f
	req.PurchaseToken = tokens["purchase"]
	req.FinanceToken = tokens["finance"]
	req.InventoryToken = tokens["inventory"]
	req.SalesToken = tokens["sales"]
	if daily {
		out, err := s.Store.ReadDaily(ctx, req, date)
		writeResult(w, out, err)
		return
	}
	out, e := s.Store.Read(ctx, req)
	writeResult(w, out, e)
}

func parseFilter(raw string) (Filter, error) {
	if len(raw) > 1024 {
		return Filter{}, ErrInvalid
	}
	q, e := url.ParseQuery(raw)
	if e != nil {
		return Filter{}, ErrInvalid
	}
	for k, v := range q {
		if (k != "source" && k != "code") || len(v) != 1 || v[0] == "" {
			return Filter{}, ErrInvalid
		}
	}
	f := Filter{Source: q.Get("source"), Code: q.Get("code")}
	return f, validateFilter(f)
}

func credential(h http.Header, name string, required bool) (string, error) {
	var values []string
	for k, v := range h {
		if strings.EqualFold(k, name) {
			values = append(values, v...)
		}
	}
	if len(values) == 0 {
		if required {
			return "", errUnauthorized
		}
		return "", nil
	}
	if len(values) != 1 || len(values[0]) > 263 {
		return "", ErrInvalid
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(token) < 32 || len(token) > 256 || !tokenCharacters.MatchString(token) {
		return "", ErrInvalid
	}
	return token, nil
}

// Identify only resolves identity. It cannot grant projection access. Read repeats
// device/membership/grant checks under the M1 transaction locks, including final
// expiry. This prevents lookup-to-read revocation/expiry races and binds all source
// credentials to a single server-derived actor and tenant.
func (s Store) identify(ctx context.Context, token string) (Request, error) {
	r := Request{PrimaryToken: token}
	hash := sha256.Sum256([]byte(token))
	var device, role string
	e := s.Pool.QueryRow(ctx, `SELECT d.business_id::text,d.user_id::text,d.id::text,m.role FROM weighing_devices d JOIN memberships m ON m.business_id=d.business_id AND m.user_id=d.user_id WHERE d.token_hash=$1 AND NOT d.revoked`, hash[:]).Scan(&r.BusinessID, &r.TrustedActorID, &device, &role)
	if errors.Is(e, pgx.ErrNoRows) {
		return Request{}, errUnauthorized
	}
	if e != nil {
		return Request{}, e
	}
	if role != "OWNER" && role != "ADMIN" {
		return Request{}, ErrForbidden
	}
	rows, e := s.Pool.Query(ctx, `SELECT module FROM (
 SELECT 'purchase' AS module,business_id,device_id,user_id,issued_role,expires_at,revoked_at FROM purchase_device_grants
 UNION ALL SELECT 'finance',business_id,device_id,user_id,issued_role,expires_at,revoked_at FROM supplier_finance_device_grants
 UNION ALL SELECT 'inventory',business_id,device_id,user_id,issued_role,expires_at,revoked_at FROM inventory_device_grants
 UNION ALL SELECT 'sales',business_id,device_id,user_id,issued_role,expires_at,revoked_at FROM sales_device_grants
 ) g WHERE business_id=$1 AND device_id=$2 AND user_id=$3 AND issued_role=$4 AND revoked_at IS NULL AND expires_at>clock_timestamp()`, r.BusinessID, device, r.TrustedActorID, role)
	if e != nil {
		return Request{}, e
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		if e = rows.Scan(&r.PrimaryModule); e != nil {
			return Request{}, e
		}
		n++
	}
	if e = rows.Err(); e != nil {
		return Request{}, e
	}
	if n != 1 {
		return Request{}, ErrForbidden
	}
	return r, nil
}

// Marshal before sending headers/body. A SQL or JSON encoding error must never
// return six partially populated sections with HTTP 200.
func writeResult(w http.ResponseWriter, out any, e error) {
	if e != nil {
		status, code := 503, "UNAVAILABLE"
		var pg *pgconn.PgError
		switch {
		case errors.Is(e, errUnauthorized):
			status, code = 401, "UNAUTHORIZED"
		case errors.Is(e, ErrForbidden):
			status, code = 403, "FORBIDDEN"
		case errors.Is(e, ErrInvalid):
			status, code = 400, "INVALID_REQUEST"
		case errors.Is(e, ErrLimit):
			status, code = 422, "OVERVIEW_LIMIT_EXCEEDED"
		case errors.Is(e, ErrOverflow):
			status, code = 422, "INTEGER_OVERFLOW"
		case errors.As(e, &pg):
			if pg.Code == "40001" || pg.Code == "40P01" {
				status, code = 409, "RETRY_REQUIRED"
			} else if pg.Code == "22003" {
				status, code = 422, "INTEGER_OVERFLOW"
			}
		}
		writeFailure(w, status, code)
		return
	}
	raw, e := json.Marshal(out)
	if e != nil {
		writeFailure(w, 500, "UNAVAILABLE")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	_, _ = w.Write(raw)
}
func writeFailure(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if status == 401 {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	// Static text only: never echo SQL, request/header values, counts or identities.
	raw, _ := json.Marshal(map[string]any{"error": map[string]string{"code": code, "message": "Ringkasan belum dapat ditampilkan. Periksa akses atau coba lagi."}})
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
