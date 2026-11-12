import { paint2d } from "./paint-2d";
import {
  type Cam,
  clamp01,
  CUTS,
  drawAtlas,
  ease,
  FPS,
  type GlowRockerView,
  litOff,
  litOn,
  LOOP_FRAMES,
  mix,
  mixCam,
  OFF_FRAMES,
  ON_FRAMES,
  parseColor,
  type RGB,
  type RockerIcon,
  rockOff,
  rockOn,
  unrockOff,
  unrockOn,
  VIEWS,
} from "./scene";
import { FRAG, UNIFORMS, VERT } from "./shader";

/** Everything the running scene reads from the latest props. */
export interface Live {
  view: GlowRockerView;
  autoplay: boolean;
  glowColor: string;
  lightColor: string;
  darkColor: string;
  labelColor: string;
  labels: string[];
  /** icons drawn instead of the words, per label row */
  icons: (RockerIcon | null)[];
  font: string;
  tracking: string;
  dots: number;
  duration: number;
  orbit: number;
}

export interface Engine {
  /** rock towards a state */
  aim(on: boolean): void;
  /** the state the scene shows right now */
  shown(): boolean;
  /** leave autoplay and keep going from the frame on screen */
  takeOver(): void;
  /** props changed */
  refresh(textChanged: boolean): void;
  orbitTo(x: number, y: number): void;
  /** stop the loop and free the GPU resources */
  dispose(): void;
}

interface EngineInput {
  root: HTMLElement;
  canvas: HTMLCanvasElement;
  mode: "gl" | "2d";
  live: { current: Live };
  initialOn: boolean;
  /** WebGL failed to compile: the component remounts the canvas for the 2D fallback. */
  onNeed2d: () => void;
  /** the GPU context came back after being lost */
  onRestored: () => void;
  /** the first frame is on the canvas */
  onReady?: () => void;
}

const CAM_MS = 900;
/**
 * The scene is drawn at twice the screen's pixel density and shrunk by the
 * browser, so every edge is smoothed from four samples (the shader has no
 * antialiasing of its own). Capped so a zoomed in 4K screen stays light.
 */
const SUPERSAMPLE = 2;
const MAX_SCALE = 6;

