package weighing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"lame.local/backend/internal/platform/dbgen"
)

type Service struct{ Pool *pgxpool.Pool }
type Scope struct {
	BusinessID string `json:"business_id"`
	UserID     string `json:"user_id"`
	DeviceID   string `json:"device_id"`
}

func UUID(s string) pgtype.UUID { var id pgtype.UUID; _ = id.Scan(s); return id }
func optionalID(s *string) pgtype.UUID {
	if s == nil {
		return pgtype.UUID{}
	}
	return UUID(*s)
}
func timestamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
func idText(id pgtype.UUID) string {
	v, _ := id.Value()
	if v == nil {
		return ""
	}
	return v.(string)
}

func (s Service) Authenticate(ctx context.Context, token string) (Scope, error) {
	hash := sha256.Sum256([]byte(token))
	d, err := dbgen.New(s.Pool).AuthenticateWeighingDevice(ctx, hash[:])
	if err != nil {
		return Scope{}, err
	}
	scope := Scope{idText(d.BusinessID), idText(d.UserID), idText(d.ID)}
	if _, err = accountDeviceAccess(ctx, s.Pool, scope, false); err != nil {
		return Scope{}, err
	}
	return scope, nil
}

type Snapshot struct {
	Session     dbgen.WeighingSession      `json:"session"`
	Entries     []dbgen.WeighingEntry      `json:"entries"`
	Corrections []dbgen.WeighingCorrection `json:"corrections"`
	Totals      Totals                     `json:"totals"`
}

func effective(entries []dbgen.WeighingEntry, corrections []dbgen.WeighingCorrection) map[pgtype.UUID]Weight {
	weights := make(map[pgtype.UUID]Weight, len(entries))
	for _, e := range entries {
		weights[e.ID] = Weight{e.GrossWeightGrams, e.TareWeightGrams, e.NetWeightGrams, false}
	}
	for _, c := range corrections {
		weights[c.EntryID] = Weight{c.GrossWeightGrams, c.TareWeightGrams, c.NetWeightGrams, c.Status == "CANCELED"}
	}
	return weights
}
func sumMap(weights map[pgtype.UUID]Weight) (Totals, error) {
	items := make([]Weight, 0, len(weights))
	for _, w := range weights {
		items = append(items, w)
	}
	return Sum(items)
}
func snapshot(ctx context.Context, q *dbgen.Queries, business, id pgtype.UUID) (Snapshot, error) {
	var out Snapshot
	var err error
	out.Session, err = q.GetWeighingSession(ctx, dbgen.GetWeighingSessionParams{BusinessID: business, ID: id})
	if err != nil {
		return out, err
	}
	out.Entries, err = q.ListWeighingEntries(ctx, dbgen.ListWeighingEntriesParams{BusinessID: business, SessionID: id})
	if err != nil {
		return out, err
	}
	out.Corrections, err = q.ListWeighingCorrections(ctx, dbgen.ListWeighingCorrectionsParams{BusinessID: business, SessionID: id})
	if err != nil {
		return out, err
	}
	out.Totals, err = sumMap(effective(out.Entries, out.Corrections))
	return out, err
}
func (s Service) Snapshot(ctx context.Context, scope Scope, id string) (Snapshot, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Snapshot{}, err
	}
	defer tx.Rollback(ctx)
	result, err := snapshot(ctx, dbgen.New(tx), UUID(scope.BusinessID), UUID(id))
	if err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

