package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

func (a *App) registerMosDNSRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/mosdns/status", a.handleMosDNSStatus)
	mux.HandleFunc("GET /api/v1/mosdns/overview", a.handleMosDNSOverview)
	mux.HandleFunc("GET /api/v1/mosdns/overview/dashboard", a.handleMosDNSOverview)
	mux.HandleFunc("GET /api/v1/mosdns/stats", a.handleMosDNSStats)
	mux.HandleFunc("GET /api/v1/mosdns/metrics", a.handleMosDNSMetrics)
	mux.HandleFunc("GET /api/v1/mosdns/version", a.handleMosDNSVersion)
	mux.HandleFunc("GET /api/v1/mosdns/versions", a.handleMosDNSVersions)
	mux.HandleFunc("POST /api/v1/mosdns/version", a.handleMosDNSVersionSwitch)
	mux.HandleFunc("GET /api/v1/mosdns/logs", a.handleMosDNSLogs)
	mux.HandleFunc("POST /api/v1/mosdns/install", a.handleMosDNSInstall)
	mux.HandleFunc("POST /api/v1/mosdns/start", a.handleMosDNSStart)
	mux.HandleFunc("POST /api/v1/mosdns/stop", a.handleMosDNSStop)
	mux.HandleFunc("POST /api/v1/mosdns/restart", a.handleMosDNSRestart)
	mux.HandleFunc("POST /api/v1/mosdns/cache/clear", a.handleMosDNSCacheClear)
	mux.HandleFunc("POST /api/v1/mosdns/clear-cache", a.handleMosDNSCacheClear)

	mux.HandleFunc("GET /api/v1/mosdns/clients", a.handleMosDNSClients)
	mux.HandleFunc("POST /api/v1/mosdns/clients", a.handleMosDNSClientCreate)
	mux.HandleFunc("PATCH /api/v1/mosdns/clients/{id}", a.handleMosDNSClientPatch)
	mux.HandleFunc("DELETE /api/v1/mosdns/clients/{id}", a.handleMosDNSClientDelete)
	mux.HandleFunc("POST /api/v1/mosdns/clients/{id}/move", a.handleMosDNSClientMove)
	mux.HandleFunc("POST /api/v1/mosdns/clients/scan", a.handleMosDNSClientScan)
	mux.HandleFunc("POST /api/v1/mosdns/clients/scan/reset", a.handleMosDNSClientScanReset)
	mux.HandleFunc("GET /api/v1/mosdns/clients/scan/{id}", a.handleMosDNSClientScanTask)
	mux.HandleFunc("POST /api/v1/mosdns/scan", a.handleMosDNSClientScan)
	mux.HandleFunc("GET /api/v1/mosdns/client-ips", a.handleMosDNSClientIPs)
	mux.HandleFunc("POST /api/v1/mosdns/client-ips", a.handleMosDNSClientIPCreate)
	mux.HandleFunc("DELETE /api/v1/mosdns/client-ips/{id}", a.handleMosDNSClientIPDelete)
	mux.HandleFunc("GET /api/v1/mosdns/client-proxy-mode", a.handleMosDNSClientProxyMode)
	mux.HandleFunc("POST /api/v1/mosdns/client-proxy-mode", a.handleMosDNSClientProxyModePut)

	mux.HandleFunc("GET /api/v1/mosdns/rules", a.handleMosDNSRules)
	mux.HandleFunc("POST /api/v1/mosdns/rules/{type}/import", a.handleMosDNSRuleImport)
	mux.HandleFunc("GET /api/v1/mosdns/rules/{type}/export", a.handleMosDNSRuleExport)
	mux.HandleFunc("GET /api/v1/mosdns/rules/{path...}", a.handleMosDNSRuleGet)
	mux.HandleFunc("PUT /api/v1/mosdns/rules/{path...}", a.handleMosDNSRulePut)
	mux.HandleFunc("POST /api/v1/mosdns/rules/{path...}", a.handleMosDNSRulePut)
	mux.HandleFunc("DELETE /api/v1/mosdns/rules/{path...}", a.handleMosDNSRuleDelete)
	mux.HandleFunc("GET /api/v1/mosdns/switches", a.handleMosDNSSwitches)
	mux.HandleFunc("PUT /api/v1/mosdns/switches", a.handleMosDNSSwitchesPut)
	mux.HandleFunc("GET /api/v1/mosdns/feature-switches", a.handleMosDNSSwitches)
	mux.HandleFunc("PUT /api/v1/mosdns/feature-switches", a.handleMosDNSSwitchesPut)

	mux.HandleFunc("GET /api/v1/mosdns/query-log", a.handleMosDNSQueryLog)
	mux.HandleFunc("GET /api/v1/mosdns/query-logs", a.handleMosDNSQueryLog)
	mux.HandleFunc("GET /api/v1/mosdns/query-meta", a.handleMosDNSQueryMeta)
	mux.HandleFunc("GET /api/v1/mosdns/trend", a.handleMosDNSTrend)
	mux.HandleFunc("GET /api/v1/mosdns/rule-sets", a.handleMosDNSRuleSets)
	mux.HandleFunc("POST /api/v1/mosdns/rule-sets", a.handleMosDNSRuleSourceCreate)
	mux.HandleFunc("GET /api/v1/mosdns/rule-sets/{id}", a.handleMosDNSRuleSourceGet)
	mux.HandleFunc("PUT /api/v1/mosdns/rule-sets/{id}", a.handleMosDNSRuleSourcePut)
	mux.HandleFunc("PATCH /api/v1/mosdns/rule-sets/{id}", a.handleMosDNSRuleSourcePut)
	mux.HandleFunc("DELETE /api/v1/mosdns/rule-sets/{id}", a.handleMosDNSRuleSourceDelete)
	mux.HandleFunc("POST /api/v1/mosdns/rule-sets/{id}/update", a.handleMosDNSRuleSourceUpdate)
	mux.HandleFunc("POST /api/v1/mosdns/rule-sets/update", a.handleMosDNSRuleSourcesUpdateAll)
	mux.HandleFunc("POST /api/v1/mosdns/rule-sets/refresh", a.handleMosDNSRuleSourcesUpdateAll)
	mux.HandleFunc("GET /api/v1/mosdns/rule-sources", a.handleMosDNSRuleSets)
	mux.HandleFunc("POST /api/v1/mosdns/rule-sources", a.handleMosDNSRuleSourceCreate)
	mux.HandleFunc("GET /api/v1/mosdns/rule-sources/{id}", a.handleMosDNSRuleSourceGet)
	mux.HandleFunc("PUT /api/v1/mosdns/rule-sources/{id}", a.handleMosDNSRuleSourcePut)
	mux.HandleFunc("PATCH /api/v1/mosdns/rule-sources/{id}", a.handleMosDNSRuleSourcePut)
	mux.HandleFunc("DELETE /api/v1/mosdns/rule-sources/{id}", a.handleMosDNSRuleSourceDelete)
	mux.HandleFunc("POST /api/v1/mosdns/rule-sources/{id}/update", a.handleMosDNSRuleSourceUpdate)
	mux.HandleFunc("POST /api/v1/mosdns/rule-sources/update", a.handleMosDNSRuleSourcesUpdateAll)
	mux.HandleFunc("GET /api/v1/mosdns/adguard/rules", a.handleMosDNSAdguardRules)
	mux.HandleFunc("POST /api/v1/mosdns/adguard/rules", a.handleMosDNSAdguardRuleCreate)
	mux.HandleFunc("PUT /api/v1/mosdns/adguard/rules/{id}", a.handleMosDNSAdguardRulePut)
	mux.HandleFunc("DELETE /api/v1/mosdns/adguard/rules/{id}", a.handleMosDNSAdguardRuleDelete)
	mux.HandleFunc("POST /api/v1/mosdns/adguard/update", a.handleMosDNSAdguardUpdate)
	mux.HandleFunc("GET /api/v1/mosdns/geosite/rules", a.handleMosDNSGeositeRules)
	mux.HandleFunc("PUT /api/v1/mosdns/geosite/rules/{type}/{name}", a.handleMosDNSGeositeRulePut)
	mux.HandleFunc("DELETE /api/v1/mosdns/geosite/rules/{type}/{name}", a.handleMosDNSGeositeRuleDelete)
	mux.HandleFunc("POST /api/v1/mosdns/geosite/rules/{type}/{name}/update", a.handleMosDNSGeositeRuleUpdate)
	mux.HandleFunc("GET /api/v1/mosdns/audit", a.handleMosDNSAudit)
	mux.HandleFunc("GET /api/v1/mosdns/audit/rank", a.handleMosDNSAuditRank)
	mux.HandleFunc("GET /api/v1/mosdns/audit/ranks", a.handleMosDNSAuditRank)
	mux.HandleFunc("GET /api/v1/mosdns/audit/stats", a.handleMosDNSAuditStats)
	mux.HandleFunc("GET /api/v1/mosdns/cache/detailed", a.handleMosDNSCacheDetailed)
	mux.HandleFunc("GET /api/v1/mosdns/upstream/stats", a.handleMosDNSUpstreamStats)
	mux.HandleFunc("GET /api/v1/mosdns/routing/task", a.handleMosDNSRoutingTask)
	mux.HandleFunc("GET /api/v1/mosdns/upstreams", a.handleMosDNSUpstreams)
	mux.HandleFunc("PUT /api/v1/mosdns/upstreams", a.handleMosDNSUpstreamsPut)
	mux.HandleFunc("GET /api/v1/mosdns/forward-settings", a.handleMosDNSUpstreams)
	mux.HandleFunc("PUT /api/v1/mosdns/forward-settings", a.handleMosDNSUpstreamsPut)
	mux.HandleFunc("GET /api/v1/mosdns/config/file", a.handleMosDNSConfigFile)
	mux.HandleFunc("PUT /api/v1/mosdns/config/file", a.handleMosDNSConfigFilePut)
	mux.HandleFunc("GET /api/v1/mosdns/config/files", a.handleMosDNSConfigFiles)
	mux.HandleFunc("GET /api/v1/mosdns/config/download", a.handleMosDNSConfigDownload)
	mux.HandleFunc("POST /api/v1/mosdns/config/upload", a.handleMosDNSConfigUpload)

	mux.HandleFunc("GET /api/v1/mosdns/system/cache", a.handleMosDNSSystemCache)
	mux.HandleFunc("POST /api/v1/mosdns/system/cache/clear", a.handleMosDNSCacheClear)
	mux.HandleFunc("GET /api/v1/mosdns/system/client-ip-list", a.handleMosDNSClientIPListGet)
	mux.HandleFunc("POST /api/v1/mosdns/system/client-ip-list", a.handleMosDNSClientIPListPut)
	mux.HandleFunc("GET /api/v1/mosdns/system/domains/{name...}", a.handleMosDNSSystemDomains)
	mux.HandleFunc("GET /api/v1/mosdns/system/feature-switches", a.handleMosDNSSystemFeatureSwitches)
	mux.HandleFunc("POST /api/v1/mosdns/system/feature-switches", a.handleMosDNSSystemFeatureSwitchesPut)
	mux.HandleFunc("GET /api/v1/mosdns/system/forward-settings", a.handleMosDNSUpstreams)
	mux.HandleFunc("POST /api/v1/mosdns/system/forward-settings", a.handleMosDNSUpstreamsPut)
	mux.HandleFunc("GET /api/v1/mosdns/system/log-capacity", a.handleMosDNSLogCapacity)
	mux.HandleFunc("POST /api/v1/mosdns/system/log-capacity", a.handleMosDNSLogCapacityPut)
	mux.HandleFunc("GET /api/v1/mosdns/system/overrides", a.handleMosDNSOverrides)
	mux.HandleFunc("POST /api/v1/mosdns/system/overrides", a.handleMosDNSOverridesPut)
	mux.HandleFunc("GET /api/v1/mosdns/system/routing", a.handleMosDNSRoutingTask)
	mux.HandleFunc("GET /api/v1/mosdns/system/routing/status", a.handleMosDNSRoutingTask)
	mux.HandleFunc("POST /api/v1/mosdns/system/routing/start", a.handleMosDNSRoutingStart)
	mux.HandleFunc("POST /api/v1/mosdns/system/routing/save", a.handleMosDNSRoutingSave)
	mux.HandleFunc("POST /api/v1/mosdns/system/routing/clear", a.handleMosDNSRoutingClear)
	mux.HandleFunc("GET /api/v1/mosdns/system/routing/scheduler", a.handleMosDNSRoutingScheduler)
	mux.HandleFunc("POST /api/v1/mosdns/system/routing/scheduler", a.handleMosDNSRoutingSchedulerPut)
	mux.HandleFunc("GET /api/v1/mosdns/system/switches", a.handleMosDNSSystemSwitches)
	mux.HandleFunc("POST /api/v1/mosdns/system/switches", a.handleMosDNSSwitchesPutCompat)
	mux.HandleFunc("PUT /api/v1/mosdns/system/priority", a.handleMosDNSResolutionPriorityPut)
	mux.HandleFunc("GET /api/v1/mosdns/system/upstream-overrides", a.handleMosDNSUpstreamOverrides)
	mux.HandleFunc("POST /api/v1/mosdns/system/upstream-overrides", a.handleMosDNSUpstreamOverridesPut)
}