/** Starts the scene on the canvas. Returns null when nothing can be drawn there. */
export function createEngine({ root, canvas, mode, live, initialOn, onNeed2d, onRestored, onReady }: EngineInput): Engine | null {
  const reduce = typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;

  /* ---------- renderer ---------- */
  let gl: WebGLRenderingContext | null = null;
  let ctx: CanvasRenderingContext2D | null = null;
  let prog: WebGLProgram | null = null;
  let tex: WebGLTexture | null = null;
  let buf: WebGLBuffer | null = null;
  const U: Record<string, WebGLUniformLocation | null> = {};
  // the shader is compiled in the background where the browser can (KHR_parallel_shader_compile),
  // so starting the scene never freezes an animation running at the same time
  let parallel: { COMPLETION_STATUS_KHR: number } | null = null;
  let glReady = false;

  if (mode === "gl") {
    try {
      gl = canvas.getContext("webgl", { antialias: false, alpha: false, powerPreference: "low-power" });
    } catch {
      gl = null;
    }
    if (gl) {
      const g = gl;
      parallel = g.getExtension("KHR_parallel_shader_compile");
      const make = (type: number, src: string) => {
        const s = g.createShader(type);
        if (!s) return null;
        g.shaderSource(s, src);
        g.compileShader(s);
        return s;
      };
      const vs = make(g.VERTEX_SHADER, VERT);
      const fs = make(g.FRAGMENT_SHADER, FRAG);
      prog = g.createProgram();
      if (!vs || !fs || !prog) {
        onNeed2d();
        return null;
      }
      g.attachShader(prog, vs);
      g.attachShader(prog, fs);
      g.linkProgram(prog);
    }
  }

  /** True once the shader is linked and the buffers are set; false while the GPU is still compiling. */
  const finishGl = (): boolean | "failed" => {
    if (!gl || !prog) return false;
    if (glReady) return true;
    if (parallel && !gl.getProgramParameter(prog, parallel.COMPLETION_STATUS_KHR)) return false;
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) return "failed";
    gl.useProgram(prog);
    buf = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    const loc = gl.getAttribLocation(prog, "aPos");
    gl.enableVertexAttribArray(loc);
    gl.vertexAttribPointer(loc, 2, gl.FLOAT, false, 0, 0);
    for (const n of UNIFORMS) U[n] = gl.getUniformLocation(prog, n);
    tex = gl.createTexture();
    glReady = true;
    readText();
    return true;
  };
  if (!gl) {
    try {
      ctx = canvas.getContext("2d");
    } catch {
      ctx = null;
    }
  }
  if (!gl && !ctx) return null;

  /* ---------- colours and text ---------- */
  let cGlow: RGB = [1, 1, 1];
  let cLight: RGB = [0.8, 0.8, 0.8];
  let cDark: RGB = [0.08, 0.08, 0.08];
  let cInk: RGB = [1, 1, 1];
  const readColors = () => {
    const p = live.current;
    cGlow = parseColor(p.glowColor, [1, 1, 1]);
    cLight = parseColor(p.lightColor, [0.8, 0.8, 0.8]);
    cDark = parseColor(p.darkColor, [0.08, 0.08, 0.08]);
    cInk = parseColor(p.labelColor, [1, 1, 1]);
  };
  const readText = () => {
    const p = live.current;
    if (gl && tex) {
      const atlas = drawAtlas(p.labels, p.icons, p.font, p.tracking);
      gl.bindTexture(gl.TEXTURE_2D, tex);
      gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, true);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, atlas);
      gl.generateMipmap(gl.TEXTURE_2D);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
    }
  };
  readColors();
  if (!gl) readText();

  /* ---------- state ---------- */
  let W = 1;
  let H = 1;
  let dpr = 1;
  let raf = 0;
  let alive = true;
  let seen = true;
  let clock = 0; // runs only while the scene is on screen
  let last = -1;
  let auto = live.current.autoplay && !reduce;
  let autoT0 = 0;

  let pose = initialOn ? 1 : 0;
  let dark = initialOn ? 1 : 0;
  let bloom = dark;
  let lit = initialOn ? live.current.dots : 0;
  // a rock in progress: `to` is where it lands, `u0` where on the curve it started
  let rock: { to: boolean; t0: number; u0: number; dur: number } | null = null;
  // the snap home after the flip, or a quiet return when a rock is called off
  let settle: { to: boolean; t0: number; from: number; lit0: number; flip: boolean } | null = null;

  let cam: Cam = { ...VIEWS[live.current.view] };
  let camFrom: Cam = cam;
  let camTo: GlowRockerView = live.current.view;
  let camT0 = -1e9;
  let ox = 0;
  let oy = 0;
  let oxT = 0;
  let oyT = 0;

  const shown = () => dark >= 0.5;

  const aim = (to: boolean) => {
    const dur = live.current.duration;
    if (reduce) {
      rock = null;
      settle = null;
      pose = to ? 1 : 0;
      dark = bloom = to ? 1 : 0;
      lit = to ? live.current.dots : 0;
      kick();
      return;
    }
    if (shown() === to && !(rock && rock.to === to)) {
      // the scene already shows this state: let the plate fall back
      if (rock || Math.abs(pose - (to ? 1 : 0)) > 1e-3) {
        rock = null;
        settle = { to, t0: clock, from: pose, lit0: lit, flip: false };
      }
    } else if (!rock || rock.to !== to) {
      settle = null;
      const u0 = to ? unrockOn(pose) : unrockOff(1 - pose);
      rock = { to, t0: clock, u0: Math.min(u0, 0.92), dur };
    }
    kick();
  };

  /** the film, as a pure function of time */
  const film = (ms: number) => {
    const f = ((ms / 1000) * FPS) % LOOP_FRAMES;
    let cut = CUTS[0];
    for (const c of CUTS) if (f >= c[0]) cut = c;
    const j = f - cut[0] + cut[4];
    const n = live.current.dots;
    if (cut[2]) {
      const u = Math.min(j / OFF_FRAMES, 0.9999);
      return { pose: 1 - rockOff(u), dark: 1, lit: litOff(u, n), view: cut[3] };
    }
    const u = Math.min(j / ON_FRAMES, 0.9999);
    return { pose: rockOn(u), dark: 0, lit: litOn(u, n), view: cut[3] };
  };

  const stepRock = () => {
    if (!rock) return false;
    const p = live.current;
    const u = rock.u0 + (clock - rock.t0) / rock.dur;
    if (u >= 1) {
      settle = { to: rock.to, t0: rock.t0 + (1 - rock.u0) * rock.dur, from: rock.to ? rockOn(0.9999) : 1 - rockOff(0.9999), lit0: lit, flip: true };
      rock = null;
    } else {
      pose = rock.to ? rockOn(u) : 1 - rockOff(u);
      lit = rock.to ? litOn(u, p.dots) : litOff(u, p.dots);
    }
    return true;
  };

  const stepSettle = () => {
    if (!settle) return false;
    const p = live.current;
    const e = clock - settle.t0;
    const home = settle.to ? 1 : 0;
    const sign = settle.to ? 1 : -1;
    if (settle.flip) {
      // snap, a small overshoot, then rest; the scene and the glow come up behind it
      pose = home + (settle.from - home) * Math.exp(-e / 24) + sign * 0.03 * Math.exp(-e / 95) * Math.sin(e / 34);
      const k = clamp01(e / 130);
      const fade = k * k * (3 - 2 * k);
      dark = settle.to ? fade : 1 - fade;
      bloom = settle.to ? fade * (1 + 0.45 * Math.exp(-e / 190) * Math.sin(Math.min(e / 120, 1) * Math.PI)) : 1 - fade;
      lit = settle.to ? p.dots : 0;
      if (e > 620) {
        pose = home;
        dark = bloom = home;
        settle = null;
      }
    } else {
      const k = 1 - Math.exp(-e / 70);
      pose = mix(settle.from, home, k);
      lit = Math.round(mix(settle.lit0, settle.to ? p.dots : 0, k));
      if (e > 420) {
        pose = home;
        lit = settle.to ? p.dots : 0;
        settle = null;
      }
    }
    return true;
  };

  /** advance everything to `clock`; returns true while something is still moving */
  const step = (dt: number) => {
    const p = live.current;
    let moving = false;
    if (auto) {
      const s = film(clock - autoT0);
      pose = s.pose;
      dark = bloom = s.dark;
      lit = s.lit;
      cam = { ...VIEWS[s.view] };
      camTo = s.view;
      camT0 = -1e9;
      moving = true;
    } else {
      if (stepRock()) moving = true;
      if (stepSettle()) moving = true;
      if (!rock && !settle) lit = shown() ? p.dots : 0;
      // camera glide between presets
      if (p.view !== camTo) {
        camFrom = cam;
        camTo = p.view;
        camT0 = reduce ? -1e9 : clock;
      }
      const ck = clamp01((clock - camT0) / CAM_MS);
      cam = ck >= 1 ? { ...VIEWS[camTo] } : mixCam(camFrom, VIEWS[camTo], ease(ck));
      if (ck < 1) moving = true;
    }
    // pointer orbit, eased
    const a = reduce ? 1 : 1 - Math.exp(-dt / 140);
    ox += (oxT - ox) * a;
    oy += (oyT - oy) * a;
    if (Math.abs(oxT - ox) + Math.abs(oyT - oy) > 0.002) moving = true;
    else {
      ox = oxT;
      oy = oyT;
    }
    return moving;
  };

  const draw = () => {
    const p = live.current;
    const scale = Math.min(W / 720, H / cam.need);
    const c: Cam = { ...cam, az: cam.az + ox * p.orbit, el: cam.el - oy * p.orbit * 0.7 };
    if (gl && prog && glReady) {
      gl.viewport(0, 0, canvas.width, canvas.height);
      gl.uniform2f(U.uRes, canvas.width, canvas.height);
      gl.uniform1f(U.uScale, scale * dpr);
      gl.uniform4f(U.uCam, c.az, c.el, c.dist, c.zoom);
      gl.uniform4f(U.uTgt, c.tx, c.ty, c.roll, c.gain);
      gl.uniform1f(U.uDim, c.dim);
      gl.uniform1f(U.uPose, pose);
      gl.uniform1f(U.uDark, dark);
      gl.uniform1f(U.uBloom, bloom);
      gl.uniform1f(U.uLit, lit);
      gl.uniform1f(U.uDots, p.dots);
      gl.uniform3f(U.uGlow, cGlow[0], cGlow[1], cGlow[2]);
      gl.uniform3f(U.uLight, cLight[0], cLight[1], cLight[2]);
      gl.uniform3f(U.uShade, cDark[0], cDark[1], cDark[2]);
      gl.uniform3f(U.uInk, cInk[0], cInk[1], cInk[2]);
      gl.activeTexture(gl.TEXTURE0);
      gl.bindTexture(gl.TEXTURE_2D, tex);
      gl.uniform1i(U.uText, 0);
      gl.drawArrays(gl.TRIANGLES, 0, 3);
    } else if (ctx) {
      paint2d(ctx, {
        w: canvas.width,
        h: canvas.height,
        scale: scale * dpr,
        cam: c,
        pose,
        dark,
        bloom,
        lit,
        dots: p.dots,
        labels: p.labels,
        icons: p.icons,
        font: p.font,
        glow: cGlow,
        light: cLight,
        shade: cDark,
        ink: cInk,
      });
    }
  };

  let shownFirst = false;
  const tick = (now: number) => {
    raf = 0;
    if (!alive) return;
    if (gl) {
      const state = finishGl();
      if (state === "failed") {
        // the context is taken, so a fresh canvas has to carry the 2D fallback
        onNeed2d();
        return;
      }
      if (!state) {
        raf = requestAnimationFrame(tick);
        return;
      }
    }
    const dt = last < 0 ? 0 : Math.min(now - last, 100000);
    last = now;
    clock += dt;
    const moving = step(dt);
    draw();
    if (!shownFirst) {
      shownFirst = true;
      onReady?.();
    }
    if (moving && seen && !document.hidden) raf = requestAnimationFrame(tick);
    else last = -1;
  };
  function kick() {
    if (!raf && alive && seen && !document.hidden) raf = requestAnimationFrame(tick);
  }

  const resize = () => {
    const r = root.getBoundingClientRect();
    W = Math.max(1, r.width);
    H = Math.max(1, r.height);
    dpr = Math.min(Math.max(window.devicePixelRatio || 1, 1) * SUPERSAMPLE, MAX_SCALE);
    const w = Math.round(W * dpr);
    const h = Math.round(H * dpr);
    if (canvas.width !== w || canvas.height !== h) {
      canvas.width = w;
      canvas.height = h;
    }
    kick();
  };

  const takeOver = () => {
    if (!auto) return;
    auto = false;
    const s = film(clock - autoT0);
    pose = s.pose;
    dark = bloom = s.dark;
    lit = s.lit;
    // hold the film's camera, then glide to the chosen view
    cam = { ...VIEWS[s.view] };
    camTo = s.view;
  };

  let autoWas = live.current.autoplay && !reduce;

  const ro = typeof ResizeObserver === "function" ? new ResizeObserver(resize) : null;
  ro?.observe(root);
  const io =
    typeof IntersectionObserver === "function"
      ? new IntersectionObserver((es) => {
          seen = es[es.length - 1].isIntersecting;
          if (seen) kick();
        })
      : null;
  io?.observe(root);
  const onVis = () => {
    if (!document.hidden) kick();
  };
  document.addEventListener("visibilitychange", onVis);
  window.addEventListener("resize", resize);
  const onLost = (e: Event) => e.preventDefault();
  canvas.addEventListener("webglcontextlost", onLost);
  canvas.addEventListener("webglcontextrestored", onRestored);
  const fonts = (document as Document & { fonts?: { ready: Promise<unknown> } }).fonts;
  fonts?.ready.then(() => {
    if (alive && (!gl || glReady)) {
      readText();
      kick();
    }
  });

  resize();

  return {
    aim,
    shown,
    takeOver,
    refresh(textChanged: boolean) {
      readColors();
      if (textChanged && (!gl || glReady)) readText();
      const wantAuto = live.current.autoplay && !reduce;
      if (wantAuto && !auto && !rock && !settle && wantAuto !== autoWas) {
        auto = true;
        autoT0 = clock;
      }
      if (!wantAuto && auto) takeOver();
      autoWas = wantAuto;
      kick();
    },
    orbitTo(x: number, y: number) {
      oxT = x;
      oyT = y;
      kick();
    },
    dispose() {
      alive = false;
      if (raf) cancelAnimationFrame(raf);
      ro?.disconnect();
      io?.disconnect();
      document.removeEventListener("visibilitychange", onVis);
      window.removeEventListener("resize", resize);
      canvas.removeEventListener("webglcontextlost", onLost);
      canvas.removeEventListener("webglcontextrestored", onRestored);
      if (gl) {
        if (tex) gl.deleteTexture(tex);
        if (buf) gl.deleteBuffer(buf);
        if (prog) gl.deleteProgram(prog);
      }
    },
  };
}

