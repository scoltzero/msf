package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	telemetryHistoryRetentionSeconds = 360
	telemetryHistoryMinSeconds       = 10
	telemetryHistoryInterval         = time.Second
	telemetryMosDNSMarginSeconds     = 5
	telemetryMosDNSBootstrapLimit    = 5000
	telemetryMosDNSPollLimit         = 300
	telemetryMosDNSBurstLimit        = 2000
	telemetryHTTPTimeout             = 800 * time.Millisecond
	telemetryFreshCPUMaxAge          = 2 * time.Second
	telemetryMosDNSMaxBodyBytes      = 8 << 20
)

type systemHistorySample struct {
	TimestampSec  int64
	CPUPercent    float64
	MemoryPercent float64
	DownloadSpeed float64
	UploadSpeed   float64
	Connections   float64
}

type mihomoHistorySample struct {
	TimestampMs   int64   `json:"timestamp"`
	DownloadSpeed float64 `json:"download_speed"`
	UploadSpeed   float64 `json:"upload_speed"`
	Connections   int     `json:"connections"`
}

type mosdnsTrendBucketAccum struct {
	queries       int
	durationTotal float64
	durationCount int
}

type mosdnsFPState struct {
	maxCount     int
	bucketEndSec int64
}

type telemetryHistoryStore struct {
	mu sync.RWMutex

	system []systemHistorySample
	mihomo []mihomoHistorySample

	mosdnsBuckets        map[int64]*mosdnsTrendBucketAccum
	mosdnsSeenIDs        map[string]int64
	mosdnsSeenFP         map[string]mosdnsFPState
	mosdnsBootstrapped   bool
	mosdnsAuditPath      string
	mosdnsLastPoll       time.Time
	mosdnsLatestEntrySec int64

	cpuMu              sync.Mutex
	cpuCgroupChecked   bool
	cpuCgroup          cgroupCPUSource
	cpuHasCgroup       bool
	cpuLastAt          time.Time
	cpuLastCgroupUsage uint64
	cpuLastTimes       cpuTimes
	cpuHasPrev         bool
	cpuCachedAt        time.Time
	cpuCachedPercent   float64

	httpClient *http.Client

	loopMu   sync.Mutex
	loopRun  bool
	stopOnce sync.Once
	stopCh   chan struct{}
}

func newTelemetryHistoryStore() *telemetryHistoryStore {
	return &telemetryHistoryStore{
		system:        make([]systemHistorySample, 0, telemetryHistoryRetentionSeconds),
		mihomo:        make([]mihomoHistorySample, 0, telemetryHistoryRetentionSeconds),
		mosdnsBuckets: make(map[int64]*mosdnsTrendBucketAccum, telemetryHistoryRetentionSeconds+telemetryMosDNSMarginSeconds),
		mosdnsSeenIDs: make(map[string]int64),
		mosdnsSeenFP:  make(map[string]mosdnsFPState),
		httpClient:    &http.Client{Timeout: telemetryHTTPTimeout},
		stopCh:        make(chan struct{}),
	}
}

func clampTelemetrySeconds(seconds int) int {
	if seconds <= 0 {
		return telemetryHistoryRetentionSeconds
	}
	if seconds < telemetryHistoryMinSeconds {
		return telemetryHistoryMinSeconds
	}
	if seconds > telemetryHistoryRetentionSeconds {
		return telemetryHistoryRetentionSeconds
	}
	return seconds
}

func (s *telemetryHistoryStore) reset() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.system = s.system[:0]
	s.mihomo = s.mihomo[:0]
	s.mosdnsBuckets = make(map[int64]*mosdnsTrendBucketAccum, telemetryHistoryRetentionSeconds+telemetryMosDNSMarginSeconds)
	s.mosdnsSeenIDs = make(map[string]int64)
	s.mosdnsSeenFP = make(map[string]mosdnsFPState)
	s.mosdnsBootstrapped = false
	s.mosdnsAuditPath = ""
	s.mosdnsLastPoll = time.Time{}
	s.mosdnsLatestEntrySec = 0
	s.mu.Unlock()

	s.cpuMu.Lock()
	s.cpuLastAt = time.Time{}
	s.cpuLastCgroupUsage = 0
	s.cpuLastTimes = cpuTimes{}
	s.cpuHasPrev = false
	s.cpuCachedAt = time.Time{}
	s.cpuCachedPercent = 0
	s.cpuMu.Unlock()
}

