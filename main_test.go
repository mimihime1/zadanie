package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestWorkshop(t *testing.T) {
	url := os.Getenv("EMPTY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires fresh test database")
	}
	db, e := sql.Open("postgres", url)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	token := ""
	run := func(path, body string) *httptest.ResponseRecorder {
		method := "POST"
		if body == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		api{db}.ServeHTTP(w, r)
		return w
	}
	call := func(path, body string, code int) string {
		t.Helper()
		w := run(path, body)
		if w.Code != code {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		return strings.TrimSpace(w.Body.String())
	}
	call("/orders", "", 401)
	c := `{"email":"test@example.org","password":"testing-only-123"}`
	call("/register", c, 200)
	var auth struct{ Token string }
	json.Unmarshal([]byte(call("/login", c, 200)), &auth)
	token = auth.Token
	client := call("/clients", `{"name":"Alex","phone":"123"}`, 200)
	product := call("/products", `{"name":"LCD","sku":"L","price":1500}`, 200)
	call("/receipts", fmt.Sprintf(`{"product":%s,"quantity":2,"cost":800}`, product), 200)
	order := "/orders/" + call("/orders", fmt.Sprintf(`{"client":%s,"device":"phone","problem":"screen"}`, client), 200)
	items := fmt.Sprintf(`{"items":[{"product":%s,"quantity":1}]}`, product)
	call(order+"/parts", items, 200)
	call(order+"/jobs", `{"name":"install","price":500}`, 200)
	call(order+"/status", `{"status":"issued"}`, 409)
	for _, s := range []string{"repair", "ready", "issued"} {
		call(order+"/status", fmt.Sprintf(`{"status":"%s"}`, s), 200)
	}
	ch := make(chan int, 2)
	for range 2 {
		go func() { ch <- run("/sales", items).Code }()
	}
	a, b := <-ch, <-ch
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatal(a, b)
	}
	report := call("/reports?from=2000-01-01T00:00:00Z&to=2100-01-01T00:00:00Z", "", 200)
	for _, s := range []string{`"amount":2000`, `"amount":1500`, `"stock":0`} {
		if !strings.Contains(report, s) {
			t.Fatal(report)
		}
	}
	call("/logout", "{}", 200)
	call("/orders", "", 401)
}
