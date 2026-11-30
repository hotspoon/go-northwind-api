package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"northwind-api/internal/migrations"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type businessRuntime struct {
	authTestRuntime
	tokens map[string]string
}

func setupBusiness(t *testing.T) businessRuntime {
	t.Helper()
	r := setupAuthRouter(t)
	_, err := r.db.Exec(`
 CREATE TABLE Customers(CustomerID TEXT PRIMARY KEY,CompanyName TEXT,ContactName TEXT,ContactTitle TEXT,Address TEXT,City TEXT,Region TEXT,PostalCode TEXT,Country TEXT,Phone TEXT,Fax TEXT);
 CREATE TABLE Categories(CategoryID INTEGER PRIMARY KEY,CategoryName TEXT,Description TEXT,Picture BLOB);
 CREATE TABLE Suppliers(SupplierID INTEGER PRIMARY KEY,CompanyName TEXT,ContactName TEXT,ContactTitle TEXT,Address TEXT,City TEXT,Region TEXT,PostalCode TEXT,Country TEXT,Phone TEXT,Fax TEXT,HomePage TEXT);
 CREATE TABLE Shippers(ShipperID INTEGER PRIMARY KEY,CompanyName TEXT,Phone TEXT);
 CREATE TABLE Products(ProductID INTEGER PRIMARY KEY,ProductName TEXT,SupplierID INTEGER,CategoryID INTEGER,QuantityPerUnit TEXT,UnitPrice NUMERIC,UnitsInStock INTEGER,UnitsOnOrder INTEGER,ReorderLevel INTEGER,Discontinued TEXT);
 CREATE TABLE Orders(OrderID INTEGER PRIMARY KEY,CustomerID TEXT,EmployeeID INTEGER,OrderDate TEXT,RequiredDate TEXT,ShippedDate TEXT,ShipVia INTEGER,Freight NUMERIC,ShipName TEXT,ShipAddress TEXT,ShipCity TEXT,ShipRegion TEXT,ShipPostalCode TEXT,ShipCountry TEXT);
 CREATE TABLE OrderDetails(OrderID INTEGER,ProductID INTEGER,UnitPrice NUMERIC,Quantity INTEGER,Discount REAL);
 INSERT INTO Customers(CustomerID,CompanyName) VALUES('legacy','Legacy'),('other','Other'),('own','Own');
 INSERT INTO Orders(OrderID,CustomerID)VALUES(1,'own'),(2,'other'),(3,'legacy');
 INSERT INTO OrderDetails VALUES(1,1,100,1,0),(2,2,200,2,0),(3,3,300,3,0);
 INSERT INTO Categories VALUES(1,'Active','',NULL),(2,'Inactive','',NULL);
 INSERT INTO Suppliers VALUES(1,'Active','','','','','','','','','',''),(2,'Inactive','','','','','','','','','','');
 INSERT INTO Shippers VALUES(1,'Active',''),(2,'Inactive','');
 INSERT INTO Products VALUES(1,'Active',1,1,'unit',100,5,0,0,'0'),(2,'Inactive',2,2,'unit',100,5,0,0,'1'),(3,'Active with inactive relations',2,2,'unit',100,5,0,0,'0');
 `)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, name := range []string{"003_create_sales_orders.sql", "004_create_inventory_core.sql", "005_create_stock_receipts_and_adjustments.sql", "008_business_access_scope.sql", "009_product_master_mvp.sql"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = migrations.Run(context.Background(), r.db, dir); err != nil {
		t.Fatal(err)
	}
	if err = migrations.Run(context.Background(), r.db, dir); err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{}
	for _, name := range []string{"admin", "sales1", "sales2", "owner"} {
		seedLoginUser(t, r.db, name, "PasswordKuatMin12", true)
		role := name
		if strings.HasPrefix(name, "sales") {
			role = "sales"
		}
		if _, err = r.db.Exec("UPDATE Users SET Role=? WHERE Username=?", role, name); err != nil {
			t.Fatal(err)
		}
		tokens[name] = doLogin(t, r.engine, name, "PasswordKuatMin12").AccessToken
	}
	_, err = r.db.Exec(`UPDATE Customers SET SalesUserID=2 WHERE CustomerID='own';UPDATE Customers SET SalesUserID=3 WHERE CustomerID='other';UPDATE Orders SET SalesUserID=2 WHERE OrderID=1;UPDATE Orders SET SalesUserID=3 WHERE OrderID=2;UPDATE Categories SET IsActive=0 WHERE CategoryID=2;UPDATE Suppliers SET IsActive=0 WHERE SupplierID=2;UPDATE Shippers SET IsActive=0 WHERE ShipperID=2;`)
	if err != nil {
		t.Fatal(err)
	}
	return businessRuntime{r, tokens}
}

func TestBusinessRoleMatrix(t *testing.T) {
	r := setupBusiness(t)
	for _, role := range []string{"sales1", "owner"} {
		for _, resource := range []string{"products", "categories", "suppliers", "shippers", "employees", "orders"} {
			for _, method := range []string{"POST", "PUT", "DELETE"} {
				path := "/api/v1/" + resource
				if method != "POST" {
					path += "/1"
				}
				expectStatus(t, accountRequest(t, r.authTestRuntime, method, path, r.tokens[role], `{}`), 403)
			}
		}
	}
	for _, path := range []string{"/api/v1/employees", "/api/v1/reports/top-products", "/api/v1/reports/sales-by-employee", "/api/v1/reports/monthly-sales", "/api/v1/reports/inventory-status"} {
		expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", path, r.tokens["sales1"], ""), 403)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "DELETE", "/api/v1/orders/1", r.tokens["admin"], ""), 409)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/shippers/999", r.tokens["admin"], `{}`), 404)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "POST", "/api/v1/customers", r.tokens["owner"], `{"company_name":"forbidden"}`), 403)
}