func (a *App) handleMosDNSStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.enhancedServiceStatus("mosdns")})
}

func (a *App) handleMosDNSOverview(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.mosDNSSnapshot(queryInt(r, "lines", 5000))})
}

func (a *App) handleMosDNSStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.mosDNSSnapshot(queryInt(r, "lines", 5000))})
}

func (a *App) handleMosDNSMetrics(w http.ResponseWriter, r *http.Request) {
	if text, ok := proxyText(a.mosDNSAPIURL("/metrics")); ok {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(text))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("# mosdns metrics unavailable\n"))
}

func (a *App) handleMosDNSVersion(w http.ResponseWriter, r *http.Request) {
	version := "unknown"
	if st := a.Services.Status("mosdns"); st.Installed {
		if out, err := exec.Command(st.BinaryPath, "version").CombinedOutput(); err == nil {
			version = strings.TrimSpace(string(out))
		} else {
			version = "installed"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "version": version, "data": map[string]any{"version": version}})
}

func (a *App) handleMosDNSVersions(w http.ResponseWriter, r *http.Request) {
	version := "not-installed"
	if st := a.Services.Status("mosdns"); st.Installed {
		version = "installed"
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": []string{version}, "current_version": version})
}

func (a *App) handleMosDNSVersionSwitch(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.Services.Status("mosdns")})
}

func (a *App) handleMosDNSLogs(w http.ResponseWriter, r *http.Request) {
	// Public compat endpoint (auth-exempt list); mirrors of the same entries
	// (lines/data/content) quadrupled the payload — keep the chain-head key.
	lines := filterLogLines(a.serviceLogLines("mosdns", queryInt(r, "lines", 500)), r)
	entries := structuredLogLines(lines)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "logs": entries})
}

func (a *App) handleMosDNSInstall(w http.ResponseWriter, r *http.Request) {
	a.runInstallJSON(w, "mosdns")
}

func (a *App) handleMosDNSStart(w http.ResponseWriter, r *http.Request) {
	st, err := a.Services.Start(r.Context(), "mosdns")
	a.writeServiceResult(w, st, err)
}

func (a *App) handleMosDNSStop(w http.ResponseWriter, r *http.Request) {
	st, err := a.Services.Stop(r.Context(), "mosdns")
	a.writeServiceResult(w, st, err)
}

func (a *App) handleMosDNSRestart(w http.ResponseWriter, r *http.Request) {
	st, err := a.Services.Restart(r.Context(), "mosdns")
	a.writeServiceResult(w, st, err)
}

func (a *App) handleMosDNSCacheClear(w http.ResponseWriter, r *http.Request) {
	cleared := make([]string, 0, len(mosDNSCachePluginTags))
	failed := map[string]string{}
	for _, tag := range mosDNSCachePluginTags {
		path := "/plugins/" + url.PathEscape(tag) + "/flush"
		if err := a.mosDNSRuntimeJSONRequest(http.MethodGet, path, nil, nil); err != nil {
			failed[tag] = err.Error()
			continue
		}
		cleared = append(cleared, tag)
	}
	data := map[string]any{
		"cleared":       cleared,
		"cleared_count": len(cleared),
		"failed":        failed,
		"failed_count":  len(failed),
		"total":         len(mosDNSCachePluginTags),
	}
	learningCleared, learningErr := a.clearMosDNSFakeIPLearning()
	data["fakeip_learning_cleared"] = learningCleared
	if learningErr != nil {
		data["fakeip_learning_error"] = learningErr.Error()
	}
	if len(failed) > 0 {
		failedTags := make([]string, 0, len(failed))
		for tag := range failed {
			failedTags = append(failedTags, tag)
		}
		sort.Strings(failedTags)
		writeJSON(w, http.StatusOK, map[string]any{
			"success": false,
			"error":   "mosdns_cache_partial_failure",
			"message": fmt.Sprintf("已清理 %d/%d 个 MosDNS 缓存；失败：%s", len(cleared), len(mosDNSCachePluginTags), strings.Join(failedTags, "、")),
			"data":    data,
		})
		return
	}
	if learningErr != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"success": false,
			"error":   "mosdns_cache_learning_clear_failed",
			"message": fmt.Sprintf("DNS 缓存已清理，但 FakeIP 学习记忆清理失败：%s", learningErr),
			"data":    data,
		})
		return
	}
	message := fmt.Sprintf("已清理全部 %d 个 MosDNS 缓存", len(cleared))
	if learningCleared {
		message += "，并同步清除 FakeIP 学习记忆"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": message,
		"data":    data,
	})
}

