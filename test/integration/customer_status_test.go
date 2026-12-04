package integration_test

import "testing"

func TestCustomerStatusActivation(t *testing.T) {
	r := setupBusiness(t)
	path := "/api/v1/customers/own/active"
	set := func(role, body string, status int) {
		t.Helper()
		expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", path, r.tokens[role], body), status)
	}
	set("sales1", `{"is_active":false}`, 403)
	set("owner", `{"is_active":false}`, 403)
	set("admin", `{}`, 400)
	set("admin", `{"is_active":null}`, 400)
	set("admin", `{"is_active":false}`, 200)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/customers/own", r.tokens["sales1"], ""), 404)
	if _, err := r.db.Exec(`CREATE FUNCTION fail_activation() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit unavailable'; END; $$;
 CREATE TRIGGER fail_activation BEFORE INSERT ON AuditLogs FOR EACH ROW WHEN (NEW.Action='customer.activated') EXECUTE FUNCTION fail_activation()`); err != nil {
		t.Fatal(err)
	}
	set("admin", `{"is_active":true}`, 500)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/customers/own", r.tokens["sales1"], ""), 404)
	if _, err := r.db.Exec("DROP TRIGGER fail_activation ON AuditLogs"); err != nil {
		t.Fatal(err)
	}
	set("admin", `{"is_active":true}`, 200)
	set("admin", `{"is_active":true}`, 200)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "GET", "/api/v1/customers/own", r.tokens["sales1"], ""), 200)
	expectStatus(t, accountRequest(t, r.authTestRuntime, "PATCH", "/api/v1/customers/missing/active", r.tokens["admin"], `{"is_active":true}`), 404)
	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM AuditLogs WHERE ObjectType='customer' AND ObjectID='own' AND Action='customer.activated'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("activation audit count=%d err=%v", count, err)
	}
}