func (s *telemetryHistoryStore) recordSystem(sample systemHistorySample) {
	if s == nil || sample.TimestampSec <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.system); n > 0 {
		if s.system[n-1].TimestampSec == sample.TimestampSec {
			s.system[n-1] = sample
			return
		}
		if sample.TimestampSec < s.system[n-1].TimestampSec {
			idx := sort.Search(n, func(i int) bool { return s.system[i].TimestampSec >= sample.TimestampSec })
			if idx < n && s.system[idx].TimestampSec == sample.TimestampSec {
				s.system[idx] = sample
			} else {
				s.system = append(s.system, systemHistorySample{})
				copy(s.system[idx+1:], s.system[idx:])
				s.system[idx] = sample
			}
		} else {
			s.system = append(s.system, sample)
		}
	} else {
		s.system = append(s.system, sample)
	}
	newest := s.system[len(s.system)-1].TimestampSec
	cutoff := newest - telemetryHistoryRetentionSeconds
	drop := 0
	for drop < len(s.system) && s.system[drop].TimestampSec < cutoff {
		drop++
	}
	if len(s.system)-drop > telemetryHistoryRetentionSeconds {
		drop = len(s.system) - telemetryHistoryRetentionSeconds
	}
	if drop > 0 {
		remaining := len(s.system) - drop
		copy(s.system[:remaining], s.system[drop:])
		s.system = s.system[:remaining]
	}
}

func (s *telemetryHistoryStore) systemHistoryMaps(seconds int) []map[string]any {
	if s == nil {
		return nil
	}
	seconds = clampTelemetrySeconds(seconds)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.system) == 0 {
		return nil
	}
	newest := s.system[len(s.system)-1].TimestampSec
	cutoff := newest - int64(seconds)
	out := make([]map[string]any, 0, len(s.system))
	for _, sample := range s.system {
		if sample.TimestampSec < cutoff {
			continue
		}
		out = append(out, systemHistorySampleToMap(sample))
	}
	return out
}

func systemHistorySampleToMap(sample systemHistorySample) map[string]any {
	t := time.Unix(sample.TimestampSec, 0)
	network := map[string]any{
		"download_speed":   sample.DownloadSpeed,
		"upload_speed":     sample.UploadSpeed,
		"connections":      sample.Connections,
		"connection_count": sample.Connections,
	}
	return map[string]any{
		"time":             t.Format(time.RFC3339),
		"timestamp":        sample.TimestampSec,
		"cpu_percent":      sample.CPUPercent,
		"memory_percent":   sample.MemoryPercent,
		"network":          network,
		"download_speed":   sample.DownloadSpeed,
		"upload_speed":     sample.UploadSpeed,
		"connections":      sample.Connections,
		"connection_count": sample.Connections,
	}
}

func (s *telemetryHistoryStore) recordMihomo(sample mihomoHistorySample) {
	if s == nil || sample.TimestampMs <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.mihomo); n > 0 {
		if s.mihomo[n-1].TimestampMs == sample.TimestampMs {
			s.mihomo[n-1] = sample
			return
		}
		if sample.TimestampMs < s.mihomo[n-1].TimestampMs {
			idx := sort.Search(n, func(i int) bool { return s.mihomo[i].TimestampMs >= sample.TimestampMs })
			if idx < n && s.mihomo[idx].TimestampMs == sample.TimestampMs {
				s.mihomo[idx] = sample
			} else {
				s.mihomo = append(s.mihomo, mihomoHistorySample{})
				copy(s.mihomo[idx+1:], s.mihomo[idx:])
				s.mihomo[idx] = sample
			}
		} else {
			s.mihomo = append(s.mihomo, sample)
		}
	} else {
		s.mihomo = append(s.mihomo, sample)
	}
	newest := s.mihomo[len(s.mihomo)-1].TimestampMs
	cutoff := newest - int64(telemetryHistoryRetentionSeconds)*1000
	drop := 0
	for drop < len(s.mihomo) && s.mihomo[drop].TimestampMs < cutoff {
		drop++
	}
	if len(s.mihomo)-drop > telemetryHistoryRetentionSeconds {
		drop = len(s.mihomo) - telemetryHistoryRetentionSeconds
	}
	if drop > 0 {
		remaining := len(s.mihomo) - drop
		copy(s.mihomo[:remaining], s.mihomo[drop:])
		s.mihomo = s.mihomo[:remaining]
	}
}

