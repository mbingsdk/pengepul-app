package platformadmin

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const PlanReadScope = "platform.plans.read"
const PlanWriteScope = "platform.plans.write"
const planPrefix = "lame_plan_"

var ErrPlanConflict = errors.New("plan operation conflict")
var ErrPlanStale = errors.New("plan version stale")
var planCode = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

type PlanPeriod struct {
	Unit  string `json:"unit"`
	Count int64  `json:"count"`
}
type PlanLimit struct {
	Mode  string  `json:"mode"`
	Value *string `json:"value"`
}
type PlanFeature struct {
	Code      string `json:"code"`
	Available *bool  `json:"available"`
}
type PlanUsage struct {
	Code   string    `json:"code"`
	Unit   string    `json:"unit"`
	Window string    `json:"window"`
	Limit  PlanLimit `json:"limit"`
}
type PlanEntitlements struct {
	Features []PlanFeature `json:"features"`
	Users    PlanLimit     `json:"users"`
	Devices  PlanLimit     `json:"devices"`
	Usage    []PlanUsage   `json:"usage"`
}
type PlanDraft struct {
	Code         string           `json:"code"`
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	Period       *PlanPeriod      `json:"period"`
	PriceRupiah  *string          `json:"price_rupiah"`
	Entitlements PlanEntitlements `json:"entitlements"`
}
type PlanSaveRequest struct {
	OperationID     string    `json:"operation_id"`
	ExpectedVersion string    `json:"expected_version"`
	Reason          string    `json:"reason"`
	Draft           PlanDraft `json:"draft"`
}

func planInteger(s string) (int64, error) {
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil || n < 0 || strconv.FormatInt(n, 10) != s {
		return 0, ErrRequest
	}
	return n, nil
}
func (l PlanLimit) valid() bool {
	switch l.Mode {
	case "UNSPECIFIED", "UNLIMITED":
		return l.Value == nil
	case "CAPPED":
		if l.Value == nil {
			return false
		}
		_, e := planInteger(*l.Value)
		return e == nil
	}
	return false
}
func (d PlanDraft) normalize() (PlanDraft, error) {
	if !planCode.MatchString(d.Code) || !reference(d.Name, 120) || d.Name != strings.TrimSpace(d.Name) || !utf8.ValidString(d.Name) || len(d.Description) > 2000 || !utf8.ValidString(d.Description) || strings.ContainsRune(d.Description, 0) {
		return d, ErrRequest
	}
	if d.PriceRupiah != nil {
		if _, e := planInteger(*d.PriceRupiah); e != nil {
			return d, e
		}
	}
	if d.Period != nil && ((d.Period.Unit != "DAYS" && d.Period.Unit != "MONTHS") || d.Period.Count < 1 || d.Period.Count > 2147483647) {
		return d, ErrRequest
	}
	e := d.Entitlements
	if e.Features == nil || e.Usage == nil || len(e.Features) > 64 || len(e.Usage) > 64 || !e.Users.valid() || !e.Devices.valid() {
		return d, ErrRequest
	}
	// Canonical order makes equivalent row order replay safely; never mutate caller slices.
	e.Features = append([]PlanFeature{}, e.Features...)
	e.Usage = append([]PlanUsage{}, e.Usage...)
	sort.Slice(e.Features, func(i, j int) bool { return e.Features[i].Code < e.Features[j].Code })
	sort.Slice(e.Usage, func(i, j int) bool { return e.Usage[i].Code < e.Usage[j].Code })
	for i, f := range e.Features {
		if !planCode.MatchString(f.Code) || f.Available == nil || (i > 0 && e.Features[i-1].Code == f.Code) {
			return d, ErrRequest
		}
	}
	for i, u := range e.Usage {
		if !planCode.MatchString(u.Code) || (u.Unit != "GRAM" && u.Unit != "BYTE" && u.Unit != "OPERATION") || (u.Window != "PER_PERIOD" && u.Window != "LIFETIME") || !u.Limit.valid() || (i > 0 && e.Usage[i-1].Code == u.Code) {
			return d, ErrRequest
		}
	}
	d.Entitlements = e
	return d, nil
}
func (r PlanSaveRequest) normalize() (PlanSaveRequest, int64, error) {
	version, e := planInteger(r.ExpectedVersion)
	if e != nil || version == 9223372036854775807 || !canonicalID(r.OperationID) || !approvalReason(r.Reason) {
		return r, 0, ErrRequest
	}
	r.Draft, e = r.Draft.normalize()
	return r, version, e
}
func planHash(plan string, r PlanSaveRequest) []byte {
	b, _ := json.Marshal(struct {
		PlanID string `json:"plan_id"`
		PlanSaveRequest
	}{plan, r})
	h := sha256.Sum256(b)
	return h[:]
}
func planSnapshotHash(d PlanDraft) []byte {
	b, _ := json.Marshal(d)
	h := sha256.Sum256(b)
	return h[:]
}

type PlanVersion struct {
	Publication    *PublicationRef `json:"publication,omitempty"`
	PlanID         string          `json:"plan_id"`
	Version        string          `json:"version"`
	OperationID    string          `json:"operation_id"`
	PrincipalID    string          `json:"principal_id"`
	Status         string          `json:"status"`
	Draft          PlanDraft       `json:"draft"`
	SnapshotDigest string          `json:"snapshot_digest"`
	Reason         string          `json:"reason"`
	RecordedAt     time.Time       `json:"recorded_at"`
}
type PlanReceipt struct {
	PlanVersion
	GrantID            string `json:"grant_id"`
	RequestDigest      string `json:"request_digest"`
	PublicationEnabled bool   `json:"publication_enabled"`
}
type PlanPage struct {
	Plans              []PlanVersion `json:"plans"`
	NextCursor         string        `json:"next_cursor,omitempty"`
	ObservedAt         time.Time     `json:"observed_at"`
	AccessExpiresAt    time.Time     `json:"access_expires_at"`
	PublicationEnabled bool          `json:"publication_enabled"`
}
type PlanReceiptPage struct {
	Receipt         PlanReceipt `json:"receipt"`
	ObservedAt      time.Time   `json:"observed_at"`
	AccessExpiresAt time.Time   `json:"access_expires_at"`
}
