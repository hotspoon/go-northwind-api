package integration_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestStockReceipts(t *testing.T) {
	r := setupBusiness(t)
	const path = "/api/v1/stock-receipts"
	if _, err := r.db.Exec("INSERT INTO InventoryBalances(ProductID,PhysicalQty,ReservedQty) VALUES(1,10,3),(3,5,0)"); err != nil {
		t.Fatal(err)
	}
	post := func(role, key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		if token := r.tokens[role]; token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		r.engine.ServeHTTP(response, req)
		return response
	}
	payload := func(ref string, items string) string {
		return fmt.Sprintf(`{"receipt_ref_no":%q,"supplier_id":1,"receipt_date":"2026-11-30","items":%s}`, ref, items)
	}
	const item = `[{"product_id":1,"quantity":20}]`
	body := payload("PO-1", item)
	expectStatus(t, post("", "k", body), 401)
	for _, role := range []string{"owner", "sales1"} {
		expectStatus(t, post(role, "k", body), 403)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", path, r.tokens["sales1"], ""), 403)
	expectStatus(t, post("admin", "", body), 400)
	for _, bad := range []string{
		strings.Replace(body, "2026-11-30", "2026-02-30", 1),
		strings.Replace(body, `"supplier_id":1`, `"supplier_id":2`, 1),
		payload("PO-1", `[]`),
		payload("PO-1", `[{"product_id":1,"quantity":0}]`),
		payload("PO-1", `[{"product_id":1,"quantity":1.5}]`),
		payload("PO-1", `[{"product_id":1,"quantity":1},{"product_id":1,"quantity":2}]`),
		payload("PO-1", `[{"product_id":1,"quantity":20},{"product_id":2,"quantity":1}]`),
	} {
		expectStatus(t, post("admin", "k", bad), 400)
	}
	var responses [2]*httptest.ResponseRecorder
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range responses {
		wg.Add(1)
		go func(i int) { defer wg.Done(); <-start; responses[i] = post("admin", "k", body) }(i)
	}
	close(start)
	wg.Wait()
	for _, resp := range responses {
		expectStatus(t, resp, 201)
	}
	if responses[0].Body.String() != responses[1].Body.String() {
		t.Fatal("replay changed response")
	}
	expectStatus(t, post("admin", "k", payload("PO-2", item)), 409)
	expectStatus(t, post("admin", "another-key", body), 409)
	if _, err := r.db.Exec(`CREATE FUNCTION fail_receipt_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit unavailable'; END; $$;
 CREATE TRIGGER fail_receipt_audit BEFORE INSERT ON AuditLogs FOR EACH ROW EXECUTE FUNCTION fail_receipt_audit()`); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, post("admin", "rollback", payload("PO-2", item)), 500)
	var headers, items, mutations, keys, audits, physical, reserved int
	err := r.db.QueryRow(`SELECT (SELECT COUNT(*) FROM StockReceipts),(SELECT COUNT(*) FROM StockReceiptItems),
 (SELECT COUNT(*) FROM InventoryMutations WHERE MutationType='RECEIPT' AND DeltaPhysicalQty=20 AND DeltaReservedQty=0 AND PhysicalAfter=30 AND ReservedAfter=3 AND ActorUserID=1),
 (SELECT COUNT(*) FROM IdempotencyKeys),(SELECT COUNT(*) FROM AuditLogs WHERE Action='stock_receipt.created'),
 PhysicalQty,ReservedQty FROM InventoryBalances WHERE ProductID=1`).Scan(&headers, &items, &mutations, &keys, &audits, &physical, &reserved)
	if err != nil || headers != 1 || items != 1 || mutations != 1 || keys != 1 || audits != 1 || physical != 30 || reserved != 3 {
		t.Fatalf("receipt state: %d %d %d %d %d %d %d (%v)", headers, items, mutations, keys, audits, physical, reserved, err)
	}
	list := accountRequest(t, r.authTestRuntime, "GET", path+"?limit=1", r.tokens["owner"], "")
	expectStatus(t, list, 200)
	if !strings.Contains(list.Body.String(), `"receipt_ref_no":"PO-1"`) {
		t.Fatal("receipt missing from list")
	}
	empty := accountRequest(t, r.authTestRuntime, "GET", path+"?offset=1", r.tokens["admin"], "")
	expectStatus(t, empty, 200)
	if empty.Body.String() != "[]" {
		t.Fatal("expected empty page")
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", path+"?limit=101", r.tokens["admin"], ""), 400)
}
