package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSystemTelemetryHistoryRetainsAndPrunes360s(t *testing.T) {
	controller := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/connections" {
			writeJSON(w, http.StatusOK, map[string]any{"connections": []any{}, "downloadTotal": 0, "uploadTotal": 0})
			return
		}
		http.NotFound(w, r)
	}))
	defer controller.Close()

	app := newTestApp(t)
	app.setSetting("mihomo_controller_endpoint", controller.URL)
	base := int64(1_700_000_000)
	for i := int64(0); i < 400; i++ {
		app.telemetry.recordSystem(systemHistorySample{
			TimestampSec:  base + i,
			CPUPercent:    float64(i % 100),
			MemoryPercent: 50,
			DownloadSpeed: float64(i * 10),
			UploadSpeed:   float64(i * 5),
			Connections:   float64(i % 20),
		})
	}

	token := tokenForRole(t, app, "admin")
	res := requestJSON(t, app, http.MethodGet, "/api/v1/monitor/history", token, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("monitor history status=%d body=%s", res.Code, res.Body.String())
	}
	var body struct {
		Success bool             `json:"success"`
		Data    []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Success || len(body.Data) != telemetryHistoryRetentionSeconds {
		t.Fatalf("expected %d system points, got %d", telemetryHistoryRetentionSeconds, len(body.Data))
	}
	firstTS := int64(numericMapValue(body.Data[0], "timestamp"))
	lastTS := int64(numericMapValue(body.Data[len(body.Data)-1], "timestamp"))
	if firstTS != base+40 || lastTS != base+399 {
		t.Fatalf("unexpected system retention range: first=%d last=%d want=[%d,%d]", firstTS, lastTS, base+40, base+399)
	}
}

