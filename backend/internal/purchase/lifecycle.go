package purchase

import "strings"

type State string

const (
	Draft     State = "DRAFT"
	InReview  State = "REVIEW"
	Finalized State = "FINALIZED"
	Canceled  State = "CANCELED"
)

type Version struct {
	id, priorID, adjustmentID, reason string
	review                            Review
	delta                             int64
}

func (v Version) ID() string      { return v.id }
func (v Version) PriorID() string { return v.priorID }
func (v Version) Total() int64    { return v.review.total }
func (v Version) Delta() int64    { return v.delta }
func (v Version) Review() Review  { return v.review }

type adjustment struct {
	id, kind, reason, base string
	source                 Source
	review                 Review
	state                  State
}

// Purchase methods return a new value only after every invariant succeeds.
// The original aggregate and finalized versions remain unchanged on errors/edits.
type Purchase struct {
	id, deviceID    string
	state           State
	revision        int64
	source          Source
	review          Review
	versions        []Version
	pending         *adjustment
	usedAdjustments map[string]bool
}

func NewPurchase(id, deviceID string, source Source) (Purchase, error) {
	id, err := normalizeID(id)
	if err != nil {
		return Purchase{}, err
	}
	deviceID, err = normalizeID(deviceID)
	if err != nil {
		return Purchase{}, err
	}
	if source.hash == "" || source.Net() <= 0 {
		return Purchase{}, ErrSource
	}
	return Purchase{id: id, deviceID: deviceID, state: Draft, revision: 1, source: source, usedAdjustments: map[string]bool{}}, nil
}
func (p Purchase) State() State        { return p.state }
func (p Purchase) Revision() int64     { return p.revision }
func (p Purchase) Review() Review      { return p.review }
func (p Purchase) Versions() []Version { return append([]Version(nil), p.versions...) }
func (p Purchase) check(expected int64) error {
	if p.id == "" || p.revision != expected {
		return ErrStale
	}
	return nil
}
func (p Purchase) next() (Purchase, error) {
	n, err := NextRevision(p.revision)
	if err != nil {
		return p, err
	}
	p.revision = n
	return p, nil
}
func (p Purchase) sameSource(s Source) bool {
	return s.hash != "" && s.input.BusinessID == p.source.input.BusinessID && s.input.SessionID == p.source.input.SessionID && s.input.SupplierID == p.source.input.SupplierID && (s.Revision() > p.source.Revision() || s.Hash() == p.source.Hash())
}

