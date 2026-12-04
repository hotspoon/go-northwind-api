package integration_test

import (
	"fmt"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"northwind-api/internal/models"
)

const draftPath = "/api/v1/sales-orders"
const draftPayload = `{"customer_id":"own","required_date":"2099-12-31","shipping_address":{"name":"Shop","address":"Street","city":"Jakarta","country":"Indonesia"},"items":[{"product_id":1,"quantity":3},{"product_id":3,"quantity":1}]}`

func setupDraft(t *testing.T) businessRuntime {
	t.Helper()
	r := setupBusiness(t)
	if _, err := r.db.Exec(`UPDATE Products SET UnitPriceRp=101,UnitName='unit' WHERE ProductID=1;
 UPDATE Products SET UnitPriceRp=50,UnitName='unit' WHERE ProductID=3;
 INSERT INTO InventoryBalances(ProductID,PhysicalQty,ReservedQty) VALUES(1,3,1)`); err != nil {
		t.Fatal(err)
	}
	return r
}

func draftRequest(r businessRuntime, role, method, path, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if token := r.tokens[role]; token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	out := httptest.NewRecorder()
	r.engine.ServeHTTP(out, req)
	return out
}

func TestDraftCreate(t *testing.T) {
	r := setupDraft(t)
	post := func(role, key, payload string, want int) *httptest.ResponseRecorder {
		t.Helper()
		out := draftRequest(r, role, "POST", draftPath, key, payload)
		expectStatus(t, out, want)
		return out
	}
	post("", "key", draftPayload, 401)
	post("owner", "key", draftPayload, 403)
	post("admin", "", draftPayload, 400)
	privileged := strings.Replace(draftPayload, `"quantity":3`, `"quantity":3,"discount_bps":5000`, 1)
	post("sales1", "key", privileged, 403)
	post("sales1", "key", strings.Replace(draftPayload, `"customer_id"`, `"shipping_cost_rp":0,"customer_id"`, 1), 403)
	for _, bad := range []string{
		strings.Replace(draftPayload, "2099-12-31", "2000-01-01", 1),
		strings.Replace(draftPayload, `"own"`, `"missing"`, 1),
		strings.Replace(draftPayload, `"product_id":3`, `"product_id":2`, 1),
		strings.Replace(draftPayload, `"product_id":3`, `"product_id":1`, 1),
		strings.Replace(draftPayload, `"quantity":3`, `"quantity":9223372036854775807`, 1),
		strings.Replace(draftPayload, `"quantity":3`, `"quantity":3,"unit_price_rp":0`, 1),
	} {
		post("admin", "key", bad, 400)
	}
	if _, err := r.db.Exec(`CREATE FUNCTION fail_draft_item() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'item failed'; END; $$;
 CREATE TRIGGER fail_draft_item BEFORE INSERT ON SalesOrderItems FOR EACH ROW WHEN (NEW.ProductID=3) EXECUTE FUNCTION fail_draft_item()`); err != nil {
		t.Fatal(err)
	}
	post("admin", "key", privileged, 500)
	if _, err := r.db.Exec("DROP TRIGGER fail_draft_item ON SalesOrderItems"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`CREATE FUNCTION fail_draft_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit failed'; END; $$;
 CREATE TRIGGER fail_draft_audit BEFORE INSERT ON AuditLogs FOR EACH ROW WHEN (NEW.Action='sales_order.created') EXECUTE FUNCTION fail_draft_audit()`); err != nil {
		t.Fatal(err)
	}
	post("admin", "key", privileged, 500)
	if _, err := r.db.Exec("DROP TRIGGER fail_draft_audit ON AuditLogs"); err != nil {
		t.Fatal(err)
	}
	privileged = strings.Replace(privileged, `"customer_id"`, `"shipping_cost_rp":10,"customer_id"`, 1)
	first := post("admin", "key", privileged, 201)
	replay := post("admin", "key", privileged, 201)
	if first.Body.String() != replay.Body.String() {
		t.Fatal("replay mismatch")
	}
	post("admin", "key", draftPayload, 409)
	var result models.DraftResult
	decodeJSON(t, first.Body.Bytes(), &result)
	if result.ID == 0 || result.Status != "Draft" || result.Version != 1 || result.SalesUserID != 1 || result.CustomerNameSnapshot != "Own" || len(result.Items) != 2 || result.Items[0].UnitPriceRp != 101 || result.ItemsSubtotalRp != 353 || result.ItemsDiscountRp != 152 || result.GrandTotalRp != 211 || len(result.Warnings) != 2 || result.Warnings[0].Code != "insufficient_stock" || result.Warnings[1].Code != "balance_missing" {
		t.Fatalf("unexpected draft: %+v", result)
	}
	var headers, items, audit, keys, mutations, physical, reserved int
	if err := r.db.QueryRow(`SELECT (SELECT COUNT(*) FROM SalesOrders),(SELECT COUNT(*) FROM SalesOrderItems),
 (SELECT COUNT(*) FROM AuditLogs WHERE Action='sales_order.created'),(SELECT COUNT(*) FROM IdempotencyKeys),
 (SELECT COUNT(*) FROM InventoryMutations),PhysicalQty,ReservedQty FROM InventoryBalances WHERE ProductID=1`).Scan(&headers, &items, &audit, &keys, &mutations, &physical, &reserved); err != nil {
		t.Fatal(err)
	}
	if headers != 1 || items != 2 || audit != 1 || keys != 1 || mutations != 0 || physical != 3 || reserved != 1 {
		t.Fatal("unexpected persisted draft or stock changes")
	}
	var salesDraft models.DraftResult
	out := post("sales1", "key", draftPayload, 201)
	decodeJSON(t, out.Body.Bytes(), &salesDraft)
	if salesDraft.SalesUserID != 2 || salesDraft.GrandTotalRp != 353 {
		t.Fatal("wrong owner or sales totals")
	}
}

