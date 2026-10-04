package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	values := map[string]string{"DATABASE_URL": "postgres://user:secret@localhost/app"}
	cfg, err := Load(func(k string) string { return values[k] })
	if err != nil || cfg.HTTPAddr != "127.0.0.1:8080" {
		t.Fatalf("unexpected config: %v", err)
	}
	for _, invalid := range []string{"", "https://localhost/app", "postgres://user:secret@%/app"} {
		values["DATABASE_URL"] = invalid
		_, err := Load(func(k string) string { return values[k] })
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid config must fail without leaking credentials")
		}
	}
}
