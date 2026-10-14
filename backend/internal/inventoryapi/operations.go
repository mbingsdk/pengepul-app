package inventoryapi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/inventory"
)

const Sort = "inventory.sort"
const Shrinkage = "inventory.shrinkage"

type Operation struct {
	BusinessID  string `json:"business_id"`
	DeviceID    string `json:"device_id"`
	OperationID string `json:"operation_id"`
	SourceID    string `json:"source_id"`
	inventory.Transformation
}
type Receipt struct {
	Operation  Operation `json:"operation"`
	ActorID    string    `json:"actor_id"`
	AcceptedAt time.Time `json:"accepted_at"`
}

func capability(kind string) string {
	if kind == "SORT" {
		return Sort
	}
	if kind == "SHRINKAGE" {
		return Shrinkage
	}
	return ""
}
func (o *Operation) normalize() error {
	for _, id := range []*string{&o.BusinessID, &o.DeviceID, &o.OperationID, &o.SourceID, &o.CommodityID, &o.SourceGradeID} {
		n, e := normalizeID(*id)
		if e != nil {
			return e
		}
		*id = n
	}
	o.Outputs = slices.Clone(o.Outputs)
	if o.Outputs == nil {
		o.Outputs = []inventory.Output{}
	}
	for i := range o.Outputs {
		n, e := normalizeID(o.Outputs[i].GradeID)
		if e != nil {
			return e
		}
		o.Outputs[i].GradeID = n
	}
	slices.SortFunc(o.Outputs, func(a, b inventory.Output) int {
		if a.GradeID < b.GradeID {
			return -1
		}
		if a.GradeID > b.GradeID {
			return 1
		}
		return 0
	})
	return o.Transformation.Validate()
}
func operationReceipt(ctx context.Context, tx pgx.Tx, a Access, id string) (Receipt, error) {
	var out Receipt
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT result FROM inventory_operations WHERE business_id=$1 AND operation_id=$2`, a.BusinessID, id).Scan(&raw)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return Receipt{}, e
	}
	if !slices.Contains(a.Capabilities, Read) && !(out.Operation.DeviceID == a.DeviceID && slices.Contains(a.Capabilities, capability(out.Operation.Kind))) {
		return Receipt{}, fault("FORBIDDEN")
	}
	return out, nil
}
func (s Service) Receipt(ctx context.Context, token, id string) (Receipt, error) {
	var out Receipt
	id, e := normalizeID(id)
	if e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	a, e := authorize(ctx, tx, token, "")
	if e != nil {
		return out, e
	}
	out, e = operationReceipt(ctx, tx, a, id)
	if e != nil {
		return Receipt{}, e
	}
	return out, commitAuthorized(ctx, tx, a)
}
func (s Service) Apply(ctx context.Context, token string, op Operation) (Receipt, error) {
	var out Receipt
	if e := op.normalize(); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	a, e := authorize(ctx, tx, token, capability(op.Kind))
	if e != nil {
		return out, e
	}
	if op.BusinessID != a.BusinessID || op.DeviceID != a.DeviceID {
		return out, fault("FORBIDDEN")
	}
	previous, e := operationReceipt(ctx, tx, a, op.OperationID)
	if e == nil {
		raw, _ := json.Marshal(op)
		var matches bool
		e = tx.QueryRow(ctx, `SELECT result->'operation'=$3::jsonb FROM inventory_operations WHERE business_id=$1 AND operation_id=$2`, a.BusinessID, op.OperationID, raw).Scan(&matches)
		if e != nil {
			return out, e
		}
		if !matches {
			return out, fault("OPERATION_REUSED")
		}
		return previous, commitAuthorized(ctx, tx, a)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var active, used bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_cutovers WHERE business_id=$1),EXISTS(SELECT 1 FROM inventory_sources WHERE business_id=$1 AND source_id=$2)`, a.BusinessID, op.SourceID).Scan(&active, &used)
	if e != nil {
		return out, e
	}
	if !active {
		return out, fault("INVENTORY_INACTIVE")
	}
	if used {
		return out, fault("SOURCE_ALREADY_RECORDED")
	}
	if e = validateFilters(ctx, tx, a.BusinessID, query{Commodity: op.CommodityID, Grade: op.SourceGradeID}); e != nil {
		return out, e
	}
	for _, o := range op.Outputs {
		if e = validateFilters(ctx, tx, a.BusinessID, query{Commodity: op.CommodityID, Grade: o.GradeID}); e != nil {
			return out, e
		}
	}
	outputs, _ := json.Marshal(op.Outputs)
	// SQL independently authorizes, validates gross availability and mass balance,
	// generates the receipt, and posts source/movements/audit in this statement.
	var raw []byte
	e = tx.QueryRow(ctx, `INSERT INTO inventory_operations(business_id,operation_id,source_id,device_id,actor_id,kind,commodity_id,source_grade_id,input_grams,shrinkage_grams,outputs,reason)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING result`, a.BusinessID, op.OperationID, op.SourceID, a.DeviceID, a.UserID, op.Kind, op.CommodityID, op.SourceGradeID, op.Input, op.Loss, outputs, op.Reason).Scan(&raw)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return Receipt{}, e
	}
	return out, commitAuthorized(ctx, tx, a)
}