func TestDraftDetailOwnership(t *testing.T) {
	r := setupDraft(t)
	out := draftRequest(r, "sales1", "POST", draftPath, "create", draftPayload)
	expectStatus(t, out, 201)
	var created models.DraftResult
	decodeJSON(t, out.Body.Bytes(), &created)
	path := draftPath + "/" + strconv.FormatInt(created.ID, 10)
	for _, role := range []string{"sales1", "admin", "owner"} {
		out := draftRequest(r, role, "GET", path, "", "")
		expectStatus(t, out, 200)
		var detail models.SalesOrderDetail
		decodeJSON(t, out.Body.Bytes(), &detail)
		if !reflect.DeepEqual(detail, created.SalesOrderDetail) {
			t.Fatalf("%s: persisted detail differs: %+v", role, detail)
		}
	}
	denied := draftRequest(r, "sales2", "GET", path, "", "")
	expectStatus(t, denied, 404)
	missing := draftRequest(r, "sales2", "GET", draftPath+"/999", "", "")
	expectStatus(t, missing, 404)
	if denied.Body.String() != missing.Body.String() {
		t.Fatal("out-of-scope order disclosed")
	}
	expectStatus(t, draftRequest(r, "", "GET", path, "", ""), 401)
	expectStatus(t, draftRequest(r, "admin", "GET", draftPath+"/0", "", ""), 400)
}

