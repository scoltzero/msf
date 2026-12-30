/* Opaque Early-Z 3D Three.js heightfield wave mesh with far-horizon damping
 * and single-eval per-pixel crest shading (zero loops, zero MSAA overdraw). */
import {
  Color,
  FrontSide,
  Mesh,
  PerspectiveCamera,
  PlaneGeometry,
  Scene,
  ShaderMaterial,
  Vector2,
  WebGLRenderer,
} from "three";

export type GradientWavesProps = {
  horizonColor?: string;
  waveColor?: string;
  crestColor?: string;
  speed?: number;
  amplitude?: number;
  waveScale?: number;
  waveRatio?: number;
  swell?: number;
  turbulence?: number;
  tilt?: number;
  zoom?: number;
  height?: number;
  fogDepth?: number;
  detail?: "low" | "medium" | "high";
  brightness?: number;
  opacity?: number;
  mouseInteraction?: boolean;
  parallaxStrength?: number;
  grain?: boolean;
  grainIntensity?: number;
  saturation?: number;
  contrast?: number;
  postBrightness?: number;
  maxRenderPixels?: number;
  maxDpr?: number;
  maxFps?: number;
  powerPreference?: WebGLPowerPreference;
  className?: string;
};

export type WaveOptions = Required<Omit<GradientWavesProps, "className" | "maxDpr" | "maxRenderPixels" | "powerPreference">>;
export type WaveFrame = { options: WaveOptions; width: number; height: number; visible: boolean; pointer: [number, number] };

const GRID_SEGMENTS: Record<"low" | "medium" | "high", [number, number]> = {
  low: [64, 48],
  medium: [88, 64],
  high: [112, 80],
};

function parseHexSrgb(hex: string): [number, number, number] {
  const m = /^#?([a-f\d]{2})([a-f\d]{2})([a-f\d]{2})$/i.exec(hex.trim());
  if (!m) return [1, 1, 1];
  return [parseInt(m[1], 16) / 255, parseInt(m[2], 16) / 255, parseInt(m[3], 16) / 255];
}

// Parse #RRGGBB directly as sRGB floats so custom ShaderMaterial output matches CSS palette colors
// without Three.js ColorManagement converting hex strings to linear RGB.
function setRawSrgb(target: Color, hex: string): void {
  const [r, g, b] = parseHexSrgb(hex);
  if (typeof (target as unknown as { setRGB?: (r: number, g: number, b: number) => Color }).setRGB === "function") {
    target.setRGB(r, g, b);
  } else {
    target.set(hex);
  }
}

// Match the exact color grading applied in FRAGMENT_SHADER so the WebGL clear color
// above the ocean horizon is pixel-identical to the fog limit at t = 0.
function computeGradedHorizonColor(p: WaveOptions, target: Color): void {
  const [hr, hg, hb] = parseHexSrgb(p.horizonColor);
  const luma = hr * 0.2126 + hg * 0.7152 + hb * 0.0722;
  const grade = (c: number) => {
    const sat = luma + (c - luma) * p.saturation;
    const con = (sat - 0.5) * p.contrast + 0.5;
    return Math.max(0, Math.min(1, con * p.brightness * p.postBrightness));
  };
  if (typeof (target as unknown as { setRGB?: (r: number, g: number, b: number) => Color }).setRGB === "function") {
    target.setRGB(grade(hr), grade(hg), grade(hb));
  } else {
    target.set(p.horizonColor);
  }
}

