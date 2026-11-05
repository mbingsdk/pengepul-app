package identity

import "testing"

func TestPasswordHashAndIdentityValidation(t *testing.T) {
	password := "test-only long passphrase 4839"
	a, e := HashPassword(password)
	if e != nil {
		t.Fatal(e)
	}
	b, e := HashPassword(password)
	if e != nil {
		t.Fatal(e)
	}
	if a == b || !CheckPassword(password, a) || CheckPassword("incorrect password", a) {
		t.Fatal("salt or password verification")
	}
	for _, v := range []string{"", "short", "\xff", string(make([]byte, 257))} {
		if _, e := HashPassword(v); e == nil {
			t.Fatal("invalid password accepted")
		}
	}
	for _, v := range []string{"$argon2id$v=19$m=99999999,t=99,p=99$x$x", "garbage", a + "$extra"} {
		if CheckPassword(password, v) {
			t.Fatal("malformed hash accepted")
		}
	}
	for _, c := range []struct {
		value string
		valid bool
	}{{"+628123456789", true}, {"08123456789", false}, {"+0123456789", false}, {"+62 81234567", false}} {
		t.Run(c.value, func(t *testing.T) {
			if Phone(c.value) != c.valid {
				t.Fatal("E.164 mismatch")
			}
		})
	}
	if e, err := Email(" Owner@EXAMPLE.test "); err != nil || e != "owner@example.test" {
		t.Fatal("normalization")
	}
	if _, e := Email("Name <owner@example.test>"); e == nil {
		t.Fatal("display-name mailbox accepted")
	}
}