func (s *telemetryHistoryStore) mihomoHistoryPoints(seconds int) []mihomoHistorySample {
	if s == nil {
		return nil
	}
	seconds = clampTelemetrySeconds(seconds)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.mihomo) == 0 {
		return nil
	}
	newest := s.mihomo[len(s.mihomo)-1].TimestampMs
	cutoff := newest - int64(seconds)*1000
	out := make([]mihomoHistorySample, 0, len(s.mihomo))
	for _, sample := range s.mihomo {
		if sample.TimestampMs < cutoff {
			continue
		}
		out = append(out, sample)
	}
	return out
}

func (s *telemetryHistoryStore) mosdnsPollStale(now time.Time, maxAge time.Duration) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	last := s.mosdnsLastPoll
	bootstrapped := s.mosdnsBootstrapped
	s.mu.RUnlock()
	if !bootstrapped && last.IsZero() {
		return true
	}
	return last.IsZero() || now.Sub(last) >= maxAge
}

func (s *telemetryHistoryStore) mosdnsTrendBuckets(now time.Time, seconds int) ([]map[string]any, int, float64) {
	seconds = clampTelemetrySeconds(seconds)
	finalizedEndSec := now.Unix()
	startSec := finalizedEndSec - int64(seconds) + 1
	buckets := make([]map[string]any, 0, seconds)
	windowQueries := 0
	currentDurationMs := 0.0
	if s != nil {
		s.mu.RLock()
	}
	for sec := startSec; sec <= finalizedEndSec; sec++ {
		queries := 0
		durationMs := 0.0
		if s != nil {
			if acc := s.mosdnsBuckets[sec]; acc != nil {
				queries = acc.queries
				if acc.durationCount > 0 {
					durationMs = acc.durationTotal / float64(acc.durationCount)
				}
			}
		}
		windowQueries += queries
		if queries > 0 {
			currentDurationMs = durationMs
		}
		buckets = append(buckets, map[string]any{
			"timestamp":   sec * 1000,
			"queries":     queries,
			"duration_ms": durationMs,
		})
	}
	if s != nil {
		s.mu.RUnlock()
	}
	return buckets, windowQueries, currentDurationMs
}

func (s *telemetryHistoryStore) freshCPUPercent(now time.Time, maxAge time.Duration) (float64, bool) {
	if s == nil {
		return 0, false
	}
	s.cpuMu.Lock()
	defer s.cpuMu.Unlock()
	if s.cpuCachedAt.IsZero() || now.Sub(s.cpuCachedAt) > maxAge {
		return 0, false
	}
	return s.cpuCachedPercent, true
}

func (s *telemetryHistoryStore) storeCPUPercent(now time.Time, value float64) {
	if s == nil {
		return
	}
	s.cpuMu.Lock()
	s.cpuCachedAt = now
	s.cpuCachedPercent = value
	s.cpuMu.Unlock()
}

