import { describe, expect, it } from "vitest";
import {
  mergeMihomoTrafficHistory,
  mergeMihomoTrafficHistoryPoints,
  normalizeMihomoConnections,
  normalizeMihomoProviderTraffic,
  normalizeMihomoRuleHits,
  normalizeMihomoTrafficHistory,
} from "@/components/dashboard/data";
import { mergeOverviewHistory } from "@/app/mihomo/overview/page";
import { calculateLatencyStats, providerUsage, ruleHitDisplayLimit } from "@/components/dashboard/widgets/mihomo";

describe("Mihomo dashboard shared models", () => {
  it("normalizes active connections for all five aggregation fields", () => {
    const [row] = normalizeMihomoConnections({ connections: [{
      id: "1", metadata: { sourceIP: "10.0.0.2", host: "example.com", process: "curl" }, chains: ["节点 A", "策略组"], download: 12, upload: 3,
    }] });
    expect(row).toMatchObject({ id: "1", source: "10.0.0.2", target: "example.com", process: "curl", outbound: "节点 A", proxyGroup: "策略组", download: 12, upload: 3 });
  });

  it("normalizes provider quota and applies 70/90 warning thresholds", () => {
    const rows = normalizeMihomoProviderTraffic({ data: { providers: { demo: { subscriptionInfo: { Upload: 10, Download: 60, Total: 100 } } } } });
    expect(rows[0]).toMatchObject({ name: "demo", used: 70, total: 100 });
    expect(providerUsage(rows[0])).toMatchObject({ percent: 70, remaining: 30, tone: "warning" });
    expect(providerUsage({ used: 95, total: 100 }).tone).toBe("danger");
  });

  it("does not invent zero hits when extra.hitCount is absent", () => {
    const rules = normalizeMihomoRuleHits({ data: { rules: [
      { type: "DOMAIN", payload: "missing.test", extra: { updatedAt: 1 } },
      { type: "DOMAIN", payload: "zero.test", extra: { hitCount: 0 } },
      { type: "DOMAIN", payload: "hit.test", extra: { hitCount: 5 } },
    ] } });
    expect(rules.map((row) => [row.name, row.hits])).toEqual([
      ["DOMAIN · hit.test", 5],
      ["DOMAIN · zero.test", 0],
    ]);
  });

  it("keeps frozen traffic points and prunes only outside retention", () => {
    const first = { timestamp: 1_000, downloadSpeed: 1, uploadSpeed: 2, connections: 3 };
    const next = { timestamp: 3_000, downloadSpeed: 4, uploadSpeed: 5, connections: 6 };
    expect(mergeMihomoTrafficHistory([first], next, 2_500)).toEqual([first, next]);
    expect(first.downloadSpeed).toBe(1);
  });

  it("calculates successful latency rounds and size-specific rule limits", () => {
    const stats = calculateLatencyStats([
      { targetId: "baidu", round: 1, elapsedMs: 20, ok: true, at: 1 },
      { targetId: "baidu", round: 2, elapsedMs: 40, ok: true, at: 2 },
      { targetId: "baidu", round: 3, elapsedMs: 0, ok: false, at: 3 },
    ]);
    expect(stats).toEqual({ min: 20, avg: 30, max: 40, successes: 2 });
    expect([ruleHitDisplayLimit("s"), ruleHitDisplayLimit("m"), ruleHitDisplayLimit("l")]).toEqual([10, 16, 24]);
  });

  it("normalizes backend mihomo traffic history and preserves newer live samples", () => {
    const hydrated = normalizeMihomoTrafficHistory({
      data: [
        { timestamp: 1_700_000_010_000, download_speed: 100, upload_speed: 20, connections: 5 },
        { timestamp: 1_700_000_009, downloadSpeed: 80, uploadSpeed: 10, active_connections: 3 },
      ],
    });
    expect(hydrated).toEqual([
      { timestamp: 1_700_000_009_000, downloadSpeed: 80, uploadSpeed: 10, connections: 3 },
      { timestamp: 1_700_000_010_000, downloadSpeed: 100, uploadSpeed: 20, connections: 5 },
    ]);
    const live = [{ timestamp: 1_700_000_010_000, downloadSpeed: 250, uploadSpeed: 40, connections: 7 }];
    expect(mergeMihomoTrafficHistoryPoints(hydrated, live)).toEqual([
      hydrated[0],
      live[0],
    ]);
  });

  it("merges overview history without overlapping init zero placeholders", () => {
    const makeZero = (timestamp: number): { timestamp: number; connections: number; init?: boolean } => ({ timestamp, connections: 0, init: true });
    const initial = Array.from({ length: 5 }, (_, i) => makeZero(10_000 + i * 1000));
    const live = mergeOverviewHistory(initial, [{ timestamp: 14_000, connections: 9 }], makeZero, 5);
    expect(live.filter((p) => !p.init)).toEqual([{ timestamp: 14_000, connections: 9 }]);
    const hydrated = mergeOverviewHistory(
      live,
      [
        { timestamp: 11_000, connections: 2 },
        { timestamp: 12_000, connections: 4 },
        { timestamp: 13_000, connections: 6 },
        { timestamp: 14_000, connections: 1 },
      ],
      makeZero,
      5,
    );
    expect(hydrated).toEqual([
      { timestamp: 10_000, connections: 0, init: true },
      { timestamp: 11_000, connections: 2 },
      { timestamp: 12_000, connections: 4 },
      { timestamp: 13_000, connections: 6 },
      { timestamp: 14_000, connections: 9 },
    ]);
  });
});