func (a *App) handleMosDNSClients(w http.ResponseWriter, r *http.Request) {
	allowIPs := a.mosDNSClientIPSet()
	proxyMode := a.mosDNSClientProxyMode()
	rows, err := a.DB.Query(`select id,coalesce(mac,''),ip,coalesce(hostname,''),coalesce(vendor,''),coalesce(custom_name,''),coalesce(custom_desc,''),coalesce(source,''),coalesce(type,''),query_count,first_seen_at,last_seen_at,last_scan_at,coalesce(interface,''),is_online,created_at,updated_at
		from mosdns_clients`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()
	var items []map[string]any
	for rows.Next() {
		var id, count int64
		var mac, ip, hostname, vendor, customName, customDesc, source, typ, iface string
		var first, last, scan, created, updated sql.NullTime
		var online bool
		_ = rows.Scan(&id, &mac, &ip, &hostname, &vendor, &customName, &customDesc, &source, &typ, &count, &first, &last, &scan, &iface, &online, &created, &updated)
		inClientList := allowIPs[ip]
		status := normalizeMosDNSClientStatus(typ, false)
		if inClientList {
			if proxyMode == "black" {
				status = "deny"
			} else {
				status = "allow"
			}
		} else if status == "allow" || status == "deny" {
			status = "unscanned"
		}
		name := firstNonEmpty(customName, hostname, ip)
		items = append(items, map[string]any{
			"id": id, "mac": mac, "ip": ip, "hostname": hostname, "vendor": vendor, "custom_name": customName, "custom_desc": customDesc,
			"name": name, "display_name": name,
			"source": source, "type": status, "status": status, "zone": status, "query_count": count, "interface": iface, "is_online": online, "online": online,
			"in_client_ip_list": inClientList, "in_list": inClientList, "listed": inClientList,
			"first_seen_at": nullableTimeString(first), "last_seen_at": nullableTimeString(last), "last_scan_at": nullableTimeString(scan),
			"created_at": nullableTimeString(created), "updated_at": nullableTimeString(updated),
		})
	}
	q := r.URL.Query()
	search := strings.ToLower(strings.TrimSpace(firstNonEmpty(q.Get("search"), q.Get("q"), q.Get("keyword"))))
	statusFilter := strings.TrimSpace(firstNonEmpty(q.Get("status"), q.Get("zone"), q.Get("type")))
	if statusFilter == "all" {
		statusFilter = ""
	}
	filtered := make([]map[string]any, 0, len(items))
	zones := map[string]int{"unscanned": 0, "disabled": 0, "allow": 0, "deny": 0}
	for _, item := range items {
		status := stringMapValue(item, "status")
		if _, ok := zones[status]; ok {
			zones[status]++
		}
		if statusFilter != "" && status != statusFilter {
			continue
		}
		if search != "" {
			haystack := strings.ToLower(strings.Join([]string{
				stringMapValue(item, "ip"),
				stringMapValue(item, "mac"),
				stringMapValue(item, "hostname"),
				stringMapValue(item, "custom_name"),
				stringMapValue(item, "vendor"),
			}, " "))
			if !strings.Contains(haystack, search) {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	sortBy := firstNonEmpty(q.Get("sort_by"), q.Get("sort"), "is_online")
	order := strings.ToLower(firstNonEmpty(q.Get("order"), q.Get("sort_order"), "desc"))
	sort.SliceStable(filtered, func(i, j int) bool {
		left, right := filtered[i], filtered[j]
		if sortBy == "query_count" {
			li, _ := left["query_count"].(int64)
			ri, _ := right["query_count"].(int64)
			if order == "asc" {
				return li < ri
			}
			return li > ri
		}
		lv := stringMapValue(left, sortBy)
		rv := stringMapValue(right, sortBy)
		if sortBy == "is_online" || sortBy == "online" {
			lv = fmt.Sprint(left["is_online"])
			rv = fmt.Sprint(right["is_online"])
		}
		if order == "asc" {
			return lv < rv
		}
		return lv > rv
	})
	page := queryInt(r, "page", 1)
	limit := queryInt(r, "page_size", queryInt(r, "limit", len(filtered)))
	if limit <= 0 {
		limit = 100
	}
	total := len(filtered)
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	pageItems := filtered[start:end]
	lastScan, _ := a.jsonSetting("mosdns_scan_task", map[string]any{}).(map[string]any)
	lastScanAt := ""
	if v := lastScan["completed_at"]; v != nil {
		lastScanAt = fmtAny(v)
	}
	pagination := map[string]any{
		"page": page, "limit": limit, "page_size": limit, "total": total, "total_pages": (total + limit - 1) / limit,
	}
	payload := map[string]any{
		"clients":       pageItems,
		"items":         pageItems,
		"rows":          pageItems,
		"list":          pageItems,
		"zones":         zones,
		"requires_scan": total == 0,
		"last_scan_at":  lastScanAt,
		"pagination":    pagination,
		"page":          page,
		"page_size":     limit,
		"limit":         limit,
		"total":         total,
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":       true,
		"data":          payload,
		"items":         pageItems,
		"clients":       pageItems,
		"rows":          pageItems,
		"zones":         zones,
		"requires_scan": total == 0,
		"last_scan_at":  lastScanAt,
		"pagination":    pagination,
		"total":         total,
	})
}

func (a *App) handleMosDNSClientCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MAC        string `json:"mac"`
		IP         string `json:"ip"`
		Hostname   string `json:"hostname"`
		CustomName string `json:"custom_name"`
		CustomDesc string `json:"custom_desc"`
		Type       string `json:"type"`
		Interface  string `json:"interface"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if net.ParseIP(req.IP) == nil {
		writeError(w, http.StatusBadRequest, "bad_ip", "invalid ip")
		return
	}
	now := time.Now()
	status := normalizeMosDNSClientStatus(req.Type, false)
	_, err := a.DB.Exec(`insert into mosdns_clients(mac,ip,hostname,custom_name,custom_desc,source,type,first_seen_at,last_seen_at,last_scan_at,interface,is_online,created_at,updated_at)
		values(?,?,?,?,?,'manual',?,?,?,?,?,?,?,?)
		on conflict(mac,ip) do update set hostname=excluded.hostname,custom_name=excluded.custom_name,custom_desc=excluded.custom_desc,last_seen_at=excluded.last_seen_at,last_scan_at=excluded.last_scan_at,interface=excluded.interface,is_online=excluded.is_online,updated_at=excluded.updated_at`,
		req.MAC, req.IP, req.Hostname, req.CustomName, req.CustomDesc, status, now, now, now, req.Interface, true, now, now)
	if err != nil {
		writeError(w, http.StatusBadRequest, "db_error", err.Error())
		return
	}
	if err := a.setMosDNSClientIPAllowed(req.IP, status == "allow" || status == "deny", req.CustomName); err != nil {
		writeError(w, http.StatusConflict, "runtime_sync_failed", err.Error())
		return
	}
	_ = a.applyMosDNSClientActiveStatus()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false})
}

func (a *App) handleMosDNSClientDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var ip string
	_ = a.DB.QueryRow(`select ip from mosdns_clients where id=? or ip=? or mac=? order by id desc limit 1`, id, id, id).Scan(&ip)
	_, err := a.DB.Exec(`delete from mosdns_clients where id=? or ip=? or mac=?`, id, id, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "delete_failed", err.Error())
		return
	}
	if ip != "" {
		_, _ = a.DB.Exec(`delete from mosdns_client_ips where ip=?`, ip)
	}
	if err := a.rewriteMosDNSClientIPFile(); err != nil {
		writeError(w, http.StatusConflict, "runtime_sync_failed", err.Error())
		return
	}
	_ = a.applyMosDNSClientActiveStatus()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false})
}

func (a *App) handleMosDNSClientPatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Hostname   string `json:"hostname"`
		CustomName string `json:"custom_name"`
		CustomDesc string `json:"custom_desc"`
		Type       string `json:"type"`
		Interface  string `json:"interface"`
		IsOnline   *bool  `json:"is_online"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	online := true
	if req.IsOnline != nil {
		online = *req.IsOnline
	}
	status := strings.TrimSpace(req.Type)
	if status != "" {
		status = normalizeMosDNSClientStatus(status, false)
	}
	res, err := a.DB.Exec(`update mosdns_clients set hostname=coalesce(nullif(?,''),hostname),custom_name=coalesce(nullif(?,''),custom_name),custom_desc=coalesce(nullif(?,''),custom_desc),type=coalesce(nullif(?,''),type),interface=coalesce(nullif(?,''),interface),is_online=?,updated_at=? where id=? or ip=? or mac=?`,
		req.Hostname, req.CustomName, req.CustomDesc, status, req.Interface, online, time.Now(), id, id, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "update_failed", err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "not_found", "client not found")
		return
	}
	if status != "" {
		if err := a.syncMosDNSClientListed(id, status); err != nil {
			writeError(w, http.StatusConflict, "runtime_sync_failed", err.Error())
			return
		}
		_ = a.applyMosDNSClientActiveStatus()
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false})
}