func (s Service) Apply(ctx context.Context, scope Scope, op Operation) (receipt Receipt, err error) {
	if err = op.Validate(); err != nil {
		return
	}
	if !strings.EqualFold(scope.BusinessID, op.BusinessID) || !strings.EqualFold(scope.DeviceID, op.DeviceID) {
		return receipt, &Fault{"FORBIDDEN", "Perangkat tidak memiliki akses ke usaha ini."}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	q := dbgen.New(tx)
	business := UUID(scope.BusinessID)
	if _, err = q.LockWeighingBusiness(ctx, business); err != nil {
		return
	}
	deadline, accessErr := accountDeviceAccess(ctx, tx, scope, true)
	if accessErr != nil {
		return receipt, &Fault{"UNAUTHORIZED", "Akses perangkat tidak tersedia. Data lokal tetap disimpan."}
	}
	encoded, _ := json.Marshal(op)
	hash := sha256.Sum256(encoded)
	prior, found := q.GetWeighingOperation(ctx, dbgen.GetWeighingOperationParams{BusinessID: business, OperationID: UUID(op.OperationID)})
	if found == nil {
		if !bytes.Equal(prior.RequestHash, hash[:]) || prior.DeviceID != UUID(scope.DeviceID) {
			return receipt, conflict()
		}
		err = json.Unmarshal(prior.Result, &receipt)
		return
	}
	if !errors.Is(found, pgx.ErrNoRows) {
		return receipt, found
	}
	receipt = Receipt{OperationID: op.OperationID, EntityID: op.EntityID, Revision: op.BaseRevision + 1}
	switch op.Kind {
	case "catalog.save":
		err = saveCatalog(ctx, q, scope, op)
	case "session.create":
		p := op.Payload
		if op.BaseRevision != 0 || !ValidID(p.SupplierID) || len(p.Notes) > 1000 || (p.ExpectedCount != nil && (*p.ExpectedCount < 1 || *p.ExpectedCount > MaxEntries)) {
			return receipt, invalid("Data sesi tidak valid.")
		}
		if _, err = activeCatalog(ctx, q, business, UUID(p.SupplierID), "SUPPLIER"); err != nil {
			return
		}
		expected := pgtype.Int4{}
		if p.ExpectedCount != nil {
			expected = pgtype.Int4{Int32: *p.ExpectedCount, Valid: true}
		}
		err = q.CreateWeighingSession(ctx, dbgen.CreateWeighingSessionParams{BusinessID: business, ID: UUID(op.EntityID), SupplierID: UUID(p.SupplierID), UserID: UUID(scope.UserID), DeviceID: UUID(scope.DeviceID), ExpectedCount: expected, Notes: p.Notes, StartedAt: timestamp(op.OccurredAt)})
		receipt.State = "DRAFT"
	default:
		receipt.State, err = mutateSession(ctx, q, scope, op)
	}
	if err != nil {
		return receipt, mapConstraint(err)
	}
	result, _ := json.Marshal(receipt)
	if err = q.RecordWeighingOperation(ctx, dbgen.RecordWeighingOperationParams{BusinessID: business, OperationID: UUID(op.OperationID), DeviceID: UUID(scope.DeviceID), RequestHash: hash[:], Result: result}); err != nil {
		return
	}
	if deadline != nil {
		var live bool
		if err = tx.QueryRow(ctx, `SELECT $1::timestamptz>clock_timestamp()`, *deadline).Scan(&live); err != nil {
			return receipt, err
		}
		if !live {
			return receipt, &Fault{"UNAUTHORIZED", "Akses perangkat berakhir. Data lokal tetap disimpan."}
		}
	}
	err = tx.Commit(ctx)
	return
}
func mapConstraint(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == "23505" || pgErr.Code == "23503" || pgErr.Code == "23514") {
		return conflict()
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return &Fault{"DEPENDENCY", "Data sebelumnya belum tersedia. Perlu diperiksa."}
	}
	return err
}
func activeCatalog(ctx context.Context, q *dbgen.Queries, business, id pgtype.UUID, kind string) (dbgen.WeighingCatalog, error) {
	c, err := q.GetWeighingCatalog(ctx, dbgen.GetWeighingCatalogParams{BusinessID: business, ID: id})
	if err != nil {
		return c, mapConstraint(err)
	}
	if c.Kind != kind || !c.Active {
		return c, invalid("Pilihan tidak aktif atau jenisnya tidak sesuai.")
	}
	return c, nil
}
func saveCatalog(ctx context.Context, q *dbgen.Queries, scope Scope, op Operation) error {
	p := op.Payload
	if err := validateCatalog(p); err != nil {
		return err
	}
	business := UUID(scope.BusinessID)
	prior, err := q.GetWeighingCatalog(ctx, dbgen.GetWeighingCatalogParams{BusinessID: business, ID: UUID(op.EntityID)})
	if err == nil {
		if prior.Revision != op.BaseRevision || prior.Kind != p.Kind || prior.ParentID != optionalID(p.ParentID) {
			return conflict()
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	} else if op.BaseRevision != 0 {
		return conflict()
	}
	if p.Kind == "GRADE" {
		if _, err = activeCatalog(ctx, q, business, optionalID(p.ParentID), "COMMODITY"); err != nil {
			return err
		}
	}
	return q.SaveWeighingCatalog(ctx, dbgen.SaveWeighingCatalogParams{BusinessID: business, ID: UUID(op.EntityID), Kind: p.Kind, ParentID: optionalID(p.ParentID), Name: strings.TrimSpace(p.Name), Code: p.Code, Phone: p.Phone, Address: p.Address, Note: p.Note, Active: p.Active, SortOrder: p.SortOrder, TareWeightGrams: p.TareWeightGrams, Revision: op.BaseRevision + 1, CreatedAt: timestamp(op.OccurredAt)})
}
func mutateSession(ctx context.Context, q *dbgen.Queries, scope Scope, op Operation) (string, error) {
	business := UUID(scope.BusinessID)
	sessionID := UUID(op.SessionID)
	p := op.Payload
	current, err := snapshot(ctx, q, business, sessionID)
	if err != nil {
		return "", mapConstraint(err)
	}
	if current.Session.Revision != op.BaseRevision {
		return "", conflict()
	}
	if current.Session.DeviceID != UUID(scope.DeviceID) {
		return "", &Fault{"FORBIDDEN", "Sesi ini dikerjakan perangkat lain."}
	}
	state, err := Transition(current.Session.State, op.Kind, current.Totals.Count)
	if err != nil {
		return "", err
	}
	if op.Kind == "entry.add" || op.Kind == "entry.correct" {
		net, err := Net(p.GrossWeightGrams, p.TareWeightGrams)
		if err != nil {
			return "", err
		}
		if net != p.NetWeightGrams {
			return "", invalid("Berat bersih tidak sesuai.")
		}
		if !ValidID(p.CommodityID) || !ValidID(p.GradeID) || (p.PresetID != nil && !ValidID(*p.PresetID)) {
			return "", invalid("Pilihan timbang tidak valid.")
		}
		if _, err = activeCatalog(ctx, q, business, UUID(p.CommodityID), "COMMODITY"); err != nil {
			return "", err
		}
		grade, err := activeCatalog(ctx, q, business, UUID(p.GradeID), "GRADE")
		if err != nil {
			return "", err
		}
		if grade.ParentID != UUID(p.CommodityID) {
			return "", invalid("Kategori bukan milik komoditas ini.")
		}
		if p.PresetID != nil {
			if _, err = activeCatalog(ctx, q, business, optionalID(p.PresetID), "PRESET"); err != nil {
				return "", err
			}
		}
		weights := effective(current.Entries, current.Corrections)
		if op.Kind == "entry.add" {
			if len(current.Entries) >= MaxEntries || p.SequenceNumber != int32(len(current.Entries)+1) {
				return "", conflict()
			}
			weights[UUID(op.EntityID)] = Weight{p.GrossWeightGrams, p.TareWeightGrams, net, false}
			if _, err = sumMap(weights); err != nil {
				return "", err
			}
			err = q.CreateWeighingEntry(ctx, dbgen.CreateWeighingEntryParams{BusinessID: business, ID: UUID(op.EntityID), SessionID: sessionID, SequenceNumber: p.SequenceNumber, CommodityID: UUID(p.CommodityID), GradeID: UUID(p.GradeID), PresetID: optionalID(p.PresetID), GrossWeightGrams: p.GrossWeightGrams, TareWeightGrams: p.TareWeightGrams, NetWeightGrams: net, UserID: UUID(scope.UserID), DeviceID: UUID(scope.DeviceID), CapturedAt: timestamp(op.OccurredAt), Revision: op.BaseRevision + 1})
		} else {
			if !ValidID(p.EntryID) || strings.TrimSpace(p.Reason) == "" || len(p.Reason) > 500 || (p.Status != "ACTIVE" && p.Status != "CANCELED") {
				return "", invalid("Koreksi memerlukan entri, status, dan alasan.")
			}
			if _, ok := weights[UUID(p.EntryID)]; !ok {
				return "", conflict()
			}
			weights[UUID(p.EntryID)] = Weight{p.GrossWeightGrams, p.TareWeightGrams, net, p.Status == "CANCELED"}
			if _, err = sumMap(weights); err != nil {
				return "", err
			}
			err = q.CreateWeighingCorrection(ctx, dbgen.CreateWeighingCorrectionParams{BusinessID: business, ID: UUID(op.EntityID), SessionID: sessionID, EntryID: UUID(p.EntryID), CommodityID: UUID(p.CommodityID), GradeID: UUID(p.GradeID), PresetID: optionalID(p.PresetID), GrossWeightGrams: p.GrossWeightGrams, TareWeightGrams: p.TareWeightGrams, NetWeightGrams: net, Status: p.Status, Reason: strings.TrimSpace(p.Reason), UserID: UUID(scope.UserID), DeviceID: UUID(scope.DeviceID), CapturedAt: timestamp(op.OccurredAt), Revision: op.BaseRevision + 1})
		}
		if err != nil {
			return "", err
		}
	} else if op.EntityID != op.SessionID {
		return "", invalid("Identitas sesi tidak sesuai.")
	}
	finalized := current.Session.FinalizedAt
	if state == "FINALIZED" && !finalized.Valid {
		finalized = timestamp(op.OccurredAt)
	}
	err = q.AdvanceWeighingSession(ctx, dbgen.AdvanceWeighingSessionParams{BusinessID: business, ID: sessionID, State: state, Revision: op.BaseRevision + 1, FinalizedAt: finalized})
	return state, err
}
