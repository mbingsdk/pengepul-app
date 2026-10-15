//go:build integration

package purchase

import (
	"lame.local/backend/internal/inventory"
	"lame.local/backend/internal/inventoryapi"
	"testing"
	"time"
)

// Old migration tests intentionally use their original schemas. This focused test
// exercises the existing posting paths with the additive sales extension installed.
func TestSalesPostingExistingInventoryCompatibility(t *testing.T) {
	f := newAPI(t)
	migration(t, f.pool, "000012_sales_foundation.up.sql")
	migration(t, f.pool, "000013_sales_posting.up.sql")
	inventoryActivate(t, f, 0)
	op, base, segment := ledgerExample(t, f)
	f.send(op, "")
	_, price := ledgerPriceAdjustment(t, f, base, segment, 9000)
	inventoryReplay(t, f, price.VersionID, "ALREADY_POSTED")
	inventoryStock(t, f, ident(7), 1083400)
	writer := inventoryWriter(t, f, ident(1), f.owner.UserID, "OWNER", []string{inventoryapi.Sort, inventoryapi.Shrinkage}, time.Minute)
	sort := inventoryOp(writer, "SORT", 1000, 100, inventory.Output{GradeID: ident(7), Grams: 900})
	inventorySend(t, f, writer, sort, "")
	shrink := inventoryOp(writer, "SHRINKAGE", 300, 300)
	inventorySend(t, f, writer, shrink, "")
	inventoryStock(t, f, ident(7), 1083000)
	ledgerCount(t, f, "customer_receivable_cutovers", 0)
	ledgerCount(t, f, "customer_receivable_effects", 0)
	ledgerCount(t, f, "sales_finals", 0)
}
