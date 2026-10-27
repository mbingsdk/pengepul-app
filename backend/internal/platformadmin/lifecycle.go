package platformadmin

import "time"

// LifecycleStatus is administrative metadata, never a module authorization or
// financial activation decision. Only UNSET can be recorded by M2.
type LifecycleStatus string

const (
	Unset     LifecycleStatus = "UNSET"
	Active    LifecycleStatus = "ACTIVE"
	Suspended LifecycleStatus = "SUSPENDED"
	Closed    LifecycleStatus = "CLOSED"
)

func (s LifecycleStatus) valid() bool {
	switch s {
	case Unset, Active, Suspended, Closed:
		return true
	}
	return false
}

type Lifecycle struct {
	Status     LifecycleStatus `json:"status"`
	Revision   int64           `json:"revision"`
	RecordedAt time.Time       `json:"recorded_at"`
	Origin     string          `json:"origin"`
}

func (l Lifecycle) valid() bool {
	return l.Status.valid() && l.Revision == 1 && !l.RecordedAt.IsZero() &&
		(l.Origin == "MIGRATION_000016" || l.Origin == "BUSINESS_CREATED")
}
