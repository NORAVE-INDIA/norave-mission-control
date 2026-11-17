// Glow Rocker by Louis Studios (21st.dev), adapted for NORAVE: split into files,
// colours from the theme tokens, labels in the brand type.

/** Camera presets the rocker can be seen from. */
export type GlowRockerView = "iso" | "close" | "top";

/* ------------------------------------------------------------------ */
/* Measured from the reference film (277 frames at 25 fps).            */
/* World unit is the pill radius. +y is the OFF end, +z is up.         */
/* ------------------------------------------------------------------ */

export const HALF = 1.53; // half length of the straight part of the pill
export const LEN = 2.53; // hinge to tip
export const TILT = 0.276; // how far a half swings up about the hinge, in radians
export const PLATE = 0.032; // thickness of the grey top plate
export const DOT_X = 1.374; // dotted line, to the right of the pill
export const DOT_Y0 = -1.9425;
export const DOT_Y1 = 1.9788;
export const DOT_R = 0.042;
export const SIDE_X = 1.374; // the side labels sit on the dotted line
export const OFF_Y = 1.3; // plate marks sit in the middle of each half, not at the tips
export const ON_Y = -1.3;
export const TOP_Y = 2.33; // label centres beside the dotted line
export const BOT_Y = -2.45;
export const CAP_PLATE = 0.32; // cap height of the plate marks
export const CAP_SIDE = 0.26; // cap height of the side labels

/* The rock is an exponential ease in that snaps home at the cut. */
export const ON_FRAMES = 26;
const ON_A = 0.01466;
const ON_K = 0.157 * ON_FRAMES;
export const OFF_FRAMES = 30;
const OFF_A = 0.00264;
const OFF_K = 0.19 * OFF_FRAMES;
/* Frames before the flip at which each dot switches (19 dots in the film). */
const DOTS_ON = [18, 15, 12, 10, 9, 8, 6, 5, 4, 4, 3, 2, 2, 1, 1, 1, 0, 0, 0];
const DOTS_OFF = [14, 12, 11, 9, 8, 7, 6, 5, 4, 4, 3, 2, 2, 1, 1, 0, 0, 0, 0];

/* The film's edit: [first frame, length, dark scene, view, local frame it starts on]. */
export const FPS = 25;
export const CUTS: [number, number, number, GlowRockerView, number][] = [
  [0, 25, 0, "iso", 1],
  [25, 30, 1, "iso", 0],
  [55, 26, 0, "iso", 0],
  [81, 30, 1, "iso", 0],
  [111, 25, 0, "close", 1],
  [136, 30, 1, "close", 0],
  [166, 25, 0, "top", 1],
  [191, 30, 1, "top", 0],
  [221, 26, 0, "top", 0],
  [247, 30, 1, "top", 0],
];
export const LOOP_FRAMES = 277;

export interface Cam {
  /** azimuth in degrees: screen right is (cos az, sin az) on the ground */
  az: number;
  /** elevation above the ground in degrees */
  el: number;
  /** camera distance in pill radii (sets how strong the perspective is) */
  dist: number;
  /** reference pixels per pill radius at the target (the film is 720 wide) */
  zoom: number;
  /** ground point that sits in the centre of the frame */
  tx: number;
  ty: number;
  /** how much of the 1280 tall film frame has to stay visible */
  need: number;
  /** camera roll in degrees */
  roll: number;
  /** exposure of the light scene */
  gain: number;
  /** exposure of the dark scene's surfaces (the lamp is not affected) */
  dim: number;
}

export const VIEWS: Record<GlowRockerView, Cam> = {
  iso: { az: 48.4, el: 31, dist: 30, zoom: 120, tx: -0.01, ty: 0.33, need: 760, roll: 0.4, gain: 1, dim: 1 },
  close: { az: 102.3, el: 38.6, dist: 30, zoom: 297, tx: 0.42, ty: 1.66, need: 760, roll: -9.6, gain: 1.2, dim: 0.2 },
  top: { az: 0, el: 89.9, dist: 40, zoom: 170, tx: 0.245, ty: 0.043, need: 1010, roll: 0, gain: 1, dim: 0.48 },
};

