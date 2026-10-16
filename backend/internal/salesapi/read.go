package salesapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/purchase"
	"lame.local/backend/internal/sales"
)

type historyCursor struct {
	Business string    `json:"business_id"`
	Customer string    `json:"customer_id"`
	At       time.Time `json:"posted_at"`
	Kind     string    `json:"kind"`
	Source   string    `json:"source_id"`
}

func pageQuery(raw string) (int, string, error) {
	limit := 100
	after := ""
	q, e := url.ParseQuery(raw)
	if e != nil {
		return 0, "", fault("INVALID_REQUEST")
	}
	for k, v := range q {
		if len(v) != 1 || v[0] == "" {
			return 0, "", fault("INVALID_REQUEST")
		}
		switch k {
		case "limit":
			limit, e = strconv.Atoi(v[0])
			if e != nil || limit < 1 || limit > 200 {
				return 0, "", fault("INVALID_REQUEST")
			}
		case "after":
			after = v[0]
			if len(after) > 1024 {
				return 0, "", fault("INVALID_REQUEST")
			}
		default:
			return 0, "", fault("INVALID_REQUEST")
		}
	}
	return limit, after, nil
}

const customerJSON = `jsonb_build_object('id',customer_id,'revision',revision,'name',name,'phone',phone,'address',address,'notes',notes,'active',active)`

