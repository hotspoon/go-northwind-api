package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"northwind-api/internal/models"
)

func productPayload(price int64) string {
	return fmt.Sprintf(`{"product_name":"  Beras 5 kg  ","category_id":1,"supplier_id":1,"unit_name":" karung ","unit_price_rp":%d,"min_stock_qty":5}`, price)
}
func createTestProduct(t *testing.T, r businessRuntime, price int64) models.Product {
	t.Helper()
	out := accountRequest(t, r.authTestRuntime, "POST", "/api/v1/products", r.tokens["admin"], productPayload(price))
	expectStatus(t, out, 201)
	var product models.Product
	decodeJSON(t, out.Body.Bytes(), &product)
	return product
}
func readProduct(t *testing.T, r businessRuntime, id int64) models.Product {
	t.Helper()
	out := accountRequest(t, r.authTestRuntime, "GET", fmt.Sprintf("/api/v1/products/%d", id), r.tokens["admin"], "")
	expectStatus(t, out, 200)
	var product models.Product
	decodeJSON(t, out.Body.Bytes(), &product)
	return product
}

func TestProductCreateIntegerMoneyZeroInventoryAndAudit(t *testing.T) {
	r := setupBusiness(t)
	p := createTestProduct(t, r, 9007199254740993)
	if p.ProductID <= 3 || p.UnitPriceRp == nil || *p.UnitPriceRp != 9007199254740993 || p.ProductName != "Beras 5 kg" || p.UnitName == nil || *p.UnitName != "karung" || !p.IsActive || !p.CatalogReady || !p.InventoryReady || p.PhysicalQty == nil || *p.PhysicalQty != 0 || *p.ReservedQty != 0 || *p.AvailableQty != 0 || p.IsLowStock == nil || !*p.IsLowStock {
		t.Fatalf("unexpected product %+v", p)
	}
	var actor int
	var data string
	if err := r.db.QueryRow("SELECT ActorUserID,MetadataJSON FROM AuditLogs WHERE Action='product.created' AND ObjectID=$1", fmt.Sprint(p.ProductID)).Scan(&actor, &data); err != nil || actor != 1 {
		t.Fatal("audit actor", err)
	}
	var audit struct {
		Before *models.Product `json:"before"`
		After  models.Product  `json:"after"`
	}
	decodeJSON(t, []byte(data), &audit)
	if audit.Before != nil || audit.After.UnitPriceRp == nil || *audit.After.UnitPriceRp != 9007199254740993 {
		t.Fatal("invalid audit", data)
	}
	if got := readProduct(t, r, p.ProductID); got.UnitPriceRp == nil || *got.UnitPriceRp != 9007199254740993 {
		t.Fatal("money precision lost")
	}
	out := accountRequest(t, r.authTestRuntime, "POST", "/api/v1/products", r.tokens["admin"], strings.Replace(productPayload(0), `"min_stock_qty":5`, `"min_stock_qty":0`, 1))
	expectStatus(t, out, 201)
	var zero models.Product
	decodeJSON(t, out.Body.Bytes(), &zero)
	if zero.UnitPriceRp == nil || *zero.UnitPriceRp != 0 || zero.MinStockQty != 0 {
		t.Fatal("explicit zeros rejected")
	}
}

