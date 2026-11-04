// Package identity owns authenticated accounts, not tenant operational grants.
package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

var ErrAccess = errors.New("authentication required")
var ErrInvalid = errors.New("invalid request")
var ErrConflict = errors.New("identity conflict")
var ErrLimited = errors.New("try again later")
var ErrDelivery = errors.New("contact delivery unavailable")

func ID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("secure random unavailable")
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func secret() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("secure random unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func digest(v string) []byte { h := sha256.Sum256([]byte(v)); return h[:] }
func csrfToken(token string) string {
	return base64.RawURLEncoding.EncodeToString(digest("lame-csrf:" + token))
}
func equalHash(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }
func Email(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	a, e := mail.ParseAddress(v)
	if e != nil || a.Address != v || len(v) > 254 || !strings.Contains(v, ".") {
		return "", ErrInvalid
	}
	return v, nil
}

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func Phone(v string) bool { return phonePattern.MatchString(v) }
func Password(v string) bool {
	return utf8.ValidString(v) && utf8.RuneCountInString(v) >= 15 && len(v) <= 256
}

// Fixed, bounded PHC parameters prevent corrupted rows from allocating arbitrary memory.
func HashPassword(v string) (string, error) {
	if !Password(v) {
		return "", ErrInvalid
	}
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		return "", e
	}
	key := argon2.IDKey([]byte(v), salt, 2, 19*1024, 1, 32)
	return "$argon2id$v=19$m=19456,t=2,p=1$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key), nil
}
func CheckPassword(v, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=19456,t=2,p=1" || len(v) > 256 {
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(parts[4])
	if e != nil || len(salt) != 16 {
		return false
	}
	want, e := base64.RawStdEncoding.DecodeString(parts[5])
	if e != nil || len(want) != 32 {
		return false
	}
	return equalHash(argon2.IDKey([]byte(v), salt, 2, 19*1024, 1, 32), want)
}
func validID(v string) bool {
	raw := strings.ReplaceAll(v, "-", "")
	b, e := hex.DecodeString(raw)
	return len(v) == 36 && e == nil && len(b) == 16
}