func (s Service) Read(ctx context.Context, token, resource, id, kind, query string) (any, error) {
	required := Read
	switch resource {
	case "capabilities", "receipt":
		required = ""
	case "position", "history":
		required = ReceivableRead
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	a, e := authorize(ctx, tx, token, required)
	if e != nil {
		return nil, e
	}
	if id != "" && !validID(id) {
		return nil, fault("INVALID_REQUEST")
	}
	if resource != "customers" && resource != "history" && query != "" {
		return nil, fault("INVALID_REQUEST")
	}
	var out any
	switch resource {
	case "capabilities":
		var inventory, receivable bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_cutovers WHERE business_id=$1),EXISTS(SELECT 1 FROM customer_receivable_cutovers WHERE business_id=$1)`, a.BusinessID).Scan(&inventory, &receivable)
		state := func(active bool) string {
			if active {
				return "ACTIVE"
			}
			return "DISABLED"
		}
		out = map[string]any{"access": a, "inventory_state": state(inventory), "receivable_state": state(receivable)}
	case "customers":
		limit, after, err := pageQuery(query)
		if err != nil {
			return nil, err
		}
		if after != "" && !validID(after) {
			return nil, fault("INVALID_REQUEST")
		}
		var rows pgx.Rows
		rows, e = tx.Query(ctx, `SELECT customer_id::text,`+customerJSON+` FROM (SELECT DISTINCT ON(customer_id) * FROM sales_customer_versions WHERE business_id=$1 ORDER BY customer_id,revision DESC) c WHERE ($2='' OR customer_id>NULLIF($2,'')::uuid) ORDER BY customer_id LIMIT $3`, a.BusinessID, after, limit+1)
		if e != nil {
			return nil, e
		}
		items := []json.RawMessage{}
		ids := []string{}
		for rows.Next() {
			var key string
			var raw json.RawMessage
			if e = rows.Scan(&key, &raw); e != nil {
				rows.Close()
				return nil, e
			}
			ids = append(ids, key)
			items = append(items, raw)
		}
		e = rows.Err()
		rows.Close()
		next := ""
		if len(items) > limit {
			next = ids[limit-1]
			items = items[:limit]
		}
		out = map[string]any{"items": items, "next_cursor": next}
	case "customer":
		var raw json.RawMessage
		e = tx.QueryRow(ctx, `SELECT `+customerJSON+` FROM sales_customer_versions WHERE business_id=$1 AND customer_id=$2 ORDER BY revision DESC LIMIT 1`, a.BusinessID, id).Scan(&raw)
		out = raw
	case "draft", "detail":
		var raw json.RawMessage
		e = tx.QueryRow(ctx, `SELECT jsonb_build_object('id',d.sale_id,'revision',d.revision,'customer_id',d.customer_id,'segments',coalesce((SELECT jsonb_agg(jsonb_build_object('id',l.id,'commodity_id',l.commodity_id,'grade_id',l.grade_id,'grams',l.grams,'rupiah_per_kg',l.rupiah_per_kg,'zero_confirmed',l.zero_confirmed,'zero_reason',l.zero_reason) ORDER BY l.id) FROM sales_draft_segments l WHERE (l.business_id,l.sale_id,l.draft_revision)=(d.business_id,d.sale_id,d.revision)),'[]')) FROM sales_drafts d WHERE business_id=$1 AND sale_id=$2 ORDER BY revision DESC LIMIT 1`, a.BusinessID, id).Scan(&raw)
		if e != nil {
			return nil, e
		}
		store := sales.Store{Pool: tx}
		state, err := store.State(ctx, a.BusinessID, a.UserID, id)
		if err != nil {
			return nil, err
		}
		var candidate any
		reviewError := ""
		var final json.RawMessage
		if state != "FINALIZED" {
			_, _, review, err := store.Prepare(ctx, a.BusinessID, a.UserID, id)
			if err == nil {
				candidate = map[string]any{"canonical": review.Canonical(), "review_hash": review.Hash(), "grand_total_rupiah": review.Total()}
			}
			// Unreviewable drafts remain readable; database/system errors must propagate.
			if err != nil {
				switch err {
				case sales.ErrUnpriced:
					reviewError = "SALE_UNPRICED"
				case sales.ErrInvalid:
					reviewError = "INVALID_STATE"
				case purchase.ErrOverflow:
					reviewError = "AMOUNT_OVERFLOW"
				default:
					return nil, err
				}
			}
		} else {
			e = tx.QueryRow(ctx, `SELECT jsonb_build_object('receipt',r.receipt,'canonical',f.canonical) FROM sales_finals f JOIN sales_final_receipts r USING(business_id,operation_id) WHERE f.business_id=$1 AND f.sale_id=$2`, a.BusinessID, id).Scan(&final)
		}
		out = map[string]any{"draft": raw, "state": state, "review_candidate": candidate, "review_error": reviewError, "final": final}
	case "review":
		var raw json.RawMessage
		e = tx.QueryRow(ctx, `SELECT jsonb_build_object('review_id',id,'sale_id',sale_id,'draft_revision',draft_revision,'customer_id',customer_id,'customer_revision',customer_revision,'actor_id',actor_id,'canonical',canonical,'review_hash',review_hash,'grand_total_rupiah',grand_total_rupiah,'created_at',created_at) FROM sales_reviews WHERE business_id=$1 AND id=$2`, a.BusinessID, id).Scan(&raw)
		out = raw
	case "receipt":
		if scope(kind) == "" {
			return nil, fault("INVALID_REQUEST")
		}
		reader := Read
		if kind == "PAYMENT" {
			reader = ReceivableRead
		}
		var raw json.RawMessage
		var device string
		if !slices.Contains(a.Capabilities, reader) && !slices.Contains(a.Capabilities, scope(kind)) {
			return nil, fault("FORBIDDEN")
		}
		e = tx.QueryRow(ctx, `SELECT result,device_id::text FROM sales_api_operations WHERE business_id=$1 AND kind=$2 AND operation_id=$3`, a.BusinessID, kind, id).Scan(&raw, &device)
		if e == nil && !slices.Contains(a.Capabilities, reader) && device != a.DeviceID {
			return nil, fault("FORBIDDEN")
		}
		out = raw
	case "position":
		total, err := (sales.Store{Pool: tx}).Receivable(ctx, a.BusinessID, a.UserID, id)
		e = err
		out = map[string]any{"business_id": a.BusinessID, "customer_id": id, "receivable_rupiah": total}
	case "history":
		// Validate active cutover and scoped customer without returning a balance.
		if _, e = (sales.Store{Pool: tx}).Receivable(ctx, a.BusinessID, a.UserID, id); e != nil {
			return nil, e
		}
		limit, after, err := pageQuery(query)
		if err != nil {
			return nil, err
		}
		c := historyCursor{At: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), Kind: "", Source: "00000000-0000-0000-0000-000000000000"}
		if after != "" {
			raw, err := base64.RawURLEncoding.DecodeString(after)
			if err != nil || decode(raw, &c) != nil || c.Business != a.BusinessID || c.Customer != id || !validID(c.Source) || c.At.IsZero() || !slices.Contains([]string{"OPENING", "SALE", "PAYMENT"}, c.Kind) {
				return nil, fault("INVALID_REQUEST")
			}
		}
		rows, err := tx.Query(ctx, `SELECT e.posted_at,e.kind,e.source_id::text,jsonb_build_object('kind',e.kind,'source_id',e.source_id,'customer_id',e.customer_id,'amount_rupiah',e.amount_rupiah,'actor_id',e.actor_id,'reason',e.reason,'posted_at',e.posted_at,
 'operation_id',CASE e.kind WHEN 'PAYMENT' THEN (SELECT operation_id FROM customer_payment_operations p WHERE (p.business_id,p.source_id)=(e.business_id,e.source_id)) WHEN 'SALE' THEN (SELECT operation_id FROM sales_finals f WHERE (f.business_id,f.source_id)=(e.business_id,e.source_id)) END)
 FROM customer_receivable_effects e WHERE e.business_id=$1 AND e.customer_id=$2 AND (e.posted_at,e.kind,e.source_id)>($3,$4,$5::uuid) ORDER BY e.posted_at,e.kind,e.source_id LIMIT $6`, a.BusinessID, id, c.At, c.Kind, c.Source, limit+1)
		if err != nil {
			return nil, err
		}
		items := []json.RawMessage{}
		cursors := []historyCursor{}
		for rows.Next() {
			next := historyCursor{Business: a.BusinessID, Customer: id}
			var raw json.RawMessage
			if e = rows.Scan(&next.At, &next.Kind, &next.Source, &raw); e != nil {
				rows.Close()
				return nil, e
			}
			items = append(items, raw)
			cursors = append(cursors, next)
		}
		e = rows.Err()
		rows.Close()
		next := ""
		if len(items) > limit {
			raw, _ := json.Marshal(cursors[limit-1])
			next = base64.RawURLEncoding.EncodeToString(raw)
			items = items[:limit]
		}
		out = map[string]any{"business_id": a.BusinessID, "customer_id": id, "items": items, "next_cursor": next}
	default:
		return nil, fault("NOT_FOUND")
	}
	if e != nil {
		return nil, e
	}
	if e = commitAuthorized(ctx, tx, a); e != nil {
		return nil, e
	}
	return out, nil
}
