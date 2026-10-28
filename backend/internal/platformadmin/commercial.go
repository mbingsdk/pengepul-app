package platformadmin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const PublicationProposeScope = "platform.plan_publication.propose"
const PublicationApproveScope = "platform.plan_publication.approve"
const SubscriptionAssignScope = "platform.subscriptions.assign"
const commercialPrefix = "lame_commercial_"
const CommercialPolicy = "M8_V1"

var ErrCommercialConflict = errors.New("commercial operation conflict")
var ErrCommercialState = errors.New("commercial evidence unavailable or no longer eligible")
var ErrCommercialPolicy = errors.New("commercial validation required")

func commercialToken(s string) bool {
	if len(s) != len(commercialPrefix)+64 || !strings.HasPrefix(s, commercialPrefix) {
		return false
	}
	_, e := hex.DecodeString(s[len(commercialPrefix):])
	return e == nil
}
func validCommercialScope(s string) bool {
	return s == PublicationProposeScope || s == PublicationApproveScope || s == SubscriptionAssignScope
}

type PublicationProposalRequest struct {
	OperationID        string    `json:"operation_id"`
	PlanID             string    `json:"plan_id"`
	Version            string    `json:"version"`
	SnapshotDigest     string    `json:"snapshot_digest"`
	Policy             string    `json:"policy"`
	ZeroPriceConfirmed bool      `json:"zero_price_confirmed"`
	ExpiresAt          time.Time `json:"expires_at"`
	Reason             string    `json:"reason"`
}
type PublicationApprovalRequest struct {
	OperationID        string `json:"operation_id"`
	SnapshotDigest     string `json:"snapshot_digest"`
	Policy             string `json:"policy"`
	ZeroPriceConfirmed bool   `json:"zero_price_confirmed"`
	Reason             string `json:"reason"`
}
type SubscriptionAssignRequest struct {
	OperationID    string `json:"operation_id"`
	PlanID         string `json:"plan_id"`
	Version        string `json:"version"`
	PublicationID  string `json:"publication_id"`
	SnapshotDigest string `json:"snapshot_digest"`
	Reason         string `json:"reason"`
}

func digestValid(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && s == strings.ToLower(s)
}
func commercialVersion(id, v, digest string) bool {
	n, e := planInteger(v)
	return canonicalID(id) && e == nil && n > 0 && digestValid(digest)
}
func (r PublicationProposalRequest) valid() bool {
	return canonicalID(r.OperationID) && commercialVersion(r.PlanID, r.Version, r.SnapshotDigest) && r.Policy == CommercialPolicy && approvalReason(r.Reason) && !r.ExpiresAt.IsZero() && r.ExpiresAt.Nanosecond()%1000 == 0
}
func (r PublicationApprovalRequest) valid() bool {
	return canonicalID(r.OperationID) && digestValid(r.SnapshotDigest) && r.Policy == CommercialPolicy && approvalReason(r.Reason)
}
func (r SubscriptionAssignRequest) valid() bool {
	return canonicalID(r.OperationID) && canonicalID(r.PublicationID) && commercialVersion(r.PlanID, r.Version, r.SnapshotDigest) && approvalReason(r.Reason)
}
func commercialHash(v any) []byte { b, _ := json.Marshal(v); h := sha256.Sum256(b); return h[:] }
func publishable(d PlanDraft, zero bool) bool {
	if d.PriceRupiah == nil || d.Period == nil {
		return false
	}
	n, e := planInteger(*d.PriceRupiah)
	if e != nil || (n == 0 && !zero) {
		return false
	}
	p := d.Period
	if (p.Unit == "DAYS" && (p.Count < 1 || p.Count > 3660)) || (p.Unit == "MONTHS" && (p.Count < 1 || p.Count > 120)) || (p.Unit != "DAYS" && p.Unit != "MONTHS") {
		return false
	}
	ent := d.Entitlements
	if ent.Users.Mode == "UNSPECIFIED" || ent.Devices.Mode == "UNSPECIFIED" || len(ent.Features) == 0 {
		return false
	}
	for _, u := range ent.Usage {
		if u.Limit.Mode == "UNSPECIFIED" {
			return false
		}
	}
	_, e = d.normalize()
	return e == nil
}

