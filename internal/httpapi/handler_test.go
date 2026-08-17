package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"germplasm-service/internal/service"
	"germplasm-service/internal/store"
)

type fakeClock struct {
	t time.Time
}

func (f *fakeClock) Now() time.Time          { return f.t }
func (f *fakeClock) Advance(d time.Duration) { f.t = f.t.Add(d) }

func setupHTTP(t *testing.T) (*httptest.Server, *service.Service, *fakeClock) {
	t.Helper()
	st := store.NewMemoryStore()
	clk := &fakeClock{t: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	svc := service.NewService(st, clk)
	server := httptest.NewServer(NewHandler(svc))
	t.Cleanup(server.Close)
	return server, svc, clk
}

func postJSON(t *testing.T, url string, body interface{}) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	return resp
}

func getJSON(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	return resp
}

func decodeResp(t *testing.T, resp *http.Response, v interface{}) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func TestHTTPContinuousChain(t *testing.T) {
	server, svc, clk := setupHTTP(t)
	defer server.Close()

	// 创建冷藏柜和储位
	resp := postJSON(t, server.URL+"/freezers", map[string]interface{}{"id": "fz1", "name": "柜A", "zone": "-80°C"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create freezer status = %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = postJSON(t, server.URL+"/storage-positions", map[string]interface{}{"id": "pos1", "freezer_id": "fz1", "label": "A-01", "capacity": 200})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create pos status = %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = postJSON(t, server.URL+"/storage-positions", map[string]interface{}{"id": "pos2", "freezer_id": "fz1", "label": "A-02", "capacity": 200})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create pos2 status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 创建批次
	resp = postJSON(t, server.URL+"/batches", map[string]interface{}{"id": "batch-1", "species": "杉木", "required_zone": "-80°C", "quantity": 100})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create batch status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 入位
	resp = postJSON(t, server.URL+"/batches/batch-1/place", map[string]interface{}{"storage_id": "pos1"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("place batch status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 检测
	resp = postJSON(t, server.URL+"/batches/batch-1/viability-tests", map[string]interface{}{"sample_count": 10, "consumed_count": 8, "retained_count": 2, "viability": 92.5})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add test status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 创建轮换计划
	plannedAt := clk.Now().Add(1 * time.Hour)
	resp = postJSON(t, server.URL+"/batches/batch-1/rotation-plans", map[string]interface{}{"target_storage_id": "pos2", "planned_at": plannedAt})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create plan status = %d", resp.StatusCode)
	}
	var plan map[string]interface{}
	decodeResp(t, resp, &plan)
	planID := plan["id"].(string)

	// 执行迁移
	clk.Advance(2 * time.Hour)
	resp = postJSON(t, server.URL+"/rotation-plans/"+planID+"/execute", map[string]interface{}{})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("execute plan status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 查询批次确认
	resp = getJSON(t, server.URL+"/batches/batch-1")
	var batch map[string]interface{}
	decodeResp(t, resp, &batch)
	if batch["status"] != "stored" || batch["storage_id"] != "pos2" {
		t.Fatalf("batch after migration = %+v", batch)
	}
	_ = svc
}

func TestHTTPRiskItemsEndpoint(t *testing.T) {
	server, _, clk := setupHTTP(t)
	defer server.Close()

	// 准备基本数据
	postJSON(t, server.URL+"/freezers", map[string]interface{}{"id": "fz1", "name": "柜A", "zone": "-80°C"}).Body.Close()
	postJSON(t, server.URL+"/storage-positions", map[string]interface{}{"id": "pos1", "freezer_id": "fz1", "label": "A-01", "capacity": 200}).Body.Close()
	postJSON(t, server.URL+"/batches", map[string]interface{}{"id": "batch-a", "species": "杉木", "required_zone": "-80°C", "quantity": 50}).Body.Close()
	postJSON(t, server.URL+"/batches/batch-a/place", map[string]interface{}{"storage_id": "pos1"}).Body.Close()
	clk.Advance(155 * 24 * time.Hour)

	resp := getJSON(t, server.URL+"/risk-items")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("risk items status = %d", resp.StatusCode)
	}
	var items []map[string]interface{}
	decodeResp(t, resp, &items)
	if len(items) != 1 {
		t.Fatalf("risk items len = %d, want 1", len(items))
	}
	if items[0]["batch_id"] != "batch-a" {
		t.Fatalf("unexpected risk item: %+v", items[0])
	}
}
