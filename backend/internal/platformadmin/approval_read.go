package platformadmin

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type ApprovalQuery struct {
	BusinessID, Cursor, ID string
	Limit                  int
}
type approvalCursor struct {
	Version   int    `json:"version"`
	Principal string `json:"principal"`
	Scope     string `json:"scope"`
	Business  string `json:"business"`
	After     string `json:"after"`
}

func approvalNext(a approvalAccess, business, after string) string {
	b, _ := json.Marshal(approvalCursor{1, a.principal, a.scope, business, after})
	return base64.RawURLEncoding.EncodeToString(b)
}
func (q ApprovalQuery) validate() error {
	if q.Limit < 1 || q.Limit > 100 || len(q.Cursor) > 512 || (q.BusinessID != "" && !canonicalID(q.BusinessID)) || (q.ID != "" && (!canonicalID(q.ID) || q.Cursor != "")) {
		return ErrRequest
	}
	return nil
}
func approvalAfter(a approvalAccess, q ApprovalQuery) (string, error) {
	if q.Cursor == "" {
		return "", nil
	}
	b, e := base64.RawURLEncoding.DecodeString(q.Cursor)
	if e != nil {
		return "", ErrRequest
	}
	var c approvalCursor
	if json.Unmarshal(b, &c) != nil || !canonicalID(c.After) || q.Cursor != approvalNext(a, q.BusinessID, c.After) {
		return "", ErrRequest
	}
	return c.After, nil
}