func TestSalesCatalogHidesInactiveAndNestedRelations(t *testing.T) {
	r := setupBusiness(t)
	for _, resource := range []string{"products", "categories", "suppliers", "shippers"} {
		out := accountRequest(t, r.authTestRuntime, "GET", "/api/v1/"+resource, r.tokens["sales1"], "")
		expectStatus(t, out, 200)
		if strings.Contains(out.Body.String(), `"Inactive"`) {
			t.Fatalf("inactive leaked: %s", out.Body.String())
		}
		expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/"+resource+"/2", r.tokens["sales1"], ""), 404)
		expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/"+resource+"/2", r.tokens["owner"], ""), 200)
	}
	for _, suffix := range []string{"supplier", "category"} {
		expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/products/3/"+suffix, r.tokens["sales1"], ""), 404)
	}
}

func TestOrderOwnershipListPaginationAndDetails(t *testing.T) {
	r := setupBusiness(t)
	for _, role := range []string{"sales1", "sales2"} {
		own, other := 1, 2
		if role == "sales2" {
			own, other = 2, 1
		}
		out := accountRequest(t, r.authTestRuntime, "GET", "/api/v1/orders?sales_user_id=1", r.tokens[role], "")
		expectStatus(t, out, 200)
		var list []map[string]any
		decodeJSON(t, out.Body.Bytes(), &list)
		if len(list) != 1 || int(list[0]["order_id"].(float64)) != own {
			t.Fatalf("scope leaked %s", out.Body.String())
		}
		out = accountRequest(t, r.authTestRuntime, "GET", "/api/v1/orders/paginated?page_size=1&sales_user_id=1", r.tokens[role], "")
		expectStatus(t, out, 200)
		var page struct {
			TotalItems int `json:"total_items"`
			TotalPages int `json:"total_pages"`
		}
		decodeJSON(t, out.Body.Bytes(), &page)
		if page.TotalItems != 1 || page.TotalPages != 1 {
			t.Fatalf("pagination leaked %s", out.Body.String())
		}
		for _, suffix := range []string{"", "/details"} {
			expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", fmt.Sprintf("/api/v1/orders/%d%s", own, suffix), r.tokens[role], ""), 200)
			for _, id := range []int{other, 3, 999} {
				expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", fmt.Sprintf("/api/v1/orders/%d%s", id, suffix), r.tokens[role], ""), 404)
			}
		}
	}
	for _, role := range []string{"admin", "owner"} {
		out := accountRequest(t, r.authTestRuntime, "GET", "/api/v1/orders", r.tokens[role], "")
		expectStatus(t, out, 200)
		var list []any
		decodeJSON(t, out.Body.Bytes(), &list)
		if len(list) != 3 {
			t.Fatal(out.Body.String())
		}
	}
	var legacyOwner *int64
	if err := r.db.QueryRow("SELECT SalesUserID FROM Orders WHERE OrderID=3").Scan(&legacyOwner); err != nil || legacyOwner != nil {
		t.Fatal("legacy owner inferred", err)
	}
}