func (a *App) handleMosDNSClientMove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
		Zone   string `json:"zone"`
		Type   string `json:"type"`
		Target string `json:"target"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	status := normalizeMosDNSClientStatus(firstNonEmpty(req.Status, req.Zone, req.Type, req.Target), false)
	if status == "" {
		status = "unscanned"
	}
	res, err := a.DB.Exec(`update mosdns_clients set type=?,updated_at=? where id=? or ip=? or mac=?`, status, time.Now(), id, id, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "move_failed", err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "not_found", "client not found")
		return
	}
	if err := a.syncMosDNSClientListed(id, status); err != nil {
		writeError(w, http.StatusBadRequest, "sync_failed", err.Error())
		return
	}
	_ = a.applyMosDNSClientActiveStatus()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false, "data": map[string]any{"id": id, "status": status, "zone": status}})
}

func (a *App) handleMosDNSClientScan(w http.ResponseWriter, r *http.Request) {
	iface := strings.TrimSpace(r.URL.Query().Get("interface"))
	found, meta := a.scanMosDNSClientSources(iface)
	now := time.Now()
	allowIPs := a.mosDNSClientIPSet()
	for _, item := range found {
		_ = a.upsertMosDNSScannedClient(item, allowIPs, now)
	}
	taskID := "latest"
	task := map[string]any{
		"id": taskID, "task_id": taskID, "status": "success", "running": false, "progress": 100,
		"found": len(found), "found_count": len(found), "total": len(found), "completed_at": now.Format(time.RFC3339),
		"sources": meta["sources"], "warnings": meta["warnings"],
	}
	a.storeJSONSetting("mosdns_scan_task", task)
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true, "task_id": taskID, "status": "success", "progress": 100, "count": len(found), "found_count": len(found),
		"data":    map[string]any{"task_id": taskID, "status": "success", "progress": 100, "found_count": len(found), "clients": found, "task": task},
		"clients": found, "task": task,
	})
}

func (a *App) handleMosDNSClientScanReset(w http.ResponseWriter, r *http.Request) {
	_, _ = a.DB.Exec(`delete from mosdns_clients`)
	_, _ = a.DB.Exec(`delete from mosdns_client_ips`)
	if err := a.rewriteMosDNSClientIPFile(); err != nil {
		writeError(w, http.StatusConflict, "runtime_sync_failed", err.Error())
		return
	}
	a.handleMosDNSClientScan(w, r)
}

func (a *App) handleMosDNSClientScanTask(w http.ResponseWriter, r *http.Request) {
	fallback := map[string]any{"id": r.PathValue("id"), "task_id": r.PathValue("id"), "status": "success", "running": false, "progress": 100, "found": a.countTable("mosdns_clients"), "found_count": a.countTable("mosdns_clients")}
	task, _ := a.jsonSetting("mosdns_scan_task", fallback).(map[string]any)
	if task["id"] == "" {
		task["id"] = r.PathValue("id")
	}
	if task["task_id"] == "" {
		task["task_id"] = task["id"]
	}
	if task["found_count"] == nil {
		task["found_count"] = task["found"]
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": task})
}

func (a *App) handleMosDNSClientIPs(w http.ResponseWriter, r *http.Request) {
	rows, err := a.DB.Query(`select id,ip,coalesce(comment,''),created_at,updated_at from mosdns_client_ips order by id desc`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()
	var items []map[string]any
	for rows.Next() {
		var id int64
		var ip, comment string
		var created, updated sql.NullTime
		_ = rows.Scan(&id, &ip, &comment, &created, &updated)
		items = append(items, map[string]any{"id": id, "ip": ip, "comment": comment, "created_at": nullableTimeString(created), "updated_at": nullableTimeString(updated)})
	}
	if items == nil {
		items = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": items})
}

func (a *App) handleMosDNSClientIPCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP      string `json:"ip"`
		Comment string `json:"comment"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if net.ParseIP(req.IP) == nil {
		writeError(w, http.StatusBadRequest, "bad_ip", "invalid ip")
		return
	}
	_, err := a.DB.Exec(`insert into mosdns_client_ips(ip,comment,created_at,updated_at) values(?,?,?,?) on conflict(ip) do update set comment=excluded.comment,updated_at=excluded.updated_at`, req.IP, req.Comment, time.Now(), time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, "db_error", err.Error())
		return
	}
	_, _ = a.DB.Exec(`update mosdns_clients set type=?,updated_at=? where ip=?`, a.clientListStatusForCurrentMode(), time.Now(), req.IP)
	if err := a.rewriteMosDNSClientIPFile(); err != nil {
		writeError(w, http.StatusConflict, "runtime_sync_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false})
}

func (a *App) handleMosDNSClientIPDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var ip string
	_ = a.DB.QueryRow(`select ip from mosdns_client_ips where id=? or ip=?`, id, id).Scan(&ip)
	_, err := a.DB.Exec(`delete from mosdns_client_ips where id=? or ip=?`, id, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "delete_failed", err.Error())
		return
	}
	if ip != "" {
		_, _ = a.DB.Exec(`update mosdns_clients set type='unscanned',updated_at=? where ip=?`, time.Now(), ip)
	}
	if err := a.rewriteMosDNSClientIPFile(); err != nil {
		writeError(w, http.StatusConflict, "runtime_sync_failed", err.Error())
		return
	}
	_ = a.applyMosDNSClientActiveStatus()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false})
}

func (a *App) handleMosDNSClientProxyMode(w http.ResponseWriter, r *http.Request) {
	mode := a.mosDNSClientProxyMode()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{
		"mode":     mode,
		"switch2":  mode == "white",
		"switch12": mode == "black",
	}})
}

func (a *App) handleMosDNSClientProxyModePut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	mode := normalizeMosDNSClientProxyMode(req.Mode)
	if err := a.setMosDNSClientProxyMode(mode); err != nil {
		writeError(w, http.StatusBadRequest, "update_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{
		"mode":     mode,
		"switch2":  mode == "white",
		"switch12": mode == "black",
	}})
}

func (a *App) handleMosDNSRules(w http.ResponseWriter, r *http.Request) {
	nodes, err := a.fileTree("configs/mosdns/rule", 3)
	if err != nil {
		writeError(w, http.StatusBadRequest, "path_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": nodes, "rules": nodes})
}

func (a *App) handleMosDNSRuleGet(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.PathValue("path"), "/"), "/")
	if path == "categories" {
		a.handleMosDNSRuleCategories(w, r)
		return
	}
	if path == "sources" || path == "rule-sets" {
		a.writeMosDNSRuleSources(w, r)
		return
	}
	parts := strings.Split(path, "/")
	category := parts[0]
	if len(parts) > 1 && parts[1] == "export" {
		content, _ := a.readTextFile(mosDNSRuleCategoryFile(category))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(content))
		return
	}
	items := a.readMosDNSRuleItems(category)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": items, "rules": items})
}

func (a *App) handleMosDNSRuleExport(w http.ResponseWriter, r *http.Request) {
	category := strings.TrimSpace(r.PathValue("type"))
	content, _ := a.readTextFile(mosDNSRuleCategoryFile(category))
	filename := fmt.Sprintf("mosdns-%s-rules.txt", filepath.Base(firstNonEmpty(category, "whitelist")))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = w.Write([]byte(content))
}

func (a *App) handleMosDNSRuleImport(w http.ResponseWriter, r *http.Request) {
	category := strings.TrimSpace(r.PathValue("type"))
	content, appendMode, err := readMosDNSRuleImportRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	imported := splitNonEmptyLines(content)
	patterns := imported
	if appendMode {
		patterns = append(a.readMosDNSRulePatterns(category), imported...)
	}
	if err := a.writeMosDNSRulePatterns(category, patterns); err != nil {
		writeError(w, http.StatusBadRequest, "write_failed", err.Error())
		return
	}
	items := a.readMosDNSRuleItems(category)
	writeJSON(w, http.StatusOK, map[string]any{
		"success":          true,
		"data":             items,
		"rules":            items,
		"imported":         len(imported),
		"total":            len(items),
		"restart_required": false,
	})
}

func (a *App) handleMosDNSRulePut(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.PathValue("path"), "/"), "/")
	parts := strings.Split(path, "/")
	category := parts[0]
	var req struct {
		Pattern  string   `json:"pattern"`
		Patterns []string `json:"patterns"`
		Items    []struct {
			Pattern string `json:"pattern"`
			Content string `json:"content"`
			Name    string `json:"name"`
			Value   string `json:"value"`
		} `json:"items"`
		OldPattern string `json:"old_pattern"`
		NewPattern string `json:"new_pattern"`
		Content    string `json:"content"`
	}
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
	} else {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 16<<20))
		req.Content = string(b)
	}
	patterns := a.readMosDNSRulePatterns(category)
	if len(parts) > 1 && (parts[1] == "clear" || parts[1] == "all") {
		patterns = nil
	} else if len(parts) > 1 && parts[1] == "import" {
		patterns = splitNonEmptyLines(req.Content)
	} else if len(parts) > 1 && parts[1] == "batch" {
		patterns = append(patterns, req.Patterns...)
	} else if len(parts) > 1 && (parts[1] == "sort" || parts[1] == "reorder") {
		patterns = mosDNSRulePatternsFromRequest(req.Patterns, req.Items)
	} else if len(req.Items) > 0 {
		patterns = mosDNSRulePatternsFromRequest(req.Patterns, req.Items)
	} else if req.OldPattern != "" {
		replaced := false
		for i, pattern := range patterns {
			if pattern == req.OldPattern {
				patterns[i] = req.NewPattern
				replaced = true
			}
		}
		if !replaced && req.NewPattern != "" {
			patterns = append(patterns, req.NewPattern)
		}
	} else if req.Content != "" && req.Pattern == "" {
		patterns = splitNonEmptyLines(req.Content)
	} else if req.Pattern != "" {
		patterns = append(patterns, req.Pattern)
	}
	if err := a.writeMosDNSRulePatterns(category, patterns); err != nil {
		writeError(w, http.StatusBadRequest, "write_failed", err.Error())
		return
	}
	items := a.readMosDNSRuleItems(category)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false, "data": items, "rules": items})
}

