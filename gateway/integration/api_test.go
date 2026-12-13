package integration

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFinancialAPI(t *testing.T) {
	base := os.Getenv("TEST_GATEWAY_URL")
	if base == "" {
		t.Skip("set TEST_GATEWAY_URL to run against a test database")
	}
	client := http.Client{Timeout: 10 * time.Second}
	token := ""
	call := func(path, body string, want int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req, err := http.NewRequest(method, base+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if strings.HasSuffix(path, "import.csv") {
			req.Header.Set("Content-Type", "text/csv")
		} else {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, res.StatusCode, want)
		}
		if want >= 400 {
			var problem struct{ Error string }
			if json.Unmarshal(data, &problem) != nil || problem.Error == "" {
				t.Fatal("missing error message", path)
			}
		}
		return strings.TrimSpace(string(data))
	}
	login := func() string {
		t.Helper()
		body := fmt.Sprintf(`{"email":"%s@example.org","password":"%s"}`, rand.Text(), rand.Text())
		call("/auth/register", body, 201)
		var session struct{ Token string }
		if json.Unmarshal([]byte(call("/auth/login", body, 200)), &session) != nil || session.Token == "" {
			t.Fatal("missing token")
		}
		return session.Token
	}
	const tx = "/api/transactions"
	const budgets = "/api/budgets"
	const report = "/api/reports/summary?from=2026-12-01&to=2026-12-31"
	if call("/ping", "", 200) != "pong" {
		t.Fatal("ping failed")
	}
	call(tx, "", 401)
	token = login()
	call(budgets, `{"category":"Еда","limit":0}`, 400)
	call(budgets, `{"category":"Еда","limit":10}`, 201)
	call(budgets, `{"category":"Еда","limit":100}`, 201)
	var limits []struct{ Limit float64 }
	if json.Unmarshal([]byte(call(budgets, "", 200)), &limits) != nil || len(limits) != 1 || limits[0].Limit != 100 {
		t.Fatal("budget upsert failed")
	}
	const row = `{"amount":60,"category":"Еда","description":"Обед","date":"2026-12-01"}`
	call(tx, row, 201)
	call(tx, row, 409)
	first := call(report, "", 200)
	if first != call(report, "", 200) || !strings.Contains(first, `"total":60`) {
		t.Fatal(first)
	}
	for path, body := range map[string]string{
		tx + "/bulk?workers=4": "[" + row + `,{"amount":20,"category":"Еда","date":"2026-12-31"}]`,
		tx + "/import.csv":     "amount,category,description,date\n10,Такси,,2026-12-12\nx,Такси,,2026-12-12\n",
	} {
		var result struct {
			Accepted, Rejected int
			Errors             []struct {
				Index int
				Error string
			}
		}
		if json.Unmarshal([]byte(call(path, body, 200)), &result) != nil || result.Accepted != 1 || result.Rejected != 1 || len(result.Errors) != 1 || result.Errors[0].Error == "" {
			t.Fatal(path, result)
		}
	}
	summary := call(report, "", 200)
	var r struct {
		Total      float64
		Percent    map[string]float64 `json:"budget_percent"`
		Categories map[string]float64 `json:"by_category"`
	}
	if json.Unmarshal([]byte(summary), &r) != nil || r.Total != 90 || r.Percent["Еда"] != 80 || r.Categories["Такси"] != 10 {
		t.Fatal(summary)
	}
	t.Log(summary)
	if strings.Count(call(tx+"/export.csv", "", 200), "\n") != 3 {
		t.Fatal("unexpected CSV row count")
	}
	var rows []json.RawMessage
	if json.Unmarshal([]byte(call(tx, "", 200)), &rows) != nil || len(rows) != 3 {
		t.Fatal("unexpected transactions")
	}
	token = login()
	if call(tx, "", 200) != "[]" || call(budgets, "", 200) != "[]" || !strings.Contains(call(report, "", 200), `"total":0`) {
		t.Fatal("account isolation failed")
	}
}