func (a *App) sampleBackgroundCPUPercent(now time.Time) float64 {
	if runtime.GOOS != "linux" {
		value := sampleCPUPercent()
		a.telemetry.storeCPUPercent(now, value)
		return value
	}
	s := a.telemetry
	s.cpuMu.Lock()
	if !s.cpuCgroupChecked {
		s.cpuCgroupChecked = true
		s.cpuCgroup, s.cpuHasCgroup = currentCgroupCPUSource()
	}
	hasCgroup := s.cpuHasCgroup
	cgroupSrc := s.cpuCgroup
	s.cpuMu.Unlock()

	if hasCgroup {
		usage, err := readCgroupCPUUsage(cgroupSrc.statPath)
		if err == nil {
			s.cpuMu.Lock()
			defer s.cpuMu.Unlock()
			if !s.cpuHasPrev || s.cpuLastAt.IsZero() || usage < s.cpuLastCgroupUsage || !now.After(s.cpuLastAt) {
				s.cpuHasPrev = true
				s.cpuLastAt = now
				s.cpuLastCgroupUsage = usage
				s.cpuCachedAt = now
				return s.cpuCachedPercent
			}
			elapsed := now.Sub(s.cpuLastAt)
			if value, ok := cgroupCPUPercent(s.cpuLastCgroupUsage, usage, elapsed, cgroupSrc.capacity); ok {
				s.cpuLastAt = now
				s.cpuLastCgroupUsage = usage
				s.cpuCachedAt = now
				s.cpuCachedPercent = value
				return value
			}
			return s.cpuCachedPercent
		}
	}

	cur, err := readCPUTimes()
	if err != nil {
		return 0
	}
	s.cpuMu.Lock()
	defer s.cpuMu.Unlock()
	if !s.cpuHasPrev || s.cpuLastAt.IsZero() || cur.total <= s.cpuLastTimes.total {
		s.cpuHasPrev = true
		s.cpuLastAt = now
		s.cpuLastTimes = cur
		s.cpuCachedAt = now
		return s.cpuCachedPercent
	}
	total := cur.total - s.cpuLastTimes.total
	idle := uint64(0)
	if cur.idle >= s.cpuLastTimes.idle {
		idle = cur.idle - s.cpuLastTimes.idle
	}
	s.cpuLastAt = now
	s.cpuLastTimes = cur
	if total == 0 || idle > total {
		return s.cpuCachedPercent
	}
	value := roundMetric(clampPercentFloat(float64(total-idle)*100/float64(total)), 1)
	s.cpuCachedAt = now
	s.cpuCachedPercent = value
	return value
}

func (a *App) fetchMihomoConnectionsSummaryWithClient(client *http.Client) (available bool, activeCount int, downloadTotal float64, uploadTotal float64) {
	if client == nil {
		client = &http.Client{Timeout: telemetryHTTPTimeout}
	}
	req, err := http.NewRequest(http.MethodGet, a.mihomoControllerURL("/connections"), nil)
	if err != nil {
		return false, 0, 0, 0
	}
	if secret := a.mihomoSecret(); secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, 0, 0, 0
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return false, 0, 0, 0
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil || len(body) == 0 {
		return false, 0, 0, 0
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return false, 0, 0, 0
	}
	return true, len(anySlice(raw["connections"])), numericMapValue(raw, "downloadTotal"), numericMapValue(raw, "uploadTotal")
}

func (a *App) sampleLiveSystemHistoryPoint(now time.Time) map[string]any {
	mem := readMemInfo()
	memUsed := uint64(0)
	if mem["MemTotal"] >= mem["MemAvailable"] {
		memUsed = mem["MemTotal"] - mem["MemAvailable"]
	}
	cpuPercent, ok := a.telemetry.freshCPUPercent(now, telemetryFreshCPUMaxAge)
	if !ok {
		cpuPercent = sampleCPUPercent()
	}
	network := a.monitorNetworkSnapshot(now)
	sample := systemHistorySample{
		TimestampSec:  now.Truncate(time.Second).Unix(),
		CPUPercent:    cpuPercent,
		MemoryPercent: percent(memUsed, mem["MemTotal"]),
		DownloadSpeed: numericMapValue(network, "download_speed"),
		UploadSpeed:   numericMapValue(network, "upload_speed"),
		Connections:   numericMapValue(network, "connections"),
	}
	a.telemetry.recordSystem(sample)
	return systemHistorySampleToMap(sample)
}

func (a *App) sampleLiveMihomoHistoryPoint(now time.Time) mihomoHistorySample {
	connections := a.mihomoConnectionsSummary()
	var downSpeed, upSpeed float64
	activeCount := 0
	if boolMapValue(connections, "available", false) {
		traffic := a.mihomoTrafficFromConnections(connections, now)
		downSpeed = numericMapValue(traffic, "down")
		upSpeed = numericMapValue(traffic, "up")
		activeCount = int(numericMapValue(connections, "active_count"))
	}
	sample := mihomoHistorySample{
		TimestampMs:   now.Truncate(time.Second).Unix() * 1000,
		DownloadSpeed: downSpeed,
		UploadSpeed:   upSpeed,
		Connections:   activeCount,
	}
	a.telemetry.recordMihomo(sample)
	return sample
}