// Calendar months use UTC and clamp the original day once into the target month.
func subscriptionEnd(start time.Time, p PlanPeriod) (time.Time, error) {
	start = start.UTC()
	if p.Unit == "DAYS" && p.Count >= 1 && p.Count <= 3660 {
		return start.Add(time.Duration(p.Count) * 24 * time.Hour), nil
	}
	if p.Unit != "MONTHS" || p.Count < 1 || p.Count > 120 {
		return time.Time{}, ErrCommercialPolicy
	}
	first := time.Date(start.Year(), start.Month()+time.Month(p.Count), 1, start.Hour(), start.Minute(), start.Second(), start.Nanosecond(), time.UTC)
	last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := start.Day()
	if day > last {
		day = last
	}
	return first.AddDate(0, 0, day-1), nil
}

type PublicationRef struct {
	OperationID string    `json:"operation_id"`
	RecordedAt  time.Time `json:"recorded_at"`
}
type CommercialReceipt struct {
	OperationID        string     `json:"operation_id"`
	Kind               string     `json:"kind"`
	PlanID             string     `json:"plan_id"`
	Version            string     `json:"version"`
	SnapshotDigest     string     `json:"snapshot_digest"`
	PrincipalID        string     `json:"principal_id"`
	GrantID            string     `json:"grant_id"`
	RequestDigest      string     `json:"request_digest"`
	RecordedAt         time.Time  `json:"recorded_at"`
	BusinessID         string     `json:"business_id,omitempty"`
	ProposalID         string     `json:"proposal_id,omitempty"`
	PublicationID      string     `json:"publication_id,omitempty"`
	StartedAt          *time.Time `json:"started_at,omitempty"`
	EndsAt             *time.Time `json:"ends_at,omitempty"`
	EnforcementEnabled bool       `json:"enforcement_enabled"`
}
type PublicationProposal struct {
	ID                 string          `json:"id"`
	PlanID             string          `json:"plan_id"`
	Version            string          `json:"version"`
	SnapshotDigest     string          `json:"snapshot_digest"`
	ProposerID         string          `json:"proposer_id"`
	RecordedAt         time.Time       `json:"recorded_at"`
	ExpiresAt          time.Time       `json:"expires_at"`
	ZeroPriceConfirmed bool            `json:"zero_price_confirmed"`
	Reason             string          `json:"reason"`
	State              string          `json:"state"`
	Publication        *PublicationRef `json:"publication,omitempty"`
}
type PublicationPage struct {
	Proposals          []PublicationProposal `json:"proposals"`
	Offers             []PlanVersion         `json:"offers"`
	NextCursor         string                `json:"next_cursor,omitempty"`
	ObservedAt         time.Time             `json:"observed_at"`
	AccessExpiresAt    time.Time             `json:"access_expires_at"`
	EnforcementEnabled bool                  `json:"enforcement_enabled"`
}
type SubscriptionPage struct {
	BusinessID         string              `json:"business_id"`
	Status             string              `json:"status"`
	History            []CommercialReceipt `json:"history"`
	Offer              *PlanVersion        `json:"offer,omitempty"`
	ObservedAt         time.Time           `json:"observed_at"`
	AccessExpiresAt    time.Time           `json:"access_expires_at"`
	EnforcementEnabled bool                `json:"enforcement_enabled"`
}
type CommercialReceiptPage struct {
	Receipt         CommercialReceipt `json:"receipt"`
	ObservedAt      time.Time         `json:"observed_at"`
	AccessExpiresAt time.Time         `json:"access_expires_at"`
}