// Original plasma() uses (rx, ry) horizontal coords and returns surface z height.
// Camera sits at (0, 30, 0) in Three.js Y-up space, looking toward -Z pitched down by (PI/2 - uTilt).
// Winding: PlaneGeometry(1,1) has (b-a) along -uv.y (+Z) and (d-a) along +uv.x (+X), so (+Z)x(+X)=+Y (FrontSide faces UP).
const VERTEX_SHADER = /* glsl */ `
uniform float iTime;
uniform float uSpeed;
uniform float uAmplitude;
uniform float uWaveScale;
uniform float uWaveRatio;
uniform float uSwell;
uniform float uTurbulence;
uniform float uHeight;

varying vec2 vWorldXZ;
varying float vDist;

float evalPlasmaHeight(float rx, float ry) {
  float T = iTime * uSpeed;
  vec2 freq = vec2(uWaveScale / 7.0, (uWaveScale * uWaveRatio) / 3.0);
  vec4 tc = vec4(T / 0.130, T / 0.810, T / 0.200, T / 0.710);
  float ampDamp = smoothstep(260.0, 65.0, rx);
  float swellDamp = mix(0.22, 1.0, smoothstep(220.0, 50.0, rx));
  float mx = rx + tc.x + (uSwell * swellDamp) * sin((ry + rx + tc.x) / 20.0 + tc.y);
  float my = ry - tc.z + (uTurbulence * swellDamp) * cos(rx / 23.0 + tc.w);
  return (sin(mx * freq.x) * uAmplitude + sin(my * freq.y) * uAmplitude) * ampDamp + uHeight;
}

void main() {
  // Non-linear frustum distribution: high vertex density near camera for sharp curved ridges
  float fwd = pow(uv.y, 1.75);
  float rx = mix(-10.0, 320.0, fwd);
  float halfWidth = 65.0 + max(rx, 0.0) * 1.95;
  float ry = (uv.x * 2.0 - 1.0) * halfWidth;

  float h = evalPlasmaHeight(rx, ry);
  vec3 worldPos = vec3(ry, h, -rx);

  vWorldXZ = vec2(rx, ry);
  vDist = length(cameraPosition - worldPos);

  gl_Position = projectionMatrix * viewMatrix * vec4(worldPos, 1.0);
}
`;

// Zero-loop opaque fragment shader: exact single-eval plasma height eliminates polygon faceting
// while Early-Z + FrontSide handle occlusion with zero double-premultiplication or MSAA overhead.
const FRAGMENT_SHADER = /* glsl */ `
precision highp float;
uniform vec3 uHorizonColor;
uniform vec3 uWaveColor;
uniform vec3 uCrestColor;
uniform float iTime;
uniform float uSpeed;
uniform float uAmplitude;
uniform float uWaveScale;
uniform float uWaveRatio;
uniform float uSwell;
uniform float uTurbulence;
uniform float uHeight;
uniform float uFogDepth;
uniform float uBrightness;
uniform float uSaturation;
uniform float uContrast;
uniform float uPostBrightness;
uniform float uGrain;
uniform float uGrainIntensity;

varying vec2 vWorldXZ;
varying float vDist;

float hash21(vec2 p) {
  vec3 p3 = fract(vec3(p.xyx) * 0.1031);
  p3 += dot(p3, p3.yzx + 33.33);
  return fract((p3.x + p3.y) * p3.z);
}

void main() {
  float T = iTime * uSpeed;
  vec2 freq = vec2(uWaveScale / 7.0, (uWaveScale * uWaveRatio) / 3.0);
  vec4 tc = vec4(T / 0.130, T / 0.810, T / 0.200, T / 0.710);
  float rx = vWorldXZ.x;
  float ry = vWorldXZ.y;
  float ampDamp = smoothstep(260.0, 65.0, rx);
  float swellDamp = mix(0.22, 1.0, smoothstep(220.0, 50.0, rx));
  float mx = rx + tc.x + (uSwell * swellDamp) * sin((ry + rx + tc.x) / 20.0 + tc.y);
  float my = ry - tc.z + (uTurbulence * swellDamp) * cos(rx / 23.0 + tc.w);
  float h = (sin(mx * freq.x) * uAmplitude + sin(my * freq.y) * uAmplitude) * ampDamp + uHeight;

  float t = clamp(uFogDepth / max(vDist, 0.001), 0.0, 1.0);
  // Smoothly fade t to 0 near the far plane so there is NEVER a visible horizon seam
  t *= smoothstep(320.0, 150.0, rx);
  float crest = clamp(h * 0.08 + 0.5, 0.0, 1.0);
  vec3 body = mix(uWaveColor, uCrestColor, crest);
  vec3 col = mix(uHorizonColor, body, t);

  float luma = dot(col, vec3(0.2126, 0.7152, 0.0722));
  col = mix(vec3(luma), col, uSaturation);
  col = (col - 0.5) * uContrast + 0.5;
  col = clamp(col * uBrightness * uPostBrightness, 0.0, 1.0);
  if (uGrain > 0.5) {
    float g = hash21(gl_FragCoord.xy + mod(iTime, 64.0) * 11.0);
    col = clamp(col + (g - 0.5) * uGrainIntensity, 0.0, 1.0);
  }
  gl_FragColor = vec4(col, 1.0);
}
`;

export function defaultFpsForDetail(detail: "low" | "medium" | "high"): number {
  return detail === "low" ? 30 : 45;
}