func (a *App) handleMosDNSRuleDelete(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.PathValue("path"), "/"), "/")
	parts := strings.Split(path, "/")
	category := parts[0]
	if len(parts) > 1 && parts[1] == "all" {
		if err := a.writeMosDNSRulePatterns(category, nil); err != nil {
			writeError(w, http.StatusBadRequest, "delete_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false, "data": []any{}})
		return
	}
	var req struct {
		Pattern string `json:"pattern"`
	}
	_ = decodeJSON(r, &req)
	if req.Pattern != "" {
		var next []string
		for _, pattern := range a.readMosDNSRulePatterns(category) {
			if pattern != req.Pattern {
				next = append(next, pattern)
			}
		}
		if err := a.writeMosDNSRulePatterns(category, next); err != nil {
			writeError(w, http.StatusBadRequest, "delete_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false, "data": a.readMosDNSRuleItems(category)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.readMosDNSRuleItems(category)})
}

func (a *App) handleMosDNSSwitches(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.mosDNSSwitchMap()})
}

func (a *App) handleMosDNSSwitchesPut(w http.ResponseWriter, r *http.Request) {
	var req map[string]bool
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	now := time.Now()
	for k, enabled := range req {
		a.setMosDNSSwitchStateAt(k, enabled, now)
	}
	_ = a.rewriteMosDNSSwitchFile()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.mosDNSSwitchMap()})
}

func (a *App) handleMosDNSQueryLog(w http.ResponseWriter, r *http.Request) {
	capacity := a.mosDNSLogCapacity()
	entries := a.mosDNSQueryDataset(queryInt(r, "lines", capacity))
	entries = filterMosDNSQueryEntries(entries, r)
	page := queryInt(r, "page", 1)
	limit := queryInt(r, "limit", len(entries))
	if limit <= 0 {
		limit = 100
	}
	total := len(entries)
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	pageEntries := entries[start:end]
	// Single canonical shape: data.logs.  The former items/lines mirrors and
	// root-level lifts serialized the same entries five times (7MB responses
	// on a 1s-polled endpoint); the web client only reads `data.logs`.
	payload := map[string]any{
		"logs":        pageEntries,
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": (total + limit - 1) / limit,
		"pagination": map[string]any{
			"page": page, "limit": limit, "page_size": limit, "total": total, "total_pages": (total + limit - 1) / limit,
		},
	}
	if r.URL.Query().Get("stream") == "true" {
		a.sseLoop(w, r, 2*time.Second, func() any { return payload })
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": payload})
}

func (a *App) handleMosDNSQueryMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": mosDNSQueryMeta(a.mosDNSQueryDataset(5000))})
}

func (a *App) handleMosDNSTrend(w http.ResponseWriter, r *http.Request) {
	seconds := clampTelemetrySeconds(queryInt(r, "seconds", telemetryHistoryRetentionSeconds))
	now := time.Now()
	if a.telemetry.mosdnsPollStale(now, 800*time.Millisecond) {
		a.sampleMosDNSTrend(now)
	}
	buckets, windowQueries, currentDurationMs := a.telemetry.mosdnsTrendBuckets(now, seconds)
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"buckets":             buckets,
			"window_queries":      windowQueries,
			"current_duration_ms": currentDurationMs,
		},
	})
}

func (a *App) handleMosDNSRuleSets(w http.ResponseWriter, r *http.Request) {
	a.writeMosDNSRuleSources(w, r)
}

func (a *App) handleMosDNSAudit(w http.ResponseWriter, r *http.Request) {
	entries := filterMosDNSQueryEntries(a.mosDNSQueryDataset(5000), r)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": entries, "total": len(entries)})
}

func (a *App) handleMosDNSAuditRank(w http.ResponseWriter, r *http.Request) {
	entries := a.mosDNSQueryDataset(5000)
	ranks := map[string]any{
		"clients": mosDNSRank(entries, "client_ip", 20),
		"domains": mosDNSRank(entries, "query_name", 20),
		"rules":   mosDNSRank(entries, "domain_set", 20),
		"types":   mosDNSRank(entries, "query_type", 20),
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": ranks, "ranks": ranks})
}

func (a *App) handleMosDNSAuditStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.mosDNSAuditStats(a.mosDNSQueryDataset(5000))})
}

func (a *App) handleMosDNSCacheDetailed(w http.ResponseWriter, r *http.Request) {
	entries := a.mosDNSQueryDataset(5000)
	metrics, _ := a.mosDNSProxyMetrics()
	cacheRows := a.mosDNSCacheOverviewRows(mosDNSMetricCacheCounters(metrics), entries)
	summary := mosDNSCacheSummaryFromRows(cacheRows)
	domains := a.mosDNSCacheDomainBuckets(entries)
	domainStats := mosDNSCacheDomainStats(domains)
	if data, ok := a.mosDNSProxyCache(); ok {
		if _, ok := data["summary"]; !ok {
			data["summary"] = summary
		}
		if _, ok := data["stats"]; !ok {
			data["stats"] = domainStats
		}
		if _, ok := data["domain_stats"]; !ok {
			data["domain_stats"] = domainStats
		}
		if _, ok := data["caches"]; !ok {
			data["caches"] = cacheRows
		}
		if _, ok := data["entries"]; !ok {
			data["entries"] = mosDNSCacheRows(entries)
		}
		if _, ok := data["items"]; !ok {
			data["items"] = mosDNSCacheRows(entries)
		}
		if _, ok := data["domains"]; !ok {
			data["domains"] = domains
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": data})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{
		"summary":      summary,
		"stats":        domainStats,
		"domain_stats": domainStats,
		"caches":       cacheRows,
		"entries":      mosDNSCacheRows(entries),
		"items":        mosDNSCacheRows(entries),
		"domains":      domains,
	}})
}

func (a *App) handleMosDNSUpstreamStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.mosDNSUpstreamStats(a.mosDNSQueryDataset(5000))})
}

func (a *App) handleMosDNSRoutingTask(w http.ResponseWriter, r *http.Request) {
	scheduler := a.mosDNSRoutingScheduler()
	state := a.mosDNSRoutingState()
	state["scheduler"] = scheduler
	if execution, ok := scheduler["execution_settings"].(map[string]any); ok && len(execution) > 0 {
		state["execution_settings"] = execution
	}
	if days, ok := scheduler["date_range_days"]; ok {
		execution, _ := state["execution_settings"].(map[string]any)
		if execution == nil {
			execution = mosDNSRoutingExecutionDefaults()
		}
		execution["date_range_days"] = days
		state["execution_settings"] = execution
	}
	if _, ok := state["execution_settings"]; !ok {
		state["execution_settings"] = mosDNSRoutingExecutionDefaults()
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": state})
}

func mosDNSRoutingExecutionDefaults() map[string]any {
	return map[string]any{
		"date_range_days":      30,
		"queries_per_second":   5,
		"resolver_address":     "127.0.0.1:53",
		"url_call_delay_ms":    100,
		"concurrency":          1,
		"include_empty_answer": false,
	}
}

func defaultMosDNSRoutingState() map[string]any {
	return map[string]any{
		"running": false, "enabled": false, "status": "idle", "progress": 0, "last_run_at": "", "rules": []any{},
		"execution_settings": mosDNSRoutingExecutionDefaults(),
	}
}

func (a *App) handleMosDNSUpstreams(w http.ResponseWriter, r *http.Request) {
	local, _ := a.readTextFile("configs/mosdns/sub_config/forward_local.yaml")
	remote, _ := a.readTextFile("configs/mosdns/sub_config/forward_nocn.yaml")
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]string{"forward_local": local, "forward_remote": remote}})
}

func (a *App) handleMosDNSUpstreamsPut(w http.ResponseWriter, r *http.Request) {
	var req map[string]string
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	for name, content := range req {
		if strings.TrimSpace(content) == "" {
			continue
		}
		if strings.HasPrefix(name, "forward_") || name == "local" || name == "remote" {
			var v any
			if err := yaml.Unmarshal([]byte(content), &v); err != nil {
				writeJSON(w, http.StatusOK, map[string]any{"success": false, "valid": false, "error": fmt.Sprintf("%s: %v", name, err)})
				return
			}
		}
	}
	for name, content := range req {
		switch name {
		case "forward_local", "local":
			_ = a.writeTextFile("configs/mosdns/sub_config/forward_local.yaml", content)
		case "forward_remote", "remote":
			_ = a.writeTextFile("configs/mosdns/sub_config/forward_nocn.yaml", content)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": true, "data": map[string]any{"restart_required": true}})
}

func (a *App) handleMosDNSConfigFile(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		path = "configs/mosdns/config.yaml"
	}
	if !strings.HasPrefix(path, "configs/mosdns/") {
		path = filepath.ToSlash(filepath.Join("configs/mosdns", path))
	}
	content, err := a.readTextFile(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, "read_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "path": path, "content": content})
}

func (a *App) handleMosDNSConfigFilePut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.Path == "" {
		req.Path = "configs/mosdns/config.yaml"
	}
	if !strings.HasPrefix(req.Path, "configs/mosdns/") {
		req.Path = filepath.ToSlash(filepath.Join("configs/mosdns", req.Path))
	}
	if old, err := a.readTextFile(req.Path); err == nil {
		a.createConfigHistory("mosdns", req.Path, old, "auto backup before MosDNS save", currentUsername(r))
	}
	if err := a.writeTextFile(req.Path, req.Content); err != nil {
		writeError(w, http.StatusBadRequest, "write_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": true, "data": map[string]any{"restart_required": true}})
}

func (a *App) handleMosDNSConfigFiles(w http.ResponseWriter, r *http.Request) {
	const root = "configs/mosdns"
	nodes, err := a.fileTree(root, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "path_error", err.Error())
		return
	}
	absolutePath, _ := a.safePath(root)
	writeJSON(w, http.StatusOK, map[string]any{
		"success":       true,
		"root":          root,
		"absolute_path": absolutePath,
		"data":          nodes,
	})
}