func TestCustomerOwnershipAndSpoofedOwner(t *testing.T) {
	r := setupBusiness(t)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/customers/own", r.tokens["sales1"], `{}`), 400)
	out := accountRequest(t, r.authTestRuntime, "POST", "/api/v1/customers", r.tokens["sales1"], `{"company_name":"New","sales_user_id":3}`)
	expectStatus(t, out, 201)
	var created struct {
		ID      string `json:"customer_id"`
		SalesID int64  `json:"sales_user_id"`
	}
	decodeJSON(t, out.Body.Bytes(), &created)
	if created.SalesID != 2 {
		t.Fatal("owner spoofed")
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/customers/own", r.tokens["sales1"], `{"company_name":"Own edited"}`), 200)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/customers/other", r.tokens["sales1"], `{"company_name":"Stolen"}`), 403)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/customers/own", r.tokens["sales1"], `{"company_name":"Own","sales_user_id":3}`), 403)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/customers/own", r.tokens["admin"], `{"company_name":"Reassigned","sales_user_id":3}`), 200)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/customers/own", r.tokens["sales1"], `{"company_name":"Stale owner"}`), 403)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/customers/own", r.tokens["sales2"], `{"company_name":"New owner"}`), 200)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/customers/own", r.tokens["admin"], `{"company_name":"Invalid","sales_user_id":4}`), 400)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/customers/other", r.tokens["sales1"], ""), 200)
}

func TestOwnerAssignmentAuditAndRollback(t *testing.T) {
	r := setupBusiness(t)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", "/api/v1/orders/1/owner", r.tokens["sales1"], `{"sales_user_id":3}`), 403)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", "/api/v1/orders/1/owner", r.tokens["admin"], `{"sales_user_id":3}`), 200)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/orders/1/details", r.tokens["sales1"], ""), 404)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/orders/1/details", r.tokens["sales2"], ""), 200)
	var actor int
	var metadata string
	if err := r.db.QueryRow("SELECT ActorUserID,MetadataJSON FROM AuditLogs WHERE Action='legacy_order.owner_changed'").Scan(&actor, &metadata); err != nil || actor != 1 {
		t.Fatal(err)
	}
	var change map[string]any
	if err := json.Unmarshal([]byte(metadata), &change); err != nil || change["before"] != float64(2) || change["after"] != float64(3) {
		t.Fatal(metadata, err)
	}
	if _, err := r.db.Exec(`CREATE TRIGGER fail_business_audit BEFORE INSERT ON AuditLogs BEGIN SELECT RAISE(ABORT,'audit unavailable');END`); err != nil {
		t.Fatal(err)
	}
	for _, op := range []struct{ method, path, body string }{{"PATCH", "/api/v1/orders/1/owner", `{"sales_user_id":2}`}, {"PUT", "/api/v1/customers/own", `{"company_name":"Rollback","sales_user_id":3}`}, {"POST", "/api/v1/customers", `{"company_name":"Rollback new"}`}, {"DELETE", "/api/v1/products/1", ""}} {
		out := accountRequest(t, r.authTestRuntime, op.method, op.path, r.tokens["admin"], op.body)
		expectStatus(t, out, 500)
		if strings.Contains(out.Body.String(), "audit unavailable") {
			t.Fatal("SQL leaked")
		}
	}
	var owner int
	if err := r.db.QueryRow("SELECT SalesUserID FROM Orders WHERE OrderID=1").Scan(&owner); err != nil || owner != 3 {
		t.Fatal("owner rollback failed", err)
	}
	var name string
	if err := r.db.QueryRow("SELECT CompanyName FROM Customers WHERE CustomerID='own'").Scan(&name); err != nil || name != "Own" {
		t.Fatal("customer rollback failed", err)
	}
	var flag string
	if err := r.db.QueryRow("SELECT Discontinued FROM Products WHERE ProductID=1").Scan(&flag); err != nil || flag != "0" {
		t.Fatal("deactivation rollback failed", err)
	}
}

