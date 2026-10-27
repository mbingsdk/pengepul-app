package platformadmin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

const ProposeScope = "platform.approvals.propose"
const DecideScope = "platform.approvals.decide"
const approvalPrefix = "lame_approval_"

var ErrApprovalConflict = errors.New("approval operation conflict")
var ErrApprovalState = errors.New("proposal not pending or authority unavailable")
var ErrSelfApproval = errors.New("independent approver required")
var ErrStaleProposal = errors.New("stale lifecycle revision")

func approvalToken(s string) bool {
	if len(s) != len(approvalPrefix)+64 || !strings.HasPrefix(s, approvalPrefix) {
		return false
	}
	_, e := hex.DecodeString(s[len(approvalPrefix):])
	return e == nil
}
func canonicalID(s string) bool { return validID(s) && s == strings.ToLower(s) }
func approvalReason(s string) bool {
	return utf8.ValidString(s) && reference(s, 500) && s == strings.TrimSpace(s)
}

type ProposalRequest struct {
	OperationID      string          `json:"operation_id"`
	BusinessID       string          `json:"business_id"`
	Target           LifecycleStatus `json:"target_status"`
	ExpectedRevision int64           `json:"expected_revision"`
	Reason           string          `json:"reason"`
	ExpiresAt        time.Time       `json:"expires_at"`
}

func (r ProposalRequest) validate() error {
	if !canonicalID(r.OperationID) || !canonicalID(r.BusinessID) || r.ExpectedRevision < 1 || !approvalReason(r.Reason) || r.Target == Unset || !r.Target.valid() || r.ExpiresAt.IsZero() || r.ExpiresAt.Nanosecond()%1000 != 0 {
		return ErrRequest
	}
	return nil
}

type DecisionRequest struct {
	OperationID    string `json:"operation_id"`
	BusinessID     string `json:"business_id"`
	Decision       string `json:"decision"`
	ProposalDigest string `json:"proposal_digest"`
	Reason         string `json:"reason"`
}

func (r DecisionRequest) validate() error {
	digest, e := hex.DecodeString(r.ProposalDigest)
	if !canonicalID(r.OperationID) || !canonicalID(r.BusinessID) || (r.Decision != "APPROVE" && r.Decision != "REJECT") || !approvalReason(r.Reason) || e != nil || len(digest) != 32 || r.ProposalDigest != strings.ToLower(r.ProposalDigest) {
		return ErrRequest
	}
	return nil
}
func approvalHash(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, ErrRequest
	}
	h := sha256.Sum256(b)
	return h[:], nil
}

type ApprovalReceipt struct {
	OperationID      string    `json:"operation_id"`
	ProposalID       string    `json:"proposal_id"`
	BusinessID       string    `json:"business_id"`
	PrincipalID      string    `json:"principal_id"`
	GrantID          string    `json:"grant_id"`
	Kind             string    `json:"kind"`
	RequestDigest    string    `json:"request_digest"`
	RecordedAt       time.Time `json:"recorded_at"`
	ExecutionEnabled bool      `json:"execution_enabled"`
}
type ApprovalDecision struct {
	OperationID   string    `json:"operation_id"`
	PrincipalID   string    `json:"principal_id"`
	PrincipalName string    `json:"principal_name"`
	Kind          string    `json:"kind"`
	Reason        string    `json:"reason"`
	RecordedAt    time.Time `json:"recorded_at"`
}
type ApprovalProposal struct {
	ID               string            `json:"id"`
	BusinessID       string            `json:"business_id"`
	BusinessName     string            `json:"business_name"`
	ProposerID       string            `json:"proposer_id"`
	ProposerName     string            `json:"proposer_name"`
	Target           LifecycleStatus   `json:"target_status"`
	ExpectedRevision int64             `json:"expected_revision"`
	Reason           string            `json:"reason"`
	ExpiresAt        time.Time         `json:"expires_at"`
	RecordedAt       time.Time         `json:"recorded_at"`
	Digest           string            `json:"digest"`
	State            string            `json:"state"`
	CanDecide        bool              `json:"can_decide"`
	Decision         *ApprovalDecision `json:"decision,omitempty"`
}
type ApprovalPage struct {
	GrantID          string             `json:"grant_id"`
	PrincipalID      string             `json:"principal_id"`
	Scope            string             `json:"scope"`
	Proposals        []ApprovalProposal `json:"proposals"`
	NextCursor       string             `json:"next_cursor,omitempty"`
	ObservedAt       time.Time          `json:"observed_at"`
	AccessExpiresAt  time.Time          `json:"access_expires_at"`
	ExecutionEnabled bool               `json:"execution_enabled"`
}
