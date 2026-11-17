import { type Cam, CAP_PLATE, drawIcon, ICON_SCALE, type RockerIcon, CAP_SIDE, clamp01, DOT_R, DOT_X, DOT_Y0, DOT_Y1, HALF, LEN, mix, OFF_Y, ON_Y, SIDE_X, TILT, TOP_Y, BOT_Y, type RGB } from "./scene";

/* ------------------------------------------------------------------ */
/* Canvas 2D fallback, for browsers without WebGL                      */
/* ------------------------------------------------------------------ */

type V3 = RGB;

const SUN_2D: V3 = [-0.711, -0.556, 0.431]; // the same sun as the shader
const lin3 = (c: V3): V3 => [Math.pow(c[0], 2.2), Math.pow(c[1], 2.2), Math.pow(c[2], 2.2)];
const mix3 = (a: V3, b: V3, t: number): V3 => [mix(a[0], b[0], t), mix(a[1], b[1], t), mix(a[2], b[2], t)];
const mul3 = (a: V3, k: number): V3 => [a[0] * k, a[1] * k, a[2] * k];
const add3 = (a: V3, b: V3): V3 => [a[0] + b[0], a[1] + b[1], a[2] + b[2]];
const grey = (v: number): V3 => [v, v, v];
const step01 = (a: number, b: number, v: number) => {
  const t = clamp01((v - a) / (b - a));
  return t * t * (3 - 2 * t);
};
/** Linear rgb to a CSS colour. */
function css(c: V3, alpha = 1) {
  const g = (v: number) => Math.round(255 * Math.pow(clamp01(v), 1 / 2.2));
  return `rgba(${g(c[0])}, ${g(c[1])}, ${g(c[2])}, ${clamp01(alpha).toFixed(3)})`;
}

export interface Paint2dInput {
  w: number;
  h: number;
  scale: number;
  cam: Cam;
  pose: number;
  dark: number;
  bloom: number;
  lit: number;
  dots: number;
  labels: string[];
  icons: (RockerIcon | null)[];
  font: string;
  glow: V3;
  light: V3;
  shade: V3;
  ink: V3;
}

/**
 * The same scene without WebGL: the rocker is built from projected polygons
 * (leaning wall quads, two tilting plates), canvas blur stands in for the soft
 * shadow and the halo, and the labels are drawn as text in perspective.
 */