func (a *App) handleMosDNSConfigDownload(w http.ResponseWriter, r *http.Request) {
	root, err := a.safePath("configs/mosdns")
	if err != nil {
		writeError(w, http.StatusBadRequest, "path_error", err.Error())
		return
	}
	b, err := zipDir(root)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "zip_failed", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename=mosdns-configs.zip")
	_, _ = w.Write(b)
}

func (a *App) handleMosDNSConfigUpload(w http.ResponseWriter, r *http.Request) {
	if !strings.Contains(r.Header.Get("Content-Type"), "multipart/form-data") {
		writeError(w, http.StatusBadRequest, "bad_upload", "multipart file required")
		return
	}
	if err := r.ParseMultipartForm(128 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "bad_upload", err.Error())
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_upload", err.Error())
		return
	}
	defer file.Close()
	tmp, err := os.CreateTemp("", "msf-mosdns-*.zip")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "temp_failed", err.Error())
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := io.Copy(tmp, io.LimitReader(file, 128<<20)); err != nil {
		tmp.Close()
		writeError(w, http.StatusInternalServerError, "upload_failed", err.Error())
		return
	}
	tmp.Close()
	dest, err := a.safePath("configs/mosdns")
	if err != nil {
		writeError(w, http.StatusBadRequest, "path_error", err.Error())
		return
	}
	if err := restoreZipToDir(tmpPath, dest); err != nil {
		writeError(w, http.StatusBadRequest, "restore_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": true, "data": map[string]any{"restart_required": true}})
}

func (a *App) handleMosDNSSystemCache(w http.ResponseWriter, r *http.Request) {
	entries := a.mosDNSQueryDataset(5000)
	metrics, _ := a.mosDNSProxyMetrics()
	cacheRows := a.mosDNSCacheOverviewRows(mosDNSMetricCacheCounters(metrics), entries)
	summary := mosDNSCacheSummaryFromRows(cacheRows)
	domains := a.mosDNSCacheDomainBuckets(entries)
	domainStats := mosDNSCacheDomainStats(domains)
	if data, ok := a.mosDNSProxyCache(); ok {
		if _, ok := data["summary"]; !ok {
			data["summary"] = summary
		}
		if _, ok := data["stats"]; !ok {
			data["stats"] = domainStats
		}
		if _, ok := data["domain_stats"]; !ok {
			data["domain_stats"] = domainStats
		}
		if _, ok := data["domains"]; !ok {
			data["domains"] = domains
		}
		if _, ok := data["caches"]; !ok {
			data["caches"] = cacheRows
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": data})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{
		"entries":      summary["entries"],
		"memory":       0,
		"hit_rate":     summary["hit_rate"],
		"summary":      summary,
		"stats":        domainStats,
		"domain_stats": domainStats,
		"caches":       cacheRows,
		"items":        mosDNSCacheRows(entries),
		"domains":      domains,
	}})
}

func (a *App) handleMosDNSClientIPListGet(w http.ResponseWriter, r *http.Request) {
	rows, err := a.DB.Query(`select ip from mosdns_client_ips order by ip`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()
	var ips []string
	for rows.Next() {
		var ip string
		_ = rows.Scan(&ip)
		ips = append(ips, ip)
	}
	if ips == nil {
		ips = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"ips": ips, "items": ips, "total": len(ips)}, "ips": ips, "items": ips, "total": len(ips)})
}

func (a *App) handleMosDNSClientIPListPut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IPs []string `json:"ips"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	_, _ = a.DB.Exec(`delete from mosdns_client_ips`)
	_, _ = a.DB.Exec(`update mosdns_clients set type='unscanned',updated_at=? where type in ('allow','deny')`, time.Now())
	now := time.Now()
	status := a.clientListStatusForCurrentMode()
	for _, ip := range req.IPs {
		if net.ParseIP(ip) != nil {
			_, _ = a.DB.Exec(`insert into mosdns_client_ips(ip,created_at,updated_at) values(?,?,?) on conflict(ip) do nothing`, ip, now, now)
			_, _ = a.DB.Exec(`update mosdns_clients set type=?,updated_at=? where ip=?`, status, now, ip)
		}
	}
	if err := a.rewriteMosDNSClientIPFile(); err != nil {
		writeError(w, http.StatusConflict, "runtime_sync_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "restart_required": false})
}

func (a *App) handleMosDNSSystemDomains(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.PathValue("name"), "/")
	content, _ := a.readTextFile(filepath.ToSlash(filepath.Join("configs/mosdns/rule", name)))
	lines := splitNonEmptyLines(content)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": lines, "domains": lines})
}

func (a *App) handleMosDNSSystemFeatureSwitches(w http.ResponseWriter, r *http.Request) {
	switches := a.mosDNSSwitchMap()
	keys := strings.Split(r.URL.Query().Get("keys"), ",")
	items := switchItems(switches, keys, "enable")
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": items, "switches": items})
}

func (a *App) handleMosDNSSystemFeatureSwitchesPut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key    string `json:"key"`
		Enable bool   `json:"enable"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.Key != "" {
		a.setMosDNSSwitchState(req.Key, req.Enable)
		_ = a.rewriteMosDNSSwitchFile()
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.mosDNSSwitchMap()})
}

func (a *App) handleMosDNSLogCapacity(w http.ResponseWriter, r *http.Request) {
	capacity := a.setting("mosdns_log_capacity", "")
	if capacity == "" {
		if raw, ok := a.readJSONFile("configs/mosdns/audit_settings.json", map[string]any{"capacity": 100000}).(map[string]any); ok {
			capacity = fmtAny(raw["capacity"])
		}
	}
	if capacity == "" {
		capacity = "100000"
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"capacity": capacity}})
}

func (a *App) handleMosDNSLogCapacityPut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Capacity any `json:"capacity"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	value := "5000"
	if req.Capacity != nil {
		value = strings.TrimSpace(fmtAny(req.Capacity))
	}
	a.setSetting("mosdns_log_capacity", value)
	_ = a.writeJSONFile("configs/mosdns/audit_settings.json", map[string]any{"capacity": value})
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"capacity": value}})
}

func (a *App) handleMosDNSOverrides(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.jsonSettingWithFileFallback("mosdns_overrides", "configs/mosdns/config_overrides.json", map[string]any{})})
}

func (a *App) handleMosDNSOverridesPut(w http.ResponseWriter, r *http.Request) {
	a.configApplyMu.Lock()
	defer a.configApplyMu.Unlock()
	var req any
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	old := a.jsonSettingWithFileFallback("mosdns_overrides", "configs/mosdns/config_overrides.json", map[string]any{})
	a.storeJSONSetting("mosdns_overrides", req)
	if err := a.writeJSONFile("configs/mosdns/config_overrides.json", req); err != nil {
		a.storeJSONSetting("mosdns_overrides", old)
		writeError(w, http.StatusInternalServerError, "config_error", err.Error())
		return
	}
	if cfg, ok := a.latestSetupConfig(); ok {
		if err := a.writeGeneratedConfigs(cfg); err != nil {
			a.storeJSONSetting("mosdns_overrides", old)
			_ = a.writeJSONFile("configs/mosdns/config_overrides.json", old)
			_ = a.writeGeneratedConfigs(cfg)
			writeError(w, http.StatusBadRequest, "invalid_mosdns_overrides", err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": req, "saved": true, "generated": true, "restart_required": true})
}

func (a *App) handleMosDNSRoutingStart(w http.ResponseWriter, r *http.Request) {
	a.configApplyMu.Lock()
	defer a.configApplyMu.Unlock()
	state, err := a.generateMosDNSRoutingRules(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"success": false, "error": err.Error(), "data": state})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": state})
}

func (a *App) handleMosDNSRoutingSave(w http.ResponseWriter, r *http.Request) {
	state := a.mosDNSRoutingState()
	state["saved_at"] = time.Now().Format(time.RFC3339)
	a.storeJSONSetting("mosdns_routing_task", state)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": state})
}

func (a *App) handleMosDNSRoutingClear(w http.ResponseWriter, r *http.Request) {
	a.configApplyMu.Lock()
	defer a.configApplyMu.Unlock()
	files := map[string][]string{}
	for _, name := range []string{"fakeiprule.txt", "fakeiplist.txt", "realiprule.txt", "realiplist.txt", "top_domains.txt"} {
		files[name] = nil
	}
	if err := a.replaceMosDNSLearningFiles(r.Context(), files); err != nil {
		writeError(w, http.StatusInternalServerError, "routing_clear_failed", err.Error())
		return
	}
	state := defaultMosDNSRoutingState()
	a.storeJSONSetting("mosdns_routing_task", state)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": state})
}

func (a *App) handleMosDNSRoutingScheduler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.mosDNSRoutingScheduler()})
}

func (a *App) handleMosDNSRoutingSchedulerPut(w http.ResponseWriter, r *http.Request) {
	a.storeJSONBodySetting(w, r, "mosdns_routing_scheduler")
}

func (a *App) handleMosDNSSystemSwitches(w http.ResponseWriter, r *http.Request) {
	keys := strings.Split(r.URL.Query().Get("keys"), ",")
	items := switchItems(a.mosDNSSwitchMap(), keys, "value")
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": items, "switches": items})
}

func (a *App) handleMosDNSSwitchesPutCompat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key    string `json:"key"`
		Value  bool   `json:"value"`
		Enable bool   `json:"enable"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.Key != "" {
		a.setMosDNSSwitchState(req.Key, req.Value || req.Enable)
	}
	_ = a.rewriteMosDNSSwitchFile()
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": a.mosDNSSwitchMap()})
}

