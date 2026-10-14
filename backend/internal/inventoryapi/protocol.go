// Package inventoryapi provides separately authorized reads over inventory M1.
package inventoryapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const Read = "inventory.read"

type fault string

func (f fault) Error() string { return string(f) }
func normalizeID(s string) (string, error) {
	var id pgtype.UUID
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' || id.Scan(s) != nil || id.Bytes == [16]byte{} {
		return "", fault("INVALID_REQUEST")
	}
	return strings.ToLower(s), nil
}

type Stock struct {
	CommodityID string `json:"commodity_id"`
	GradeID     string `json:"grade_id"`
	Grams       int64  `json:"quantity_grams"`
}
type Movement struct {
	Stock
	SourceID          string    `json:"source_id"`
	Kind              string    `json:"kind"`
	PurchaseVersionID *string   `json:"purchase_version_id"`
	ActorID           string    `json:"actor_id"`
	Reason            string    `json:"reason"`
	PostedAt          time.Time `json:"posted_at"`
}
type Stocks struct {
	BusinessID string    `json:"business_id"`
	ObservedAt time.Time `json:"observed_at"`
	Items      []Stock   `json:"items"`
}
type Movements struct {
	BusinessID string     `json:"business_id"`
	ObservedAt time.Time  `json:"observed_at"`
	Items      []Movement `json:"items"`
	Next       string     `json:"next_cursor"`
}
type cursor struct {
	Business        string    `json:"business_id"`
	CommodityFilter string    `json:"commodity_filter"`
	GradeFilter     string    `json:"grade_filter"`
	At              time.Time `json:"at"`
	Source          string    `json:"source_id"`
	Commodity       string    `json:"commodity_id"`
	Grade           string    `json:"grade_id"`
}
type query struct {
	Commodity, Grade string
	Limit            int
	After            *cursor
}

// Reject unknown/duplicate/empty parameters instead of silently broadening scope.
func parseQuery(raw string, history bool) (query, error) {
	q := query{Limit: 100}
	values, e := url.ParseQuery(raw)
	if e != nil {
		return q, fault("INVALID_REQUEST")
	}
	for key, v := range values {
		if len(v) != 1 || v[0] == "" {
			return q, fault("INVALID_REQUEST")
		}
		switch key {
		case "commodity_id", "grade_id":
			id, e := normalizeID(v[0])
			if e != nil {
				return q, e
			}
			if key == "commodity_id" {
				q.Commodity = id
			} else {
				q.Grade = id
			}
		case "limit":
			if !history {
				return q, fault("INVALID_REQUEST")
			}
			n, e := strconv.Atoi(v[0])
			if e != nil || n < 1 || n > 200 {
				return q, fault("INVALID_REQUEST")
			}
			q.Limit = n
		case "after":
			if !history || len(v[0]) > 1024 {
				return q, fault("INVALID_REQUEST")
			}
			raw, e := base64.RawURLEncoding.DecodeString(v[0])
			if e != nil {
				return q, fault("INVALID_REQUEST")
			}
			var c cursor
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if d.Decode(&c) != nil || d.Decode(&struct{}{}) != io.EOF || c.At.IsZero() || c.At.Year() < 1 || c.At.Year() > 9999 {
				return q, fault("INVALID_REQUEST")
			}
			for _, id := range []string{c.Business, c.Source, c.Commodity, c.Grade} {
				if normalized, e := normalizeID(id); e != nil || normalized != id {
					return q, fault("INVALID_REQUEST")
				}
			}
			q.After = &c
		default:
			return q, fault("INVALID_REQUEST")
		}
	}
	if q.After != nil && (q.After.CommodityFilter != q.Commodity || q.After.GradeFilter != q.Grade) {
		return q, fault("INVALID_REQUEST")
	}
	return q, nil
}
