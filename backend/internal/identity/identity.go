// Package identity defines the authorization boundary for future authenticated
// use cases. Phase 0 deliberately exposes no login or tenant mutation endpoints.
package identity

import (
	"errors"

	"github.com/jackc/pgx/v5/pgtype"
)

type Role string

const (
	Owner       Role = "OWNER"
	Admin       Role = "ADMIN"
	FieldWorker Role = "FIELD_WORKER"
)

// Principal must be constructed by a trusted authentication adapter, never from
// client-supplied role or business headers. Membership is checked separately.
type Principal struct{ UserID pgtype.UUID }
type BusinessScope struct {
	BusinessID pgtype.UUID
	Principal  Principal
}

func (s BusinessScope) Validate() error {
	if !s.BusinessID.Valid || !s.Principal.UserID.Valid || s.BusinessID.Bytes == [16]byte{} || s.Principal.UserID.Bytes == [16]byte{} {
		return errors.New("authenticated user and business scope required")
	}
	return nil
}
