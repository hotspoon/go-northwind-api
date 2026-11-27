package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"northwind-api/internal/migrations"
	"northwind-api/internal/models"
)

func TestInventoryList(t *testing.T) {
	r := setupBusiness(t)
	const path = "/api/v1/inventory"
	if _, err := r.db.Exec(`UPDATE Products SET ReorderLevel=7 WHERE ProductID=1;
 INSERT INTO InventoryBalances(ProductID,PhysicalQty,ReservedQty) VALUES (1,10,3),(2,0,0);
 INSERT INTO Products(ProductID,ProductName,ReorderLevel,Discontinued) VALUES (4,'Above minimum',2,'0');
 INSERT INTO InventoryBalances(ProductID,PhysicalQty,ReservedQty) VALUES (4,5,0);`); err != nil {
		t.Fatal(err)
	}
	get := func(query, role string, status int) []models.InventoryItem {
		t.Helper()
		response := accountRequest(t, r.authTestRuntime, "GET", path+query, r.tokens[role], "")
		expectStatus(t, response, status)
		if status != 200 {
			return nil
		}
		var items []models.InventoryItem
		if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil || items == nil {
			t.Fatalf("expected JSON array: %s (%v)", response.Body.String(), err)
		}
		return items
	}
	get("", "", 401)
	get("", "sales1", 403)
	for _, query := range []string{"?low_stock=", "?low_stock=yes", "?is_active=1", "?limit=0", "?limit=101", "?limit=", "?offset=-1", "?offset=nan"} {
		get(query, "admin", 400)
	}
	all := get("", "owner", 200)
	if len(all) != 4 {
		t.Fatalf("count=%d", len(all))
	}
	first := all[0]
	if first.ProductID != 1 || !first.IsActive || !first.InventoryReady || first.PhysicalQty == nil || *first.PhysicalQty != 10 || first.ReservedQty == nil || *first.ReservedQty != 3 || first.AvailableQty == nil || *first.AvailableQty != 7 || first.IsLowStock == nil || !*first.IsLowStock || first.MinStockQty != 7 {
		t.Fatalf("unexpected first item: %+v", first)
	}
	zero := all[1]
	if zero.IsActive || !zero.InventoryReady || zero.AvailableQty == nil || *zero.AvailableQty != 0 {
		t.Fatalf("unexpected zero saldo: %+v", zero)
	}
	missing := all[2]
	if missing.InventoryReady || missing.PhysicalQty != nil || missing.ReservedQty != nil || missing.AvailableQty != nil || missing.IsLowStock != nil {
		t.Fatalf("unexpected missing saldo: %+v", missing)
	}
	for _, tc := range []struct {
		query string
		ids   []int64
	}{
		{"?low_stock=true", []int64{1, 2}}, {"?low_stock=false", []int64{4}}, {"?is_active=false", []int64{2}},
		{"?is_active=true&low_stock=true", []int64{1}}, {"?limit=1&offset=2", []int64{3}}, {"?offset=4", nil},
	} {
		items := get(tc.query, "admin", 200)
		if len(items) != len(tc.ids) {
			t.Fatalf("%s: count=%d want=%d", tc.query, len(items), len(tc.ids))
		}
		for i, id := range tc.ids {
			if items[i].ProductID != id {
				t.Fatalf("%s: item %d has ID %d want %d", tc.query, i, items[i].ProductID, id)
			}
		}
	}
}

func TestInventoryOpeningMigrationReplay(t *testing.T) {
	r := setupBusiness(t)
	const filename = "007_seed_inventory_opening_from_products.sql"
	data, err := os.ReadFile(filepath.Join("..", "..", "migrations", filename))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, filename), data, 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrations.Run(context.Background(), r.db, dir); err != nil {
			t.Fatal(err)
		}
	}
	var balances, events, matched int
	if err := r.db.QueryRow(`SELECT
 (SELECT COUNT(*) FROM InventoryBalances),
 (SELECT COUNT(*) FROM InventoryMutations WHERE MutationType='OPENING'),
 (SELECT COUNT(*) FROM InventoryBalances b JOIN Products p ON p.ProductID=b.ProductID
 JOIN InventoryMutations m ON m.ProductID=b.ProductID AND m.MutationType='OPENING'
 WHERE b.PhysicalQty=p.UnitsInStock AND b.ReservedQty=0 AND m.DeltaPhysicalQty=b.PhysicalQty AND m.PhysicalAfter=b.PhysicalQty AND m.ReservedAfter=0)`).Scan(&balances, &events, &matched); err != nil {
		t.Fatal(err)
	}
	if balances != 3 || events != 3 || matched != 3 {
		t.Fatalf("balances=%d events=%d matched=%d", balances, events, matched)
	}
}