func TestProductLegacyPriceUnitAndInventoryAreNotInferred(t *testing.T) {
	r := setupBusiness(t)
	if _, err := r.db.Exec("UPDATE Products SET UnitPrice=18.75,QuantityPerUnit='10 boxes x 20 bags',UnitsInStock=999,ReorderLevel=3 WHERE ProductID=1"); err != nil {
		t.Fatal(err)
	}
	p := readProduct(t, r, 1)
	if p.UnitPriceRp != nil || p.UnitName != nil || p.CatalogReady || p.InventoryReady || p.PhysicalQty != nil || p.AvailableQty != nil || !p.IsActive {
		t.Fatalf("legacy inferred %+v", p)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", "/api/v1/products/1/active", r.tokens["admin"], `{"is_active":true}`), 409)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/products/1", r.tokens["admin"], productPayload(75000)), 200)
	p = readProduct(t, r, 1)
	if !p.CatalogReady || p.InventoryReady || *p.UnitPriceRp != 75000 {
		t.Fatal("manual setup failed", p)
	}
	var oldPrice string
	var oldUnit string
	var oldStock int
	if err := r.db.QueryRow("SELECT CAST(UnitPrice AS TEXT),QuantityPerUnit,UnitsInStock FROM Products WHERE ProductID=1").Scan(&oldPrice, &oldUnit, &oldStock); err != nil || oldPrice != "18.75" || oldUnit != "10 boxes x 20 bags" || oldStock != 999 {
		t.Fatal("legacy changed", oldPrice, oldUnit, oldStock, err)
	}
}

func TestProductStrictPayloadAndFieldValidation(t *testing.T) {
	r := setupBusiness(t)
	valid := productPayload(75000)
	invalid := []string{`{}`, `null`, valid + `{}`, strings.Replace(valid, `"product_name":"  Beras 5 kg  "`, `"product_name":"  "`, 1), strings.Replace(valid, `"unit_name":" karung "`, `"unit_name":" "`, 1), strings.Replace(valid, `"unit_price_rp":75000`, `"unit_price_rp":1.5`, 1), strings.Replace(valid, `"unit_price_rp":75000`, `"unit_price_rp":1e3`, 1), strings.Replace(valid, `"unit_price_rp":75000`, `"unit_price_rp":"75000"`, 1), strings.Replace(valid, `"unit_price_rp":75000`, `"unit_price_rp":null`, 1), strings.Replace(valid, `"unit_price_rp":75000`, `"unit_price_rp":-1`, 1), strings.Replace(valid, `"unit_price_rp":75000`, `"unit_price_rp":9223372036854775808`, 1), strings.Replace(valid, `"min_stock_qty":5`, `"min_stock_qty":-1`, 1), strings.Replace(valid, `"category_id":1`, `"category_id":0`, 1), strings.Replace(valid, `"unit_name":" karung "`, `"unit_name":"`+strings.Repeat("a", 51)+`"`, 1), strings.Replace(valid, `"product_name":"  Beras 5 kg  "`, `"product_name":"`+strings.Repeat("a", 201)+`"`, 1)}
	for _, field := range []string{"units_in_stock", "units_on_order", "physical_qty", "reserved_qty", "available_qty", "unit_price", "quantity_per_unit", "discontinued", "product_id", "unknown"} {
		for _, value := range []string{"0", "null"} {
			invalid = append(invalid, strings.TrimSuffix(valid, "}")+`,"`+field+`":`+value+`}`)
		}
	}
	for i, body := range invalid {
		out := accountRequest(t, r.authTestRuntime, "POST", "/api/v1/products", r.tokens["admin"], body)
		if out.Code != 400 {
			t.Fatalf("case=%d status=%d body=%s", i, out.Code, out.Body.String())
		}
	}
	for _, path := range []string{"/api/v1/products/0", "/api/v1/products/-1", "/api/v1/products/not-an-id", "/api/v1/products/9223372036854775808"} {
		expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", path, r.tokens["admin"], ""), 400)
		expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", path, r.tokens["sales1"], ""), 400)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/products/999", r.tokens["admin"], valid), 404)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "DELETE", "/api/v1/products/999", r.tokens["admin"], ""), 404)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", "/api/v1/products/999/active", r.tokens["admin"], `{"is_active":false}`), 404)
	for _, body := range []string{`{}`, `{"is_active":null}`, `{"is_active":"true"}`, `{"is_active":false,"physical_qty":0}`} {
		expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", "/api/v1/products/1/active", r.tokens["admin"], body), 400)
	}
}

