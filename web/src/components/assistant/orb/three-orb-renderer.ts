import {
  Color,
  Mesh,
  PerspectiveCamera,
  Scene,
  ShaderMaterial,
  SphereGeometry,
  WebGLRenderer,
} from "three";
import type { OrbParams } from "./vendor/ler-sent001-orb/presets";

export type ThreeOrbRendererOptions = {
  canvas: HTMLCanvasElement;
  getParams: () => OrbParams;
  isPaused?: () => boolean;
  onError: (error: Error) => void;
  onReady: () => void;
};

const TARGET_FPS = 30;
const MIN_FRAME_INTERVAL_MS = 1000 / TARGET_FPS;

const VERTEX_SHADER = /* glsl */ `
uniform float uTime;
uniform float uSpeed;
uniform float uDeform;

varying vec3 vNormalView;
varying vec3 vViewPos;
varying vec3 vLocalPos;

void main() {
  float t = uTime * max(uSpeed, 0.25);
  float wobble =
    sin(position.x * 3.1 + t * 1.1) *
    cos(position.y * 2.7 - t * 0.9) *
    0.045 * (0.4 + uDeform * 4.0);
  wobble += sin(position.z * 3.8 + t * 1.35) * 0.025 * (0.4 + uDeform * 3.0);

  vec3 displaced = position + normal * wobble;
  vLocalPos = displaced;

  vec4 mvPos = modelViewMatrix * vec4(displaced, 1.0);
  vViewPos = -mvPos.xyz;
  vNormalView = normalize(normalMatrix * normal);

  gl_Position = projectionMatrix * mvPos;
}
`;

const FRAGMENT_SHADER = /* glsl */ `
precision highp float;

uniform float uTime;
uniform float uSpeed;
uniform vec3 uColorA;
uniform vec3 uColorB;
uniform vec3 uColorC;
uniform vec3 uColorD;
uniform vec3 uRimColor;
uniform vec3 uGlowColor;

varying vec3 vNormalView;
varying vec3 vViewPos;
varying vec3 vLocalPos;

void main() {
  float t = uTime * max(uSpeed, 0.25);
  vec3 N = normalize(vNormalView);
  vec3 V = normalize(vViewPos);
  float ndotv = max(dot(N, V), 0.0);
  float fresnel = pow(1.0 - ndotv, 2.4);

  // Flowing iridescent gradient across the sphere surface
  float wave1 = sin(vLocalPos.x * 2.6 + vLocalPos.y * 1.8 + t * 1.05) * 0.5 + 0.5;
  float wave2 = cos(vLocalPos.y * 2.8 - vLocalPos.z * 2.1 - t * 0.85) * 0.5 + 0.5;
  float blend = clamp(wave1 * 0.62 + wave2 * 0.38, 0.0, 1.0);

  vec3 core = mix(uColorA, uColorB, smoothstep(0.05, 0.48, blend));
  core = mix(core, uColorC, smoothstep(0.38, 0.76, blend));
  core = mix(core, uColorD, smoothstep(0.68, 1.0, blend));

  // Crisp soft studio highlight
  vec3 L = normalize(vec3(-0.45, 0.65, 0.85));
  vec3 H = normalize(L + V);
  float spec = pow(max(dot(N, H), 0.0), 28.0) * 0.68;

  vec3 color = core * (0.72 + 0.28 * ndotv);
  color += mix(uRimColor, uGlowColor, wave2) * fresnel * 0.95;
  color += vec3(spec);

  gl_FragColor = vec4(clamp(color, 0.0, 1.0), 1.0);
}
`;

function setRawSrgb(target: Color, hex: string): void {
  const m = /^#?([a-f\d]{2})([a-f\d]{2})([a-f\d]{2})$/i.exec(hex.trim());
  const r = m ? parseInt(m[1], 16) / 255 : 1;
  const g = m ? parseInt(m[2], 16) / 255 : 1;
  const b = m ? parseInt(m[3], 16) / 255 : 1;
  target.setRGB(r, g, b);
}