func (a *App) handleMosDNSResolutionPriorityPut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Priority string `json:"priority"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var ipv4First, ipv6First bool
	priority := strings.ToLower(strings.TrimSpace(req.Priority))
	switch priority {
	case "auto":
	case "ipv4":
		ipv4First = true
	case "ipv6":
		ipv6First = true
	default:
		writeError(w, http.StatusBadRequest, "invalid_priority", "priority must be auto, ipv4, or ipv6")
		return
	}
	tx, err := a.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	now := time.Now()
	for key, enabled := range map[string]bool{"switch8": ipv4First, "switch10": ipv6First} {
		if _, err = tx.Exec(`insert into mosdns_switch_states(switch_key,enabled,created_at,updated_at) values(?,?,?,?) on conflict(switch_key) do update set enabled=excluded.enabled,updated_at=excluded.updated_at`, key, enabled, now, now); err != nil {
			_ = tx.Rollback()
			writeError(w, http.StatusInternalServerError, "db_error", err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	if err := a.rewriteMosDNSSwitchFile(); err != nil {
		writeError(w, http.StatusInternalServerError, "config_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "priority": priority, "data": a.mosDNSSwitchMap()})
}

func (a *App) setMosDNSSwitchState(key string, enabled bool) {
	a.setMosDNSSwitchStateAt(key, enabled, time.Now())
}

func (a *App) setMosDNSSwitchStateAt(key string, enabled bool, now time.Time) {
	_, _ = a.DB.Exec(`insert into mosdns_switch_states(switch_key,enabled,created_at,updated_at) values(?,?,?,?) on conflict(switch_key) do update set enabled=excluded.enabled,updated_at=excluded.updated_at`, key, enabled, now, now)
	if enabled && (key == "switch8" || key == "switch10") {
		other := "switch8"
		if key == "switch8" {
			other = "switch10"
		}
		_, _ = a.DB.Exec(`insert into mosdns_switch_states(switch_key,enabled,created_at,updated_at) values(?,?,?,?) on conflict(switch_key) do update set enabled=excluded.enabled,updated_at=excluded.updated_at`, other, false, now, now)
	}
}

func (a *App) handleMosDNSUpstreamOverrides(w http.ResponseWriter, r *http.Request) {
	stored := a.jsonSettingWithFileFallback("mosdns_upstream_overrides", "configs/mosdns/upstream_overrides.json", map[string]any{})
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": redactMosDNSUpstreamSecrets(stored)})
}

func (a *App) handleMosDNSUpstreamOverridesPut(w http.ResponseWriter, r *http.Request) {
	a.configApplyMu.Lock()
	defer a.configApplyMu.Unlock()
	var req any
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	old := a.jsonSettingWithFileFallback("mosdns_upstream_overrides", "configs/mosdns/upstream_overrides.json", map[string]any{})
	merged, err := mergeMosDNSUpstreamSecrets(req, old)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_mosdns_upstreams", err.Error())
		return
	}
	if _, err := normalizeMosDNSUpstreamGroups(merged); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_mosdns_upstreams", err.Error())
		return
	}
	a.storeJSONSetting("mosdns_upstream_overrides", merged)
	if err := a.writeJSONFilePrivate("configs/mosdns/upstream_overrides.json", merged); err != nil {
		a.storeJSONSetting("mosdns_upstream_overrides", old)
		writeError(w, http.StatusInternalServerError, "config_error", err.Error())
		return
	}
	if cfg, ok := a.latestSetupConfig(); ok {
		if err := a.writeGeneratedConfigs(cfg); err != nil {
			a.storeJSONSetting("mosdns_upstream_overrides", old)
			_ = a.writeJSONFilePrivate("configs/mosdns/upstream_overrides.json", old)
			_ = a.writeGeneratedConfigs(cfg)
			writeError(w, http.StatusBadRequest, "invalid_mosdns_upstreams", err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": redactMosDNSUpstreamSecrets(merged), "saved": true, "generated": true, "restart_required": true})
}

func (a *App) handleMosDNSRuleCategories(w http.ResponseWriter, r *http.Request) {
	defs := []struct {
		ID   string
		Name string
	}{
		{"whitelist", "直连"},
		{"blocklist", "拦截"},
		{"greylist", "代理"},
		{"ddnslist", "DDNS域名"},
		{"direct_ip", "直连IP"},
		{"redirect", "重定向"},
	}
	items := make([]map[string]any, 0, len(defs))
	for _, def := range defs {
		count := len(a.readMosDNSRulePatterns(def.ID))
		items = append(items, map[string]any{
			"id":    def.ID,
			"name":  def.Name,
			"count": count,
		})
	}
	special := []map[string]any{
		{"id": "adguard", "name": "广告拦截", "count": a.mosDNSRuleSourceCount("adguard"), "tab": "adblock"},
		{"id": "online", "name": "在线分流", "count": a.mosDNSRuleSourceCount("srs"), "tab": "routing"},
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": items, "special_categories": special, "all_categories": append(append([]map[string]any{}, items...), special...)})
}

func mosDNSRuleCategoryFile(category string) string {
	category = strings.TrimSpace(category)
	switch category {
	case "blacklist", "block", "deny":
		category = "blocklist"
	case "proxy":
		category = "greylist"
	case "direct", "allow":
		category = "whitelist"
	case "ddns":
		category = "ddnslist"
	case "redirect", "rewrite":
		category = "rewrite"
	case "":
		category = "whitelist"
	}
	category = filepath.Base(category)
	return filepath.ToSlash(filepath.Join("configs/mosdns/rule", category+".txt"))
}

func (a *App) readMosDNSRulePatterns(category string) []string {
	content, _ := a.readTextFile(mosDNSRuleCategoryFile(category))
	return splitNonEmptyLines(content)
}

func (a *App) writeMosDNSRulePatterns(category string, patterns []string) error {
	seen := map[string]bool{}
	out := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		pattern = normalizeMosDNSRulePattern(category, pattern)
		if pattern == "" || seen[pattern] {
			continue
		}
		seen[pattern] = true
		out = append(out, pattern)
	}
	if err := validateMosDNSRulePatterns(category, out); err != nil {
		return err
	}
	content := strings.Join(out, "\n")
	if content != "" {
		content += "\n"
	}
	rel := mosDNSRuleCategoryFile(category)
	if err := a.writeTextFile(rel, content); err != nil {
		return err
	}
	tag := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	return a.syncMosDNSPluginValues(tag, out)
}

func validateMosDNSRulePatterns(category string, patterns []string) error {
	switch mosDNSRuleCategoryFile(category) {
	case mosDNSRuleCategoryFile("direct_ip"):
		for i, pattern := range patterns {
			if strings.ContainsRune(pattern, '/') {
				if _, err := netip.ParsePrefix(pattern); err != nil {
					return fmt.Errorf("直连 IP 第 %d 行不是有效的 IP 或 CIDR：%s", i+1, pattern)
				}
			} else if _, err := netip.ParseAddr(pattern); err != nil {
				return fmt.Errorf("直连 IP 第 %d 行不是有效的 IP 或 CIDR：%s", i+1, pattern)
			}
		}
	case mosDNSRuleCategoryFile("rewrite"):
		for i, pattern := range patterns {
			fields := strings.Fields(pattern)
			if len(fields) != 2 {
				return fmt.Errorf("重定向第 %d 行必须为“匹配规则 目标 IP/域名”：%s", i+1, pattern)
			}
			if err := validateMosDNSRewriteMatcher(fields[0]); err != nil {
				return fmt.Errorf("重定向第 %d 行的匹配规则无效：%w", i+1, err)
			}
			if net.ParseIP(fields[1]) == nil && !validMosDNSRewriteDomain(fields[1]) {
				return fmt.Errorf("重定向第 %d 行的目标不是有效 IP 或域名：%s", i+1, fields[1])
			}
		}
	}
	return nil
}

func validateMosDNSRewriteMatcher(value string) error {
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 || parts[1] == "" {
		return fmt.Errorf("必须使用 domain/full/keyword/regexp 前缀：%s", value)
	}
	switch parts[0] {
	case "domain", "full":
		if !validMosDNSRewriteDomain(parts[1]) {
			return fmt.Errorf("域名格式无效：%s", parts[1])
		}
	case "keyword":
		return nil
	case "regexp":
		if _, err := regexp.Compile(parts[1]); err != nil {
			return fmt.Errorf("正则表达式无效：%s", parts[1])
		}
	default:
		return fmt.Errorf("不支持的匹配前缀：%s", parts[0])
	}
	return nil
}

func validMosDNSRewriteDomain(value string) bool {
	value = strings.TrimSuffix(strings.TrimSpace(value), ".")
	if value == "" || len(value) > 253 {
		return false
	}
	for _, label := range strings.Split(value, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, ch := range label {
			if (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') && ch != '-' && ch != '_' {
				return false
			}
		}
	}
	return true
}

func normalizeMosDNSRulePattern(category, pattern string) string {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return pattern
	}
	for _, prefix := range []string{"domain:", "full:", "keyword:", "regexp:"} {
		if strings.HasPrefix(pattern, prefix) {
			return pattern
		}
	}
	categoryFile := mosDNSRuleCategoryFile(category)
	switch categoryFile {
	case mosDNSRuleCategoryFile("ddnslist"):
		// A DDNS entry is normally one dynamic hostname, so keep plain input exact.
		return "full:" + pattern
	case mosDNSRuleCategoryFile("whitelist"), mosDNSRuleCategoryFile("blocklist"), mosDNSRuleCategoryFile("greylist"):
		// The rule editor defaults these categories to domain matching (the root
		// domain and its subdomains). Apply the same semantics to imports and API
		// callers. domain_mapper ignores rules without a matcher prefix entirely.
		return "domain:" + pattern
	default:
		return pattern
	}
}

func readMosDNSRuleImportRequest(r *http.Request) (string, bool, error) {
	appendMode := queryBool(r, "append", false)
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(contentType, "multipart/form-data") {
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			return "", appendMode, err
		}
		if raw := strings.TrimSpace(r.FormValue("append")); raw != "" {
			appendMode = raw == "1" || raw == "true" || raw == "yes" || raw == "on"
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			return "", appendMode, err
		}
		defer file.Close()
		b, err := io.ReadAll(io.LimitReader(file, 16<<20))
		return string(b), appendMode, err
	}

	b, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		return "", appendMode, err
	}
	defer r.Body.Close()
	if !strings.Contains(contentType, "application/json") {
		return string(b), appendMode, nil
	}
	var req struct {
		Content  string   `json:"content"`
		Text     string   `json:"text"`
		Rule     string   `json:"rule"`
		Pattern  string   `json:"pattern"`
		Rules    []string `json:"rules"`
		Patterns []string `json:"patterns"`
		Items    []struct {
			Pattern string `json:"pattern"`
			Content string `json:"content"`
			Name    string `json:"name"`
			Value   string `json:"value"`
		} `json:"items"`
		Mode   string `json:"mode"`
		Append bool   `json:"append"`
	}
	if err := json.Unmarshal(b, &req); err != nil {
		return "", appendMode, err
	}
	if req.Append || strings.EqualFold(req.Mode, "append") {
		appendMode = true
	}
	lines := make([]string, 0, len(req.Rules)+len(req.Patterns)+len(req.Items)+4)
	for _, value := range []string{req.Content, req.Text, req.Rule, req.Pattern} {
		lines = append(lines, splitNonEmptyLines(value)...)
	}
	lines = append(lines, req.Rules...)
	lines = append(lines, req.Patterns...)
	for _, item := range req.Items {
		value := firstNonEmpty(item.Pattern, item.Content, item.Name, item.Value)
		if value != "" {
			lines = append(lines, value)
		}
	}
	return strings.Join(lines, "\n"), appendMode, nil
}

func (a *App) readMosDNSRuleItems(category string) []map[string]any {
	patterns := a.readMosDNSRulePatterns(category)
	items := make([]map[string]any, 0, len(patterns))
	for i, pattern := range patterns {
		mode := ""
		value := pattern
		for _, prefix := range []string{"domain:", "full:", "keyword:", "regexp:"} {
			if strings.HasPrefix(pattern, prefix) {
				mode = strings.TrimSuffix(prefix, ":")
				value = strings.TrimPrefix(pattern, prefix)
				break
			}
		}
		items = append(items, map[string]any{
			"id":         fmt.Sprintf("%s-%d", category, i+1),
			"name":       value,
			"content":    value,
			"type":       category,
			"pattern":    pattern,
			"match_mode": mode,
			"category":   category,
			"enabled":    true,
			"order":      i + 1,
		})
	}
	return items
}

func mosDNSQueryEntries(lines []string) []map[string]any {
	return parseMosDNSQueryEntries(lines)
}

func extractDomainLike(line string) string {
	fields := strings.FieldsFunc(line, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '"' || r == '\'' || r == '[' || r == ']' || r == '(' || r == ')' || r == ',' || r == ';'
	})
	for _, field := range fields {
		field = strings.Trim(field, ".")
		if strings.Contains(field, ".") && !strings.Contains(field, "/") && net.ParseIP(field) == nil {
			return field
		}
	}
	return ""
}

func (a *App) mosDNSSwitchMap() map[string]bool {
	out := map[string]bool{}
	rows, err := a.DB.Query(`select switch_key,enabled from mosdns_switch_states order by switch_key`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var enabled bool
		_ = rows.Scan(&key, &enabled)
		out[key] = enabled
	}
	return out
}

func (a *App) rewriteMosDNSSwitchFile() error {
	for k, v := range a.mosDNSSwitchMap() {
		value := "B"
		if v {
			value = "A"
		}
		if err := a.writeTextFile(filepath.ToSlash(filepath.Join("configs/mosdns/rule", k+".txt")), value+"\n"); err != nil {
			return err
		}
		if a.Services.Status("mosdns").Running {
			_ = httpPostJSONText(a.mosDNSAPIURL("/plugins/"+k+"/post"), fmt.Sprintf(`{"value":%q}`, value))
		}
	}
	return nil
}

func (a *App) rewriteMosDNSClientIPFile() error {
	rows, err := a.DB.Query(`select ip from mosdns_client_ips order by ip`)
	if err != nil {
		return err
	}
	var lines []string
	for rows.Next() {
		var ip string
		_ = rows.Scan(&ip)
		lines = append(lines, ip)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := a.writeTextFile("configs/mosdns/client_ip.txt", strings.Join(lines, "\n")+"\n"); err != nil {
		return err
	}
	return a.syncMosDNSPluginValues("client_ip", lines)
}

func nullableTimeString(v sql.NullTime) string {
	if !v.Valid {
		return ""
	}
	return v.Time.Format(time.RFC3339)
}

func queryInt(r *http.Request, key string, def int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || v <= 0 {
		return def
	}
	return v
}

func (a *App) countTable(table string) int64 {
	var n int64
	switch table {
	case "mosdns_clients":
		_ = a.DB.QueryRow(`select count(*) from mosdns_clients`).Scan(&n)
	case "mosdns_client_ips":
		_ = a.DB.QueryRow(`select count(*) from mosdns_client_ips`).Scan(&n)
	}
	return n
}

func (a *App) runInstallJSON(w http.ResponseWriter, component string) {
	var last DownloadEvent
	err := a.installComponent(component, func(ev DownloadEvent) { last = ev })
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"success": false, "error": err.Error(), "event": last})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "event": last})
}

func (a *App) writeServiceResult(w http.ResponseWriter, st ServiceStatus, err error) {
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"success": false, "error": err.Error(), "data": st})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": st})
}

func proxyJSON(url string, dst any) bool {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return false
	}
	return json.NewDecoder(resp.Body).Decode(dst) == nil
}

func proxyText(url string) (string, bool) {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(url)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", false
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", false
	}
	return string(b), true
}

func httpPostNoBody(url string) error {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Post(url, "application/json", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("http %d from %s", resp.StatusCode, url)
	}
	return nil
}

func httpPostJSONText(url, body string) error {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("http %d from %s", resp.StatusCode, url)
	}
	return nil
}

func splitNonEmptyLines(content string) []string {
	var out []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func switchItems(values map[string]bool, keys []string, boolField string) []map[string]any {
	var items []map[string]any
	if len(keys) == 0 || (len(keys) == 1 && strings.TrimSpace(keys[0]) == "") {
		for key, value := range values {
			items = append(items, map[string]any{"key": key, "name": key, boolField: value, "value": value, "enable": value})
		}
		return items
	}
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		value := values[key]
		items = append(items, map[string]any{"key": key, "name": key, boolField: value, "value": value, "enable": value})
	}
	return items
}

func fmtAny(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	default:
		return fmt.Sprint(v)
	}
}

func (a *App) setting(key, fallback string) string {
	var value string
	if err := a.DB.QueryRow(`select value from settings where key=?`, key).Scan(&value); err == nil {
		return value
	}
	return fallback
}

func (a *App) setSetting(key, value string) {
	_, _ = a.DB.Exec(`insert or replace into settings(key,value,updated_at) values(?,?,?)`, key, value, time.Now())
	// Keep in-memory copies coherent: renderNFT runs inside factory-reset
	// transactions that hold the single sqlite connection, so these cached
	// readers must never fall back to the DB.
	if key == mihomoControllerSecretSettingKey {
		a.setCachedMihomoControllerSecret(strings.TrimSpace(value))
	}
	if key == "network.game_udp_bypass_ports" {
		a.setCachedGameUDPBypassPorts(value)
	}
	if key == "network.china_udp_bypass" {
		a.setCachedChinaUDPBypass(value)
	}
}

func (a *App) jsonSetting(key string, fallback any) any {
	value := a.setting(key, "")
	if value == "" {
		return fallback
	}
	var out any
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return fallback
	}
	return out
}

func (a *App) mosDNSRoutingScheduler() map[string]any {
	fallback := map[string]any{"enabled": false, "interval": 2592000, "interval_minutes": 43200, "start_datetime": time.Now().Format(time.RFC3339), "date_range_days": 30}
	raw := a.jsonSetting("mosdns_routing_scheduler", fallback)
	scheduler, ok := raw.(map[string]any)
	if !ok {
		return fallback
	}
	for key, value := range fallback {
		if _, ok := scheduler[key]; !ok {
			scheduler[key] = value
		}
	}
	return scheduler
}

func (a *App) storeJSONBodySetting(w http.ResponseWriter, r *http.Request, key string) {
	var req any
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	b, err := json.Marshal(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	a.setSetting(key, string(b))
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": req})
}
