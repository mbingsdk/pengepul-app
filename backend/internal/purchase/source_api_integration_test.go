//go:build integration

package purchase

import (
	"encoding/json"
	"testing"
)

func TestPurchaseSourceManifestBeforeCreationIncludesCanceledEntries(t *testing.T) {
	f := newAPI(t)
	f.correction(49200, true)
	path := "/v1/purchases/sources/" + ident(2)
	status, raw := f.request("GET", path, f.token, nil)
	if status != 200 {
		t.Fatal(status, string(raw))
	}
	var manifest struct {
		Count   int    `json:"entry_count"`
		Hash    string `json:"source_hash"`
		Entries []struct {
			Status string `json:"status"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Count != 2 || manifest.Hash != f.hash || len(manifest.Entries) != 2 || manifest.Entries[0].Status != "CANCELED" {
		t.Fatal(string(raw))
	}
	// No purchase/version exists yet. Its priced-entry endpoint therefore cannot
	// supply the complete cache needed for offline creation, particularly canceled rows.
	if status, _ = f.request("GET", "/v1/purchases/"+f.purchaseID, f.token, nil); status != 404 {
		t.Fatal(status)
	}
	if status, _ = f.request("GET", path, f.fieldToken, nil); status != 403 {
		t.Fatal(status)
	}
	if status, _ = f.request("GET", "/v1/purchases/sources/"+ident(999), f.token, nil); status != 404 {
		t.Fatal(status)
	}
}