func finishApprovalRead(ctx context.Context, tx pgx.Tx, a approvalAccess, business *string) error {
	if e := approvalCheckExpiry(ctx, tx, a); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO platform_approval_audit(action,principal_id,grant_id,business_id,reference) VALUES('proposal.read',$1,$2,$3,'authenticated approval evidence read')`, a.principal, a.grant, business); e != nil {
		return e
	}
	if e := approvalCheckExpiry(ctx, tx, a); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// Approvals uses one statement snapshot. A proposer sees only their own work;
// a separately provisioned approver may inspect proposals across businesses.
func (s Store) Approvals(ctx context.Context, token string, q ApprovalQuery) (ApprovalPage, error) {
	var empty ApprovalPage
	if e := q.validate(); e != nil {
		return empty, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := approvalAuthorize(ctx, tx, token, "")
	if e != nil {
		return empty, e
	}
	after, e := approvalAfter(a, q)
	if e != nil {
		return empty, e
	}
	out := ApprovalPage{GrantID: a.grant, PrincipalID: a.principal, Scope: a.scope, AccessExpiresAt: a.expiry, Proposals: []ApprovalProposal{}}
	rows, e := tx.Query(ctx, `SELECT p.id::text,p.business_id::text,b.name,o.principal_id::text,author.display_name,
 p.target_status,p.expected_revision,p.reason,p.expires_at,o.recorded_at,o.request_hash,
 g.revoked_at,g.expires_at,l.revision,
 d.operation_id::text,decision_op.principal_id::text,reviewer.display_name,decision_op.kind,d.reason,decision_op.recorded_at,
 dg.revoked_at,dg.expires_at,statement_timestamp()
 FROM platform_lifecycle_proposals p JOIN businesses b ON b.id=p.business_id
 JOIN platform_approval_operations o ON o.operation_id=p.id
 JOIN platform_approval_principals author ON author.id=o.principal_id
 JOIN platform_approval_grants g ON g.id=o.grant_id
 LEFT JOIN LATERAL (SELECT revision FROM tenant_lifecycle_events WHERE business_id=p.business_id ORDER BY revision DESC LIMIT 1) l ON true
 LEFT JOIN platform_lifecycle_decisions d ON d.proposal_id=p.id
 LEFT JOIN platform_approval_operations decision_op ON decision_op.operation_id=d.operation_id
 LEFT JOIN platform_approval_principals reviewer ON reviewer.id=decision_op.principal_id
 LEFT JOIN platform_approval_grants dg ON dg.id=decision_op.grant_id
 WHERE ($1=$2 OR o.principal_id=$3::uuid) AND ($4='' OR p.business_id=NULLIF($4,'')::uuid)
 AND ($5='' OR p.id>NULLIF($5,'')::uuid) AND ($6='' OR p.id=NULLIF($6,'')::uuid)
 ORDER BY p.id LIMIT $7`, a.scope, DecideScope, a.principal, q.BusinessID, after, q.ID, q.Limit+1)
	if e != nil {
		return empty, e
	}
	defer rows.Close()
	for rows.Next() {
		var p ApprovalProposal
		var digest []byte
		var revoked, decisionRevoked *time.Time
		var expiry time.Time
		var revision int64
		var did, actor, name, kind, reason *string
		var decidedAt, decisionExpiry *time.Time
		if e = rows.Scan(&p.ID, &p.BusinessID, &p.BusinessName, &p.ProposerID, &p.ProposerName, &p.Target, &p.ExpectedRevision, &p.Reason, &p.ExpiresAt, &p.RecordedAt, &digest, &revoked, &expiry, &revision, &did, &actor, &name, &kind, &reason, &decidedAt, &decisionRevoked, &decisionExpiry, &out.ObservedAt); e != nil {
			return empty, e
		}
		p.Digest = hex.EncodeToString(digest)
		p.State = "PENDING"
		if did != nil {
			if actor == nil || name == nil || kind == nil || reason == nil || decidedAt == nil || decisionExpiry == nil {
				return empty, errors.New("incomplete decision evidence")
			}
			p.Decision = &ApprovalDecision{*did, *actor, *name, *kind, *reason, *decidedAt}
			if *kind == "APPROVE" {
				p.State = "APPROVED"
			} else {
				p.State = "REJECTED"
			}
		}
		if revision != p.ExpectedRevision {
			p.State = "STALE"
		}
		if !p.ExpiresAt.After(out.ObservedAt) || !expiry.After(out.ObservedAt) || (decisionExpiry != nil && !decisionExpiry.After(out.ObservedAt)) {
			p.State = "EXPIRED"
		}
		if revoked != nil || decisionRevoked != nil {
			p.State = "REVOKED"
		}
		p.CanDecide = a.scope == DecideScope && a.principal != p.ProposerID && p.State == "PENDING"
		out.Proposals = append(out.Proposals, p)
	}
	if e = rows.Err(); e != nil {
		return empty, e
	}
	rows.Close()
	if q.ID != "" && len(out.Proposals) == 0 {
		if e = approvalCheckExpiry(ctx, tx, a); e != nil {
			return empty, e
		}
		return empty, ErrNotFound
	}
	if len(out.Proposals) > q.Limit {
		out.Proposals = out.Proposals[:q.Limit]
		out.NextCursor = approvalNext(a, q.BusinessID, out.Proposals[q.Limit-1].ID)
	}
	if out.ObservedAt.IsZero() {
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&out.ObservedAt); e != nil {
			return empty, e
		}
	}
	var business *string
	if q.BusinessID != "" {
		business = &q.BusinessID
	} else if q.ID != "" {
		business = &out.Proposals[0].BusinessID
	}
	if e = finishApprovalRead(ctx, tx, a, business); e != nil {
		return empty, e
	}
	return out, nil
}

type ApprovalReceiptPage struct {
	Receipt         ApprovalReceipt `json:"receipt"`
	ObservedAt      time.Time       `json:"observed_at"`
	AccessExpiresAt time.Time       `json:"access_expires_at"`
}

func (s Store) ReadApprovalReceipt(ctx context.Context, token, id string) (ApprovalReceiptPage, error) {
	var empty ApprovalReceiptPage
	if !canonicalID(id) {
		return empty, ErrRequest
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := approvalAuthorize(ctx, tx, token, "")
	if e != nil {
		return empty, e
	}
	var out ApprovalReceiptPage
	var digest []byte
	out.AccessExpiresAt = a.expiry
	e = tx.QueryRow(ctx, `SELECT o.operation_id::text,COALESCE(d.proposal_id,o.operation_id)::text,o.business_id::text,o.principal_id::text,o.grant_id::text,o.kind,o.request_hash,o.recorded_at,statement_timestamp()
 FROM platform_approval_operations o LEFT JOIN platform_lifecycle_decisions d ON d.operation_id=o.operation_id
 WHERE o.operation_id=$1 AND o.principal_id=$2 AND o.scope=$3`, id, a.principal, a.scope).Scan(&out.Receipt.OperationID, &out.Receipt.ProposalID, &out.Receipt.BusinessID, &out.Receipt.PrincipalID, &out.Receipt.GrantID, &out.Receipt.Kind, &digest, &out.Receipt.RecordedAt, &out.ObservedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		if e = approvalCheckExpiry(ctx, tx, a); e != nil {
			return empty, e
		}
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	out.Receipt.RequestDigest = hex.EncodeToString(digest)
	out.Receipt.RecordedAt = out.Receipt.RecordedAt.UTC()
	if e = finishApprovalRead(ctx, tx, a, &out.Receipt.BusinessID); e != nil {
		return empty, e
	}
	return out, nil
}
