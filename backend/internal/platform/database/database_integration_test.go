//go:build integration

package database_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"pengepul.local/backend/internal/platform/database"
	"pengepul.local/backend/internal/platform/dbgen"
	"pengepul.local/backend/internal/platform/httpapi"
)

func TestPostgresFoundation(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL is required; use a migrated development/test database")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	w := httptest.NewRecorder()
	httpapi.New(pool, slog.New(slog.NewJSONHandler(io.Discard, nil))).ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
	if w.Code != 200 {
		t.Fatalf("health status: %d", w.Code)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Test fixtures roll back even on failure; no real tenant data is modified.
	_, err = tx.Exec(ctx, `
		INSERT INTO users(id) VALUES ('00000000-0000-4000-8000-000000000001');
		INSERT INTO businesses(id,name) VALUES ('00000000-0000-4000-8000-000000000002','Test A'), ('00000000-0000-4000-8000-000000000003','Test B');
		INSERT INTO memberships(business_id,user_id,role) VALUES ('00000000-0000-4000-8000-000000000002','00000000-0000-4000-8000-000000000001','OWNER');`)
	if err != nil {
		t.Fatal(err)
	}
	queries := dbgen.New(tx)
	uuid := func(value string) pgtype.UUID {
		var id pgtype.UUID
		if err := id.Scan(value); err != nil {
			t.Fatal(err)
		}
		return id
	}
	params := dbgen.GetMembershipParams{BusinessID: uuid("00000000-0000-4000-8000-000000000002"), UserID: uuid("00000000-0000-4000-8000-000000000001")}
	membership, err := queries.GetMembership(ctx, params)
	if err != nil || membership.Role != "OWNER" {
		t.Fatalf("membership: %v", err)
	}
	params.BusinessID = uuid("00000000-0000-4000-8000-000000000003")
	if _, err := queries.GetMembership(ctx, params); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("cross-business lookup returned membership")
	}
	for _, tc := range []struct{ name, sql, code string }{
		{"duplicate", `INSERT INTO memberships SELECT * FROM memberships WHERE business_id='00000000-0000-4000-8000-000000000002'`, "23505"},
		{"role", `UPDATE memberships SET role='PLATFORM_ADMIN' WHERE business_id='00000000-0000-4000-8000-000000000002'`, "23514"},
		{"missing scope", `UPDATE memberships SET business_id=NULL WHERE business_id='00000000-0000-4000-8000-000000000002'`, "23502"},
		{"unknown user", `UPDATE memberships SET user_id='00000000-0000-4000-8000-000000000099' WHERE business_id='00000000-0000-4000-8000-000000000002'`, "23503"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			savepoint, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer savepoint.Rollback(ctx)
			_, err = savepoint.Exec(ctx, tc.sql)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.code {
				t.Fatalf("expected constraint %s, got %v", tc.code, err)
			}
		})
	}
}