// Edit invalidates review, even for a price/assignment-only change.
func (p Purchase) Edit(expected int64, source Source) (Purchase, error) {
	if err := p.check(expected); err != nil {
		return p, err
	}
	if p.state != Draft && p.state != InReview {
		return p, ErrState
	}
	if !p.sameSource(source) {
		return p, ErrSource
	}
	next, err := p.next()
	if err != nil {
		return p, err
	}
	next.source = source
	next.review = Review{}
	next.state = Draft
	return next, nil
}
func (p Purchase) ReviewDraft(expected, currentSourceRevision int64, segments []Segment) (Purchase, error) {
	if err := p.check(expected); err != nil {
		return p, err
	}
	if p.state != Draft {
		return p, ErrState
	}
	if currentSourceRevision != p.source.Revision() {
		return p, ErrSourceChanged
	}
	next, err := p.next()
	if err != nil {
		return p, err
	}
	review, err := NewReview(ReviewInput{BusinessID: p.source.input.BusinessID, PurchaseID: p.id, Revision: next.revision, Source: p.source, Kind: "BASE_FINAL", Segments: segments})
	if err != nil {
		return p, err
	}
	next.review = review
	next.state = InReview
	return next, nil
}
func (p Purchase) Finalize(expected, currentSourceRevision int64, reviewDigest, versionID string) (Purchase, error) {
	if err := p.check(expected); err != nil {
		return p, err
	}
	if p.state != InReview || !p.review.CanFinalize() {
		return p, ErrState
	}
	if currentSourceRevision != p.source.Revision() {
		return p, ErrSourceChanged
	}
	if reviewDigest != p.review.hash {
		return p, ErrReview
	}
	id, err := normalizeID(versionID)
	if err != nil {
		return p, err
	}
	next, err := p.next()
	if err != nil {
		return p, err
	}
	next.state = Finalized
	next.versions = []Version{{id: id, review: p.review}}
	return next, nil
}
func (p Purchase) Cancel(expected int64, reason string) (Purchase, error) {
	return p.changeDraftState(expected, reason, false)
}
func (p Purchase) Reopen(expected int64, reason string) (Purchase, error) {
	return p.changeDraftState(expected, reason, true)
}
func (p Purchase) changeDraftState(expected int64, reason string, reopen bool) (Purchase, error) {
	if err := p.check(expected); err != nil {
		return p, err
	}
	if strings.TrimSpace(reason) == "" || len(p.versions) != 0 {
		return p, ErrState
	}
	if (reopen && p.state != Canceled) || (!reopen && p.state != Draft && p.state != InReview) {
		return p, ErrState
	}
	next, err := p.next()
	if err != nil {
		return p, err
	}
	next.review = Review{}
	next.state = Canceled
	if reopen {
		next.state = Draft
	}
	return next, nil
}
func (p Purchase) StartAdjustment(expected int64, id, kind, reason string, source Source) (Purchase, error) {
	if err := p.check(expected); err != nil {
		return p, err
	}
	if p.state != Finalized || p.pending != nil || strings.TrimSpace(reason) == "" || (kind != "WEIGHING" && kind != "PRICE") {
		return p, ErrState
	}
	if !p.sameSource(source) {
		return p, ErrSource
	}
	id, err := normalizeID(id)
	if err != nil {
		return p, err
	}
	if p.usedAdjustments[id] {
		return p, ErrState
	}
	next, err := p.next()
	if err != nil {
		return p, err
	}
	next.usedAdjustments = map[string]bool{}
	for k, v := range p.usedAdjustments {
		next.usedAdjustments[k] = v
	}
	next.usedAdjustments[id] = true
	next.pending = &adjustment{id: id, kind: kind, reason: reason, base: p.versions[len(p.versions)-1].id, source: source, state: Draft}
	return next, nil
}
func (p Purchase) ReviewAdjustment(expected, currentSourceRevision int64, segments []Segment) (Purchase, error) {
	if err := p.check(expected); err != nil {
		return p, err
	}
	if p.state != Finalized || p.pending == nil || p.pending.state != Draft {
		return p, ErrState
	}
	if currentSourceRevision != p.pending.source.Revision() {
		return p, ErrSourceChanged
	}
	next, err := p.next()
	if err != nil {
		return p, err
	}
	a := *p.pending
	a.review, err = NewReview(ReviewInput{BusinessID: p.source.input.BusinessID, PurchaseID: p.id, Revision: next.revision, Source: a.source, Kind: "ADJUSTMENT", AdjustmentID: a.id, BaseVersionID: a.base, Segments: segments})
	if err != nil {
		return p, err
	}
	a.state = InReview
	next.pending = &a
	return next, nil
}
func (p Purchase) AdjustmentReview() Review {
	if p.pending == nil {
		return Review{}
	}
	return p.pending.review
}

// Editing a pending replacement invalidates its review, never the accepted base.
func (p Purchase) EditAdjustment(expected int64) (Purchase, error) {
	if err := p.check(expected); err != nil {
		return p, err
	}
	if p.state != Finalized || p.pending == nil || (p.pending.state != Draft && p.pending.state != InReview) {
		return p, ErrState
	}
	next, err := p.next()
	if err != nil {
		return p, err
	}
	a := *p.pending
	a.state = Draft
	a.review = Review{}
	next.pending = &a
	return next, nil
}
func (p Purchase) CancelAdjustment(expected int64, reason string) (Purchase, error) {
	if err := p.check(expected); err != nil {
		return p, err
	}
	if p.pending == nil || strings.TrimSpace(reason) == "" {
		return p, ErrState
	}
	next, err := p.next()
	if err != nil {
		return p, err
	}
	next.pending = nil
	return next, nil
}
func (p Purchase) ApplyAdjustment(expected, currentSourceRevision int64, reviewDigest, versionID string) (Purchase, error) {
	if err := p.check(expected); err != nil {
		return p, err
	}
	if p.state != Finalized || p.pending == nil || p.pending.state != InReview || !p.pending.review.CanFinalize() {
		return p, ErrState
	}
	a := p.pending
	if currentSourceRevision != a.source.Revision() {
		return p, ErrSourceChanged
	}
	if reviewDigest != a.review.hash {
		return p, ErrReview
	}
	latest := p.versions[len(p.versions)-1]
	if latest.id != a.base {
		return p, ErrStale
	}
	id, err := normalizeID(versionID)
	if err != nil {
		return p, err
	}
	for _, v := range p.versions {
		if v.id == id {
			return p, ErrState
		}
	}
	delta, err := Delta(latest.Total(), a.review.total)
	if err != nil {
		return p, err
	}
	next, err := p.next()
	if err != nil {
		return p, err
	}
	next.versions = append(append([]Version(nil), p.versions...), Version{id: id, priorID: latest.id, adjustmentID: a.id, reason: a.reason, review: a.review, delta: delta})
	next.source = a.source
	next.pending = nil
	return next, nil
}