export function createWaveRenderer(
  canvas: HTMLCanvasElement | OffscreenCanvas,
  initial: WaveFrame,
  powerPreference: WebGLPowerPreference
) {
  const gl = canvas.getContext("webgl2", {
    alpha: false,
    antialias: false,
    depth: true,
    stencil: false,
    powerPreference,
  }) as WebGL2RenderingContext | null;
  if (!gl) throw new Error("WebGL2 unavailable");

  let renderer: WebGLRenderer | undefined;
  let geometry: PlaneGeometry | undefined;
  let material: ShaderMaterial | undefined;
  let disposed = false;
  let raf = 0;
  let elapsed = 0;
  let lastFrame = performance.now();
  let lastDraw = 0;
  let currentDetail = initial.options.detail;
  let frame = initial;

  const requestFrame = typeof requestAnimationFrame === "function"
    ? requestAnimationFrame.bind(globalThis)
    : (fn: FrameRequestCallback) => setTimeout(() => fn(performance.now()), 16) as unknown as number;
  const cancelFrame = typeof cancelAnimationFrame === "function"
    ? cancelAnimationFrame.bind(globalThis)
    : (id: number) => clearTimeout(id);

  const dispose = () => {
    disposed = true;
    if (raf) {
      cancelFrame(raf);
      raf = 0;
    }
    geometry?.dispose();
    material?.dispose();
    renderer?.dispose();
    geometry = undefined;
    material = undefined;
    renderer = undefined;
    gl.getExtension("WEBGL_lose_context")?.loseContext();
  };

  try {
    renderer = new WebGLRenderer({
      canvas: canvas as HTMLCanvasElement,
      context: gl,
      alpha: false,
      antialias: false,
      depth: true,
      stencil: false,
      powerPreference,
    });
    renderer.setPixelRatio(1);
    const clearColor = new Color(initial.options.horizonColor);
    computeGradedHorizonColor(initial.options, clearColor);
    renderer.setClearColor(clearColor, 1);
    // 3rd arg `false` prevents touching `.style` so OffscreenCanvas remains compatible
    renderer.setSize(Math.max(1, initial.width), Math.max(1, initial.height), false);

    const scene = new Scene();
    const aspect = Math.max(1, initial.width) / Math.max(1, initial.height);
    const camera = new PerspectiveCamera(72 / Math.max(initial.options.zoom, 0.35), aspect, 1.0, 600.0);
    camera.position.set(0, 30, 0);

    const updateCameraPose = (p: WaveOptions, curPointer: [number, number]) => {
      const fov = Math.max(32, Math.min(95, 72 / Math.max(p.zoom, 0.35)));
      if (camera.fov !== fov) {
        camera.fov = fov;
        camera.updateProjectionMatrix();
      }
      const basePitch = Math.max(0.18, Math.PI * 0.5 - p.tilt);
      const yaw = p.mouseInteraction ? (curPointer[0] - 0.5) * p.parallaxStrength * 0.24 : 0;
      const pitchOffset = p.mouseInteraction ? (curPointer[1] - 0.5) * p.parallaxStrength * 0.16 : 0;
      const pitch = Math.max(0.12, basePitch + pitchOffset);
      camera.lookAt(
        Math.sin(yaw) * 60,
        30 - Math.sin(pitch) * 60,
        -Math.cos(pitch) * Math.cos(yaw) * 60
      );
    };

    const [segX, segY] = GRID_SEGMENTS[currentDetail];
    geometry = new PlaneGeometry(1, 1, segX, segY);

    const horizonColor = new Color(initial.options.horizonColor);
    const waveColor = new Color(initial.options.waveColor);
    const crestColor = new Color(initial.options.crestColor);
    setRawSrgb(horizonColor, initial.options.horizonColor);
    setRawSrgb(waveColor, initial.options.waveColor);
    setRawSrgb(crestColor, initial.options.crestColor);

    const uniforms = {
      iTime: { value: 0 },
      uSpeed: { value: initial.options.speed },
      uAmplitude: { value: initial.options.amplitude },
      uWaveScale: { value: initial.options.waveScale },
      uWaveRatio: { value: initial.options.waveRatio },
      uSwell: { value: initial.options.swell },
      uTurbulence: { value: initial.options.turbulence },
      uHeight: { value: initial.options.height },
      uFogDepth: { value: initial.options.fogDepth },
      uBrightness: { value: initial.options.brightness },
      uSaturation: { value: initial.options.saturation },
      uContrast: { value: initial.options.contrast },
      uPostBrightness: { value: initial.options.postBrightness },
      uGrain: { value: initial.options.grain ? 1 : 0 },
      uGrainIntensity: { value: initial.options.grainIntensity },
      uHorizonColor: { value: horizonColor },
      uWaveColor: { value: waveColor },
      uCrestColor: { value: crestColor },
      uMouse: { value: new Vector2(0.5, 0.5) },
    };

    material = new ShaderMaterial({
      vertexShader: VERTEX_SHADER,
      fragmentShader: FRAGMENT_SHADER,
      uniforms,
      transparent: false,
      depthTest: true,
      depthWrite: true,
      side: FrontSide,
    });

    const mesh = new Mesh(geometry, material);
    mesh.frustumCulled = false;
    scene.add(mesh);

    const pointer: [number, number] = [0.5, 0.5];
    let currentWidth = Math.max(1, initial.width);
    let currentHeight = Math.max(1, initial.height);

    const applyUniforms = (next: WaveFrame) => {
      const p = next.options;
      uniforms.uSpeed.value = p.speed;
      uniforms.uAmplitude.value = p.amplitude;
      uniforms.uWaveScale.value = p.waveScale;
      uniforms.uWaveRatio.value = p.waveRatio;
      uniforms.uSwell.value = p.swell;
      uniforms.uTurbulence.value = p.turbulence;
      uniforms.uHeight.value = p.height;
      uniforms.uFogDepth.value = p.fogDepth;
      uniforms.uBrightness.value = p.brightness;
      uniforms.uSaturation.value = p.saturation;
      uniforms.uContrast.value = p.contrast;
      uniforms.uPostBrightness.value = p.postBrightness;
      uniforms.uGrain.value = p.grain ? 1 : 0;
      uniforms.uGrainIntensity.value = p.grainIntensity;
      setRawSrgb(uniforms.uHorizonColor.value, p.horizonColor);
      setRawSrgb(uniforms.uWaveColor.value, p.waveColor);
      setRawSrgb(uniforms.uCrestColor.value, p.crestColor);
      computeGradedHorizonColor(p, clearColor);
      renderer?.setClearColor(clearColor, 1);
      updateCameraPose(p, pointer);

      if (p.detail !== currentDetail && geometry) {
        currentDetail = p.detail;
        const [nx, ny] = GRID_SEGMENTS[currentDetail];
        const nextGeo = new PlaneGeometry(1, 1, nx, ny);
        mesh.geometry = nextGeo;
        geometry.dispose();
        geometry = nextGeo;
      }
    };

    const drawFrame = (time: number, force = false) => {
      if (disposed || !renderer || !frame.visible) return;
      const p = frame.options;
      const targetFps = Math.max(1, p.maxFps || defaultFpsForDetail(p.detail));
      const minInterval = 1000 / targetFps;
      const isAnimated = p.speed !== 0 || p.grain || p.mouseInteraction;

      if (!force && lastDraw > 0 && isAnimated && time - lastDraw < minInterval - 1) {
        raf = requestFrame(tick);
        return;
      }

      elapsed += Math.max(0, time - lastFrame);
      lastFrame = time;
      lastDraw = time;

      const w = Math.max(1, frame.width);
      const h = Math.max(1, frame.height);
      if (w !== currentWidth || h !== currentHeight) {
        currentWidth = w;
        currentHeight = h;
        camera.aspect = w / h;
        camera.updateProjectionMatrix();
        renderer.setSize(w, h, false);
      }

      uniforms.iTime.value = elapsed * 0.001;
      pointer[0] += 0.08 * (frame.pointer[0] - pointer[0]);
      pointer[1] += 0.08 * (frame.pointer[1] - pointer[1]);
      uniforms.uMouse.value.set(pointer[0], pointer[1]);
      if (p.mouseInteraction) {
        updateCameraPose(p, pointer);
      }

      renderer.render(scene, camera);

      if (isAnimated) {
        raf = requestFrame(tick);
      }
    };

    const tick = (time: number) => {
      raf = 0;
      drawFrame(time, false);
    };

    const start = (forceRedraw = false) => {
      if (disposed || !frame.visible) return;
      if (forceRedraw && raf) {
        cancelFrame(raf);
        raf = 0;
      }
      if (raf) return;
      lastFrame = performance.now();
      if (forceRedraw) lastDraw = 0;
      raf = requestFrame((t) => {
        raf = 0;
        drawFrame(t, forceRedraw);
      });
    };

    applyUniforms(initial);
    start(true);

    return {
      update(next: WaveFrame) {
        if (disposed) return;
        frame = next;
        applyUniforms(next);
        if (!frame.visible) {
          if (raf) {
            cancelFrame(raf);
            raf = 0;
          }
          return;
        }
        start(true);
      },
      dispose,
    };
  } catch (error) {
    dispose();
    throw error;
  }
}
