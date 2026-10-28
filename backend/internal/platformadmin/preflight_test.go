package platformadmin

import (
	"encoding/hex"
	"testing"
	"time"
)

func preflightCheck(t *testing.T, checks []PreflightCheck, code, want string) {
	t.Helper()
	for _, c := range checks {
		if c.Code == code {
			if c.Status != want {
				t.Fatalf("%s: %s, want %s", code, c.Status, want)
			}
			return
		}
	}
	t.Fatal("missing check", code)
}
func TestPreflightConservativeEvidence(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	for _, tc := range []struct {
		name, code, want string
		change           func(*preflightEvidence)
	}{
		{"valid evidence cannot enable execution", "EXECUTION_GATE", "BLOCKED", func(*preflightEvidence) {}},
		{"missing decision", "APPROVED_DECISION", "BLOCKED", func(e *preflightEvidence) { e.decision = nil }},
		{"rejected", "APPROVED_DECISION", "BLOCKED", func(e *preflightEvidence) { e.decision.Decision = "REJECT" }},
		{"stale revision", "CURRENT_REVISION", "BLOCKED", func(e *preflightEvidence) { v := int64(2); e.revision = &v }},
		{"missing lifecycle", "LIFECYCLE_BASELINE", "UNKNOWN", func(e *preflightEvidence) { e.revision = nil }},
		{"unknown lifecycle", "LIFECYCLE_BASELINE", "UNKNOWN", func(e *preflightEvidence) { v := "FUTURE"; e.status = &v }},
		{"self", "INDEPENDENT_IDENTITIES", "BLOCKED", func(e *preflightEvidence) { e.approver = e.proposer }},
		{"wrong grant scope", "APPROVER_AUTHORITY", "BLOCKED", func(e *preflightEvidence) {
			g := e.grants[e.approverGrant]
			g.scope = ProposeScope
			e.grants[e.approverGrant] = g
		}},
		{"missing grant", "PROPOSER_AUTHORITY", "UNKNOWN", func(e *preflightEvidence) { delete(e.grants, e.proposerGrant) }},
		{"expired grant", "APPROVER_AUTHORITY", "BLOCKED", func(e *preflightEvidence) {
			g := e.grants[e.approverGrant]
			g.expires = now
			e.grants[e.approverGrant] = g
		}},
		{"deadline", "PROPOSAL_DEADLINE", "BLOCKED", func(e *preflightEvidence) { e.proposal.ExpiresAt = now }},
		{"changed payload", "EVIDENCE_INTEGRITY", "BLOCKED", func(e *preflightEvidence) { e.proposal.Reason = "changed" }},
		{"conflict", "CONFLICTING_PROPOSALS", "BLOCKED", func(e *preflightEvidence) { e.conflict = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ProposalRequest{newID(), newID(), Active, 1, "Verified", now.Add(time.Hour)}
			ph, _ := approvalHash(p)
			d := DecisionRequest{newID(), p.BusinessID, "APPROVE", hex.EncodeToString(ph), "Independent"}
			dh, _ := approvalHash(struct {
				ProposalID string `json:"proposal_id"`
				DecisionRequest
			}{p.OperationID, d})
			revision := int64(1)
			status := "UNSET"
			author, reviewer, g1, g2 := newID(), newID(), newID(), newID()
			e := preflightEvidence{proposal: p, proposer: author, proposerGrant: g1, proposerScope: ProposeScope, proposalKind: "PROPOSE", proposalHash: ph, decision: &d, approver: reviewer, approverGrant: g2, approverScope: DecideScope, decisionHash: dh, revision: &revision, status: &status, lifecycleCount: 1, grants: map[string]preflightGrant{g1: {author, ProposeScope, now.Add(time.Hour), nil}, g2: {reviewer, DecideScope, now.Add(time.Hour), nil}}}
			before := evaluatePreflight(e, approvalAccess{scope: DecideScope}, now)
			for _, code := range []string{"APPROVED_DECISION", "CURRENT_REVISION", "INDEPENDENT_IDENTITIES", "EVIDENCE_INTEGRITY", "PROPOSER_AUTHORITY", "APPROVER_AUTHORITY"} {
				preflightCheck(t, before, code, "PASS")
			}
			tc.change(&e)
			checks := evaluatePreflight(e, approvalAccess{scope: DecideScope}, now)
			preflightCheck(t, checks, tc.code, tc.want)
			preflightCheck(t, checks, "ENFORCEMENT_POLICY", "UNKNOWN")
			preflightCheck(t, checks, "EXECUTION_GATE", "BLOCKED")
			e.proposal.Target = Closed
			limited := evaluatePreflight(e, approvalAccess{scope: ProposeScope}, now)
			preflightCheck(t, limited, "CONFLICTING_PROPOSALS", "UNKNOWN")
			preflightCheck(t, limited, "CLOSURE_OBLIGATIONS", "UNKNOWN")
		})
	}
}
