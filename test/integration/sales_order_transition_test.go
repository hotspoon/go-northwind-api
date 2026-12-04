package integration_test

import (
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"northwind-api/internal/models"
)

const transitionDraft = `{"customer_id":"own","required_date":"2099-12-31","shipping_address":{"name":"Shop","address":"Street","city":"Jakarta","country":"Indonesia"},"items":[{"product_id":1,"quantity":6}]}`

func transitionOrder(t *testing.T, r businessRuntime, key, payload string) string {
	t.Helper()
	res := draftRequest(r, "sales1", "POST", draftPath, key, payload)
	expectStatus(t, res, 201)
	var order models.DraftResult
	decodeJSON(t, res.Body.Bytes(), &order)
	return draftPath + "/" + strconv.FormatInt(order.ID, 10)
}

func transitionBalance(t *testing.T, r businessRuntime, physical, reserved int64) {
	t.Helper()
	var p, q int64
	if err := r.db.QueryRow("SELECT PhysicalQty,ReservedQty FROM InventoryBalances WHERE ProductID=1").Scan(&p, &q); err != nil {
		t.Fatal(err)
	}
	if p != physical || q != reserved {
		t.Fatalf("saldo fisik=%d reservasi=%d, want %d/%d", p, q, physical, reserved)
	}
}

func TestSalesOrderConfirmAndCancel(t *testing.T) {
	r := setupDraft(t)
	if _, err := r.db.Exec("UPDATE InventoryBalances SET PhysicalQty=10,ReservedQty=0 WHERE ProductID=1"); err != nil {
		t.Fatal(err)
	}
	a, b := transitionOrder(t, r, "a", transitionDraft), transitionOrder(t, r, "b", transitionDraft)
	for _, role := range []string{"sales1", "owner"} {
		expectStatus(t, draftRequest(r, role, "POST", a+"/confirm", "key", "{}"), 403)
	}
	expectStatus(t, draftRequest(r, "", "POST", a+"/confirm", "key", "{}"), 401)
	expectStatus(t, draftRequest(r, "admin", "POST", a+"/confirm", "", "{}"), 400)
	expectStatus(t, draftRequest(r, "admin", "POST", a+"/confirm", "key", "null"), 400)
	var wg sync.WaitGroup
	var codes [2]int
	paths := [2]string{a, b}
	start := make(chan struct{})
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			codes[i] = draftRequest(r, "admin", "POST", paths[i]+"/confirm", "key", "{}").Code
		}(i)
	}
	close(start)
	wg.Wait()
	confirmed, draft := a, b
	if codes == [2]int{409, 200} {
		confirmed, draft = b, a
	} else if codes != [2]int{200, 409} {
		t.Fatalf("concurrency: %v", codes)
	}
	transitionBalance(t, r, 10, 6)
	expectStatus(t, draftRequest(r, "admin", "POST", confirmed+"/confirm", "key", ""), 200)
	expectStatus(t, draftRequest(r, "admin", "POST", confirmed+"/confirm", "new", "{}"), 409)
	expectStatus(t, draftRequest(r, "admin", "POST", confirmed+"/cancel", "cancel", `{"reason":" "}`), 400)
	cancel := `{"reason":"Pelanggan membatalkan"}`
	out := draftRequest(r, "admin", "POST", confirmed+"/cancel", "cancel", cancel)
	expectStatus(t, out, 200)
	retry := draftRequest(r, "admin", "POST", confirmed+"/cancel", "cancel", cancel)
	expectStatus(t, retry, 200)
	if out.Body.String() != retry.Body.String() {
		t.Fatal("response replay berbeda")
	}
	expectStatus(t, draftRequest(r, "admin", "POST", confirmed+"/cancel", "cancel", `{"reason":"Berbeda"}`), 409)
	expectStatus(t, draftRequest(r, "admin", "POST", draft+"/cancel", "cancel", cancel), 200)
	transitionBalance(t, r, 10, 0)
	var reserve, release, events int
	if err := r.db.QueryRow(`SELECT (SELECT count(*) FROM InventoryMutations WHERE MutationType='ORDER_RESERVE' AND DeltaReservedQty=6),
 (SELECT count(*) FROM InventoryMutations WHERE MutationType='ORDER_RELEASE' AND DeltaReservedQty=-6),
 (SELECT count(*) FROM SalesOrderStatusHistory)`).Scan(&reserve, &release, &events); err != nil {
		t.Fatal(err)
	}
	if reserve != 1 || release != 1 || events != 3 {
		t.Fatalf("unexpected counts %d/%d/%d", reserve, release, events)
	}
}

