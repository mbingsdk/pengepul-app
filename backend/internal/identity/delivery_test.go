package identity

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestOfficialDeliveryConfigurationAndSanitization(t *testing.T) {
	empty, e := ConfigureDelivery(func(string) string { return "" })
	if e != nil || empty.Available("WHATSAPP") || empty.Available("EMAIL") {
		t.Fatal("unconfigured delivery enabled")
	}
	env := map[string]string{"AUTH_WHATSAPP_ACCESS_TOKEN": "test-secret-only", "AUTH_WHATSAPP_PHONE_ID": "123456", "AUTH_WHATSAPP_GRAPH_VERSION": "v23.0", "AUTH_WHATSAPP_AUTH_TEMPLATE": "test_auth", "AUTH_WHATSAPP_LANGUAGE": "id"}
	provider, e := ConfigureDelivery(func(k string) string { return env[k] })
	if e != nil {
		t.Fatal(e)
	}
	cloud := provider.(ContactDelivery).whatsapp
	cloud.client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "graph.facebook.com" || r.URL.Path != "/v23.0/123456/messages" || r.Header.Get("Authorization") != "Bearer test-secret-only" {
			t.Fatal("official endpoint contract")
		}
		var b map[string]any
		if e := json.NewDecoder(r.Body).Decode(&b); e != nil {
			t.Fatal(e)
		}
		if b["to"] != "628123456789" || b["messaging_product"] != "whatsapp" {
			t.Fatal("destination")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"test-message"}]}`)), Header: http.Header{}}, nil
	})
	if e = provider.Send(context.Background(), "WHATSAPP", "+628123456789", "12345678"); e != nil {
		t.Fatal(e)
	}
	cloud.client.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader("private upstream error test-secret-only 12345678")), Header: http.Header{}}, nil
	})
	if e = provider.Send(context.Background(), "WHATSAPP", "+628123456789", "12345678"); e != ErrDelivery {
		t.Fatal("upstream error leaked", e)
	}
	env["AUTH_WHATSAPP_PHONE_ID"] = "../other"
	if _, e = ConfigureDelivery(func(k string) string { return env[k] }); e == nil {
		t.Fatal("path injection")
	}
}