func TestCompletedSalesSummaryScopeDatesAndIntegerMoney(t *testing.T) {
	r := setupBusiness(t)
	for _, row := range []struct {
		number, status     string
		owner              int
		subtotal, discount int64
	}{{"own-completed", "Completed", 2, 1000, 100}, {"other-completed", "Completed", 3, 2000, 200}, {"own-draft", "Draft", 2, 50000, 0}, {"own-shipped", "Shipped", 2, 60000, 0}} {
		var confirmed, shipped, completed any
		if row.status != "Draft" {
			confirmed = "2026-11-21T00:00:00Z"
		}
		if row.status == "Shipped" || row.status == "Completed" {
			shipped = "2026-11-22T00:00:00Z"
		}
		if row.status == "Completed" {
			completed = "2026-11-23T12:00:00Z"
		}
		_, err := r.db.Exec(`INSERT INTO SalesOrders(OrderNumber,CustomerID,SalesUserID,Status,CustomerNameSnapshot,ShipNameSnapshot,ShipAddressSnapshot,ShipCitySnapshot,ShipCountrySnapshot,OrderDate,RequiredDate,ConfirmedAt,ShippedAt,CompletedAt,ShipperID,ItemsSubtotalRp,ItemsDiscountRp,ShippingCostRp,GrandTotalRp,CreatedByUserID,UpdatedByUserID)VALUES(?,'own',?,?,'Name','Name','Address','City','ID','2026-11-01','2026-11-23',?,?,?,1,?,?,99999,99999,1,1)`, row.number, row.owner, row.status, confirmed, shipped, completed, row.subtotal, row.discount)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct {
		role  string
		total int64
	}{{"sales1", 900}, {"sales2", 1800}, {"admin", 2700}, {"owner", 2700}} {
		out := accountRequest(t, r.authTestRuntime, "GET", "/api/v1/reports/sales-summary?from=2026-11-23T00:00:00Z&to=2026-11-24T00:00:00Z&sales_user_id=3", r.tokens[row.role], "")
		expectStatus(t, out, 200)
		var summary struct {
			Total  int64 `json:"total_revenue_rp"`
			Orders int64 `json:"total_orders"`
		}
		decodeJSON(t, out.Body.Bytes(), &summary)
		if summary.Total != row.total {
			t.Fatalf("%s total=%d want=%d", row.role, summary.Total, row.total)
		}
	}
	out := accountRequest(t, r.authTestRuntime, "GET", "/api/v1/reports/sales-summary?to=2026-11-23T12:00:00Z", r.tokens["sales1"], "")
	expectStatus(t, out, 200)
	if !strings.Contains(out.Body.String(), `"total_revenue_rp":0`) {
		t.Fatal("exclusive boundary failed", out.Body.String())
	}
	for _, query := range []string{"from=invalid", "from=2026-11-24T00:00:00Z&to=2026-11-23T00:00:00Z"} {
		expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/reports/sales-summary?"+query, r.tokens["sales1"], ""), 400)
	}
	if _, err := r.db.Exec("UPDATE SalesOrders SET ItemsSubtotalRp=9007199254740993 WHERE OrderNumber='own-completed'"); err != nil {
		t.Fatal(err)
	}
	exact := accountRequest(t, r.authTestRuntime, "GET", "/api/v1/reports/sales-summary", r.tokens["sales1"], "")
	expectStatus(t, exact, 200)
	var money struct {
		Value int64 `json:"total_revenue_rp"`
	}
	decodeJSON(t, exact.Body.Bytes(), &money)
	if money.Value != 9007199254740893 {
		t.Fatalf("integer money lost precision: %d", money.Value)
	}

}

func TestMasterDeactivationPreservesHistory(t *testing.T) {
	r := setupBusiness(t)
	for _, row := range []struct{ resource, table, key string }{{"products", "Products", "ProductID"}, {"categories", "Categories", "CategoryID"}, {"suppliers", "Suppliers", "SupplierID"}, {"shippers", "Shippers", "ShipperID"}, {"customers", "Customers", "CustomerID"}} {
		id := "1"
		if row.resource == "customers" {
			id = "own"
		}
		expectStatus(t, accountRequest(t, r.authTestRuntime, "DELETE", "/api/v1/"+row.resource+"/"+id, r.tokens["sales1"], ""), 403)
		expectStatus(t, accountRequest(t, r.authTestRuntime, "DELETE", "/api/v1/"+row.resource+"/"+id, r.tokens["admin"], ""), 200)
		var count int
		if err := r.db.QueryRow("SELECT COUNT(*) FROM "+row.table+" WHERE "+row.key+"=?", id).Scan(&count); err != nil || count != 1 {
			t.Fatal("history removed", row.table, err)
		}
		expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/"+row.resource+"/"+id, r.tokens["sales1"], ""), 404)
		expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/"+row.resource+"/"+id, r.tokens["owner"], ""), 200)
	}
}

func TestLegacyOrderCreationUsesAuthenticatedOwner(t *testing.T) {
	r := setupBusiness(t)
	out := accountRequest(t, r.authTestRuntime, "POST", "/api/v1/orders", r.tokens["admin"], `{"customer_id":"own","sales_user_id":3}`)
	expectStatus(t, out, 201)
	var created struct {
		ID int64 `json:"order_id"`
	}
	decodeJSON(t, out.Body.Bytes(), &created)
	var owner int64
	if err := r.db.QueryRow("SELECT SalesUserID FROM Orders WHERE OrderID=?", created.ID).Scan(&owner); err != nil || owner != 1 {
		t.Fatal("spoofed owner", err)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", fmt.Sprintf("/api/v1/orders/%d", created.ID), r.tokens["admin"], `{"customer_id":"own","sales_user_id":3}`), 403)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", "/api/v1/orders/1/owner", r.tokens["admin"], `{"sales_user_id":4}`), 400)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", "/api/v1/orders/999/owner", r.tokens["admin"], `{"sales_user_id":2}`), 404)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "POST", "/api/v1/orders", r.tokens["admin"], `{"customer_id":"missing"}`), 400)
}