func TestSalesOrderTransitionRollbackAndInactive(t *testing.T) {
	r := setupDraft(t)
	if _, err := r.db.Exec("UPDATE InventoryBalances SET PhysicalQty=10,ReservedQty=0 WHERE ProductID=1"); err != nil {
		t.Fatal(err)
	}
	multi := transitionOrder(t, r, "multi", draftPayload)
	expectStatus(t, draftRequest(r, "admin", "POST", multi+"/confirm", "multi", "{}"), 409)
	transitionBalance(t, r, 10, 0)
	path := transitionOrder(t, r, "one", transitionDraft)
	for _, pair := range [][2]string{{"UPDATE Products SET Discontinued='1' WHERE ProductID=1", "UPDATE Products SET Discontinued='0' WHERE ProductID=1"}, {"UPDATE Customers SET IsActive=0 WHERE CustomerID='own'", "UPDATE Customers SET IsActive=1 WHERE CustomerID='own'"}} {
		if _, err := r.db.Exec(pair[0]); err != nil {
			t.Fatal(err)
		}
		expectStatus(t, draftRequest(r, "admin", "POST", path+"/confirm", "confirm", "{}"), 400)
		if _, err := r.db.Exec(pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.db.Exec(`CREATE FUNCTION fail_confirm() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit failed'; END; $$;
 CREATE TRIGGER fail_confirm BEFORE INSERT ON AuditLogs FOR EACH ROW WHEN (NEW.Action='sales_order.confirm') EXECUTE FUNCTION fail_confirm()`); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, draftRequest(r, "admin", "POST", path+"/confirm", "confirm", "{}"), 500)
	transitionBalance(t, r, 10, 0)
	var states, events, mutations, keys int
	if err := r.db.QueryRow(`SELECT (SELECT count(*) FROM SalesOrders WHERE Status='Draft' AND Version=1),
 (SELECT count(*) FROM SalesOrderStatusHistory),(SELECT count(*) FROM InventoryMutations),
 (SELECT count(*) FROM IdempotencyKeys WHERE Scope LIKE 'sales-orders:confirm:%')`).Scan(&states, &events, &mutations, &keys); err != nil {
		t.Fatal(err)
	}
	if states != 2 || events != 0 || mutations != 0 || keys != 0 {
		t.Fatal("transaksi gagal meninggalkan data")
	}
	if _, err := r.db.Exec("DROP TRIGGER fail_confirm ON AuditLogs"); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, draftRequest(r, "admin", "POST", path+"/confirm", "confirm", "{}"), 200)
	transitionBalance(t, r, 10, 6)
}

func TestSalesOrderShipAndComplete(t *testing.T) {
	r := setupDraft(t)
	if _, err := r.db.Exec("UPDATE InventoryBalances SET PhysicalQty=10,ReservedQty=0 WHERE ProductID=1"); err != nil {
		t.Fatal(err)
	}
	path := transitionOrder(t, r, "ship-order", transitionDraft)
	post := func(action, key, payload string, want int) []byte {
		t.Helper()
		out := draftRequest(r, "admin", "POST", path+"/"+action, key, payload)
		expectStatus(t, out, want)
		return out.Body.Bytes()
	}
	eventTime := func(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
	ship := func(shipper int, at time.Time) string {
		return fmt.Sprintf(`{"shipper_id":%d,"shipped_at":%q,"shipping_ref_no":"TEST-123"}`, shipper, eventTime(at))
	}
	complete := func(at time.Time) string { return fmt.Sprintf(`{"completed_at":%q}`, eventTime(at)) }
	post("ship", "ship", ship(1, time.Now()), 409)
	post("confirm", "confirm", "{}", 200)
	expectStatus(t, draftRequest(r, "admin", "PUT", path, "", `{"version":2,`+transitionDraft[1:]), 409)
	post("complete", "complete", complete(time.Now()), 409)
	post("ship", "ship", ship(2, time.Now()), 400)
	post("ship", "ship", ship(1, time.Now().Add(-time.Hour)), 400)
	post("ship", "ship", ship(1, time.Now().Add(time.Hour)), 400)
	shippedAt := time.Now()
	payload := ship(1, shippedAt)
	var result models.SalesOrderTransitionResult
	if err := json.Unmarshal(post("ship", "ship", payload, 200), &result); err != nil || result.Status != "Shipped" || result.Version != 3 {
		t.Fatalf("ship result %+v %v", result, err)
	}
	post("ship", "ship", payload, 200)
	post("ship", "new", payload, 409)
	transitionBalance(t, r, 4, 0)
	post("cancel", "cancel", `{"reason":"Sudah dikirim"}`, 409)
	post("complete", "complete", complete(shippedAt.Add(-time.Second)), 400)
	completed := complete(time.Now())
	post("complete", "complete", completed, 200)
	post("complete", "complete", completed, 200)
	post("complete", "new", completed, 409)
	transitionBalance(t, r, 4, 0)
	out := draftRequest(r, "sales1", "GET", path, "", "")
	expectStatus(t, out, 200)
	var detail models.SalesOrderDetail
	decodeJSON(t, out.Body.Bytes(), &detail)
	if detail.Status != "Completed" || detail.Version != 4 || detail.ShippedAt == nil || detail.CompletedAt == nil || detail.ShipperID == nil || *detail.ShipperID != 1 ||
		detail.ShippingRefNo == nil || *detail.ShippingRefNo != "TEST-123" || len(detail.StatusHistory) != 3 ||
		detail.StatusHistory[0].Action != "confirm" || detail.StatusHistory[1].Action != "ship" || detail.StatusHistory[2].Action != "complete" {
		t.Fatalf("unexpected detail %+v", detail)
	}
	var movements int
	if err := r.db.QueryRow("SELECT count(*) FROM InventoryMutations WHERE MutationType='ORDER_SHIP' AND DeltaPhysicalQty=-6 AND DeltaReservedQty=-6").Scan(&movements); err != nil || movements != 1 {
		t.Fatalf("ship mutations=%d err=%v", movements, err)
	}
}
