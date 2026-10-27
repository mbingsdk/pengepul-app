package platformadmin

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestApprovalInputAndCanonicalEnvelope(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000001"
	r := ProposalRequest{id, id, Active, 1, "Reviewed reason", time.Date(2026, 10, 28, 1, 0, 0, 0, time.UTC)}
	if e := r.validate(); e != nil {
		t.Fatal(e)
	}
	tests := []struct {
		name   string
		change func(*ProposalRequest)
	}{
		{"zero revision", func(p *ProposalRequest) { p.ExpectedRevision = 0 }},
		{"no reset", func(p *ProposalRequest) { p.Target = Unset }},
		{"controls", func(p *ProposalRequest) { p.Reason = "line\nbreak" }},
		{"empty reason", func(p *ProposalRequest) { p.Reason = " " }},
		{"microsecond precision", func(p *ProposalRequest) { p.ExpiresAt = p.ExpiresAt.Add(time.Nanosecond) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			bad := r
			tc.change(&bad)
			if bad.validate() == nil {
				t.Fatal("invalid accepted")
			}
		})
	}
	first, _ := approvalHash(r)
	changed := r
	changed.Reason = "Different reason"
	second, _ := approvalHash(changed)
	if string(first) == string(second) {
		t.Fatal("reason not bound")
	}
	d := DecisionRequest{id, id, "APPROVE", strings.Repeat("a", 64), "Verified"}
	if e := d.validate(); e != nil {
		t.Fatal(e)
	}
	d.Decision = "APPLY"
	if d.validate() == nil {
		t.Fatal("execution action accepted")
	}
	for _, raw := range []string{`{"operation_id":"a","operation_id":"b"}`, `{"a":1} {"b":2}`, `null`, `[]`, `{`} {
		if approvalUniqueKeys([]byte(raw)) {
			t.Fatal("ambiguous body accepted", raw)
		}
	}
	b, e := json.Marshal(r)
	if e != nil || !approvalUniqueKeys(b) {
		t.Fatal(e)
	}
}