export const clamp01 = (x: number) => (x < 0 ? 0 : x > 1 ? 1 : x);
export const mix = (a: number, b: number, t: number) => a + (b - a) * t;
export const ease = (t: number) => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2);

export const rockOn = (u: number) => (u >= 1 ? 1 : ON_A * (Math.exp(ON_K * u) - 1));
export const rockOff = (u: number) => (u >= 1 ? 1 : OFF_A * (Math.exp(OFF_K * u) - 1));
export const unrockOn = (p: number) => clamp01(Math.log(Math.max(p, 0) / ON_A + 1) / ON_K);
export const unrockOff = (p: number) => clamp01(Math.log(Math.max(p, 0) / OFF_A + 1) / OFF_K);

/** How many of `n` dots have switched when `rem` frames are left before the flip. */
function switched(table: number[], rem: number, n: number) {
  let c = 0;
  for (let i = 0; i < n; i++) {
    const f = n > 1 ? (i * (table.length - 1)) / (n - 1) : 0;
    const a = Math.floor(f);
    const b = Math.min(table.length - 1, a + 1);
    if (mix(table[a], table[b], f - a) >= rem - 1e-3) c++;
  }
  return c;
}
export const litOn = (u: number, n: number) => (u >= 1 ? n : switched(DOTS_ON, ON_FRAMES * (1 - u), n));
export const litOff = (u: number, n: number) => (u >= 1 ? 0 : n - switched(DOTS_OFF, OFF_FRAMES * (1 - u), n));

export function mixCam(a: Cam, b: Cam, t: number): Cam {
  return {
    az: mix(a.az, b.az, t),
    el: mix(a.el, b.el, t),
    dist: mix(a.dist, b.dist, t),
    zoom: Math.exp(mix(Math.log(a.zoom), Math.log(b.zoom), t)),
    tx: mix(a.tx, b.tx, t),
    ty: mix(a.ty, b.ty, t),
    need: mix(a.need, b.need, t),
    roll: mix(a.roll, b.roll, t),
    gain: mix(a.gain, b.gain, t),
    dim: mix(a.dim, b.dim, t),
  };
}

export type RGB = [number, number, number];

const parsed = new Map<string, RGB>();

/** Hex (#rgb, #rrggbb) and rgb()/rgba() read directly: the theme tokens are written this way. */
function parseQuick(c: string): RGB | null {
  const s = c.trim().toLowerCase();
  const hex = /^#([0-9a-f]{3}|[0-9a-f]{6})$/.exec(s);
  if (hex) {
    const h = hex[1].length === 3 ? [...hex[1]].map((d) => d + d).join("") : hex[1];
    return [parseInt(h.slice(0, 2), 16) / 255, parseInt(h.slice(2, 4), 16) / 255, parseInt(h.slice(4, 6), 16) / 255];
  }
  const rgb = /^rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)/.exec(s);
  if (rgb) return [Number(rgb[1]) / 255, Number(rgb[2]) / 255, Number(rgb[3]) / 255];
  return null;
}

/**
 * Any CSS colour to 0..1 rgb. Hex and rgb() are read directly and every result
 * is remembered: reading a pixel back from a canvas stalls the page for tens of
 * milliseconds, so the canvas is only the last resort for other syntaxes.
 */
export function parseColor(c: string, fallback: RGB): RGB {
  if (!c) return fallback;
  const known = parsed.get(c);
  if (known) return known;
  const quick = parseQuick(c);
  if (quick) {
    parsed.set(c, quick);
    return quick;
  }
  try {
    const cv = document.createElement("canvas");
    cv.width = cv.height = 1;
    const x = cv.getContext("2d", { willReadFrequently: true });
    if (!x) return fallback;
    x.fillStyle = "#000000";
    x.fillStyle = c;
    x.fillRect(0, 0, 1, 1);
    const d = x.getImageData(0, 0, 1, 1).data;
    const out: RGB = [d[0] / 255, d[1] / 255, d[2] / 255];
    parsed.set(c, out);
    return out;
  } catch {
    return fallback;
  }
}

