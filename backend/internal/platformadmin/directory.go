// Package platformadmin provides explicitly provisioned platform-only reads.
package platformadmin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const Scope = "platform.tenants.read"
const tokenPrefix = "lame_platform_"

var ErrAccess = errors.New("platform access required")
var ErrRequest = errors.New("invalid directory request")

type Tenant struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Timezone  string    `json:"timezone"`
	CreatedAt time.Time `json:"created_at"`
	Lifecycle Lifecycle `json:"lifecycle"`
}
type Page struct {
	Tenants         []Tenant  `json:"tenants"`
	NextCursor      string    `json:"next_cursor,omitempty"`
	ObservedAt      time.Time `json:"observed_at"`
	AccessExpiresAt time.Time `json:"access_expires_at"`
}
type Query struct {
	Search, Cursor string
	Limit          int
	Status         LifecycleStatus
}
type cursor struct {
	After      string          `json:"after"`
	SearchHash string          `json:"search_hash"`
	Status     LifecycleStatus `json:"status,omitempty"`
}
type Store struct{ Pool *pgxpool.Pool }

func validID(s string) bool {
	var id pgtype.UUID
	return len(s) == 36 && id.Scan(s) == nil && id.Valid && id.Bytes != [16]byte{}
}
func validToken(s string) bool {
	if !strings.HasPrefix(s, tokenPrefix) || len(s) != len(tokenPrefix)+64 {
		return false
	}
	_, e := hex.DecodeString(strings.TrimPrefix(s, tokenPrefix))
	return e == nil
}
func (q Query) validate() (string, error) {
	if q.Status != "" && !q.Status.valid() {
		return "", ErrRequest
	}
	if q.Limit < 1 || q.Limit > 100 || len(q.Search) > 480 || !utf8.ValidString(q.Search) || utf8.RuneCountInString(q.Search) > 120 || strings.IndexFunc(q.Search, unicode.IsControl) >= 0 {
		return "", ErrRequest
	}
	if q.Cursor == "" {
		return "", nil
	}
	if len(q.Cursor) > 512 {
		return "", ErrRequest
	}
	b, e := base64.RawURLEncoding.DecodeString(q.Cursor)
	if e != nil {
		return "", ErrRequest
	}
	var c cursor
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || !validID(c.After) || c.SearchHash != searchHash(q.Search) || c.Status != q.Status {
		return "", ErrRequest
	}
	canonical, _ := json.Marshal(c)
	if string(canonical) != string(b) {
		return "", ErrRequest
	}
	return c.After, nil
}
func searchHash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func nextCursor(id, search string, status LifecycleStatus) string {
	b, _ := json.Marshal(cursor{id, searchHash(search), status})
	return base64.RawURLEncoding.EncodeToString(b)
}

// List reads only identity fields. Grant locks serialize revocation against each
// response; expiry is rechecked using the server clock before audit and commit.
func (s Store) List(ctx context.Context, token string, q Query) (Page, error) {
	var empty Page
	if !validToken(token) {
		return empty, ErrAccess
	}
	after, e := q.validate()
	if e != nil {
		return empty, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	hash := sha256.Sum256([]byte(token))
	var grant, operator string
	var expiry time.Time
	e = tx.QueryRow(ctx, `SELECT id::text,operator_reference,expires_at FROM platform_operator_grants
 WHERE token_hash=$1 AND role='PLATFORM_ADMIN' AND scope=$2 AND revoked_at IS NULL
 AND expires_at>clock_timestamp() FOR SHARE`, hash[:], Scope).Scan(&grant, &operator, &expiry)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrAccess
	}
	if e != nil {
		return empty, e
	}
	out := Page{Tenants: []Tenant{}, AccessExpiresAt: expiry}
	// This single statement gives items and observed_at one PostgreSQL snapshot.
	rows, e := tx.Query(ctx, `SELECT b.id::text,b.name,b.timezone,b.created_at,
 l.status,l.revision,l.recorded_at,l.origin,statement_timestamp()
 FROM businesses b LEFT JOIN tenant_lifecycle_events l ON l.business_id=b.id
 WHERE ($1='' OR strpos(lower(b.name),lower($1))>0) AND ($2='' OR b.id>NULLIF($2,'')::uuid)
 AND ($4='' OR l.status=$4 OR l.business_id IS NULL)
 ORDER BY b.id LIMIT $3`, q.Search, after, q.Limit+1, string(q.Status))
	if e != nil {
		return empty, e
	}
	defer rows.Close()
	for rows.Next() {
		var t Tenant
		if e = rows.Scan(&t.ID, &t.Name, &t.Timezone, &t.CreatedAt, &t.Lifecycle.Status, &t.Lifecycle.Revision, &t.Lifecycle.RecordedAt, &t.Lifecycle.Origin, &out.ObservedAt); e != nil {
			return empty, e
		}
		if !t.Lifecycle.valid() {
			return empty, errors.New("incomplete lifecycle evidence")
		}
		out.Tenants = append(out.Tenants, t)
	}
	if e = rows.Err(); e != nil {
		return empty, e
	}
	rows.Close()
	if len(out.Tenants) > q.Limit {
		out.Tenants = out.Tenants[:q.Limit]
		out.NextCursor = nextCursor(out.Tenants[q.Limit-1].ID, q.Search, q.Status)
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return empty, e
	}
	if !expiry.After(now) {
		return empty, ErrAccess
	}
	if out.ObservedAt.IsZero() {
		out.ObservedAt = now
	}
	// No search term, returned identity, bearer or transaction data enters audit.
	_, e = tx.Exec(ctx, `INSERT INTO platform_directory_audit(grant_id,action,operator_reference,approval_reference,reason)
 VALUES($1,'directory.read',$2,'provisioned platform.tenants.read','tenant identity directory read')`, grant, operator)
	if e != nil {
		return empty, e
	}
	// Audit can itself wait on storage; do not release data if access expired
	// during that wait. Its insert rolls back together with a denied read.
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return empty, e
	}
	if !expiry.After(now) {
		return empty, ErrAccess
	}
	if e = tx.Commit(ctx); e != nil {
		return empty, e
	}
	return out, nil
}
