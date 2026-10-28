package platformadmin

import (
	"encoding/hex"
	"strings"
	"time"
)

const EntitlementReadScope = "platform.entitlements.read"
const entitlementPrefix = "lame_entitlement_"

func entitlementToken(s string) bool {
	if !strings.HasPrefix(s, entitlementPrefix) || len(s) != len(entitlementPrefix)+64 {
		return false
	}
	_, e := hex.DecodeString(s[len(entitlementPrefix):])
	return e == nil
}
func validEntitlementScope(s string) bool { return s == EntitlementReadScope }

type PreviewPeriod struct {
	Status      string     `json:"status"`
	OperationID string     `json:"operation_id,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	EndsAt      *time.Time `json:"ends_at,omitempty"`
}

func previewPeriod(id string, start, end *time.Time, now time.Time, absent string) PreviewPeriod {
	p := PreviewPeriod{Status: absent, OperationID: id, StartedAt: start, EndsAt: end}
	if id == "" {
		return p
	}
	p.Status = "UNKNOWN"
	if start == nil || end == nil || !end.After(*start) || now.Before(*start) {
		return p
	}
	p.Status = "ACTIVE"
	if !now.Before(*end) {
		p.Status = "EXPIRED"
	}
	return p
}

type PreviewLimit struct {
	Mode              string  `json:"mode"`
	Value             *string `json:"value"`
	MeasurementStatus string  `json:"measurement_status"`
	Used              *string `json:"used"`
	Remaining         *string `json:"remaining"`
	Exceeded          *bool   `json:"exceeded"`
}

func previewLimit(l PlanLimit) PreviewLimit {
	out := PreviewLimit{Mode: "UNKNOWN", MeasurementStatus: "NOT_MEASURED"}
	if l.valid() && (l.Mode == "CAPPED" || l.Mode == "UNLIMITED") {
		out.Mode = l.Mode
		if l.Value != nil {
			v := *l.Value
			out.Value = &v
		}
	}
	return out
}

type PreviewFeature struct {
	Code         string `json:"code"`
	Availability string `json:"availability"`
}
type PreviewCapacity struct {
	Code   string       `json:"code"`
	Unit   string       `json:"unit"`
	Window string       `json:"window"`
	Limit  PreviewLimit `json:"limit"`
}
type PreviewOffer struct {
	PlanID         string     `json:"plan_id"`
	Version        string     `json:"version"`
	PublicationID  string     `json:"publication_id"`
	SnapshotDigest string     `json:"snapshot_digest"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	PriceRupiah    string     `json:"price_rupiah"`
	Period         PlanPeriod `json:"period"`
}
type EntitlementResolution struct {
	State          string            `json:"state"`
	Reason         string            `json:"reason"`
	Offer          *PreviewOffer     `json:"offer,omitempty"`
	Features       []PreviewFeature  `json:"features"`
	Users          PreviewLimit      `json:"users"`
	Devices        PreviewLimit      `json:"devices"`
	Usage          []PreviewCapacity `json:"usage"`
	AccessDecision string            `json:"access_decision"`
}

func resolveEntitlement(subscription PreviewPeriod, offer *PlanVersion) EntitlementResolution {
	out := EntitlementResolution{State: "UNKNOWN", Reason: "NO_SUBSCRIPTION", Features: []PreviewFeature{}, Users: previewLimit(PlanLimit{}), Devices: previewLimit(PlanLimit{}), Usage: []PreviewCapacity{}, AccessDecision: "NOT_EVALUATED"}
	if subscription.Status == "NOT_ASSIGNED" {
		return out
	}
	out.Reason = "SOURCE_UNVERIFIED"
	if subscription.Status == "UNKNOWN" {
		out.Reason = "SUBSCRIPTION_TIME_UNKNOWN"
		return out
	}
	if (subscription.Status != "ACTIVE" && subscription.Status != "EXPIRED") || offer == nil || offer.Publication == nil || offer.Status != "PUBLISHED" || !publishable(offer.Draft, true) {
		return out
	}
	d := offer.Draft
	out.State = "RESOLVED"
	out.Reason = "EXACT_PUBLISHED_VERSION"
	out.Offer = &PreviewOffer{offer.PlanID, offer.Version, offer.Publication.OperationID, offer.SnapshotDigest, d.Code, d.Name, *d.PriceRupiah, *d.Period}
	out.Users = previewLimit(d.Entitlements.Users)
	out.Devices = previewLimit(d.Entitlements.Devices)
	for _, f := range d.Entitlements.Features {
		availability := "UNKNOWN"
		if f.Available != nil {
			availability = "NOT_INCLUDED"
			if *f.Available {
				availability = "INCLUDED"
			}
		}
		out.Features = append(out.Features, PreviewFeature{f.Code, availability})
	}
	for _, u := range d.Entitlements.Usage {
		out.Usage = append(out.Usage, PreviewCapacity{u.Code, u.Unit, u.Window, previewLimit(u.Limit)})
	}
	return out
}

type PreviewInvoice struct {
	Status            string  `json:"status"`
	SubscriptionID    string  `json:"subscription_id,omitempty"`
	ID                string  `json:"id,omitempty"`
	Reference         string  `json:"reference,omitempty"`
	AmountRupiah      *string `json:"amount_rupiah"`
	OutstandingRupiah *string `json:"outstanding_rupiah"`
}
type PreviewPayments struct {
	Status         string     `json:"status"`
	Count          string     `json:"count"`
	TotalRupiah    string     `json:"total_rupiah"`
	LastRecordedAt *time.Time `json:"last_recorded_at"`
}
type EntitlementPreview struct {
	BusinessID         string                `json:"business_id"`
	ObservedAt         time.Time             `json:"observed_at"`
	AccessExpiresAt    time.Time             `json:"access_expires_at"`
	Subscription       PreviewPeriod         `json:"subscription"`
	Trial              PreviewPeriod         `json:"trial"`
	Invoice            PreviewInvoice        `json:"invoice"`
	Payments           PreviewPayments       `json:"payments"`
	Entitlement        EntitlementResolution `json:"entitlement"`
	EnforcementEnabled bool                  `json:"enforcement_enabled"`
}
