package integration_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestCatalogMasterWrites(t *testing.T) {
	for _, tc := range []struct{ resource, table, key, nameColumn, field string }{
		{"categories", "Categories", "CategoryID", "CategoryName", "category_name"},
		{"suppliers", "Suppliers", "SupplierID", "CompanyName", "company_name"},
		{"shippers", "Shippers", "ShipperID", "CompanyName", "company_name"},
	} {
		t.Run(tc.resource, func(t *testing.T) {
			r := setupBusiness(t)
			base := "/api/v1/" + tc.resource
			body := func(name string) string { return fmt.Sprintf(`{%q:%q}`, tc.field, name) }
			request := func(role, method, path, payload string, want int) string {
				t.Helper()
				out := accountRequest(t, r.authTestRuntime, method, path, r.tokens[role], payload)
				expectStatus(t, out, want)
				return out.Body.String()
			}
			request("admin", "POST", base, body(" "), 400)
			request("admin", "POST", base, body("Tahap Satu"), 201)
			var id int64
			if err := r.db.QueryRow("SELECT "+tc.key+" FROM "+tc.table+" WHERE "+tc.nameColumn+"=$1", "Tahap Satu").Scan(&id); err != nil {
				t.Fatal(err)
			}
			path := fmt.Sprintf("%s/%d", base, id)
			request("admin", "PUT", path, body("Nama Baru"), 200)
			request("admin", "PUT", base+"/999", body("Nama Baru"), 404)
			for _, role := range []string{"sales1", "owner"} {
				request(role, "PATCH", path+"/active", `{"is_active":false}`, 403)
			}
			request("admin", "PATCH", base+"/999/active", `{"is_active":false}`, 404)
			request("admin", "PATCH", path+"/active", `{}`, 400)
			request("admin", "DELETE", path, "", 200)
			request("sales1", "GET", path, "", 404)
			if got := request("owner", "GET", path, "", 200); !strings.Contains(got, `"is_active":false`) {
				t.Fatal(got)
			}
			request("admin", "PATCH", path+"/active", `{"is_active":true}`, 200)
			request("admin", "PATCH", path+"/active", `{"is_active":true}`, 200)
			request("sales1", "GET", path, "", 200)
			for _, action := range []string{"master.created", "master.updated", "master.deactivated", "master.activated"} {
				var count int
				if err := r.db.QueryRow("SELECT COUNT(*) FROM AuditLogs WHERE ObjectType=$1 AND ObjectID=$2 AND Action=$3", tc.table, fmt.Sprint(id), action).Scan(&count); err != nil || count != 1 {
					t.Fatalf("%s count=%d err=%v", action, count, err)
				}
			}
			if _, err := r.db.Exec(`CREATE FUNCTION fail_catalog_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit unavailable'; END; $$;
 CREATE TRIGGER fail_catalog_audit BEFORE INSERT ON AuditLogs FOR EACH ROW EXECUTE FUNCTION fail_catalog_audit()`); err != nil {
				t.Fatal(err)
			}
			request("admin", "POST", base, body("Rollback Create"), 500)
			request("admin", "PUT", path, body("Rollback Update"), 500)
			request("admin", "PATCH", path+"/active", `{"is_active":false}`, 500)
			var count int
			if err := r.db.QueryRow("SELECT COUNT(*) FROM "+tc.table+" WHERE "+tc.nameColumn+"=$1", "Rollback Create").Scan(&count); err != nil || count != 0 {
				t.Fatalf("count=%d err=%v", count, err)
			}
			got := request("sales1", "GET", path, "", 200)
			if !strings.Contains(got, "Nama Baru") || !strings.Contains(got, `"is_active":true`) {
				t.Fatal(got)
			}
		})
	}
}

func TestCategoryUpdatePreservesOmittedPicture(t *testing.T) {
	r := setupBusiness(t)
	update := func(payload string, want int) {
		t.Helper()
		result := accountRequest(t, r.authTestRuntime, "PUT", "/api/v1/categories/1", r.tokens["admin"], payload)
		expectStatus(t, result, want)
	}
	picture := func() string {
		t.Helper()
		var data []byte
		if err := r.db.QueryRow("SELECT Picture FROM Categories WHERE CategoryID=1").Scan(&data); err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	update(`{"category_name":"Dengan gambar","picture":"AQI="}`, 200)
	update(`{"category_name":"Nama baru"}`, 200)
	if got := picture(); got != "\x01\x02" {
		t.Fatalf("picture after omitted update = %q", got)
	}

	update(`{"category_name":"Nama baru","picture":null}`, 200)
	if got := picture(); got != "" {
		t.Fatalf("picture after explicit removal = %q", got)
	}
}