func TestDraftUpdateVersionAndSnapshots(t *testing.T) {
	r := setupDraft(t)
	first := strings.Replace(draftPayload, `,{"product_id":3,"quantity":1}`, "", 1)
	out := draftRequest(r, "sales1", "POST", draftPath, "draft", first)
	expectStatus(t, out, 201)
	var created models.DraftResult
	decodeJSON(t, out.Body.Bytes(), &created)
	path := draftPath + "/" + strconv.FormatInt(created.ID, 10)
	versioned := func(version int, payload string) string {
		return fmt.Sprintf(`{"version":%d,%s`, version, strings.TrimPrefix(payload, "{"))
	}
	put := func(role, payload string, want int) *httptest.ResponseRecorder {
		t.Helper()
		out := draftRequest(r, role, "PUT", path, "", payload)
		expectStatus(t, out, want)
		return out
	}
	put("owner", versioned(1, first), 403)
	put("sales2", versioned(1, first), 404)
	put("sales1", first, 400)
	put("sales1", versioned(1, strings.Replace(first, `"customer_id"`, `"shipping_cost_rp":null,"customer_id"`, 1)), 403)
	put("sales1", versioned(1, strings.Replace(first, `"quantity":3`, `"quantity":3,"discount_bps":null`, 1)), 403)
	priced := strings.Replace(first, `"quantity":3`, `"quantity":3,"discount_bps":5000`, 1)
	priced = strings.Replace(priced, `"customer_id"`, `"shipping_cost_rp":10,"customer_id"`, 1)
	put("admin", versioned(1, priced), 200)
	if _, err := r.db.Exec(`UPDATE Products SET UnitPriceRp=999,ProductName='Renamed',UnitName='new' WHERE ProductID=1;
 UPDATE Products SET UnitPriceRp=75 WHERE ProductID=3;
 UPDATE Customers SET CompanyName='Renamed customer' WHERE CustomerID='own';
 CREATE FUNCTION fail_draft_update_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit failed'; END; $$;
 CREATE TRIGGER fail_draft_update_audit BEFORE INSERT ON AuditLogs FOR EACH ROW WHEN (NEW.Action='sales_order.updated') EXECUTE FUNCTION fail_draft_update_audit()`); err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(draftPayload, `"quantity":3`, `"quantity":2`, 1)
	put("sales1", versioned(2, updated), 500)
	get := func() models.SalesOrderDetail {
		t.Helper()
		out := draftRequest(r, "admin", "GET", path, "", "")
		expectStatus(t, out, 200)
		var detail models.SalesOrderDetail
		decodeJSON(t, out.Body.Bytes(), &detail)
		return detail
	}
	if got := get(); got.Version != 2 || len(got.Items) != 1 || got.Items[0].Quantity != 3 {
		t.Fatalf("failed rollback: %+v", got)
	}
	if _, err := r.db.Exec("DROP TRIGGER fail_draft_update_audit ON AuditLogs"); err != nil {
		t.Fatal(err)
	}
	out = put("sales1", versioned(2, updated), 200)
	var result models.DraftResult
	decodeJSON(t, out.Body.Bytes(), &result)
	if result.Version != 3 || result.OrderDate != created.OrderDate || result.SalesUserID != created.SalesUserID || result.CustomerNameSnapshot != "Own" || len(result.Items) != 2 ||
		result.Items[0].UnitPriceRp != 101 || result.Items[0].ProductNameSnapshot != "Active" || result.Items[0].UnitNameSnapshot == nil || *result.Items[0].UnitNameSnapshot != "unit" || result.Items[1].UnitPriceRp != 75 ||
		result.Items[0].DiscountBps != 5000 || result.ShippingCostRp != 10 || result.ItemsSubtotalRp != 277 || result.ItemsDiscountRp != 101 || result.GrandTotalRp != 186 {
		t.Fatalf("unexpected updated draft: %+v", result)
	}
	put("sales1", versioned(2, updated), 409)
	var codes [2]int
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = draftRequest(r, "sales1", "PUT", path, "", versioned(3, updated)).Code
		}(i)
	}
	wg.Wait()
	if codes != [2]int{200, 409} && codes != [2]int{409, 200} {
		t.Fatalf("unexpected concurrent status: %v", codes)
	}
	if _, err := r.db.Exec("UPDATE SalesOrders SET Status='Confirmed',ConfirmedAt='2026-12-01T00:00:00.000Z' WHERE SalesOrderID=$1", created.ID); err != nil {
		t.Fatal(err)
	}
	put("admin", versioned(4, updated), 409)
	var mutations, physical, reserved, audits int
	if err := r.db.QueryRow(`SELECT (SELECT COUNT(*) FROM InventoryMutations),PhysicalQty,ReservedQty,
 (SELECT COUNT(*) FROM AuditLogs WHERE Action='sales_order.updated') FROM InventoryBalances WHERE ProductID=1`).Scan(&mutations, &physical, &reserved, &audits); err != nil {
		t.Fatal(err)
	}
	if mutations != 0 || physical != 3 || reserved != 1 || audits != 3 {
		t.Fatal("unexpected stock or audit changes")
	}
}
