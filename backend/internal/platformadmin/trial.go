package platformadmin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const TrialScope = "platform.trials.start"
const trialPrefix = "lame_trial_"

var ErrTrialConflict = errors.New("trial operation conflicts")
var ErrTrialStarted = errors.New("trial already started")

type TrialStartRequest struct {
	OperationID  string `json:"operation_id"`
	DurationDays int64  `json:"duration_days"`
	Reason       string `json:"reason"`
}

func (r TrialStartRequest) validate() error {
	if !canonicalID(r.OperationID) || r.DurationDays < 1 || r.DurationDays > 90 || !approvalReason(r.Reason) {
		return ErrRequest
	}
	return nil
}
func trialToken(s string) bool {
	if len(s) != len(trialPrefix)+64 || !strings.HasPrefix(s, trialPrefix) {
		return false
	}
	_, err := hex.DecodeString(s[len(trialPrefix):])
	return err == nil
}
func trialHash(business string, r TrialStartRequest) []byte {
	b, _ := json.Marshal(struct {
		BusinessID string `json:"business_id"`
		TrialStartRequest
	}{business, r})
	h := sha256.Sum256(b)
	return h[:]
}

type TrialReceipt struct {
	OperationID        string    `json:"operation_id"`
	BusinessID         string    `json:"business_id"`
	PrincipalID        string    `json:"principal_id"`
	GrantID            string    `json:"grant_id"`
	Kind               string    `json:"kind"`
	DurationDays       int64     `json:"duration_days"`
	Reason             string    `json:"reason"`
	RequestDigest      string    `json:"request_digest"`
	StartedAt          time.Time `json:"started_at"`
	EndsAt             time.Time `json:"ends_at"`
	EnforcementEnabled bool      `json:"enforcement_enabled"`
}
type TrialPage struct {
	BusinessID         string         `json:"business_id"`
	Status             string         `json:"status"`
	History            []TrialReceipt `json:"history"`
	ObservedAt         time.Time      `json:"observed_at"`
	AccessExpiresAt    time.Time      `json:"access_expires_at"`
	EnforcementEnabled bool           `json:"enforcement_enabled"`
}
type TrialReceiptPage struct {
	Receipt         TrialReceipt `json:"receipt"`
	ObservedAt      time.Time    `json:"observed_at"`
	AccessExpiresAt time.Time    `json:"access_expires_at"`
}

func trialStatus(receipt *TrialReceipt, now time.Time) string {
	if receipt == nil {
		return "NOT_STARTED"
	}
	if now.Before(receipt.StartedAt) {
		return "UNKNOWN"
	}
	if !now.Before(receipt.EndsAt) {
		return "EXPIRED"
	}
	return "ACTIVE"
}