func TestProductRelationsAndPermissions(t *testing.T) {
	r := setupBusiness(t)
	valid := productPayload(100)
	for _, field := range []string{"category_id", "supplier_id"} {
		for _, id := range []string{"2", "999"} {
			bad := strings.Replace(valid, `"`+field+`":1`, `"`+field+`":`+id, 1)
			expectStatus(t, accountRequest(t, r.authTestRuntime, "POST", "/api/v1/products", r.tokens["admin"], bad), 400)
			expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/products/1", r.tokens["admin"], bad), 400)
		}
	}
	for _, role := range []string{"sales1", "owner"} {
		for _, op := range []struct{ method, path, body string }{{"POST", "/api/v1/products", valid}, {"PUT", "/api/v1/products/1", valid}, {"PATCH", "/api/v1/products/1/active", `{"is_active":false}`}, {"DELETE", "/api/v1/products/1", ""}} {
			expectStatus(t, accountRequest(t, r.authTestRuntime, op.method, op.path, r.tokens[role], op.body), 403)
		}
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "POST", "/api/v1/products", "", valid), 401)
	p := createTestProduct(t, r, 100)
	if _, err := r.db.Exec("UPDATE Suppliers SET IsActive=0 WHERE SupplierID=1"); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", fmt.Sprintf("/api/v1/products/%d/active", p.ProductID), r.tokens["admin"], `{"is_active":false}`), 200)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", fmt.Sprintf("/api/v1/products/%d/active", p.ProductID), r.tokens["admin"], `{"is_active":true}`), 409)
}