func (a *App) sampleTelemetryOnce(now time.Time) {
	if a == nil || a.telemetry == nil {
		return
	}
	sec := now.Truncate(time.Second).Unix()
	tsMs := sec * 1000

	var (
		wg              sync.WaitGroup
		mihomoAvailable bool
		mihomoConns     int
		mihomoDownTotal float64
		mihomoUpTotal   float64
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		available, conns, downTotal, upTotal := a.fetchMihomoConnectionsSummaryWithClient(a.telemetry.httpClient)
		mihomoAvailable = available
		mihomoConns = conns
		mihomoDownTotal = downTotal
		mihomoUpTotal = upTotal
		var downSpeed, upSpeed float64
		if available {
			connections := map[string]any{
				"available":     true,
				"total":         conns,
				"active_count":  conns,
				"downloadTotal": downTotal,
				"uploadTotal":   upTotal,
			}
			traffic := a.mihomoTrafficFromConnections(connections, now)
			downSpeed = numericMapValue(traffic, "down")
			upSpeed = numericMapValue(traffic, "up")
		}
		a.telemetry.recordMihomo(mihomoHistorySample{
			TimestampMs:   tsMs,
			DownloadSpeed: downSpeed,
			UploadSpeed:   upSpeed,
			Connections:   conns,
		})
	}()
	go func() {
		defer wg.Done()
		a.sampleMosDNSTrend(now)
	}()
	wg.Wait()

	cpu := a.sampleBackgroundCPUPercent(now)
	mem := readMemInfo()
	memUsed := uint64(0)
	if mem["MemTotal"] >= mem["MemAvailable"] {
		memUsed = mem["MemTotal"] - mem["MemAvailable"]
	}
	var connFloat float64
	if mihomoAvailable {
		connFloat = float64(mihomoConns)
	}
	network := a.monitorNetworkSnapshotWithMihomo(now, connFloat, mihomoDownTotal, mihomoUpTotal)
	a.telemetry.recordSystem(systemHistorySample{
		TimestampSec:  sec,
		CPUPercent:    cpu,
		MemoryPercent: percent(memUsed, mem["MemTotal"]),
		DownloadSpeed: numericMapValue(network, "download_speed"),
		UploadSpeed:   numericMapValue(network, "upload_speed"),
		Connections:   connFloat,
	})
}

var mosdnsAuditCandidatePaths = []string{
	"/api/v2/audit/logs",
	"/api/v1/audit/logs",
	"/api/query-logs",
	"/query-logs",
	"/plugins/query_log/get",
}

func (a *App) fetchMosDNSAuditTrendRaw(limit int) ([]map[string]any, string, bool) {
	s := a.telemetry
	s.mu.RLock()
	cachedPath := s.mosdnsAuditPath
	s.mu.RUnlock()

	candidates := mosdnsAuditCandidatePaths
	if cachedPath != "" {
		candidates = append([]string{cachedPath}, mosdnsAuditCandidatePaths...)
	}
	seen := make(map[string]struct{}, len(candidates))
	for _, path := range candidates {
		if _, dup := seen[path]; dup {
			continue
		}
		seen[path] = struct{}{}
		endpoint := a.mosDNSAPIURL(fmt.Sprintf("%s?limit=%d", path, limit))
		rows, ok, dialFailed := fetchMosDNSAuditJSONRows(s.httpClient, endpoint)
		if dialFailed {
			return nil, "", false
		}
		if ok {
			return rows, path, true
		}
	}
	return nil, "", false
}

func fetchMosDNSAuditJSONRows(client *http.Client, endpoint string) ([]map[string]any, bool, bool) {
	if client == nil {
		client = &http.Client{Timeout: telemetryHTTPTimeout}
	}
	resp, err := client.Get(endpoint)
	if err != nil {
		// Network/connection failure (e.g. port closed or service stopped): abort early
		// rather than probing every fallback endpoint.
		var netErr interface{ Timeout() bool }
		if errors.As(err, &netErr) || strings.Contains(strings.ToLower(err.Error()), "connection refused") || strings.Contains(strings.ToLower(err.Error()), "no such host") {
			return nil, false, true
		}
		return nil, false, true
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, false, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, telemetryMosDNSMaxBodyBytes))
	if err != nil || len(body) == 0 {
		return nil, false, false
	}
	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, false, false
	}
	rows, ok := extractMosDNSTrendRows(raw)
	return rows, ok, false
}

