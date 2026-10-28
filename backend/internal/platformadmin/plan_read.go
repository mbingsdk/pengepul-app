package platformadmin

import (
	"context"
	"encoding/base64"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

type PlanQuery struct {
	ID, Version, Cursor, Search, Status string
	History                             bool
	Limit                               int
}
type planCursor struct{ Kind, Plan, Search, Status, After string }

func planNext(q PlanQuery, after string) string {
	kind := "list"
	if q.History {
		kind = "versions"
	}
	b, _ := json.Marshal(planCursor{kind, q.ID, q.Search, q.Status, after})
	return base64.RawURLEncoding.EncodeToString(b)
}
func (q PlanQuery) validate() (string, error) {
	if q.Limit < 1 || q.Limit > 100 || len(q.Search) > 120 || !reference(q.Search+"x", 121) || (q.Status != "" && q.Status != "DRAFT" && q.Status != "PUBLISHED" && q.Status != "ARCHIVED") || (q.ID != "" && !canonicalID(q.ID)) || (q.History && q.ID == "") {
		return "", ErrRequest
	}
	if q.Version != "" {
		n, e := planInteger(q.Version)
		if e != nil || n == 0 || q.ID == "" || q.History {
			return "", ErrRequest
		}
	}
	if q.ID != "" && (q.Search != "" || q.Status != "") {
		return "", ErrRequest
	}
	if q.Cursor == "" {
		return "", nil
	}
	if len(q.Cursor) > 1024 || (q.ID != "" && !q.History) {
		return "", ErrRequest
	}
	raw, e := base64.RawURLEncoding.DecodeString(q.Cursor)
	if e != nil {
		return "", ErrRequest
	}
	var c planCursor
	if json.Unmarshal(raw, &c) != nil || q.Cursor != planNext(q, c.After) {
		return "", ErrRequest
	}
	if q.History {
		n, e := planInteger(c.After)
		if e != nil || n < 1 {
			return "", ErrRequest
		}
	} else if !canonicalID(c.After) {
		return "", ErrRequest
	}
	return c.After, nil
}
func (s Store) Plans(ctx context.Context, token string, q PlanQuery) (PlanPage, error) {
	var empty PlanPage
	after, e := q.validate()
	if e != nil {
		return empty, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := planAuthorize(ctx, tx, token, PlanReadScope)
	if e != nil {
		return empty, e
	}
	var plan *string
	if q.ID != "" {
		plan = &q.ID
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform_plans WHERE id=$1)`, q.ID).Scan(&exists); e != nil {
			return empty, e
		}
		if !exists {
			if e = approvalCheckExpiry(ctx, tx, a); e != nil {
				return empty, e
			}
			return empty, ErrNotFound
		}
	}
	out := PlanPage{Plans: []PlanVersion{}, AccessExpiresAt: a.expiry}
	query := `SELECT ` + planColumns + ` FROM platform_plan_versions v WHERE ($1='' OR v.plan_id=NULLIF($1,'')::uuid) AND ($2='' OR strpos(lower(v.name||' '||v.code),lower($2))>0) AND ($3='' OR v.status=$3)`
	args := []any{q.ID, q.Search, q.Status}
	if q.History {
		query += ` AND ($4='' OR v.version>NULLIF($4,'')::bigint) ORDER BY v.version LIMIT $5`
		args = append(args, after, q.Limit+1)
	} else if q.Version != "" {
		query += ` AND v.version=$4::bigint`
		args = append(args, q.Version)
	} else {
		query += ` AND v.version=(SELECT max(version) FROM platform_plan_versions WHERE plan_id=v.plan_id) AND ($4='' OR v.plan_id>NULLIF($4,'')::uuid) ORDER BY v.plan_id LIMIT $5`
		args = append(args, after, q.Limit+1)
	}
	rows, e := tx.Query(ctx, query, args...)
	if e != nil {
		return empty, e
	}
	defer rows.Close()
	for rows.Next() {
		r, e := scanPlan(rows)
		if e != nil {
			return empty, e
		}
		out.Plans = append(out.Plans, r.PlanVersion)
	}
	if e = rows.Err(); e != nil {
		return empty, e
	}
	rows.Close()
	if q.ID != "" && !q.History && len(out.Plans) == 0 {
		if e = approvalCheckExpiry(ctx, tx, a); e != nil {
			return empty, e
		}
		return empty, ErrNotFound
	}
	if len(out.Plans) > q.Limit {
		out.Plans = out.Plans[:q.Limit]
		last := out.Plans[q.Limit-1]
		key := last.PlanID
		if q.History {
			key = last.Version
		}
		out.NextCursor = planNext(q, key)
	}
	if e = planAudit(ctx, tx, a, "plan.read", plan, nil); e != nil {
		return empty, e
	}
	out.ObservedAt, e = finishTrial(ctx, tx, a.expiry)
	if e != nil {
		return empty, e
	}
	return out, nil
}
