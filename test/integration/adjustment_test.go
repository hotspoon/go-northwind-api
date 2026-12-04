package integration_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestStockAdjustments(t *testing.T) {
	r := setupBusiness(t)
	const path = "/api/v1/stock-adjustments"
	if _, err := r.db.Exec(`INSERT INTO InventoryBalances(ProductID,PhysicalQty,ReservedQty)VALUES(1,10,3),(2,4,0);
 INSERT INTO StockReceipts(ReceiptRefNo,SupplierID,ReceiptDate,CreatedByUserID)VALUES('source',1,'2026-11-30',1);
 INSERT INTO StockReceiptItems(StockReceiptID,ProductID,Quantity)VALUES(1,1,10)`); err != nil {
		t.Fatal(err)
	}
	body := func(ref string, delta int) string {
		return fmt.Sprintf(`{"adjustment_ref_no":%q,"adjustment_date":"2026-11-30","reason":"Koreksi hitung","source_receipt_id":1,"items":[{"product_id":1,"delta_qty":%d}]}`, ref, delta)
	}
	post := func(role, key, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		if token := r.tokens[role]; token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		r.engine.ServeHTTP(response, req)
		return response
	}
	expectStatus(t, post("", "k", body("A", 2)), 401)
	for _, role := range []string{"sales1", "owner"} {
		expectStatus(t, post(role, "k", body("A", 2)), 403)
	}
	for _, bad := range []string{body("A", 0), strings.Replace(body("A", 2), "Koreksi hitung", " ", 1), strings.Replace(body("A", 2), `"product_id":1`, `"product_id":2`, 1), strings.Replace(body("A", 2), `"source_receipt_id":1`, `"source_receipt_id":999`, 1)} {
		expectStatus(t, post("admin", "k", bad), 400)
	}
	first := post("admin", "k", body("A", 2))
	expectStatus(t, first, 201)
	replay := post("admin", "k", body("A", 2))
	expectStatus(t, replay, 201)
	if first.Body.String() != replay.Body.String() {
		t.Fatal("response changed on replay")
	}
	expectStatus(t, post("admin", "k", body("A", 3)), 409)
	expectStatus(t, post("admin", "new", body("A", 2)), 409)
	// Dua pengurangan masing-masing cukup secara terpisah. Hanya satu boleh mencapai batas.
	var wg sync.WaitGroup
	var results [2]int
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ref := fmt.Sprintf("B%d", i)
			results[i] = post("admin", ref, body(ref, -9)).Code
		}(i)
	}
	wg.Wait()
	if !(results == [2]int{201, 409} || results == [2]int{409, 201}) {
		t.Fatalf("concurrent status: %v", results)
	}
	invalidBatch := `{"adjustment_ref_no":"batch","adjustment_date":"2026-11-30","reason":"uji","items":[{"product_id":2,"delta_qty":1},{"product_id":1,"delta_qty":-1}]}`
	expectStatus(t, post("admin", "batch", invalidBatch), 409)
	if _, err := r.db.Exec(`CREATE FUNCTION fail_adjustment_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit unavailable'; END; $$;
 CREATE TRIGGER fail_adjustment_audit BEFORE INSERT ON AuditLogs FOR EACH ROW EXECUTE FUNCTION fail_adjustment_audit()`); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, post("admin", "audit", body("Audit", 1)), 500)
	var physical, reserved, other, headers, items, mutations, audits, keys, sourceQty int
	err := r.db.QueryRow(`SELECT PhysicalQty,ReservedQty,(SELECT PhysicalQty FROM InventoryBalances WHERE ProductID=2),
 (SELECT COUNT(*) FROM StockAdjustments WHERE SourceReceiptID=1),(SELECT COUNT(*) FROM StockAdjustmentItems),
 (SELECT COUNT(*) FROM InventoryMutations WHERE (MutationType='ADJUSTMENT_PLUS' AND DeltaPhysicalQty=2 OR MutationType='ADJUSTMENT_MINUS' AND DeltaPhysicalQty=-9) AND DeltaReservedQty=0),
 (SELECT COUNT(*) FROM AuditLogs WHERE Action='stock_adjustment.created'),(SELECT COUNT(*) FROM IdempotencyKeys),
 (SELECT Quantity FROM StockReceiptItems WHERE StockReceiptID=1 AND ProductID=1)
 FROM InventoryBalances WHERE ProductID=1`).Scan(&physical, &reserved, &other, &headers, &items, &mutations, &audits, &keys, &sourceQty)
	if err != nil || physical != 3 || reserved != 3 || other != 4 || headers != 2 || items != 2 || mutations != 2 || audits != 2 || keys != 2 || sourceQty != 10 {
		t.Fatalf("unexpected adjustment state: %v %v", []int{physical, reserved, other, headers, items, mutations, audits, keys, sourceQty}, err)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", path, r.tokens["sales1"], ""), 403)
	listing := accountRequest(t, r.authTestRuntime, "GET", path+"?limit=1", r.tokens["owner"], "")
	expectStatus(t, listing, 200)
	if !strings.Contains(listing.Body.String(), `"source_receipt_id":1`) {
		t.Fatal(listing.Body.String())
	}
}