export function paint2d(x: CanvasRenderingContext2D, input: Paint2dInput) {
  const { w, h, scale, cam, pose, dark, bloom, lit, dots, labels, icons, font, glow, light, shade, ink } = input;
  const gGlow = lin3(glow);
  const gInk = lin3(ink);
  const gLight = mul3(lin3(light), mix(cam.gain, 1, dark));
  const gShade = mul3(lin3(shade), cam.dim);
  const px = cam.zoom * scale;
  const amb = 0.06;

  // camera: the picture plane passes through the target
  const rad = Math.PI / 180;
  const az = cam.az * rad;
  const el = cam.el * rad;
  const ro = cam.roll * rad;
  const fx = -Math.sin(az);
  const fy = Math.cos(az);
  const bk: V3 = [-fx * Math.cos(el), -fy * Math.cos(el), Math.sin(el)];
  const r0: V3 = [Math.cos(az), Math.sin(az), 0];
  const u0: V3 = [fx * Math.sin(el), fy * Math.sin(el), Math.cos(el)];
  const rr = [0, 1, 2].map((i) => r0[i] * Math.cos(ro) + u0[i] * Math.sin(ro)) as V3;
  const uu = [0, 1, 2].map((i) => u0[i] * Math.cos(ro) - r0[i] * Math.sin(ro)) as V3;
  const proj = (X: number, Y: number, Z: number): [number, number] => {
    const dx = X - cam.tx;
    const dy = Y - cam.ty;
    const k = (cam.dist / Math.max(cam.dist - (dx * bk[0] + dy * bk[1] + Z * bk[2]), 0.01)) * px;
    return [w / 2 + (dx * rr[0] + dy * rr[1] + Z * rr[2]) * k, h / 2 - (dx * uu[0] + dy * uu[1] + Z * uu[2]) * k];
  };
  const path = (pts: [number, number][], shift = 0) => {
    x.moveTo(pts[0][0] + shift, pts[0][1]);
    for (let i = 1; i < pts.length; i++) x.lineTo(pts[i][0] + shift, pts[i][1]);
    x.closePath();
  };

  // floor
  x.setTransform(1, 0, 0, 1, 0, 0);
  x.globalCompositeOperation = "source-over";
  x.globalAlpha = 1;
  x.shadowColor = "transparent";
  x.shadowBlur = 0;
  x.fillStyle = css(mix3(gLight, gShade, dark));
  x.fillRect(0, 0, w, h);

  // one half of the pill outline, from the hinge round the tip and back: [x, y]
  const N = 28;
  const out: [number, number][] = [[1, 0]];
  for (let i = 0; i <= N; i++) {
    const f = (Math.PI * i) / N;
    out.push([Math.cos(f), HALF + Math.sin(f)]);
  }
  out.push([-1, 0]);

  const halves = [1, -1].map((sg) => {
    const a = Math.min(Math.max(sg > 0 ? pose : 1 - pose, 0), 1.08) * TILT;
    const ca = Math.cos(a);
    const sa = Math.sin(a);
    const foot = out.map(([X, Y]) => proj(X, sg * Y, 0));
    const top = out.map(([X, Y]) => proj(X, sg * Y * ca, Y * sa));
    return { sg, a, ca, sa, foot, top, open: clamp01(a / TILT), ajar: clamp01(a / 0.02) };
  });

  // light scene: the lifted half throws a soft shadow away from the sun
  const far = Math.max(w, h) * 3;
  if (dark < 0.999) {
    x.beginPath();
    let any = false;
    for (const hf of halves) {
      if (hf.a < 0.004) continue;
      any = true;
      for (let s = 0; s <= 4; s++) {
        const t = s / 4;
        const pts = out.map(([X, Y]) => {
          const z = Y * hf.sa * t;
          return proj(X + 0.95 * z, hf.sg * Y * mix(1, hf.ca, t) + 0.5 * z, 0);
        });
        path(pts, -far);
      }
    }
    if (any) {
      x.shadowOffsetX = far;
      x.shadowBlur = 0.3 * px;
      x.shadowColor = css(mul3(gLight, 0.07), 0.8 * (1 - dark));
      x.fillStyle = "#000000";
      x.fill();
      x.shadowBlur = 0.8 * px;
      x.shadowColor = css(mul3(gLight, 0.07), 0.4 * (1 - dark));
      x.fill();
    }
  }

  // dark scene: the open half pours light on the floor
  const deepCol: V3 = [Math.pow(gGlow[0], 1.25), Math.pow(gGlow[1], 1.25), Math.pow(gGlow[2], 1.25)];
  if (dark * bloom > 0.004) {
    const hotCol = mix3(grey(0.8), gGlow, 0.5);
    for (const hf of halves) {
      if (hf.ajar <= 0) continue;
      const k = dark * bloom * Math.max(hf.open, 0.15 * hf.ajar);
      x.beginPath();
      path(hf.foot, -far);
      x.shadowOffsetX = far;
      x.fillStyle = "#000000";
      x.shadowBlur = (0.3 + 0.9 * hf.open) * px;
      x.shadowColor = css(deepCol, 0.85 * k);
      x.fill();
      x.shadowBlur = (0.15 + 0.3 * hf.open) * px;
      x.shadowColor = css(mix3(deepCol, gGlow, 0.5), 0.95 * k);
      x.fill();
      x.fill();
      x.shadowBlur = 0.08 * px;
      x.shadowColor = css(mix3(gGlow, hotCol, 0.6), 0.9 * k);
      x.fill();
    }
  }
  x.shadowOffsetX = 0;
  x.shadowBlur = 0;
  x.shadowColor = "transparent";

  // text laid on a plane through (cx, cy, cz) with the given up vector
  const write = (text: string, c: V3, up: V3, cap: number, heavy: boolean, col: string, maxW: number, icon: RockerIcon | null = null) => {
    if (!text && !icon) return;
    const p0 = proj(c[0], c[1], c[2]);
    const pu = proj(c[0] + 0.1, c[1], c[2]);
    const pv = proj(c[0] + up[0] * 0.1, c[1] + up[1] * 0.1, c[2] + up[2] * 0.1);
    x.font = `${heavy ? 600 : 400} 100px ${font}`;
    const capPx = x.measureText("H").actualBoundingBoxAscent || 71;
    const m = (cap / capPx) * 10;
    x.setTransform((pu[0] - p0[0]) * m, (pu[1] - p0[1]) * m, -(pv[0] - p0[0]) * m, -(pv[1] - p0[1]) * m, p0[0], p0[1]);
    x.textAlign = "center";
    x.textBaseline = "alphabetic";
    x.fillStyle = col;
    if (icon) drawIcon(x, icon, 0, 0, capPx * ICON_SCALE, heavy, col);
    else x.fillText(text, 0, capPx / 2, (maxW * capPx) / cap);
    x.setTransform(1, 0, 0, 1, 0, 0);
  };

  // dotted line and side labels on the floor
  const sp = (DOT_Y1 - DOT_Y0) / Math.max(dots - 1, 1);
  const pitLightCol = mul3(mix3(gLight, lin3(grey(0.6)), 0.5), 0.8);
  const pitDarkCol = add3(gShade, mul3(gGlow, 0.14));
  const offCol = mix3(pitLightCol, pitDarkCol, dark);
  const onCol = mul3(gInk, 0.87);
  for (let i = 0; i < dots; i++) {
    const cy = DOT_Y0 + i * sp;
    const p0 = proj(DOT_X, cy, 0);
    const pu = proj(DOT_X + 0.1, cy, 0);
    const pv = proj(DOT_X, cy + 0.1, 0);
    const on = i + 0.5 < lit;
    x.setTransform((pu[0] - p0[0]) * 10, (pu[1] - p0[1]) * 10, (pv[0] - p0[0]) * 10, (pv[1] - p0[1]) * 10, p0[0], p0[1]);
    x.beginPath();
    x.arc(0, 0, DOT_R, 0, Math.PI * 2);
    if (on) {
      x.shadowBlur = 0.12 * px;
      x.shadowColor = css(gInk, 0.55 - 0.25 * dark);
    }
    x.fillStyle = css(on ? onCol : offCol);
    x.fill();
    x.shadowBlur = 0;
    x.shadowColor = "transparent";
  }
  x.setTransform(1, 0, 0, 1, 0, 0);
  const sideInkCol = css(mix3(lin3(grey(0.47)), gInk, dark));
  write(labels[2], [SIDE_X, TOP_Y, 0], [0, 1, 0], CAP_SIDE, dark >= 0.5, sideInkCol, 2.1);
  write(labels[3], [SIDE_X, BOT_Y, 0], [0, 1, 0], CAP_SIDE, dark >= 0.5, sideInkCol, 2.1);

  // walls: a body in the glow colour in the light scene, a lamp in the dark scene
  const sunlitCol = mix3(grey(0.66), gGlow, 0.25);
  const warmCol = mul3(gGlow, 0.6);
  const lampCol = mix3(grey(1), gGlow, 0.4);
  const quads: { z: number; a: [number, number]; b: [number, number]; c: [number, number]; d: [number, number]; lo: string; hi: string }[] = [];
  for (const hf of halves) {
    if (hf.a < 0.004) continue;
    for (let i = 0; i < out.length - 1; i++) {
      const mx = (out[i][0] + out[i + 1][0]) / 2;
      const my = (out[i][1] + out[i + 1][1]) / 2;
      let nx = mx;
      let ny = Math.max(my - HALF, 0);
      if (i === 0) {
        nx = 1;
        ny = 0;
      }
      if (i === out.length - 2) {
        nx = -1;
        ny = 0;
      }
      const nl = Math.hypot(nx, ny) || 1;
      const lam2 = (nx / nl) * -0.788 + ((hf.sg * ny) / nl) * -0.616;
      const lt = clamp01((lam2 - 0.1) / 0.9);
      const base = mix(0.14, 0.63, step01(-0.95, 0.2, lam2)) - 0.27 * step01(0.5, 1, lam2);
      const warm = 0.11 * step01(-0.3, 0.3, lam2) * (1 - step01(0.7, 1, lam2));
      const wallLightCol = add3(add3(mul3(gGlow, base), mul3(sunlitCol, 0.8 * lt * Math.sqrt(lt))), mul3(warmCol, warm));
      const away = 1 - step01(-0.7, -0.2, lam2);
      const wallDarkCol = mix3(mul3(gGlow, 1.6), lampCol, 0.25 + 0.75 * bloom);
      const depth = mx * bk[0] + hf.sg * my * bk[1];
      quads.push({
        z: depth,
        a: hf.foot[i],
        b: hf.foot[i + 1],
        c: hf.top[i + 1],
        d: hf.top[i],
        lo: css(mix3(mul3(wallLightCol, mix(1, 0.12, away)), wallDarkCol, dark)),
        hi: css(mix3(mul3(wallLightCol, mix(1, 1.25, away)), wallDarkCol, dark)),
      });
    }
  }
  quads.sort((p, q) => p.z - q.z);
  x.lineWidth = 1;
  x.lineJoin = "round";
  for (const q of quads) {
    const g = x.createLinearGradient((q.a[0] + q.b[0]) / 2, (q.a[1] + q.b[1]) / 2, (q.c[0] + q.d[0]) / 2, (q.c[1] + q.d[1]) / 2);
    g.addColorStop(0, q.lo);
    g.addColorStop(0.9, q.hi);
    x.beginPath();
    path([q.a, q.b, q.c, q.d]);
    x.fillStyle = g;
    x.strokeStyle = g;
    x.fill();
    x.stroke();
  }

  // plates, their edges and their labels
  const inkLightCol = lin3(grey(0.31));
  const inkDarkCol = lin3(grey(0.65));
  for (const hf of halves) {
    const lam = Math.max(-hf.sg * hf.sa * SUN_2D[1] + hf.ca * SUN_2D[2], 0) / SUN_2D[2];
    const topLam = Math.min(lam, 1) + Math.max(lam - 1, 0) * 0.47;
    const topLightCol = mul3(gLight, amb + (1 - amb) * topLam);
    const topDarkCol = mul3(gShade, Math.min(Math.max(1 + 4.8 * hf.sg * hf.sa, 0.3), 3));
    x.beginPath();
    path(hf.top);
    x.fillStyle = css(mix3(topLightCol, topDarkCol, dark));
    x.fill();
    // edge: a grey lip by day, a lit rim by night; a fine seam where the half lies flush
    const rimLightCol = mul3(gLight, 1.12);
    const rimDarkCol = add3(add3(gShade, mul3(gGlow, 0.3 + 1.3 * hf.ajar)), mul3(mix3(grey(0.5), gGlow, 0.4), hf.ajar));
    const seamLightCol = mul3(gLight, 0.55);
    const seamDarkCol = add3(gShade, mul3(gGlow, 0.34));
    const edgeCol = mix3(mix3(seamLightCol, rimLightCol, hf.ajar), mix3(seamDarkCol, rimDarkCol, hf.ajar), dark);
    x.beginPath();
    for (let i = 0; i < hf.top.length; i++) {
      if (i) x.lineTo(hf.top[i][0], hf.top[i][1]);
      else x.moveTo(hf.top[i][0], hf.top[i][1]);
    }
    x.lineWidth = Math.max(1, mix(0.012, 0.02, hf.ajar) * px);
    x.strokeStyle = css(edgeCol, mix(0.6, 1, hf.ajar));
    if (dark * bloom * hf.ajar > 0.01) {
      x.shadowBlur = 0.16 * px;
      x.shadowColor = css(gGlow, dark * bloom * hf.ajar);
    }
    x.stroke();
    x.shadowBlur = 0;
    x.shadowColor = "transparent";

    const off = hf.sg > 0;
    const y0 = off ? OFF_Y : -ON_Y;
    const brightCol = off ? mix3(gInk, inkDarkCol, dark) : mix3(inkLightCol, gInk, dark);
    write(labels[off ? 0 : 1], [0, hf.sg * y0 * hf.ca, y0 * hf.sa], [0, hf.ca, hf.sg * hf.sa], CAP_PLATE, off ? dark < 0.5 : dark >= 0.5, css(brightCol), 1.7, icons[off ? 0 : 1]);
  }

  // bloom over everything
  if (dark * bloom > 0.004) {
    x.globalCompositeOperation = "lighter";
    for (const hf of halves) {
      if (hf.open < 0.02) continue;
      const c = proj(0, hf.sg * LEN * 0.8, 0);
      const g = x.createRadialGradient(c[0], c[1], 0, c[0], c[1], 2.6 * px);
      g.addColorStop(0, css(deepCol, 0.3 * dark * bloom * hf.open));
      g.addColorStop(0.45, css(deepCol, 0.1 * dark * bloom * hf.open));
      g.addColorStop(1, css(deepCol, 0));
      x.fillStyle = g;
      x.fillRect(0, 0, w, h);
    }
    x.globalCompositeOperation = "source-over";
  }
}
