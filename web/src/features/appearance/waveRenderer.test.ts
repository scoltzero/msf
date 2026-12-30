import { afterEach, describe, expect, it, vi } from "vitest";
import { readFileSync } from "node:fs";

const mocks = vi.hoisted(() => {
  const renderCalls: Array<{ scene: unknown; camera: unknown }> = [];
  const sizeCalls: Array<[number, number, boolean?]> = [];
  const pixelRatioCalls: number[] = [];
  const geoDisposes = vi.fn();
  const matDisposes = vi.fn();
  const rendererDisposes = vi.fn();
  const rendererOptions: Array<Record<string, unknown>> = [];

  return {
    renderCalls,
    sizeCalls,
    pixelRatioCalls,
    geoDisposes,
    matDisposes,
    rendererDisposes,
    rendererOptions,
    reset() {
      renderCalls.length = 0;
      sizeCalls.length = 0;
      pixelRatioCalls.length = 0;
      rendererOptions.length = 0;
      geoDisposes.mockClear();
      matDisposes.mockClear();
      rendererDisposes.mockClear();
    },
  };
});

vi.mock("three", () => {
  class Color {
    value: string;
    constructor(v: string) { this.value = v; }
    set(v: string) { this.value = v; return this; }
  }
  class Vector2 {
    x: number;
    y: number;
    constructor(x = 0, y = 0) { this.x = x; this.y = y; }
    set(x: number, y: number) { this.x = x; this.y = y; return this; }
  }
  class Scene {
    children: unknown[] = [];
    add(obj: unknown) { this.children.push(obj); }
  }
  class PerspectiveCamera {
    fov: number;
    aspect: number;
    position = { set: vi.fn() };
    constructor(fov: number, aspect: number) { this.fov = fov; this.aspect = aspect; }
    lookAt = vi.fn();
    updateProjectionMatrix = vi.fn();
  }
  class PlaneGeometry {
    width: number;
    height: number;
    segX: number;
    segY: number;
    constructor(w: number, h: number, sx: number, sy: number) {
      this.width = w; this.height = h; this.segX = sx; this.segY = sy;
    }
    dispose = mocks.geoDisposes;
  }
  class ShaderMaterial {
    vertexShader: string;
    fragmentShader: string;
    uniforms: Record<string, { value: unknown }>;
    constructor(opts: { vertexShader: string; fragmentShader: string; uniforms: Record<string, { value: unknown }> }) {
      this.vertexShader = opts.vertexShader;
      this.fragmentShader = opts.fragmentShader;
      this.uniforms = opts.uniforms;
    }
    dispose = mocks.matDisposes;
  }
  class Mesh {
    geometry: unknown;
    material: unknown;
    position = { set: vi.fn() };
    scale = { set: vi.fn() };
    rotation = { x: 0, y: 0, z: 0 };
    constructor(geo: unknown, mat: unknown) {
      this.geometry = geo;
      this.material = mat;
    }
  }
  class WebGLRenderer {
    constructor(opts: Record<string, unknown>) {
      mocks.rendererOptions.push(opts);
    }
    setPixelRatio(r: number) { mocks.pixelRatioCalls.push(r); }
    setClearColor = vi.fn();
    setSize(w: number, h: number, updateStyle?: boolean) { mocks.sizeCalls.push([w, h, updateStyle]); }
    render(scene: unknown, camera: unknown) { mocks.renderCalls.push({ scene, camera }); }
    dispose = mocks.rendererDisposes;
  }
  return { Color, FrontSide: 0, Mesh, PerspectiveCamera, PlaneGeometry, Scene, ShaderMaterial, Vector2, WebGLRenderer };
});

import { createWaveRenderer, type WaveFrame } from "../../components/react-bits/gradient-waves-renderer";

