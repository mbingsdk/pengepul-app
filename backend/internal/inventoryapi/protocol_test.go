package inventoryapi

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestInventoryQueryValidation(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	for _, s := range []string{"limit=0", "limit=201", "limit=abc", "limit=1&limit=2", "after=", "after=bad", "commodity_id=bad", "grade_id=00000000-0000-0000-0000-000000000000", "business_id=" + id, "commodity_id=" + id + "&commodity_id=" + id, "grade_id=%zz", "after=" + strings.Repeat("a", 1025)} {
		if _, e := parseQuery(s, true); e == nil {
			t.Fatal("accepted", s)
		}
	}
	if _, e := parseQuery("limit=1", false); e == nil {
		t.Fatal("stocks pagination")
	}
	q, e := parseQuery("commodity_id="+id+"&grade_id="+id+"&limit=200", true)
	if e != nil || q.Limit != 200 || q.Grade != id {
		t.Fatal(q, e)
	}
	c := cursor{Business: id, CommodityFilter: id, At: time.Now().UTC(), Source: id, Commodity: id, Grade: id}
	raw, _ := json.Marshal(c)
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	if _, e = parseQuery("after="+encoded, true); e == nil {
		t.Fatal("changed cursor filter")
	}
	if _, e = parseQuery("commodity_id="+id+"&after="+encoded, true); e != nil {
		t.Fatal(e)
	}
	raw = append(raw, []byte(` {}`)...)
	if _, e = parseQuery("after="+base64.RawURLEncoding.EncodeToString(raw), true); e == nil {
		t.Fatal("trailing cursor document")
	}
}