/* ------------------------------------------------------------------ */
/* Label atlas: four rows, regular weight in red, heavy weight in green */
/* ------------------------------------------------------------------ */

const ATLAS = 1024; // the plate icons come out about 220 px tall, more than they ever cover on screen
const ROW = ATLAS / 4;
export const CAP_FRAC = 0.45; // cap height as a share of the row

type SpacedContext = CanvasRenderingContext2D & { letterSpacing?: string };

/** A mark drawn on a half of the plate instead of a word. */
export type RockerIcon = "sun" | "moon";

/** Lucide's sun and moon (24 unit grid), the same icons as the theme button. */
const ICON_PATHS: Record<RockerIcon, { circles: [number, number, number][]; paths: string[] }> = {
  sun: {
    circles: [[12, 12, 4]],
    paths: ["M12 2v2", "M12 20v2", "m4.93 4.93 1.41 1.41", "m17.66 17.66 1.41 1.41", "M2 12h2", "M20 12h2", "m6.34 17.66-1.41 1.41", "m19.07 4.93-1.41 1.41"],
  },
  moon: { circles: [], paths: ["M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"] },
};

/** How much taller than the cap height of a word an icon is drawn. */
export const ICON_SCALE = 1.9;

/** Strokes an icon `size` px tall centred on (cx, cy); heavy is the lit weight. */
export function drawIcon(x: CanvasRenderingContext2D, icon: RockerIcon, cx: number, cy: number, size: number, heavy: boolean, color: string) {
  const k = size / 24;
  x.save();
  x.translate(cx - 12 * k, cy - 12 * k);
  x.scale(k, k);
  x.lineWidth = heavy ? 2.1 : 1.5;
  x.lineCap = "round";
  x.lineJoin = "round";
  x.strokeStyle = color;
  const def = ICON_PATHS[icon];
  for (const [ccx, ccy, r] of def.circles) {
    x.beginPath();
    x.arc(ccx, ccy, r, 0, Math.PI * 2);
    x.stroke();
  }
  for (const d of def.paths) x.stroke(new Path2D(d));
  x.restore();
}

/** `icons[r]`, when set, is drawn in row r instead of the word. */
export function drawAtlas(labels: string[], icons: (RockerIcon | null)[], font: string, tracking: string): HTMLCanvasElement {
  const cv = document.createElement("canvas");
  cv.width = cv.height = ATLAS;
  const x = cv.getContext("2d") as SpacedContext | null;
  if (!x) return cv;
  x.fillStyle = "#000000";
  x.fillRect(0, 0, ATLAS, ATLAS);
  x.globalCompositeOperation = "lighter";
  x.textAlign = "center";
  x.textBaseline = "alphabetic";
  if ("letterSpacing" in x) x.letterSpacing = tracking;
  const cap = ROW * CAP_FRAC;
  for (let r = 0; r < 4; r++) {
    const icon = icons[r];
    if (icon) {
      for (let w = 0; w < 2; w++) drawIcon(x, icon, ATLAS / 2, r * ROW + ROW / 2, cap * ICON_SCALE, w === 1, w ? "#00ff00" : "#ff0000");
      continue;
    }
    const text = labels[r];
    if (!text) continue;
    for (let w = 0; w < 2; w++) {
      const weight = w ? 600 : 400;
      x.font = `${weight} 100px ${font}`;
      const m = x.measureText("H");
      const capPx = m.actualBoundingBoxAscent || 71;
      const size = (100 * cap) / capPx;
      x.font = `${weight} ${size.toFixed(2)}px ${font}`;
      x.fillStyle = w ? "#00ff00" : "#ff0000";
      // the plate labels must stay inside the pill, the side labels inside their row
      const maxW = r < 2 ? ATLAS * 0.6 : ATLAS * 0.92;
      x.fillText(text, ATLAS / 2, r * ROW + ROW / 2 + cap / 2, maxW);
    }
  }
  return cv;
}