export function createThreeOrbRenderer({
  canvas,
  getParams,
  isPaused = () => false,
  onError,
  onReady,
}: ThreeOrbRendererOptions): () => void {
  let disposed = false;
  let failed = false;
  let readyNotified = false;
  let raf = 0;
  let lastDraw = 0;
  let currentWidth = 0;
  let currentHeight = 0;
  let renderer: WebGLRenderer | undefined;
  let geometry: SphereGeometry | undefined;
  let material: ShaderMaterial | undefined;
  let gl: WebGL2RenderingContext | WebGLRenderingContext | null = null;

  const fail = (error: Error) => {
    if (disposed || failed) return;
    failed = true;
    cancelAnimationFrame(raf);
    onError(error);
  };

  try {
    gl = canvas.getContext("webgl2", {
      alpha: true,
      antialias: true,
      depth: false,
      stencil: false,
      premultipliedAlpha: true,
      preserveDrawingBuffer: false,
      powerPreference: "low-power",
    });
    if (!gl) throw new Error("WebGL2 context unavailable for AssistantOrb");

    renderer = new WebGLRenderer({
      canvas,
      context: gl,
      alpha: true,
      antialias: true,
      depth: false,
      stencil: false,
      powerPreference: "low-power",
    });
    renderer.setClearColor(0x000000, 0);

    const scene = new Scene();
    const camera = new PerspectiveCamera(38, 1, 0.1, 10);
    camera.position.set(0, 0, 3.1);

    const initial = getParams();
    geometry = new SphereGeometry(0.86, 32, 32);
    const uniforms = {
      uTime: { value: 0 },
      uSpeed: { value: initial.speed },
      uDeform: { value: initial.contourDeform },
      uColorA: { value: new Color() },
      uColorB: { value: new Color() },
      uColorC: { value: new Color() },
      uColorD: { value: new Color() },
      uRimColor: { value: new Color() },
      uGlowColor: { value: new Color() },
    };
    setRawSrgb(uniforms.uColorA.value, initial.colorA);
    setRawSrgb(uniforms.uColorB.value, initial.colorB);
    setRawSrgb(uniforms.uColorC.value, initial.colorC);
    setRawSrgb(uniforms.uColorD.value, initial.colorD);
    setRawSrgb(uniforms.uRimColor.value, initial.shellEdge);
    setRawSrgb(uniforms.uGlowColor.value, initial.glowColor);

    material = new ShaderMaterial({
      vertexShader: VERTEX_SHADER,
      fragmentShader: FRAGMENT_SHADER,
      uniforms,
      transparent: true,
      depthWrite: false,
      depthTest: false,
    });

    const sphere = new Mesh(geometry, material);
    scene.add(sphere);

    const startedAt = performance.now();

    const resize = () => {
      if (!renderer) return;
      const dpr = Math.min(window.devicePixelRatio || 1, 1.25);
      const cssW = Math.max(1, canvas.clientWidth || 72);
      const cssH = Math.max(1, canvas.clientHeight || 72);
      const w = Math.floor(cssW * dpr);
      const h = Math.floor(cssH * dpr);
      if (w !== currentWidth || h !== currentHeight) {
        currentWidth = w;
        currentHeight = h;
        renderer.setPixelRatio(1);
        renderer.setSize(w, h, false);
        camera.aspect = w / h;
        camera.updateProjectionMatrix();
      }
    };

    const draw = (now: number) => {
      if (disposed || failed || !renderer) return;
      raf = requestAnimationFrame(draw);
      if (isPaused()) return;
      if (lastDraw > 0 && now - lastDraw < MIN_FRAME_INTERVAL_MS - 1) return;
      lastDraw = now;

      try {
        resize();
        const params = getParams();
        uniforms.uTime.value = (now - startedAt) / 1000;
        uniforms.uSpeed.value = params.speed;
        uniforms.uDeform.value = params.contourDeform;
        setRawSrgb(uniforms.uColorA.value, params.colorA);
        setRawSrgb(uniforms.uColorB.value, params.colorB);
        setRawSrgb(uniforms.uColorC.value, params.colorC);
        setRawSrgb(uniforms.uColorD.value, params.colorD);
        setRawSrgb(uniforms.uRimColor.value, params.shellEdge);
        setRawSrgb(uniforms.uGlowColor.value, params.glowColor);

        renderer.render(scene, camera);
        if (!readyNotified) {
          readyNotified = true;
          onReady();
        }
      } catch (error) {
        fail(error instanceof Error ? error : new Error(String(error)));
      }
    };

    raf = requestAnimationFrame(draw);
  } catch (error) {
    fail(error instanceof Error ? error : new Error(String(error)));
  }

  return () => {
    disposed = true;
    cancelAnimationFrame(raf);
    geometry?.dispose();
    material?.dispose();
    renderer?.dispose();
    geometry = undefined;
    material = undefined;
    renderer = undefined;
    gl?.getExtension("WEBGL_lose_context")?.loseContext();
  };
}
