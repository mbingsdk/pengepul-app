package inventoryapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

func (s Service) write(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(token) < 32 || len(token) > 256 {
		writeError(w, fault("UNAUTHORIZED"))
		return
	}
	if r.URL.RawQuery != "" {
		writeError(w, fault("INVALID_REQUEST"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	raw, e := io.ReadAll(r.Body)
	if e != nil {
		writeError(w, fault("INVALID_REQUEST"))
		return
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		writeError(w, fault("INVALID_REQUEST"))
		return
	}
	// Explicit zero loss is required; omitted/null values must not silently mean 0.
	for _, k := range []string{"business_id", "device_id", "operation_id", "source_id", "kind", "commodity_id", "source_grade_id", "input_grams", "shrinkage_grams", "outputs", "reason"} {
		v, exists := fields[k]
		if !exists || bytes.Equal(v, []byte("null")) {
			writeError(w, fault("INVALID_REQUEST"))
			return
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var op Operation
	if d.Decode(&op) != nil {
		writeError(w, fault("INVALID_REQUEST"))
		return
	}
	out, e := s.Apply(r.Context(), token, op)
	if e != nil {
		writeError(w, e)
		return
	}
	writeJSON(w, 200, out)
}
func (s Service) readReceipt(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(token) < 32 || len(token) > 256 {
		writeError(w, fault("UNAUTHORIZED"))
		return
	}
	if r.URL.RawQuery != "" {
		writeError(w, fault("INVALID_REQUEST"))
		return
	}
	out, e := s.Receipt(r.Context(), token, r.PathValue("operation_id"))
	if e != nil {
		writeError(w, e)
		return
	}
	writeJSON(w, 200, out)
}
