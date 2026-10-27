package platformadmin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

var ErrNotFound = errors.New("tenant not found")

type HistoryQuery struct {
	BusinessID, Cursor string
	Limit              int
}

type HistoryPage struct {
	BusinessID      string      `json:"business_id"`
	Events          []Lifecycle `json:"events"`
	NextCursor      string      `json:"next_cursor,omitempty"`
	ObservedAt      time.Time   `json:"observed_at"`
	AccessExpiresAt time.Time   `json:"access_expires_at"`
}

type historyCursor struct {
	Version    int    `json:"version"`
	BusinessID string `json:"business_id"`
	After      string `json:"after_revision"`
}

func nextHistoryCursor(businessID string, revision int64) string {
	b, _ := json.Marshal(historyCursor{1, businessID, strconv.FormatInt(revision, 10)})
	return base64.RawURLEncoding.EncodeToString(b)
}

func (q HistoryQuery) validate() (int64, error) {
	if !validID(q.BusinessID) || q.BusinessID != strings.ToLower(q.BusinessID) || q.Limit < 1 || q.Limit > 100 {
		return 0, ErrRequest
	}
	if q.Cursor == "" {
		return 0, nil
	}
	if len(q.Cursor) > 512 {
		return 0, ErrRequest
	}
	b, err := base64.RawURLEncoding.DecodeString(q.Cursor)
	if err != nil {
		return 0, ErrRequest
	}
	var c historyCursor
	if json.Unmarshal(b, &c) != nil || c.Version != 1 || c.BusinessID != q.BusinessID {
		return 0, ErrRequest
	}
	after, err := strconv.ParseInt(c.After, 10, 64)
	if err != nil || after < 1 || q.Cursor != nextHistoryCursor(q.BusinessID, after) {
		return 0, ErrRequest
	}
	return after, nil
}

// History returns only recorded evidence, scoped to one business. M3 intentionally
// retains the M2 baseline-only gate; richer events require a reviewed new contract.
func (s Store) History(ctx context.Context, token string, q HistoryQuery) (HistoryPage, error) {
	var empty HistoryPage
	if !validToken(token) {
		return empty, ErrAccess
	}
	after, err := q.validate()
	if err != nil {
		return empty, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(ctx)
	access, err := authorizeRead(ctx, tx, token)
	if err != nil {
		return empty, err
	}
	out := HistoryPage{BusinessID: q.BusinessID, Events: []Lifecycle{}, AccessExpiresAt: access.expiry}
	// Existence, baseline integrity, page and observation share one statement snapshot.
	// LEFT JOIN preserves a missing baseline as an error even on a terminal page.
	rows, err := tx.Query(ctx, `SELECT baseline.status,baseline.revision,baseline.recorded_at,baseline.origin,
 page.status,page.revision,page.recorded_at,page.origin,statement_timestamp()
 FROM businesses b
 LEFT JOIN tenant_lifecycle_events baseline ON baseline.business_id=b.id AND baseline.revision=1
 LEFT JOIN LATERAL (SELECT status,revision,recorded_at,origin FROM tenant_lifecycle_events
 WHERE business_id=b.id AND revision>$2 ORDER BY revision LIMIT $3) page ON true
 WHERE b.id=$1`, q.BusinessID, after, q.Limit+1)
	if err != nil {
		return empty, err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		found = true
		var baseline Lifecycle
		var status, origin pgtype.Text
		var revision pgtype.Int8
		var recorded pgtype.Timestamptz
		if err = rows.Scan(&baseline.Status, &baseline.Revision, &baseline.RecordedAt, &baseline.Origin, &status, &revision, &recorded, &origin, &out.ObservedAt); err != nil {
			return empty, err
		}
		if !baseline.valid() || baseline.Status != Unset {
			return empty, errors.New("invalid lifecycle baseline")
		}
		if !revision.Valid {
			continue
		}
		event := Lifecycle{LifecycleStatus(status.String), revision.Int64, recorded.Time, origin.String}
		if !status.Valid || !recorded.Valid || !origin.Valid || !event.valid() || event.Status != Unset {
			return empty, errors.New("invalid lifecycle history")
		}
		out.Events = append(out.Events, event)
	}
	if err = rows.Err(); err != nil {
		return empty, err
	}
	rows.Close()
	if !found {
		// A lookup may have waited on storage. Even absence is disclosed only
		// while the independently provisioned platform grant remains valid.
		var now time.Time
		if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return empty, err
		}
		if !access.expiry.After(now) {
			return empty, ErrAccess
		}
		return empty, ErrNotFound
	}
	if len(out.Events) > q.Limit {
		out.Events = out.Events[:q.Limit]
		out.NextCursor = nextHistoryCursor(q.BusinessID, out.Events[q.Limit-1].Revision)
	}
	if _, err = finishRead(ctx, tx, access, q.BusinessID); err != nil {
		return empty, err
	}
	return out, nil
}