func extractMosDNSTrendRows(raw any) ([]map[string]any, bool) {
	switch v := raw.(type) {
	case []any:
		out := make([]map[string]any, 0, len(v))
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out, true
	case map[string]any:
		for _, key := range []string{"data", "logs", "items", "records", "queries"} {
			if arr, ok := v[key].([]any); ok {
				out := make([]map[string]any, 0, len(arr))
				for _, item := range arr {
					if m, ok := item.(map[string]any); ok {
						out = append(out, m)
					}
				}
				return out, true
			}
			if nested, ok := v[key].(map[string]any); ok {
				if rows, ok := extractMosDNSTrendRows(nested); ok {
					return rows, true
				}
			}
		}
	}
	return nil, false
}

func (a *App) sampleMosDNSTrend(now time.Time) {
	if a == nil || a.telemetry == nil {
		return
	}
	s := a.telemetry
	s.mu.Lock()
	bootstrapped := s.mosdnsBootstrapped
	prevLatestSec := s.mosdnsLatestEntrySec
	s.mosdnsLastPoll = now
	s.mu.Unlock()

	limit := telemetryMosDNSPollLimit
	if !bootstrapped {
		limit = telemetryMosDNSBootstrapLimit
	}
	rows, workingPath, ok := a.fetchMosDNSAuditTrendRaw(limit)
	if !ok {
		return
	}
	if bootstrapped && len(rows) >= telemetryMosDNSPollLimit && prevLatestSec > 0 {
		oldestSec := int64(0)
		for _, row := range rows {
			t, valid := parseTelemetryTimestamp(rowRawTimeValue(row))
			if !valid {
				continue
			}
			sec := t.Unix()
			if oldestSec == 0 || sec < oldestSec {
				oldestSec = sec
			}
		}
		if oldestSec >= prevLatestSec {
			if burstRows, burstPath, burstOK := a.fetchMosDNSAuditTrendRaw(telemetryMosDNSBurstLimit); burstOK {
				rows = burstRows
				workingPath = burstPath
			}
		}
	}

	cutoffSec := now.Unix() - telemetryHistoryRetentionSeconds - telemetryMosDNSMarginSeconds
	type parsedRow struct {
		bucketEndSec int64
		durationMs   float64
		explicitID   string
		fp           string
	}
	batchFPCounts := make(map[string]int)
	batchFPBucket := make(map[string]int64)
	batchFPDuration := make(map[string]float64)
	parsed := make([]parsedRow, 0, len(rows))
	latestSec := prevLatestSec

	for _, row := range rows {
		rawTime := rowRawTimeValue(row)
		t, valid := parseTelemetryTimestamp(rawTime)
		if !valid {
			continue
		}
		entrySec := t.Unix()
		if entrySec > latestSec {
			latestSec = entrySec
		}
		bucketEndSec := entrySec + 1
		if bucketEndSec < cutoffSec {
			continue
		}
		durationMs := firstFloat(row, "duration_ms", "elapsed_ms", "cost_ms", "latency_ms", "duration", "elapsed", "cost")
		explicitID := firstString(row, "trace_id", "id")
		if strings.HasPrefix(explicitID, "log-") {
			explicitID = ""
		}
		if explicitID != "" {
			parsed = append(parsed, parsedRow{
				bucketEndSec: bucketEndSec,
				durationMs:   durationMs,
				explicitID:   explicitID,
			})
			continue
		}
		queryName := firstString(row, "query_name", "query", "domain", "qname", "name", "host")
		clientIP := firstString(row, "client_ip", "client", "client_addr", "remote_addr", "src")
		queryType := strings.ToUpper(firstString(row, "query_type", "qtype", "type"))
		fp := fmt.Sprintf("%s|%s|%s|%s|%.4f", fmtAny(rawTime), queryName, clientIP, queryType, durationMs)
		batchFPCounts[fp]++
		batchFPBucket[fp] = bucketEndSec
		batchFPDuration[fp] = durationMs
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.mosdnsBootstrapped = true
	if workingPath != "" {
		s.mosdnsAuditPath = workingPath
	}
	if latestSec > s.mosdnsLatestEntrySec {
		s.mosdnsLatestEntrySec = latestSec
	}
	addToBucket := func(bucketEndSec int64, durationMs float64) {
		acc := s.mosdnsBuckets[bucketEndSec]
		if acc == nil {
			acc = &mosdnsTrendBucketAccum{}
			s.mosdnsBuckets[bucketEndSec] = acc
		}
		acc.queries++
		if durationMs > 0 {
			acc.durationTotal += durationMs
			acc.durationCount++
		}
	}
	for _, row := range parsed {
		if _, seen := s.mosdnsSeenIDs[row.explicitID]; seen {
			continue
		}
		s.mosdnsSeenIDs[row.explicitID] = row.bucketEndSec
		addToBucket(row.bucketEndSec, row.durationMs)
	}
	for fp, count := range batchFPCounts {
		state := s.mosdnsSeenFP[fp]
		if count <= state.maxCount {
			continue
		}
		delta := count - state.maxCount
		bucketEndSec := batchFPBucket[fp]
		durationMs := batchFPDuration[fp]
		s.mosdnsSeenFP[fp] = mosdnsFPState{maxCount: count, bucketEndSec: bucketEndSec}
		for i := 0; i < delta; i++ {
			addToBucket(bucketEndSec, durationMs)
		}
	}
	for sec := range s.mosdnsBuckets {
		if sec < cutoffSec {
			delete(s.mosdnsBuckets, sec)
		}
	}
	for id, sec := range s.mosdnsSeenIDs {
		if sec < cutoffSec {
			delete(s.mosdnsSeenIDs, id)
		}
	}
	for fp, state := range s.mosdnsSeenFP {
		if state.bucketEndSec < cutoffSec {
			delete(s.mosdnsSeenFP, fp)
		}
	}
}

func rowRawTimeValue(row map[string]any) any {
	for _, key := range []string{"query_time", "time", "timestamp", "created_at", "datetime"} {
		if v, ok := row[key]; ok && v != nil {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
			return v
		}
	}
	return nil
}

func parseTelemetryTimestamp(value any) (time.Time, bool) {
	if value == nil {
		return time.Time{}, false
	}
	numericToTime := func(n float64) (time.Time, bool) {
		if n <= 0 {
			return time.Time{}, false
		}
		if n > 10_000_000_000 {
			sec := int64(n) / 1000
			nsec := (int64(n) % 1000) * int64(time.Millisecond)
			return time.Unix(sec, nsec), true
		}
		sec := int64(n)
		nsec := int64((n - float64(sec)) * float64(time.Second))
		return time.Unix(sec, nsec), true
	}
	switch v := value.(type) {
	case time.Time:
		if v.IsZero() {
			return time.Time{}, false
		}
		return v, true
	case int:
		return numericToTime(float64(v))
	case int64:
		return numericToTime(float64(v))
	case float64:
		return numericToTime(v)
	case json.Number:
		if n, err := v.Float64(); err == nil {
			return numericToTime(n)
		}
	case string:
		text := strings.TrimSpace(v)
		if text == "" {
			return time.Time{}, false
		}
		if n, err := strconv.ParseFloat(text, 64); err == nil {
			return numericToTime(n)
		}
		for _, layout := range []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02T15:04:05.999999999-0700",
			"2006-01-02T15:04:05-0700",
			"2006-01-02 15:04:05.999999999Z07:00",
			"2006-01-02 15:04:05Z07:00",
			"2006-01-02 15:04:05.999999999",
			"2006-01-02 15:04:05",
		} {
			if strings.Contains(layout, "07") || strings.Contains(layout, "Z") {
				if parsed, err := time.Parse(layout, text); err == nil {
					return parsed, true
				}
			} else {
				if parsed, err := time.ParseInLocation(layout, text, time.Local); err == nil {
					return parsed, true
				}
			}
		}
	}
	return time.Time{}, false
}

func (a *App) startTelemetryHistoryLoop() {
	if a == nil || a.telemetry == nil {
		return
	}
	a.telemetry.loopMu.Lock()
	if a.telemetry.loopRun {
		a.telemetry.loopMu.Unlock()
		return
	}
	a.telemetry.loopRun = true
	stopCh := a.telemetry.stopCh
	a.telemetry.loopMu.Unlock()

	go func() {
		a.sampleTelemetryOnce(time.Now())
		ticker := time.NewTicker(telemetryHistoryInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case now := <-ticker.C:
				a.sampleTelemetryOnce(now)
			}
		}
	}()
}

func (a *App) stopTelemetryHistoryLoop() {
	if a == nil || a.telemetry == nil {
		return
	}
	a.telemetry.stopOnce.Do(func() {
		close(a.telemetry.stopCh)
	})
}
