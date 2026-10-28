package platformadmin

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type PreflightCheck struct {
	Code   string `json:"code"`
	Status string `json:"status"`
}
type PreflightReport struct {
	ProposalID       string           `json:"proposal_id"`
	BusinessID       string           `json:"business_id"`
	PrincipalID      string           `json:"principal_id"`
	GrantID          string           `json:"grant_id"`
	Status           string           `json:"status"`
	ExecutionEnabled bool             `json:"execution_enabled"`
	ObservedAt       time.Time        `json:"observed_at"`
	AccessExpiresAt  time.Time        `json:"access_expires_at"`
	Checks           []PreflightCheck `json:"checks"`
}

// Evidence is deliberately limited to platform identity/approval/lifecycle data.
// No tenant module balance, transaction, device or outbox is queried here.
type preflightEvidence struct {
	proposal                                             ProposalRequest
	proposer, proposerGrant, proposerScope, proposalKind string
	proposalHash                                         []byte
	decision                                             *DecisionRequest
	approver, approverGrant, approverScope               string
	decisionHash                                         []byte
	revision                                             *int64
	status                                               *string
	lifecycleCount                                       int64
	conflict                                             bool
	grants                                               map[string]preflightGrant
}
type preflightGrant struct {
	principal, scope string
	expires          time.Time
	revoked          *time.Time
}

func evaluatePreflight(e preflightEvidence, a approvalAccess, observed time.Time) []PreflightCheck {
	checks := []PreflightCheck{}
	add := func(code, status string) { checks = append(checks, PreflightCheck{code, status}) }
	result := func(ok bool) string {
		if ok {
			return "PASS"
		}
		return "BLOCKED"
	}
	approved := e.decision != nil && e.decision.Decision == "APPROVE"
	add("APPROVED_DECISION", result(approved))
	if e.revision == nil || e.status == nil {
		add("CURRENT_REVISION", "UNKNOWN")
	} else {
		add("CURRENT_REVISION", result(*e.revision == e.proposal.ExpectedRevision))
	}
	// M5 knows only the real baseline contract; future lifecycle formats need review.
	if e.status == nil || e.revision == nil || *e.status != "UNSET" || *e.revision != 1 || e.lifecycleCount != 1 {
		add("LIFECYCLE_BASELINE", "UNKNOWN")
	} else {
		add("LIFECYCLE_BASELINE", "PASS")
	}
	if e.decision == nil {
		add("INDEPENDENT_IDENTITIES", "UNKNOWN")
	} else {
		add("INDEPENDENT_IDENTITIES", result(canonicalID(e.proposer) && canonicalID(e.approver) && e.proposer != e.approver))
	}
	grantStatus := func(id, principal, scope string) string {
		g, ok := e.grants[id]
		if !ok {
			return "UNKNOWN"
		}
		return result(g.principal == principal && g.scope == scope && g.revoked == nil && g.expires.After(observed))
	}
	add("PROPOSER_AUTHORITY", grantStatus(e.proposerGrant, e.proposer, ProposeScope))
	add("APPROVER_AUTHORITY", grantStatus(e.approverGrant, e.approver, DecideScope))
	add("PROPOSAL_DEADLINE", result(e.proposal.ExpiresAt.After(observed)))
	proposal := e.proposal
	proposal.ExpiresAt = proposal.ExpiresAt.UTC()
	hash, err := approvalHash(proposal)
	integrity := err == nil && proposal.validate() == nil && e.proposalKind == "PROPOSE" && e.proposerScope == ProposeScope && bytes.Equal(hash, e.proposalHash)
	if e.decision != nil {
		dh, de := approvalHash(struct {
			ProposalID string `json:"proposal_id"`
			DecisionRequest
		}{proposal.OperationID, *e.decision})
		integrity = integrity && de == nil && e.decision.validate() == nil && e.approverScope == DecideScope && e.decision.BusinessID == proposal.BusinessID && e.decision.ProposalDigest == hex.EncodeToString(e.proposalHash) && bytes.Equal(dh, e.decisionHash)
	}
	add("EVIDENCE_INTEGRITY", result(integrity))
	if a.scope != DecideScope {
		add("CONFLICTING_PROPOSALS", "UNKNOWN")
	} else {
		add("CONFLICTING_PROPOSALS", result(!e.conflict))
	}
	// No policy or cross-module assurance may be inferred from an APPROVE receipt.
	add("ENFORCEMENT_POLICY", "UNKNOWN")
	add("OFFLINE_RECOVERY_READINESS", "UNKNOWN")
	add("ROLLOUT_ROLLBACK_READINESS", "UNKNOWN")
	if proposal.Target == Closed {
		add("CLOSURE_OBLIGATIONS", "UNKNOWN")
	}
	add("EXECUTION_GATE", "BLOCKED")
	return checks
}

