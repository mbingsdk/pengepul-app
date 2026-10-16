package ownerops

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestAttentionClassificationAndDeterministicFilters(t *testing.T) {
	at := time.Unix(1, 0)
	items := []Activity{
		{Reference: Reference{BusinessID: "b", Kind: "SALE", ID: "s"}, State: "REVIEW", RecordedAt: at},
		{Reference: Reference{BusinessID: "b", Kind: "PURCHASE", ID: "p"}, State: "FINALIZED", SourceChanged: true, RecordedAt: at},
		{Reference: Reference{BusinessID: "b", Kind: "PURCHASE", ID: "c"}, State: "CANCELED", SourceChanged: true, RecordedAt: at},
		{Reference: Reference{BusinessID: "b", Kind: "SALE", ID: "f"}, State: "FINALIZED", ReviewStale: true, RecordedAt: at},
		{Reference: Reference{BusinessID: "b", Kind: "WEIGHING", ID: "w"}, State: "DRAFT", RecordedAt: at},
		{Reference: Reference{BusinessID: "b", Kind: "SALE", ID: "stale"}, State: "DRAFT", ReviewStale: true, RecordedAt: at},
		{Reference: Reference{BusinessID: "b", Kind: "PURCHASE", ID: "draft"}, State: "DRAFT", RecordedAt: at.Add(-time.Hour)},
	}
	want, e := AttentionFor(items, Filter{})
	if e != nil || len(want) != 4 || want[0].ID != "p" || want[1].ID != "stale" || want[2].ID != "draft" {
		t.Fatal(want, e)
	}
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	got, e := AttentionFor(items, Filter{})
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, e)
	}
	got, e = AttentionFor(items, Filter{Source: "SALE", Code: "SALE_REVIEW_STALE"})
	if e != nil || len(got) != 1 || got[0].ID != "stale" {
		t.Fatal(got, e)
	}
	for _, f := range []Filter{{Source: "OFFLINE"}, {Code: "OVERDUE"}, {Code: "LOW_STOCK"}} {
		if _, e = AttentionFor(items, f); !errors.Is(e, ErrInvalid) {
			t.Fatal(e)
		}
	}
	got, e = AttentionFor(nil, Filter{})
	if e != nil || len(got) != 0 {
		t.Fatal("invented unseen work", got, e)
	}
}

func TestUnavailableNeverBecomesZeroAndOverflowFailsClosed(t *testing.T) {
	called := false
	reader := func(context.Context, pgx.Tx, string) (int64, error) { called = true; return 0, nil }
	s, e := section(context.Background(), nil, "b", time.Now(), false, "", reader)
	if e != nil || s.Status != AccessRequired || s.Data != nil || s.ObservedAt != nil || called {
		t.Fatal(s, e)
	}
	s, e = section(context.Background(), nil, "b", time.Now(), true, "", reader)
	if e != nil || s.Status != Available || s.Data == nil || *s.Data != 0 {
		t.Fatal(s, e)
	}
	overflow := projectionError(&pgconn.PgError{Code: "22003"})
	s, e = section(context.Background(), nil, "b", time.Now(), true, "", func(context.Context, pgx.Tx, string) (int64, error) { return 0, overflow })
	if !errors.Is(e, ErrOverflow) || s.Status != Unknown || s.Data != nil {
		t.Fatal(s, e)
	}
	failed := unknown("b")
	if failed.SupplierFinance.Status != Unknown || failed.CustomerReceivables.Data != nil || failed.Inventory.Data != nil {
		t.Fatal(failed)
	}
}
