//go:build integration

package purchase

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func purchaseDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL required")
	}
	ctx := context.Background()
	root, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := fmt.Sprintf("purchase_test_%x", rand.Text()[:16])
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, e = root.Exec(ctx, "CREATE SCHEMA "+quoted); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, e := root.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); e != nil {
			t.Error(e)
		}
		root.Close()
	})
	for _, name := range []string{"000001_identity.up.sql", "000002_weighing.up.sql", "000003_weighing_insert_guards.up.sql", "000004_purchase_foundation.up.sql", "000005_purchase_integrity.up.sql"} {
		migration(t, pool, name)
	}
	return pool
}
func migration(t *testing.T, pool *pgxpool.Pool, name string) {
	t.Helper()
	b, e := os.ReadFile("../../migrations/" + name)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(context.Background(), string(b)); e != nil {
		t.Fatalf("migration %s: %v", name, e)
	}
}
func execSQL(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, e := pool.Exec(context.Background(), sql); e != nil {
		t.Fatal(e)
	}
}
func ident(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// $B/$P/etc here are SQL fixture UUID literals, never credentials or user input.
func sqlIDs(s string) string {
	return strings.NewReplacer("$PRICE1", ident(12), "$PRICE2", ident(13), "$SEG1", ident(10), "$SEG2", ident(11), "$SUP", ident(3), "$SRC", ident(30), "$GRADE", ident(7), "$COM", ident(6), "$E1", ident(4), "$E2", ident(5), "$B", ident(1), "$S", ident(2), "$P", ident(9), "$V", ident(16), "$D", ident(20), "$U", ident(21)).Replace(s)
}
func seedWeighing(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	execSQL(t, pool, sqlIDs(`
 INSERT INTO businesses(id,name) VALUES('$B','Purchase test');
 INSERT INTO users(id) VALUES('$U');
 INSERT INTO memberships(business_id,user_id,role) VALUES('$B','$U','OWNER');
 INSERT INTO weighing_devices(business_id,id,user_id,token_hash) VALUES('$B','$D','$U',decode(repeat('12',32),'hex'));
 INSERT INTO weighing_catalog(business_id,id,kind,name,parent_id,revision,created_at,updated_at) VALUES
 ('$B','$SUP','SUPPLIER','Supplier',NULL,1,now(),now()),
 ('$B','$COM','COMMODITY','Commodity',NULL,1,now(),now()),
 ('$B','$GRADE','GRADE','Grade','$COM',1,now(),now());
 INSERT INTO weighing_sessions(business_id,id,supplier_id,user_id,device_id,state,revision,started_at) VALUES('$B','$S','$SUP','$U','$D','IN_PROGRESS',1,now());
 INSERT INTO weighing_entries(business_id,id,session_id,sequence_number,commodity_id,grade_id,gross_weight_grams,tare_weight_grams,net_weight_grams,user_id,device_id,captured_at,revision) VALUES
 ('$B','$E1','$S',1,'$COM','$GRADE',51400,2200,49200,'$U','$D',now(),2),
 ('$B','$E2','$S',2,'$COM','$GRADE',1000,0,1000,'$U','$D',now(),3);
 UPDATE weighing_sessions SET state='FINALIZED',revision=7,finalized_at=now() WHERE business_id='$B' AND id='$S';`))
}
func draftSQL() string {
	return sqlIDs(`
 INSERT INTO purchases(business_id,id,weighing_session_id,supplier_id,device_id,user_id,state,revision,source_version_id) VALUES('$B','$P','$S','$SUP','$D','$U','DRAFT',1,'$SRC');
 INSERT INTO purchase_source_versions(business_id,id,purchase_id,session_id,source_revision,source_hash,supplier_name,entry_count) VALUES('$B','$SRC','$P','$S',7,'27f69dda012c52d66123d05ce8cddebcc5535395479fee0e536cb649bad82799','Supplier',2);
 INSERT INTO purchase_source_entries(business_id,purchase_id,source_version_id,session_id,entry_id,sequence_number,commodity_id,grade_id,commodity_name,grade_name,gross_grams,tare_grams,net_grams,status)
 SELECT business_id,'$P','$SRC',session_id,id,sequence_number,commodity_id,grade_id,'Commodity','Grade',gross_weight_grams,tare_weight_grams,net_weight_grams,'ACTIVE' FROM weighing_entries WHERE business_id='$B';
 INSERT INTO purchase_price_segments(business_id,purchase_id,id,commodity_id,grade_id) VALUES('$B','$P','$SEG1','$COM','$GRADE'),('$B','$P','$SEG2','$COM','$GRADE');
 INSERT INTO purchase_price_versions(business_id,purchase_id,id,segment_id,status,unit_price_rupiah_per_kg,user_id,device_id) VALUES('$B','$P','$PRICE1','$SEG1','FINAL',8000,'$U','$D'),('$B','$P','$PRICE2','$SEG2','FINAL',500,'$U','$D');
 `)
}
func finalSQL() string {
	return sqlIDs(`
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET state='REVIEW',revision=9,reviewed_revision=9,review_hash='a12c7975cdb1c89753777c593f485bbb93c523c97b1a0b2321cee851c3a4ba8c' WHERE business_id='$B' AND id='$P';
 INSERT INTO purchase_versions(business_id,purchase_id,id,kind,source_version_id,reviewed_revision,review_hash,subtotal_rupiah,grand_total_rupiah,delta_rupiah,user_id,device_id)
 VALUES('$B','$P','$V','BASE_FINAL','$SRC',9,'a12c7975cdb1c89753777c593f485bbb93c523c97b1a0b2321cee851c3a4ba8c',394100,394100,0,'$U','$D');
 INSERT INTO purchase_version_lines(business_id,purchase_id,version_id,segment_id,price_version_id,commodity_name,grade_name,package_count,net_grams,unit_price_rupiah_per_kg,remainder,subtotal_rupiah) VALUES
 ('$B','$P','$V','$SEG1','$PRICE1','Commodity','Grade',1,49200,8000,0,393600),
 ('$B','$P','$V','$SEG2','$PRICE2','Commodity','Grade',1,1000,500,0,500);
 INSERT INTO purchase_version_entries(business_id,purchase_id,version_id,source_version_id,entry_id,segment_id) VALUES('$B','$P','$V','$SRC','$E1','$SEG1'),('$B','$P','$V','$SRC','$E2','$SEG2');
 UPDATE purchases SET state='FINALIZED',revision=10,finalized_version_id='$V',latest_version_id='$V',finalized_at=now() WHERE business_id='$B' AND id='$P';
 `)
}
func transactionSQL(t *testing.T, pool *pgxpool.Pool, sql string) error {
	t.Helper()
	ctx := context.Background()
	tx, e := pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, sql); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func mustTransaction(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if e := transactionSQL(t, pool, sql); e != nil {
		t.Fatal(e)
	}
}
func expectConstraint(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	e := transactionSQL(t, pool, sql)
	var pg *pgconn.PgError
	if !errors.As(e, &pg) || (!strings.HasPrefix(pg.Code, "23") && pg.Code != "22003") {
		t.Fatalf("expected integrity rejection; got %v", e)
	}
}

func TestPurchasePostgresGoldenSnapshotsAndRollback(t *testing.T) {
	pool := purchaseDB(t)
	seedWeighing(t, pool)
	mustTransaction(t, pool, draftSQL())
	mustTransaction(t, pool, finalSQL())
	var got string
	ctx := context.Background()
	if e := pool.QueryRow(ctx, sqlIDs(`SELECT purchase_source_canonical('$B','$SRC')`)).Scan(&got); e != nil {
		t.Fatal(e)
	}
	if got != goldens(t).Hashes[0].Canonical {
		t.Fatal("SQL source canonical mismatch", got)
	}
	if e := pool.QueryRow(ctx, sqlIDs(`SELECT purchase_review_canonical('$B','$V')`)).Scan(&got); e != nil {
		t.Fatal(e)
	}
	if got != goldens(t).Hashes[2].Canonical {
		t.Fatal("SQL review canonical mismatch", got)
	}
	for _, table := range []string{"purchase_source_versions", "purchase_source_entries", "purchase_price_segments", "purchase_price_versions", "purchase_versions", "purchase_version_lines", "purchase_version_entries"} {
		t.Run(table+" immutable", func(t *testing.T) {
			expectConstraint(t, pool, "DELETE FROM "+table)
			expectConstraint(t, pool, "UPDATE "+table+" SET business_id=business_id")
		})
	}
	expectConstraint(t, pool, "DELETE FROM purchases")
	expectConstraint(t, pool, sqlIDs(`UPDATE purchases SET state='DRAFT',revision=11,finalized_version_id=NULL,latest_version_id=NULL,finalized_at=NULL,review_hash=NULL,reviewed_revision=NULL WHERE id='$P'`))
	expectConstraint(t, pool, sqlIDs(`INSERT INTO purchase_version_entries SELECT * FROM purchase_version_entries WHERE entry_id='$E1'`))
	migration(t, pool, "000005_purchase_integrity.down.sql")
	migration(t, pool, "000004_purchase_foundation.down.sql")
	var count int
	if e := pool.QueryRow(ctx, "SELECT count(*) FROM weighing_entries").Scan(&count); e != nil || count != 2 {
		t.Fatal("rollback affected weighing", count, e)
	}
	migration(t, pool, "000004_purchase_foundation.up.sql")
	migration(t, pool, "000005_purchase_integrity.up.sql")
	mustTransaction(t, pool, draftSQL())
	mustTransaction(t, pool, finalSQL())
}
func TestPurchasePostgresRejectInvalidSources(t *testing.T) {
	for _, tc := range []struct {
		name   string
		modify func(string) string
	}{
		{"incomplete", func(s string) string {
			return strings.Replace(s, "FROM weighing_entries WHERE", "FROM weighing_entries WHERE sequence_number=1 AND", 1)
		}},
		{"wrong hash", func(s string) string {
			return strings.ReplaceAll(s, "27f69dda012c52d66123d05ce8cddebcc5535395479fee0e536cb649bad82799", strings.Repeat("0", 64))
		}},
		{"wrong weight", func(s string) string {
			return strings.Replace(s, "gross_weight_grams,tare_weight_grams,net_weight_grams,'ACTIVE'", "gross_weight_grams+1,tare_weight_grams,net_weight_grams+1,'ACTIVE'", 1)
		}},
		{"wrong session", func(s string) string {
			return strings.Replace(s, "VALUES('"+ident(1)+"','"+ident(30)+"','"+ident(9)+"','"+ident(2)+"'", "VALUES('"+ident(1)+"','"+ident(30)+"','"+ident(9)+"','"+ident(99)+"'", 1)
		}},
		{"stale revision", func(s string) string { return strings.Replace(s, ",7,'27f", ",6,'27f", 1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := purchaseDB(t)
			seedWeighing(t, pool)
			expectConstraint(t, pool, tc.modify(draftSQL()))
			var n int
			_ = pool.QueryRow(context.Background(), "SELECT count(*) FROM purchases").Scan(&n)
			if n != 0 {
				t.Fatal("partial failed transaction")
			}
		})
	}
}
func TestPurchasePostgresRejectInvalidFinals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		modify func(string) string
	}{
		{"incorrect total", func(s string) string { return strings.ReplaceAll(s, "394100", "394101") }},
		{"incorrect rounding", func(s string) string { return strings.Replace(s, ",49200,8000,0,393600", ",49200,8000,0,393601", 1) }},
		{"incorrect count", func(s string) string {
			return strings.Replace(s, "'Commodity','Grade',1,49200", "'Commodity','Grade',2,49200", 1)
		}},
		{"incorrect digest", func(s string) string {
			return strings.ReplaceAll(s, "a12c7975cdb1c89753777c593f485bbb93c523c97b1a0b2321cee851c3a4ba8c", strings.Repeat("0", 64))
		}},
		{"missing membership", func(s string) string {
			return strings.Replace(s, ",('"+ident(1)+"','"+ident(9)+"','"+ident(16)+"','"+ident(30)+"','"+ident(5)+"','"+ident(11)+"')", "", 1)
		}},
		{"duplicate base", func(s string) string {
			return s + sqlIDs(`INSERT INTO purchase_versions SELECT * FROM purchase_versions WHERE id='$V';`)
		}},
		{"overflow", func(s string) string {
			return strings.Replace(s, ",49200,8000,0,393600", ",9223372036854775807,9223372036854775807,249,393600", 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := purchaseDB(t)
			seedWeighing(t, pool)
			mustTransaction(t, pool, draftSQL())
			expectConstraint(t, pool, tc.modify(finalSQL()))
			var state string
			if e := pool.QueryRow(context.Background(), "SELECT state FROM purchases").Scan(&state); e != nil || state != "DRAFT" {
				t.Fatal("failed finalization was not atomic", state, e)
			}
		})
	}
}
func TestPurchasePostgresTenancyPricesAndGrantBoundary(t *testing.T) {
	pool := purchaseDB(t)
	seedWeighing(t, pool)
	mustTransaction(t, pool, draftSQL())
	execSQL(t, pool, fmt.Sprintf("INSERT INTO businesses(id,name) VALUES('%s','Other tenant')", ident(90)))
	expectConstraint(t, pool, sqlIDs(`INSERT INTO purchase_price_segments(business_id,purchase_id,id,commodity_id,grade_id) VALUES('00000000-0000-4000-8000-000000000090','$P','00000000-0000-4000-8000-000000000091','$COM','$GRADE')`))
	expectConstraint(t, pool, sqlIDs(`INSERT INTO purchases(business_id,id,weighing_session_id,supplier_id,device_id,user_id,state,revision,source_version_id) VALUES('$B','00000000-0000-4000-8000-000000000092','$S','$SUP','$D','$U','DRAFT',1,'$SRC')`))
	for _, values := range []string{"'FINAL',NULL,'',false", "'FINAL',0,'',false", "'FINAL',-1,'bad',false", "'PROVISIONAL',0,'',true"} {
		expectConstraint(t, pool, sqlIDs(`INSERT INTO purchase_price_versions(business_id,purchase_id,id,segment_id,status,unit_price_rupiah_per_kg,reason,zero_confirmed,user_id,device_id) VALUES('$B','$P','00000000-0000-4000-8000-000000000094','$SEG1',`+values+`,'$U','$D')`))
	}
	execSQL(t, pool, sqlIDs(`UPDATE memberships SET role='FIELD_WORKER' WHERE business_id='$B' AND user_id='$U'`))
	expectConstraint(t, pool, sqlIDs(`INSERT INTO purchase_device_grants(business_id,device_id,user_id,issued_role,issued_at,expires_at,operator_reference,approval_reference) VALUES('$B','$D','$U','OWNER',now(),now()+interval '1 day','operator','approval')`))
	var n int
	if e := pool.QueryRow(context.Background(), "SELECT count(*) FROM purchase_device_grants").Scan(&n); e != nil || n != 0 {
		t.Fatal("unexpected financial grant", e, n)
	}
}

func correctionSQL() string {
	return sqlIDs(`INSERT INTO weighing_corrections(business_id,id,session_id,entry_id,commodity_id,grade_id,gross_weight_grams,tare_weight_grams,net_weight_grams,status,reason,user_id,device_id,captured_at,revision)
 VALUES('$B','00000000-0000-4000-8000-000000000008','$S','$E2','$COM','$GRADE',1000,0,1000,'CANCELED','cancel package','$U','$D',now(),8);
 UPDATE weighing_sessions SET revision=8 WHERE business_id='$B' AND id='$S';`)
}
func adjustmentSQL() string {
	return sqlIDs(`
 INSERT INTO purchase_source_versions(business_id,id,purchase_id,session_id,source_revision,source_hash,supplier_name,entry_count)
 VALUES('$B','00000000-0000-4000-8000-000000000031','$P','$S',8,'bb1848fa873280b4af1c60dbd789dfaee3a571921faf213b0e9c54adde6df57e','Supplier',2);
 INSERT INTO purchase_source_entries(business_id,purchase_id,source_version_id,session_id,entry_id,correction_id,sequence_number,commodity_id,grade_id,commodity_name,grade_name,gross_grams,tare_grams,net_grams,status)
 SELECT business_id,purchase_id,'00000000-0000-4000-8000-000000000031',session_id,entry_id,CASE WHEN entry_id='$E2' THEN '00000000-0000-4000-8000-000000000008'::uuid ELSE NULL END,sequence_number,commodity_id,grade_id,commodity_name,grade_name,gross_grams,tare_grams,net_grams,CASE WHEN entry_id='$E2' THEN 'CANCELED' ELSE 'ACTIVE' END FROM purchase_source_entries WHERE source_version_id='$SRC';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=revision+1 WHERE business_id='$B' AND id='$P';
 INSERT INTO purchase_versions(business_id,purchase_id,id,kind,prior_version_id,adjustment_id,adjustment_kind,source_version_id,reviewed_revision,review_hash,subtotal_rupiah,grand_total_rupiah,delta_rupiah,reason,user_id,device_id)
 VALUES('$B','$P','00000000-0000-4000-8000-000000000018','ADJUSTMENT','$V','00000000-0000-4000-8000-000000000015','WEIGHING','00000000-0000-4000-8000-000000000031',14,'4a41b294ff484a067fbd86e441b7174f4b121e9c7a87a15139068d7c39f2b646',393600,393600,-500,'cancel package','$U','$D');
 INSERT INTO purchase_version_lines(business_id,purchase_id,version_id,segment_id,price_version_id,commodity_name,grade_name,package_count,net_grams,unit_price_rupiah_per_kg,remainder,subtotal_rupiah)
 VALUES('$B','$P','00000000-0000-4000-8000-000000000018','$SEG1','$PRICE1','Commodity','Grade',1,49200,8000,0,393600);
 INSERT INTO purchase_version_entries(business_id,purchase_id,version_id,source_version_id,entry_id,segment_id) VALUES('$B','$P','00000000-0000-4000-8000-000000000018','00000000-0000-4000-8000-000000000031','$E1','$SEG1');
 UPDATE purchases SET revision=15,latest_version_id='00000000-0000-4000-8000-000000000018',source_version_id='00000000-0000-4000-8000-000000000031' WHERE business_id='$B' AND id='$P';
 `)
}
func TestPurchasePostgresLateCorrectionAndAdjustment(t *testing.T) {
	pool := purchaseDB(t)
	seedWeighing(t, pool)
	mustTransaction(t, pool, draftSQL())
	mustTransaction(t, pool, finalSQL())
	// A finalized purchase must never prevent a Phase 1A correction.
	mustTransaction(t, pool, correctionSQL())
	var oldTotal int64
	if e := pool.QueryRow(context.Background(), sqlIDs(`SELECT grand_total_rupiah FROM purchase_versions WHERE business_id='$B' AND id='$V'`)).Scan(&oldTotal); e != nil || oldTotal != 394100 {
		t.Fatal("correction repriced original", oldTotal, e)
	}
	expectConstraint(t, pool, strings.Replace(adjustmentSQL(), "393600,393600,-500", "393600,393600,500", 1))
	mustTransaction(t, pool, adjustmentSQL())
	var canonical string
	if e := pool.QueryRow(context.Background(), sqlIDs(`SELECT purchase_review_canonical('$B','00000000-0000-4000-8000-000000000018')`)).Scan(&canonical); e != nil {
		t.Fatal(e)
	}
	if canonical != goldens(t).Hashes[4].Canonical {
		t.Fatal("SQL adjustment digest parity", canonical)
	}
	// Fresh transport/entity IDs cannot duplicate the same logical adjustment or fork its predecessor.
	expectConstraint(t, pool, sqlIDs(`INSERT INTO purchase_versions(business_id,purchase_id,id,kind,prior_version_id,adjustment_id,adjustment_kind,source_version_id,reviewed_revision,review_hash,subtotal_rupiah,grand_total_rupiah,delta_rupiah,reason,user_id,device_id)
 SELECT business_id,purchase_id,'00000000-0000-4000-8000-000000000019',kind,prior_version_id,adjustment_id,adjustment_kind,source_version_id,16,review_hash,subtotal_rupiah,grand_total_rupiah,delta_rupiah,reason,user_id,device_id FROM purchase_versions WHERE id='00000000-0000-4000-8000-000000000018'`))
	expectConstraint(t, pool, sqlIDs(`UPDATE purchases SET latest_version_id='$V',source_version_id='$SRC',revision=16 WHERE business_id='$B' AND id='$P'`))
}

func TestPurchasePostgresProvisionalAndStaleSource(t *testing.T) {
	t.Run("provisional cannot finalize", func(t *testing.T) {
		pool := purchaseDB(t)
		seedWeighing(t, pool)
		mustTransaction(t, pool, strings.Replace(draftSQL(), "'FINAL',500", "'PROVISIONAL',500", 1))
		expectConstraint(t, pool, finalSQL())
	})
	t.Run("correction before finalization", func(t *testing.T) {
		pool := purchaseDB(t)
		seedWeighing(t, pool)
		mustTransaction(t, pool, draftSQL())
		mustTransaction(t, pool, correctionSQL())
		expectConstraint(t, pool, finalSQL())
	})
	t.Run("canceled source must remain in manifest", func(t *testing.T) {
		pool := purchaseDB(t)
		seedWeighing(t, pool)
		mustTransaction(t, pool, draftSQL())
		mustTransaction(t, pool, finalSQL())
		mustTransaction(t, pool, correctionSQL())
		expectConstraint(t, pool, strings.Replace(adjustmentSQL(), "FROM purchase_source_entries WHERE source_version_id=", "FROM purchase_source_entries WHERE sequence_number=1 AND source_version_id=", 1))
	})
}

func TestPurchasePostgresAllCanceledAdjustment(t *testing.T) {
	pool := purchaseDB(t)
	seedWeighing(t, pool)
	mustTransaction(t, pool, draftSQL())
	mustTransaction(t, pool, finalSQL())
	mustTransaction(t, pool, correctionSQL())
	mustTransaction(t, pool, adjustmentSQL())
	_, corrected, _, _, _ := fixtureObjects(t)
	input := corrected.input
	input.Entries = corrected.Entries()
	input.Revision = 9
	input.Entries[0].Status = "CANCELED"
	input.Entries[0].CorrectionID = ident(34)
	source, e := NewSource(input)
	if e != nil {
		t.Fatal(e)
	}
	review, e := NewReview(ReviewInput{BusinessID: ident(1), PurchaseID: ident(9), Revision: 17, Source: source, Kind: "ADJUSTMENT", AdjustmentID: ident(35), BaseVersionID: ident(18)})
	if e != nil {
		t.Fatal(e)
	}
	sql := sqlIDs(`
 INSERT INTO weighing_corrections(business_id,id,session_id,entry_id,commodity_id,grade_id,gross_weight_grams,tare_weight_grams,net_weight_grams,status,reason,user_id,device_id,captured_at,revision)
 VALUES('$B','00000000-0000-4000-8000-000000000034','$S','$E1','$COM','$GRADE',51400,2200,49200,'CANCELED','all canceled','$U','$D',now(),9);
 UPDATE weighing_sessions SET revision=9 WHERE business_id='$B' AND id='$S';
 INSERT INTO purchase_source_versions(business_id,id,purchase_id,session_id,source_revision,source_hash,supplier_name,entry_count)
 VALUES('$B','00000000-0000-4000-8000-000000000032','$P','$S',9,'SOURCE_HASH','Supplier',2);
 INSERT INTO purchase_source_entries(business_id,purchase_id,source_version_id,session_id,entry_id,correction_id,sequence_number,commodity_id,grade_id,commodity_name,grade_name,gross_grams,tare_grams,net_grams,status)
 SELECT business_id,purchase_id,'00000000-0000-4000-8000-000000000032',session_id,entry_id,CASE WHEN entry_id='$E1' THEN '00000000-0000-4000-8000-000000000034'::uuid ELSE correction_id END,sequence_number,commodity_id,grade_id,commodity_name,grade_name,gross_grams,tare_grams,net_grams,'CANCELED' FROM purchase_source_entries WHERE source_version_id='00000000-0000-4000-8000-000000000031';
 UPDATE purchases SET revision=16 WHERE business_id='$B' AND id='$P';
 UPDATE purchases SET revision=17 WHERE business_id='$B' AND id='$P';
 INSERT INTO purchase_versions(business_id,purchase_id,id,kind,prior_version_id,adjustment_id,adjustment_kind,source_version_id,reviewed_revision,review_hash,subtotal_rupiah,grand_total_rupiah,delta_rupiah,reason,user_id,device_id)
 VALUES('$B','$P','00000000-0000-4000-8000-000000000036','ADJUSTMENT','00000000-0000-4000-8000-000000000018','00000000-0000-4000-8000-000000000035','WEIGHING','00000000-0000-4000-8000-000000000032',17,'REVIEW_HASH',0,0,-393600,'all canceled','$U','$D');
 UPDATE purchases SET revision=18,latest_version_id='00000000-0000-4000-8000-000000000036',source_version_id='00000000-0000-4000-8000-000000000032' WHERE business_id='$B' AND id='$P';`)
	sql = strings.ReplaceAll(strings.ReplaceAll(sql, "SOURCE_HASH", source.Hash()), "REVIEW_HASH", review.Digest())
	mustTransaction(t, pool, sql)
	var sum int64
	if e := pool.QueryRow(context.Background(), `SELECT sum(CASE WHEN kind='BASE_FINAL' THEN grand_total_rupiah ELSE delta_rupiah END)::bigint FROM purchase_versions`).Scan(&sum); e != nil || sum != 0 {
		t.Fatal("adjustment chain did not telescope to zero", sum, e)
	}
}