// Preflight is an observed-at read, never an execution permit or reservation.
// Repeatable-read protects the evidence snapshot; source-grant share locks make
// concurrent revocation serialize or fail closed, without locking module data.
func (s Store) Preflight(ctx context.Context, token, id string) (PreflightReport, error) {
	var empty PreflightReport
	if !canonicalID(id) {
		return empty, ErrRequest
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(ctx)
	a, err := approvalAuthorize(ctx, tx, token, "")
	if err != nil {
		return empty, err
	}
	var e preflightEvidence
	var decisionID, decisionBusiness, decisionKind, decisionReason, approver, approverGrant, approverScope *string
	var decisionDigest []byte
	err = tx.QueryRow(ctx, `SELECT p.id::text,p.business_id::text,p.target_status,p.expected_revision,p.reason,p.expires_at,
 o.principal_id::text,o.grant_id::text,o.scope,o.kind,o.request_hash,
 d.operation_id::text,d.business_id::text,decision_op.kind,d.reason,decision_op.principal_id::text,decision_op.grant_id::text,decision_op.scope,d.proposal_digest,decision_op.request_hash,
 l.revision,l.status,(SELECT count(*) FROM tenant_lifecycle_events WHERE business_id=p.business_id),
 EXISTS(SELECT 1 FROM platform_lifecycle_proposals other
 JOIN platform_approval_operations oo ON oo.operation_id=other.id
 JOIN platform_approval_grants og ON og.id=oo.grant_id
 LEFT JOIN platform_lifecycle_decisions od ON od.proposal_id=other.id
 LEFT JOIN platform_approval_operations odo ON odo.operation_id=od.operation_id
 LEFT JOIN platform_approval_grants odg ON odg.id=odo.grant_id
 WHERE $2=$3 AND other.business_id=p.business_id AND other.id<>p.id AND other.expected_revision=p.expected_revision
 AND other.expires_at>statement_timestamp() AND og.expires_at>statement_timestamp() AND og.revoked_at IS NULL
 AND (od.operation_id IS NULL OR (odo.kind='APPROVE' AND odg.expires_at>statement_timestamp() AND odg.revoked_at IS NULL)))
 FROM platform_lifecycle_proposals p JOIN platform_approval_operations o ON o.operation_id=p.id AND o.business_id=p.business_id
 JOIN platform_approval_principals author ON author.id=o.principal_id
 LEFT JOIN platform_lifecycle_decisions d ON d.proposal_id=p.id AND d.business_id=p.business_id
 LEFT JOIN platform_approval_operations decision_op ON decision_op.operation_id=d.operation_id AND decision_op.business_id=p.business_id
 LEFT JOIN LATERAL (SELECT revision,status FROM tenant_lifecycle_events WHERE business_id=p.business_id ORDER BY revision DESC LIMIT 1) l ON true
 WHERE p.id=$1 AND ($2=$3 OR o.principal_id=$4::uuid)`, id, a.scope, DecideScope, a.principal).Scan(
		&e.proposal.OperationID, &e.proposal.BusinessID, &e.proposal.Target, &e.proposal.ExpectedRevision, &e.proposal.Reason, &e.proposal.ExpiresAt,
		&e.proposer, &e.proposerGrant, &e.proposerScope, &e.proposalKind, &e.proposalHash,
		&decisionID, &decisionBusiness, &decisionKind, &decisionReason, &approver, &approverGrant, &approverScope, &decisionDigest, &e.decisionHash,
		&e.revision, &e.status, &e.lifecycleCount, &e.conflict)
	if errors.Is(err, pgx.ErrNoRows) {
		if err = approvalCheckExpiry(ctx, tx, a); err != nil {
			return empty, err
		}
		return empty, ErrNotFound
	}
	if err != nil {
		return empty, err
	}
	grantIDs := []string{e.proposerGrant}
	if decisionID != nil {
		if decisionBusiness == nil || decisionKind == nil || decisionReason == nil || approver == nil || approverGrant == nil || approverScope == nil {
			return empty, errors.New("incomplete approval evidence")
		}
		e.decision = &DecisionRequest{*decisionID, *decisionBusiness, *decisionKind, hex.EncodeToString(decisionDigest), *decisionReason}
		e.approver, e.approverGrant, e.approverScope = *approver, *approverGrant, *approverScope
		grantIDs = append(grantIDs, e.approverGrant)
	}
	rows, err := tx.Query(ctx, `SELECT g.id::text,g.principal_id::text,g.scope,g.expires_at,g.revoked_at
 FROM platform_approval_grants g JOIN platform_approval_principals p ON p.id=g.principal_id
 WHERE g.id=ANY($1::uuid[]) ORDER BY g.id FOR SHARE OF g`, grantIDs)
	if err != nil {
		return empty, err
	}
	defer rows.Close()
	e.grants = map[string]preflightGrant{}
	for rows.Next() {
		var gid string
		var g preflightGrant
		if err = rows.Scan(&gid, &g.principal, &g.scope, &g.expires, &g.revoked); err != nil {
			return empty, err
		}
		e.grants[gid] = g
	}
	if err = rows.Err(); err != nil {
		return empty, err
	}
	rows.Close()
	// Existing immutable security audit vocabulary, distinguishable fixed purpose.
	if _, err = tx.Exec(ctx, `INSERT INTO platform_approval_audit(action,principal_id,grant_id,business_id,reference)
 VALUES('proposal.read',$1,$2,$3,'lifecycle.preflight; observation only; execution disabled')`, a.principal, a.grant, e.proposal.BusinessID); err != nil {
		return empty, err
	}
	var observed time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&observed); err != nil {
		return empty, err
	}
	if !a.expiry.After(observed) {
		return empty, ErrAccess
	}
	out := PreflightReport{ProposalID: id, BusinessID: e.proposal.BusinessID, PrincipalID: a.principal, GrantID: a.grant, Status: "BLOCKED", ObservedAt: observed.UTC(), AccessExpiresAt: a.expiry, Checks: evaluatePreflight(e, a, observed)}
	if err = tx.Commit(ctx); err != nil {
		return empty, err
	}
	return out, nil
}
