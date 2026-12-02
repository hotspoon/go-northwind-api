package integration_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"northwind-api/internal/models"
)

func TestDistributorMVPAcceptance(t *testing.T) {
	r := setupDraft(t)
	get := func(role, path string, status int) []byte {
		t.Helper()
		out := draftRequest(r, role, "GET", path, "", "")
		expectStatus(t, out, status)
		return out.Body.Bytes()
	}
	post := func(path, key, body string, status int) {
		t.Helper()
		expectStatus(t, draftRequest(r, "admin", "POST", path, key, body), status)
	}
	jakarta := time.FixedZone("Asia/Jakarta", 7*60*60)
	day := time.Now().In(jakarta).Format(time.DateOnly)
	const audit = "/api/v1/audit-logs"
	const reports = "/api/v1/reports/"
	receipt := fmt.Sprintf(`{"receipt_ref_no":"MVP-01","supplier_id":1,"receipt_date":%q,"items":[{"product_id":1,"quantity":12}]}`, day)
	post("/api/v1/stock-receipts", "mvp-receive", receipt, 201)
	transitionBalance(t, r, 15, 1)
	payload := strings.Replace(transitionDraft, `"items":`, `"shipping_cost_rp":50,"items":`, 1)
	payload = strings.Replace(payload, `"quantity":6`, `"quantity":6,"discount_bps":1000`, 1)
	completed := transitionOrder(t, r, "mvp-draft", transitionDraft)
	expectStatus(t, draftRequest(r, "admin", "PUT", completed, "", `{"version":1,`+payload[1:]), 200)
	cancelled := transitionOrder(t, r, "mvp-cancel-draft", transitionDraft)
	post(cancelled+"/confirm", "mvp-confirm-cancel", "{}", 200)
	transitionBalance(t, r, 15, 7)
	post(cancelled+"/cancel", "mvp-cancel", `{"reason":"Pelanggan batal"}`, 200)
	transitionBalance(t, r, 15, 1)
	post(completed+"/confirm", "mvp-confirm", "{}", 200)
	transitionBalance(t, r, 15, 7)
	var summary models.CompletedSalesSummary
	decodeJSON(t, get("owner", reports+"sales-summary", 200), &summary)
	if summary.TotalOrders != 0 {
		t.Fatalf("non-Completed counted: %+v", summary)
	}
	post(completed+"/ship", "mvp-ship", fmt.Sprintf(`{"shipper_id":1,"shipped_at":%q,"shipping_ref_no":"MVP-RESI"}`, time.Now().UTC().Format(time.RFC3339Nano)), 200)
	transitionBalance(t, r, 9, 1)
	completedAt := time.Now()
	post(completed+"/complete", "mvp-complete", fmt.Sprintf(`{"completed_at":%q}`, completedAt.UTC().Format(time.RFC3339Nano)), 200)
	transitionBalance(t, r, 9, 1)
	day = completedAt.In(jakarta).Format(time.DateOnly)
	period := "?date_from=" + day + "&date_to=" + day
	decodeJSON(t, get("owner", reports+"sales-summary"+period, 200), &summary)
	if summary.TotalOrders != 1 || summary.TotalRevenueRp != 545 || summary.TotalOrderValueRp != 595 || summary.TotalShippingRp != 50 {
		t.Fatalf("report totals: %+v", summary)
	}
	decodeJSON(t, get("sales2", reports+"sales-summary"+period, 200), &summary)
	if summary.TotalOrders != 0 || summary.TotalRevenueRp != 0 {
		t.Fatalf("other sales: %+v", summary)
	}
	otherDay := completedAt.In(jakarta).AddDate(0, 0, -1).Format(time.DateOnly)
	decodeJSON(t, get("owner", reports+"sales-summary?date_to="+otherDay, 200), &summary)
	if summary.TotalOrders != 0 {
		t.Fatalf("wrong period: %+v", summary)
	}
	decodeJSON(t, get("sales1", reports+"sales-summary"+period, 200), &summary)
	if summary.TotalOrders != 1 {
		t.Fatalf("own sales: %+v", summary)
	}
	var top []models.TopProduct
	decodeJSON(t, get("owner", reports+"top-products"+period, 200), &top)
	if len(top) != 1 || top[0].TotalSold != 6 || top[0].NetSalesRp != 545 {
		t.Fatalf("ranked products: %+v", top)
	}
	for _, path := range []string{"top-customers", "monthly-sales", "sales-by-category", "sales-by-employee", "top-suppliers", "customer-growth", "average-order-value", "order-status-summary", "inventory-status", "dashboard"} {
		get("owner", reports+path, 200)
	}
	var orders []models.SalesOrderListItem
	decodeJSON(t, get("sales1", draftPath+"?q=MVP-RESI&status=Completed&limit=1", 200), &orders)
	if len(orders) != 1 || orders[0].Status != "Completed" {
		t.Fatalf("orders: %+v", orders)
	}
	decodeJSON(t, get("sales1", draftPath+"?customer_id="+orders[0].CustomerID, 200), &orders)
	if len(orders) != 2 {
		t.Fatalf("exact customer scope: %+v", orders)
	}
	for _, query := range []string{"customer_id=" + orders[0].CustomerID + "-other", "customer_id=" + orders[0].CustomerID + "&sales_user_id=999"} {
		if got := string(get("sales1", draftPath+"?"+query, 200)); got != "[]" {
			t.Fatalf("unexpected orders for %s: %s", query, got)
		}
	}
	if got := string(get("sales2", draftPath+"?customer_id="+orders[0].CustomerID, 200)); got != "[]" {
		t.Fatalf("customer filter leaked orders: %s", got)
	}
	if got := string(get("sales2", draftPath+"?sales_user_id=2", 200)); got != "[]" {
		t.Fatalf("other sales orders: %s", got)
	}
	var entries []models.AuditEntry
	decodeJSON(t, get("owner", audit+"?object_type=sales_order&action=sales_order.complete&limit=1", 200), &entries)
	if len(entries) != 1 || entries[0].ActorUserID == nil || *entries[0].ActorUserID != 1 {
		t.Fatalf("audit: %+v", entries)
	}
	get("sales1", audit, 403)
	get("sales1", reports+"dashboard", 403)
	get("owner", audit+"?limit=101", 400)
	get("owner", reports+"sales-summary?date_from=2026-12-02&date_to=2026-12-01", 400)
	get("owner", "/api/v1/products?category_id=1&is_active=true&limit=1", 200)
	get("owner", "/api/v1/customers?q=own&is_active=true&limit=1", 200)
	get("owner", "/api/v1/products?category_id=0", 400)
	get("owner", "/api/v1/customers?limit=0", 400)
	expectStatus(t, draftRequest(r, "admin", "PATCH", "/api/v1/users/2", "", `{"is_active":false}`), 200)
	get("sales1", reports+"sales-summary", 401)
}
