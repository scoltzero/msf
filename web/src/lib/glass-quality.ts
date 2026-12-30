export type GlassQuality = "full" | "balanced" | "reduced";

export type GlassQualityProfile = {
  speed: number;
  detail: "low" | "medium";
  pixels: number;
  proxyPixels: number;
  dpr: number;
  fps: number;
};

export const GLASS_QUALITY_PROFILES: Readonly<Record<GlassQuality, GlassQualityProfile>> = Object.freeze({
  full: Object.freeze({ speed: 0.2, detail: "medium", pixels: 1_500_000, proxyPixels: 1_100_000, dpr: 1.25, fps: 45 }),
  balanced: Object.freeze({ speed: 0.16, detail: "low", pixels: 920_000, proxyPixels: 720_000, dpr: 1, fps: 30 }),
  reduced: Object.freeze({ speed: 0.12, detail: "low", pixels: 560_000, proxyPixels: 450_000, dpr: 0.75, fps: 24 }),
});

export function normalizeGlassQuality(value: unknown, fallback: GlassQuality = "balanced"): GlassQuality {
  return value === "full" || value === "balanced" || value === "reduced" ? value : fallback;
}