func TestConcurrentCustomerReassignmentDoesNotRestoreOldOwner(t *testing.T) {
	r := setupBusiness(t)
	start := make(chan struct{})
	results := make(chan struct {
		admin bool
		code  int
	}, 2)
	for _, admin := range []bool{true, false} {
		go func(admin bool) {
			<-start
			token := r.tokens["sales1"]
			body := `{"company_name":"Sales update"}`
			if admin {
				token = r.tokens["admin"]
				body = `{"company_name":"Assigned","sales_user_id":3}`
			}
			req := httptest.NewRequest("PUT", "/api/v1/customers/own", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			out := httptest.NewRecorder()
			r.engine.ServeHTTP(out, req)
			results <- struct {
				admin bool
				code  int
			}{admin, out.Code}
		}(admin)
	}
	close(start)
	for i := 0; i < 2; i++ {
		result := <-results
		if result.admin && result.code != 200 || !result.admin && result.code != 200 && result.code != 403 {
			t.Fatalf("unexpected result %+v", result)
		}
	}
	var owner int64
	if err := r.db.QueryRow("SELECT SalesUserID FROM Customers WHERE CustomerID='own'").Scan(&owner); err != nil || owner != 3 {
		t.Fatal("stale owner restored", err)
	}
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/customers/own", r.tokens["sales1"], `{"company_name":"Stale retry"}`), 403)
}

func TestRetiredNorthwindRoutesReturnNotFound(t *testing.T) {
	r := setupBusiness(t)
	for _, path := range []string{"/regions", "/regions/1", "/territories/1/employees", "/reports/region-sales", "/reports/employee-performance", "/reports/product-profitability"} {
		t.Run(path, func(t *testing.T) {
			expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1"+path, r.tokens["admin"], ""), 404)
		})
	}
}
