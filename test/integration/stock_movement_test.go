package integration_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"northwind-api/internal/models"
)

func TestStockMovements(t *testing.T) {
	r := setupBusiness(t)
	const path = "/api/v1/stock-movements"
	if _, err := r.db.Exec(`INSERT INTO InventoryBalances(ProductID,PhysicalQty,ReservedQty) VALUES(1,10,0);
 INSERT INTO InventoryMutations(ProductID,MutationType,DeltaPhysicalQty,PhysicalAfter,ReservedAfter,ReferenceType,ReferenceID,CreatedAt)
 VALUES(1,'OPENING',10,10,0,'Opening','PRODUCT-1','2026-11-29T16:59:59.999Z')`); err != nil {
		t.Fatal(err)
	}
	post := func(path, key, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+r.tokens["admin"])
		req.Header.Set("Idempotency-Key", key)
		response := httptest.NewRecorder()
		r.engine.ServeHTTP(response, req)
		expectStatus(t, response, 201)
		return response
	}
	var receipt models.ReceiptResult
	response := post("stock-receipts", "movement-receipt", `{"receipt_ref_no":"RM1","supplier_id":1,"receipt_date":"2026-11-30","items":[{"product_id":1,"quantity":20}]}`)
	decodeJSON(t, response.Body.Bytes(), &receipt)
	var adjustment models.AdjustmentResult
	response = post("stock-adjustments", "movement-adjustment", fmt.Sprintf(`{"adjustment_ref_no":"AM1","adjustment_date":"2026-11-30","source_receipt_id":%d,"reason":"Koreksi","items":[{"product_id":1,"delta_qty":-2}]}`, receipt.ID))
	decodeJSON(t, response.Body.Bytes(), &adjustment)
	// Waktu yang sama menguji tie-break dan batas hari Jakarta secara deterministik.
	if _, err := r.db.Exec(`UPDATE InventoryMutations SET CreatedAt='2026-11-29T17:00:00.000Z' WHERE MutationType IN ('RECEIPT','ADJUSTMENT_MINUS')`); err != nil {
		t.Fatal(err)
	}
	get := func(role, query string, status int) []models.StockMovement {
		t.Helper()
		response := accountRequest(t, r.authTestRuntime, "GET", path+query, r.tokens[role], "")
		expectStatus(t, response, status)
		if status != 200 {
			return nil
		}
		var items []models.StockMovement
		decodeJSON(t, response.Body.Bytes(), &items)
		if items == nil {
			t.Fatal("expected array")
		}
		return items
	}
	get("", "", 401)
	get("sales1", "", 403)
	for _, q := range []string{"?product_id=0", "?product_id=", "?mutation_type=bad", "?date_from=2026-02-30", "?date_to=", "?date_from=2026-12-01&date_to=2026-11-30", "?limit=101", "?offset=-1"} {
		get("admin", q, 400)
	}
	items := get("owner", "?product_id=1&date_from=2026-11-30&date_to=2026-11-30", 200)
	if len(items) != 2 {
		t.Fatalf("expected 2 movements within Jakarta date, got %d", len(items))
	}
	correction, received := items[0], items[1]
	if correction.ID <= received.ID || correction.Type != "ADJUSTMENT_MINUS" || correction.DeltaPhysicalQty != -2 || correction.ReferenceID != fmt.Sprint(adjustment.ID) || correction.ReferenceType != "StockAdjustment" || correction.ActorUserID == nil || *correction.ActorUserID != 1 || correction.Note == nil || *correction.Note != "Koreksi" {
		t.Fatalf("unexpected correction: %+v", correction)
	}
	if received.Type != "RECEIPT" || received.ReferenceID != fmt.Sprint(receipt.ID) || received.ReferenceType != "StockReceipt" || received.DeltaPhysicalQty != 20 || received.PhysicalAfter != 30 || received.ProductName != "Active" {
		t.Fatalf("unexpected receipt: %+v", received)
	}
	var physical, reserved int64
	if err := r.db.QueryRow("SELECT PhysicalQty,ReservedQty FROM InventoryBalances WHERE ProductID=1").Scan(&physical, &reserved); err != nil {
		t.Fatal(err)
	}
	if physical != 28 || correction.PhysicalAfter != physical || correction.ReservedAfter != reserved || correction.DeltaReservedQty != 0 {
		t.Fatal("movement does not reconcile with balance")
	}
	opening := get("admin", "?mutation_type=OPENING&date_to=2026-11-29", 200)
	if len(opening) != 1 || opening[0].ActorUserID != nil || opening[0].PhysicalAfter != 10 {
		t.Fatalf("unexpected opening: %+v", opening)
	}
	page := get("admin", "?limit=1&offset=1", 200)
	if len(page) != 1 || page[0].ID != received.ID {
		t.Fatalf("unexpected page: %+v", page)
	}
	if items := get("admin", "?product_id=2", 200); len(items) != 0 {
		t.Fatalf("unexpected items: %+v", items)
	}
}