function fixture() {
  mocks.reset();
  const callbacks = new Map<number, FrameRequestCallback>();
  let sequence = 0;
  let now = 1000;
  vi.stubGlobal("requestAnimationFrame", (fn: FrameRequestCallback) => { callbacks.set(++sequence, fn); return sequence; });
  vi.stubGlobal("cancelAnimationFrame", (id: number) => callbacks.delete(id));
  vi.spyOn(performance, "now").mockImplementation(() => now);
  const loseContext = vi.fn();
  const gl = {
    getExtension: vi.fn(() => ({ loseContext })),
  };
  const canvas = { width: 1, height: 1, getContext: vi.fn(() => gl) };
  const frame: WaveFrame = {
    width: 640, height: 400, visible: true, pointer: [0.5, 0.5],
    options: {
      horizonColor: "#f3fbff", waveColor: "#00366f", crestColor: "#24d7ee", speed: 0.16,
      amplitude: 3.4, waveScale: 0.72, waveRatio: 0.9, swell: 38, turbulence: 22, tilt: 1.11,
      zoom: 1, height: 5.5, fogDepth: 48, detail: "low", brightness: 1, opacity: 1,
      mouseInteraction: false, parallaxStrength: 0, grain: false, grainIntensity: 0,
      saturation: 1.062, contrast: 1.32, postBrightness: 1, maxFps: 30,
    },
  };
  const tick = (deltaMs = 40) => {
    now += deltaMs;
    const queued = [...callbacks.values()];
    callbacks.clear();
    queued.forEach((fn) => fn(now));
  };
  const create = () => createWaveRenderer(canvas as unknown as HTMLCanvasElement, frame, "low-power");
  return { callbacks, gl, loseContext, canvas, frame, tick, create };
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("Three.js wave mesh render lifecycle", () => {
  it("uses a vertex-displaced plane mesh with a zero-loop fragment shader and setSize(..., false)", () => {
    const f = fixture();
    const renderer = f.create();
    f.tick(40);
    expect(mocks.rendererOptions[0].powerPreference).toBe("low-power");
    expect(mocks.rendererOptions[0].depth).toBe(true);
    expect(mocks.rendererOptions[0].antialias).toBe(false);
    expect(mocks.pixelRatioCalls).toEqual([1]);
    expect(mocks.sizeCalls[0]).toEqual([640, 400, false]);
    expect(mocks.renderCalls.length).toBe(1);
    const source = readFileSync(new URL("../../components/react-bits/gradient-waves-renderer.ts", import.meta.url), "utf8");
    const fragBody = source.slice(source.indexOf("FRAGMENT_SHADER"), source.indexOf("export function defaultFpsForDetail"));
    expect(fragBody).not.toMatch(/\bfor\s*\(|\bwhile\s*\(/);
    expect(fragBody).not.toContain("raymarch");
    renderer.dispose();
  });

  it("throttles animation draws according to maxFps", () => {
    const f = fixture();
    const renderer = f.create();
    f.tick(40);
    expect(mocks.renderCalls.length).toBe(1);
    // 10ms later is well below the 30fps (33.3ms) interval: skip rendering
    f.tick(10);
    expect(mocks.renderCalls.length).toBe(1);
    // +30ms later (40ms total since last draw): draw again
    f.tick(30);
    expect(mocks.renderCalls.length).toBe(2);
    renderer.dispose();
  });

  it("updates palette, resolution, and detail geometry without rebuilding the WebGL context", () => {
    const f = fixture();
    const renderer = f.create();
    f.tick(40);
    renderer.update({
      ...f.frame,
      width: 500,
      height: 300,
      options: { ...f.frame.options, waveColor: "#7a4a24", detail: "medium" },
    });
    f.tick(40);
    expect(f.canvas.getContext).toHaveBeenCalledTimes(1);
    expect(mocks.sizeCalls.at(-1)).toEqual([500, 300, false]);
    expect(mocks.geoDisposes).toHaveBeenCalledTimes(1);
    renderer.dispose();
  });

  it("pauses hidden rendering and resumes when visible", () => {
    const f = fixture();
    f.frame.visible = false;
    const renderer = f.create();
    expect(f.callbacks.size).toBe(0);
    renderer.update({ ...f.frame, visible: true });
    f.tick(40);
    expect(mocks.renderCalls.length).toBe(1);
    renderer.update({ ...f.frame, visible: false });
    expect(f.callbacks.size).toBe(0);
    renderer.dispose();
  });

  it("renders static mode once and redraws only on updates", () => {
    const f = fixture();
    f.frame.options.speed = 0;
    const renderer = f.create();
    f.tick(40);
    expect(f.callbacks.size).toBe(0);
    expect(mocks.renderCalls.length).toBe(1);
    renderer.update({ ...f.frame });
    f.tick(40);
    expect(mocks.renderCalls.length).toBe(2);
    renderer.dispose();
  });

  it("disposes geometry, material, renderer, and loses context cleanly", () => {
    const f = fixture();
    const renderer = f.create();
    renderer.dispose();
    expect(f.callbacks.size).toBe(0);
    expect(mocks.geoDisposes).toHaveBeenCalledTimes(1);
    expect(mocks.matDisposes).toHaveBeenCalledTimes(1);
    expect(mocks.rendererDisposes).toHaveBeenCalledTimes(1);
    expect(f.loseContext).toHaveBeenCalledTimes(1);
    renderer.update(f.frame);
    expect(f.callbacks.size).toBe(0);
  });

  it("fails cleanly when WebGL2 is unavailable", () => {
    expect(() =>
      createWaveRenderer({ getContext: () => null } as unknown as HTMLCanvasElement, fixture().frame, "low-power")
    ).toThrow("WebGL2 unavailable");
  });

  it("lazily imports the shared renderer and tears down listeners and WebGL resources cleanly", () => {
    const source = readFileSync(new URL("../../components/react-bits/GradientWaves.tsx", import.meta.url), "utf8");
    expect(source).toContain('import("./gradient-waves-renderer")');
    expect(source).toContain("IntersectionObserver");
    expect(source).toContain('document.removeEventListener("visibilitychange", sync)');
    expect(source).toContain("renderer?.dispose()");
    expect(source).not.toContain("gradient-waves.worker");
  });
});
