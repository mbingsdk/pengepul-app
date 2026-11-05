package identity

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeNativeJSONContentType(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, body string
		valid                   bool
	}{
		{"browser", "application/json", `{"name":"Lame"}`, true},
		{"native UTF8", "application/json; charset=utf-8", `{"name":"Lame"}`, true},
		{"case insensitive charset", "application/json; charset=UTF-8", `{"name":"Lame"}`, true},
		{"wrong format", "text/plain", `{"name":"Lame"}`, false},
		{"wrong charset", "application/json; charset=utf-16", `{"name":"Lame"}`, false},
		{"unrecognized parameter", "application/json; boundary=x", `{"name":"Lame"}`, false},
		{"trailing payload", "application/json", `{"name":"Lame"}{}`, false},
		{"unknown field", "application/json", `{"name":"Lame","admin":true}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/v1/auth/register", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.contentType)
			var out struct {
				Name string `json:"name"`
			}
			e := decode(httptest.NewRecorder(), r, &out)
			if (e == nil) != tc.valid {
				t.Fatalf("valid=%v: %v", tc.valid, e)
			}
		})
	}
}
