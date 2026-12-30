import { stylePresets, type OrbParams } from "./vendor/ler-sent001-orb/presets";
import { createThreeOrbRenderer } from "./three-orb-renderer";
import type { OrbRenderState } from "./OrbRenderer.types";

export type { OrbRenderState } from "./OrbRenderer.types";

const stateStyles: Record<OrbRenderState, keyof typeof stylePresets> = {
  idle: "siri",
  thinking: "aurora",
  tool: "spectrum",
  success: "opal",
  warning: "violetEmber",
  error: "voiceWave",
};

export type OrbRendererBackend = "three-webgl";

export class OrbRenderer {
  private params: OrbParams = { style: "siri", ...stylePresets.siri } as OrbParams;
  private cleanup: (() => void) | null = null;
  private paused = false;

  constructor(private readonly canvas: HTMLCanvasElement) {}

  init() {
    return new Promise<OrbRendererBackend>((resolve, reject) => {
      this.cleanup = createThreeOrbRenderer({
        canvas: this.canvas,
        getParams: () => this.params,
        isPaused: () => this.paused,
        onError: reject,
        onReady: () => resolve("three-webgl"),
      });
    });
  }

  setState(state: OrbRenderState) {
    const style = stateStyles[state];
    this.params = { style, ...stylePresets[style] } as OrbParams;
  }

  setPaused(paused: boolean) {
    this.paused = paused;
  }

  resize() {
    // The Three.js renderer reads canvas client size when active.
  }

  destroy() {
    this.cleanup?.();
    this.cleanup = null;
  }
}