func TestMihomoTelemetryHistoryEndpointAndWindow(t *testing.T) {
	controller := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/connections" {
			writeJSON(w, http.StatusOK, map[string]any{
				"connections":   []any{map[string]any{"id": "1"}, map[string]any{"id": "2"}},
				"downloadTotal": 2000,
				"uploadTotal":   500,
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer controller.Close()

	app := newTestApp(t)
	app.setSetting("mihomo_controller_endpoint", controller.URL)
	token := tokenForRole(t, app, "admin")

	// Empty buffer falls back to a single live sample.
	liveRes := requestJSON(t, app, http.MethodGet, "/api/v1/mihomo/history", token, nil)
	if liveRes.Code != http.StatusOK {
		t.Fatalf("live mihomo history status=%d body=%s", liveRes.Code, liveRes.Body.String())
	}
	var liveBody struct {
		Data []mihomoHistorySample `json:"data"`
	}
	if err := json.Unmarshal(liveRes.Body.Bytes(), &liveBody); err != nil {
		t.Fatal(err)
	}
	if len(liveBody.Data) != 1 || liveBody.Data[0].Connections != 2 {
		t.Fatalf("expected 1 live sample with 2 connections, got %#v", liveBody.Data)
	}

	// Populate 400s and confirm pruning + ?seconds=65 slicing.
	app.telemetry.reset()
	baseMs := int64(1_700_000_000_000)
	for i := int64(0); i < 400; i++ {
		app.telemetry.recordMihomo(mihomoHistorySample{
			TimestampMs:   baseMs + i*1000,
			DownloadSpeed: float64(i * 100),
			UploadSpeed:   float64(i * 50),
			Connections:   int(i),
		})
	}
	fullRes := requestJSON(t, app, http.MethodGet, "/api/v1/mihomo/history", token, nil)
	var fullBody struct {
		Data []mihomoHistorySample `json:"data"`
	}
	if err := json.Unmarshal(fullRes.Body.Bytes(), &fullBody); err != nil {
		t.Fatal(err)
	}
	if len(fullBody.Data) != telemetryHistoryRetentionSeconds {
		t.Fatalf("expected %d mihomo points, got %d", telemetryHistoryRetentionSeconds, len(fullBody.Data))
	}

	sliceRes := requestJSON(t, app, http.MethodGet, "/api/v1/mihomo/history?seconds=65", token, nil)
	var sliceBody struct {
		Data []mihomoHistorySample `json:"data"`
	}
	if err := json.Unmarshal(sliceRes.Body.Bytes(), &sliceBody); err != nil {
		t.Fatal(err)
	}
	if len(sliceBody.Data) != 66 {
		t.Fatalf("expected 66 points within 65s inclusive window, got %d", len(sliceBody.Data))
	}
}

func TestMosDNSTrendDeduplicatesAggregatesAndRetains360s(t *testing.T) {
	now := time.Unix(1_700_000_400, 500_000_000).UTC()
	pollCount := 0
	mosdns := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/audit/logs" {
			http.NotFound(w, r)
			return
		}
		pollCount++
		logs := []map[string]any{
			// Explicit trace_id repeated across polls -> must count once.
			{"trace_id": "abc-1", "query_time": time.Unix(now.Unix()-1, 200_000_000).UTC().Format(time.RFC3339Nano), "query_name": "a.example", "client_ip": "10.0.0.1", "query_type": "A", "duration_ms": 10},
			{"trace_id": "abc-2", "query_time": time.Unix(now.Unix()-1, 800_000_000).UTC().Format(time.RFC3339Nano), "query_name": "b.example", "client_ip": "10.0.0.1", "query_type": "AAAA", "duration_ms": 20},
			// Missing trace_id (synthetic fallback) -> identical entries in same batch count both; repeated poll must not double-count.
			{"query_time": time.Unix(now.Unix()-30, 0).UTC().Format(time.RFC3339), "query_name": "dup.example", "client_ip": "10.0.0.2", "query_type": "A", "duration_ms": 5},
			{"query_time": time.Unix(now.Unix()-30, 0).UTC().Format(time.RFC3339), "query_name": "dup.example", "client_ip": "10.0.0.2", "query_type": "A", "duration_ms": 5},
			// Unfinished current second -> must be excluded from finalized buckets.
			{"trace_id": "future-sec", "query_time": time.Unix(now.Unix(), 100_000_000).UTC().Format(time.RFC3339Nano), "query_name": "now.example", "client_ip": "10.0.0.1", "query_type": "A", "duration_ms": 99},
			// Older than 365s -> must be pruned.
			{"trace_id": "old-1", "query_time": time.Unix(now.Unix()-400, 0).UTC().Format(time.RFC3339), "query_name": "old.example", "client_ip": "10.0.0.1", "query_type": "A", "duration_ms": 7},
		}
		if pollCount >= 2 {
			// Simulate one more identical non-ID query arriving in the second poll.
			logs = append(logs, map[string]any{"query_time": time.Unix(now.Unix()-30, 0).UTC().Format(time.RFC3339), "query_name": "dup.example", "client_ip": "10.0.0.2", "query_type": "A", "duration_ms": 5})
		}
		writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
	}))
	defer mosdns.Close()

	app := newTestApp(t)
	app.setSetting("mosdns_api_endpoint", mosdns.URL)
	app.sampleMosDNSTrend(now)
	app.sampleMosDNSTrend(now)

	buckets, windowQueries, currentDurationMs := app.telemetry.mosdnsTrendBuckets(now, telemetryHistoryRetentionSeconds)
	if len(buckets) != telemetryHistoryRetentionSeconds {
		t.Fatalf("expected %d buckets, got %d", telemetryHistoryRetentionSeconds, len(buckets))
	}
	if windowQueries != 5 {
		t.Fatalf("expected 5 deduplicated queries (2 explicit + 3 non-ID), got %d", windowQueries)
	}
	last := buckets[len(buckets)-1]
	if last["timestamp"].(int64) != now.Unix()*1000 || last["queries"].(int) != 2 || last["duration_ms"].(float64) != 15 {
		t.Fatalf("unexpected last bucket: %#v", last)
	}
	if currentDurationMs != 15 {
		t.Fatalf("expected current_duration_ms=15, got %v", currentDurationMs)
	}
	dupBucket := buckets[len(buckets)-30]
	if dupBucket["queries"].(int) != 3 || dupBucket["duration_ms"].(float64) != 5 {
		t.Fatalf("unexpected fallback-dedup bucket: %#v", dupBucket)
	}

	// Verify HTTP endpoint returns the same structure.
	token := tokenForRole(t, app, "admin")
	res := requestJSON(t, app, http.MethodGet, "/api/v1/mosdns/trend", token, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("mosdns trend status=%d body=%s", res.Code, res.Body.String())
	}
	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Buckets []map[string]any `json:"buckets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Success || len(body.Data.Buckets) != telemetryHistoryRetentionSeconds {
		t.Fatalf("unexpected mosdns trend response: ok=%v buckets=%d", body.Success, len(body.Data.Buckets))
	}

	// Verify factory reset clears all 3 buffers.
	app.telemetry.recordSystem(systemHistorySample{TimestampSec: now.Unix(), CPUPercent: 1})
	app.telemetry.recordMihomo(mihomoHistorySample{TimestampMs: now.Unix() * 1000, Connections: 1})
	app.clearFactoryResetCaches()
	if got := app.telemetry.systemHistoryMaps(360); len(got) != 0 {
		t.Fatalf("system history not cleared: %d", len(got))
	}
	if got := app.telemetry.mihomoHistoryPoints(360); len(got) != 0 {
		t.Fatalf("mihomo history not cleared: %d", len(got))
	}
	if _, q, _ := app.telemetry.mosdnsTrendBuckets(now, 360); q != 0 {
		t.Fatalf("mosdns history not cleared: %d", q)
	}
}