func TestProductUpdateAndStatusPreserveStockAndHistory(t *testing.T) {
	r := setupBusiness(t)
	if _, err := r.db.Exec(`INSERT INTO InventoryBalances(ProductID,PhysicalQty,ReservedQty)VALUES(1,8,3);UPDATE Products SET UnitPrice=18.75,UnitsInStock=555,UnitsOnOrder=22 WHERE ProductID=1`); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/products/1", r.tokens["admin"], productPayload(75000)), 200)
	p := readProduct(t, r, 1)
	if !p.InventoryReady || *p.PhysicalQty != 8 || *p.ReservedQty != 3 || *p.AvailableQty != 5 || !*p.IsLowStock {
		t.Fatal("stock read incorrect", p)
	}
	for _, value := range []bool{false, false, true, true} {
		expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", "/api/v1/products/1/active", r.tokens["admin"], fmt.Sprintf(`{"is_active":%t}`, value)), 200)
		if !value {
			expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/products/1", r.tokens["sales1"], ""), 404)
			expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/products/1/supplier", r.tokens["sales1"], ""), 404)
		}
	}
	var audits, physical, reserved, legacyStock, legacyOnOrder int
	var price, historyPrice string
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM AuditLogs WHERE ObjectType='product' AND ObjectID='1'`).Scan(&audits); err != nil || audits != 3 {
		t.Fatal("status retry duplicated audit", audits, err)
	}
	if err := r.db.QueryRow(`SELECT b.PhysicalQty,b.ReservedQty,p.UnitsInStock,p.UnitsOnOrder,CAST(p.UnitPrice AS TEXT) FROM Products p JOIN InventoryBalances b ON b.ProductID=p.ProductID WHERE p.ProductID=1`).Scan(&physical, &reserved, &legacyStock, &legacyOnOrder, &price); err != nil || physical != 8 || reserved != 3 || legacyStock != 555 || legacyOnOrder != 22 || price != "18.75" {
		t.Fatal("stock/legacy changed", err)
	}
	if err := r.db.QueryRow("SELECT CAST(UnitPrice AS TEXT) FROM OrderDetails WHERE OrderID=1 AND ProductID=1").Scan(&historyPrice); err != nil || historyPrice != "100" {
		t.Fatal("order history changed", historyPrice, err)
	}
	for _, stock := range []string{"units_in_stock", "units_on_order", "physical_qty", "reserved_qty"} {
		body := strings.TrimSuffix(productPayload(1), "}") + `,"` + stock + `":0}`
		expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/products/1", r.tokens["admin"], body), 400)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "DELETE", "/api/v1/products/1", r.tokens["admin"], ""), 200)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "DELETE", "/api/v1/products/1", r.tokens["admin"], ""), 200)
	p = readProduct(t, r, 1)
	if p.IsActive || *p.PhysicalQty != 8 || *p.ReservedQty != 3 {
		t.Fatal("delete removed or changed inventory")
	}
}

func TestProductAuditFailureRollsBackCreateUpdateAndStatus(t *testing.T) {
	r := setupBusiness(t)
	p := createTestProduct(t, r, 75000)
	if _, err := r.db.Exec(`CREATE FUNCTION fail_product_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced product audit failure'; END; $$;
 CREATE TRIGGER fail_product_audit BEFORE INSERT ON AuditLogs FOR EACH ROW EXECUTE FUNCTION fail_product_audit()`); err != nil {
		t.Fatal(err)
	}
	for _, op := range []struct{ method, path, body string }{{"POST", "/api/v1/products", productPayload(1)}, {"PUT", fmt.Sprintf("/api/v1/products/%d", p.ProductID), productPayload(2)}, {"PATCH", fmt.Sprintf("/api/v1/products/%d/active", p.ProductID), `{"is_active":false}`}} {
		out := accountRequest(t, r.authTestRuntime, op.method, op.path, r.tokens["admin"], op.body)
		expectStatus(t, out, 500)
		if strings.Contains(out.Body.String(), "forced product") {
			t.Fatal("SQL exposed")
		}
	}
	got := readProduct(t, r, p.ProductID)
	if *got.UnitPriceRp != 75000 || !got.IsActive {
		t.Fatal("product rollback failed")
	}
	var products, balances int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM Products").Scan(&products); err != nil || products != 4 {
		t.Fatal("create rollback failed", products, err)
	}
	if err := r.db.QueryRow("SELECT COUNT(*) FROM InventoryBalances").Scan(&balances); err != nil || balances != 1 {
		t.Fatal("inventory rollback failed", balances, err)
	}
}

func TestConcurrentProductUpdatesHaveConsistentAuditChain(t *testing.T) {
	r := setupBusiness(t)
	p := createTestProduct(t, r, 100)
	start := make(chan struct{})
	codes := make(chan int, 2)
	for _, price := range []int64{200, 300} {
		go func(price int64) {
			<-start
			req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/products/%d", p.ProductID), strings.NewReader(productPayload(price)))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+r.tokens["admin"])
			out := httptest.NewRecorder()
			r.engine.ServeHTTP(out, req)
			codes <- out.Code
		}(price)
	}
	close(start)
	for i := 0; i < 2; i++ {
		if code := <-codes; code != 200 {
			t.Fatalf("concurrent status=%d", code)
		}
	}
	rows, err := r.db.Query(`SELECT MetadataJSON FROM AuditLogs WHERE Action='product.updated' AND ObjectID=$1 ORDER BY AuditLogID`, fmt.Sprint(p.ProductID))
	if err != nil {
		t.Fatal(err)
	}
	previous := int64(100)
	count := 0
	for rows.Next() {
		var metadata string
		if err := rows.Scan(&metadata); err != nil {
			t.Fatal(err)
		}
		var audit struct{ Before, After models.Product }
		if err := json.Unmarshal([]byte(metadata), &audit); err != nil {
			t.Fatal(err)
		}
		if audit.Before.UnitPriceRp == nil || *audit.Before.UnitPriceRp != previous {
			t.Fatal("lost update audit chain", metadata)
		}
		previous = *audit.After.UnitPriceRp
		count++
	}
	err = rows.Err()
	rows.Close()
	if err != nil || count != 2 {
		t.Fatal("audit count", count, err)
	}
	if got := readProduct(t, r, p.ProductID); *got.UnitPriceRp != previous || *got.PhysicalQty != 0 {
		t.Fatal("final state mismatch")
	}
}