let warmed = false;

/**
 * Prepares the GPU for the scene ahead of time: builds the shader once on a
 * throwaway 1 px canvas, then lets it go. The browser keeps the compiled shader,
 * so the real switch opens without the first-time stall. Safe to call often.
 */
export function prewarmRocker(): void {
  if (warmed || typeof document === "undefined") return;
  warmed = true;
  try {
    const cv = document.createElement("canvas");
    cv.width = cv.height = 1;
    const gl = cv.getContext("webgl", { antialias: false, alpha: false, powerPreference: "low-power" });
    if (!gl) return;
    const parallel = gl.getExtension("KHR_parallel_shader_compile");
    const prog = gl.createProgram();
    const vs = gl.createShader(gl.VERTEX_SHADER);
    const fs = gl.createShader(gl.FRAGMENT_SHADER);
    if (!prog || !vs || !fs) return;
    gl.shaderSource(vs, VERT);
    gl.shaderSource(fs, FRAG);
    gl.compileShader(vs);
    gl.compileShader(fs);
    gl.attachShader(prog, vs);
    gl.attachShader(prog, fs);
    gl.linkProgram(prog);
    const release = () => {
      gl.deleteProgram(prog);
      gl.deleteShader(vs);
      gl.deleteShader(fs);
      gl.getExtension("WEBGL_lose_context")?.loseContext();
    };
    const wait = () => {
      if (parallel && !gl.getProgramParameter(prog, parallel.COMPLETION_STATUS_KHR)) {
        requestAnimationFrame(wait);
        return;
      }
      release();
    };
    wait();
  } catch {
    // warming is only a nicety; the switch still works without it
  }
}
