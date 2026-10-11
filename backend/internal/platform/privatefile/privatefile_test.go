package privatefile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewPrivateOutputAndNoOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credential.json")
	f, e := Create(path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.WriteString("synthetic test data"); e != nil {
		t.Fatal(e)
	}
	if e = f.Sync(); e != nil {
		t.Fatal(e)
	}
	_ = f.Close()
	if _, e = Create(path); e == nil {
		t.Fatal("overwrote credential output")
	}
	data, e := os.ReadFile(path)
	if e != nil || string(data) != "synthetic test data" {
		t.Fatal("output changed", e)
	}
}
