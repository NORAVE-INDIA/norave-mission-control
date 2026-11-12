import { BOT_Y, CAP_FRAC, CAP_PLATE, CAP_SIDE, DOT_R, DOT_X, DOT_Y0, DOT_Y1, HALF, LEN, OFF_Y, ON_Y, PLATE, SIDE_X, TILT, TOP_Y } from "./scene";

/* ------------------------------------------------------------------ */
/* One full screen pass that raymarches the rocker.                    */
/* Every tint comes from the glow colour, so the lamp stays on brand.  */
/* ------------------------------------------------------------------ */

export const VERT = `attribute vec2 aPos; void main(){ gl_Position = vec4(aPos, 0.0, 1.0); }`;

export const UNIFORMS = ["uRes", "uScale", "uCam", "uTgt", "uDim", "uPose", "uDark", "uBloom", "uLit", "uDots", "uGlow", "uLight", "uShade", "uInk", "uText"] as const;

export const FRAG = `
#ifdef GL_FRAGMENT_PRECISION_HIGH
precision highp float;
#else
precision mediump float;
#endif
uniform vec2 uRes;
uniform float uScale;
uniform vec4 uCam;
uniform vec4 uTgt;
uniform float uDim;
uniform float uPose;
uniform float uDark;
uniform float uBloom;
uniform float uLit;
uniform float uDots;
uniform vec3 uGlow;
uniform vec3 uLight;
uniform vec3 uShade;
uniform vec3 uInk;
uniform sampler2D uText;

const float A = ${HALF.toFixed(3)};
const float L = ${LEN.toFixed(3)};
const float TH = ${TILT.toFixed(4)};
const float TP = ${PLATE.toFixed(3)};
const float RB = 0.014;
const float DX = ${DOT_X.toFixed(4)};
const float DY0 = ${DOT_Y0.toFixed(4)};
const float DY1 = ${DOT_Y1.toFixed(4)};
const float DR = ${DOT_R.toFixed(3)};
const float AMB = 0.06;
const vec2 SUN2 = vec2(-0.788, -0.616);
const vec3 SUN = vec3(-0.711, -0.556, 0.431);
const vec3 KEYA = vec3(-0.719, -0.000, 0.695);
const vec3 KEYB = vec3(-0.439, -0.369, 0.819);
const float SOFTA = 0.45;
const float SOFTB = 0.8;

vec3 kOff;
vec3 kOn;
vec3 gView;
float gTop;
float pw;
vec3 gGlow;
vec3 gLight;
vec3 gShade;
vec3 gInk;

vec3 toLin(vec3 c){ return pow(c, vec3(2.2)); }

/* sin, cos and half angle tangent of the tilt of the half a point belongs to */
vec3 hv(float y){ return y > 0.0 ? kOff : kOn; }
float sd2(vec2 p){ return length(vec2(p.x, max(abs(p.y) - A, 0.0))) - 1.0; }
vec2 grad2(vec2 p){
  vec2 q = vec2(p.x, sign(p.y) * max(abs(p.y) - A, 0.0));
  return q / max(length(q), 1e-4);
}
/* xy: where on the plate a point sits, z: its height above the top face */
vec3 plateCo(vec3 p){
  vec3 k = hv(p.y);
  float ay = abs(p.y);
  return vec3(p.x, (p.y > 0.0 ? 1.0 : -1.0) * (ay * k.y + p.z * k.x), p.z * k.y - ay * k.x);
}
float body(vec3 p){
  vec3 k = hv(p.y);
  float ay = abs(p.y);
  vec2 w = vec2(sd2(vec2(p.x, ay + p.z * k.z)) * 0.87, p.z * k.y - ay * k.x) + RB;
  return min(max(w.x, w.y), 0.0) + length(max(w, 0.0)) - RB;
}
vec3 bodyNormal(vec3 p){
  vec2 e = vec2(1.0, -1.0) * 0.004;
  return normalize(e.xyy * body(p + e.xyy) + e.yyx * body(p + e.yyx) + e.yxy * body(p + e.yxy) + e.xxx * body(p + e.xxx));
}
/* distance to the glowing wall of one half; the wall only counts where it has some height */
float lampHalf(vec3 p, float yy, vec3 k){
  float y0 = yy + p.z * k.z;
  float ymin = 0.02 / max(k.x, 0.001);
  float s = length(vec2(p.x, max(y0 - A, 0.0))) - 1.0;
  float ht = max(min(max(y0, ymin), L) * k.x - TP, 0.0);
  return length(vec3(abs(s), max(p.z - ht, 0.0), max(ymin - y0, 0.0)));
}
float lamp(vec3 p){ return min(lampHalf(p, p.y, kOff), lampHalf(p, -p.y, kOn)); }

/* soft shadow of the rocker on the floor toward one part of the large light */
float shadow1(vec2 xy, vec3 key, float soft){
  float res = 1.0;
  float t = 0.03;
  float ph = 1000.0;
  for (int i = 0; i < 20; i++) {
    float h = body(vec3(xy, 0.004) + key * t);
    if (h < 0.0015) { res = 0.0; break; }
    float y = h * h / (2.0 * ph);
    float d = sqrt(max(h * h - y * y, 0.0));
    res = min(res, d / max(t - y, 0.0001));
    ph = h;
    t += clamp(h, 0.03, 0.22);
    if (t > 3.2) break;
  }
  res = clamp(res / soft, 0.0, 1.0);
  return res * res * (3.0 - 2.0 * res);
}
/* the light is wide, so two parts of it are sampled and averaged */
float shadow(vec2 xy){ return 0.5 * (shadow1(xy, KEYA, SOFTA) + shadow1(xy, KEYB, SOFTB)); }

/* light a vertical glowing strip of height h throws on the floor at distance d */
float strip(float d, float h){
  d = max(d, 0.0);
  return 0.5 * (1.0 - d / sqrt(d * d + h * h + 1e-5));
}

/* x: regular weight, y: heavy weight, z: soft halo of the heavy weight, w: 1 on the far (+y) half */
vec4 labels(vec2 xy, float plate){
  float up = step(0.0, xy.y);
  vec2 c = plate > 0.5 ? vec2(0.0, mix(${ON_Y.toFixed(3)}, ${OFF_Y.toFixed(3)}, up)) : vec2(${SIDE_X.toFixed(3)}, mix(${BOT_Y.toFixed(3)}, ${TOP_Y.toFixed(3)}, up));
  float cap = plate > 0.5 ? ${CAP_PLATE.toFixed(3)} : ${CAP_SIDE.toFixed(3)};
  float row = plate > 0.5 ? mix(2.0, 3.0, up) : mix(0.0, 1.0, up);
  vec2 cell = vec2(4.0, 1.0) * cap / ${CAP_FRAC.toFixed(3)};
  vec2 uv = (xy - c) / cell + 0.5;
  float inside = step(0.0, uv.x) * step(uv.x, 1.0) * step(0.0, uv.y) * step(uv.y, 1.0);
  uv = clamp(uv, 0.003, 0.997);
  vec2 st = vec2(uv.x, (row + uv.y) * 0.25);
  vec3 a = texture2D(uText, st).rgb;
  vec3 b = texture2D(uText, st, 1.6).rgb;
  vec2 ed = smoothstep(vec2(0.0), vec2(0.06, 0.2), uv) * smoothstep(vec2(1.0), vec2(0.94, 0.8), uv);
  return vec4(a.r * inside, a.g * inside, b.g * inside * ed.x * ed.y, up);
}

/* the top face of the plate, lifted or lying flush in the floor */
vec3 plateColor(vec2 xy, float lam, float sh, float tilt){
  vec4 t = labels(xy, 1.0);
  // light scene: OFF is the bright label, ON is ink
  vec3 lightCol = gLight * (AMB + (1.0 - AMB) * lam * sh);
  vec3 inkLightCol = toLin(vec3(0.31, 0.31, 0.31));
  lightCol = mix(lightCol, inkLightCol, t.x * (1.0 - t.w));
  lightCol = mix(lightCol, gInk, mix(t.x, t.y, 0.2) * t.w) + gInk * t.z * t.w * 0.1;
  // dark scene: ON is the bright label, OFF is dim; a faint key light still models the tilt
  vec3 darkCol = gShade * uDim * clamp(1.0 + 4.8 * tilt, 0.3, 3.0);
  vec3 inkDarkCol = toLin(vec3(0.65, 0.65, 0.65));
  darkCol = mix(darkCol, inkDarkCol, mix(t.x, t.y, 0.35) * t.w);
  darkCol = mix(darkCol, gInk, t.y * (1.0 - t.w)) + gInk * t.z * (1.0 - t.w) * 0.1;
  return mix(lightCol, darkCol, uDark);
}

/* how much light the top face of one half catches at its tilt, 1 when it lies flat */
float topLam(float sg, vec3 k){
  float lam = max(dot(vec3(0.0, -sg * k.x, k.y), SUN), 0.0) / SUN.z;
  return min(lam, 1.0) + max(lam - 1.0, 0.0) * 0.47;
}
vec3 shadeBody(vec3 p){
  vec3 n = bodyNormal(p);
  vec3 k = hv(p.y);
  float sg = p.y > 0.0 ? 1.0 : -1.0;
  vec3 pc = plateCo(p);
  vec3 nTop = vec3(0.0, -sg * k.x, k.y);
  float lam = max(dot(n, SUN), 0.0);
  float top = smoothstep(0.6, 0.92, dot(n, nTop));
  float wall = 1.0 - smoothstep(-TP - pw, -TP + pw, pc.z);
  wall *= smoothstep(-0.2, -0.14, sd2(p.xy));
  float ht = min(abs(p.y) + p.z * k.z, L) * k.x;
  // plate: top face and its thin grey edge
  vec3 topCol = plateColor(pc.xy, topLam(sg, k), 1.0, sg * k.x);
  vec3 rimLightCol = gLight * (AMB + (1.0 - AMB) * (0.4 + lam) * 1.1);
  rimLightCol = mix(rimLightCol, gGlow * 0.5 + vec3(0.25), 0.05);
  // by night the edge that faces the lens sits in the plate's own shade
  vec3 rimDarkCol = gShade * uDim * 0.4 + gGlow * 0.05;
  vec3 plate = mix(mix(rimLightCol, rimDarkCol, uDark), topCol, top);
  // wall: a body in the glow colour in the light scene, a lamp in the dark scene
  float lam2 = dot(normalize(n.xy + vec2(0.0001, 0.0)), SUN2);
  float lit = clamp((lam2 - 0.1) / 0.9, 0.0, 1.0);
  float base = mix(0.14, 0.63, smoothstep(-0.95, 0.2, lam2)) - 0.27 * smoothstep(0.5, 1.0, lam2);
  float warm = 0.11 * smoothstep(-0.3, 0.3, lam2) * (1.0 - smoothstep(0.7, 1.0, lam2));
  vec3 sunlitCol = mix(vec3(0.66), gGlow, 0.25);
  vec3 warmCol = gGlow * 0.6;
  vec3 wallLightCol = gGlow * base + sunlitCol * 0.8 * lit * sqrt(lit) + warmCol * warm;
  // the side turned away from the light falls off toward its foot
  float rise = max(smoothstep(0.0, 0.9, p.z / max(ht, 0.04)), 1.0 - smoothstep(0.02, 0.12, ht));
  wallLightCol *= mix(1.0, mix(0.12, 1.25, rise), 1.0 - smoothstep(-0.7, -0.2, lam2));
  // the rounded end catches a little fill light, the side straight across from the sun gets the least
  float endOn = max(n.y * sg, 0.0);
  wallLightCol *= (1.0 + 0.5 * endOn * endOn * (1.0 - smoothstep(-0.3, 0.2, lam2))) * mix(0.7, 1.0, smoothstep(-1.0, -0.8, lam2));
  float limb = smoothstep(-0.05, 0.3, dot(n, gView));
  vec3 wallDarkCol = mix(gGlow * 1.6, gGlow * 0.6 + mix(vec3(0.85), gGlow, 0.4), limb);
  vec3 side = mix(wallLightCol, wallDarkCol, uDark);
  gTop = top * (1.0 - wall);
  return mix(plate, side, wall * (1.0 - top));
}

vec3 shadeGround(vec2 xy){
  float s = sd2(xy);
  vec2 g = grad2(xy);
  vec2 q = xy - g * s;
  vec3 kq = hv(q.y);
  float lift = max(min(abs(q.y), L) * kq.x - TP, 0.0);
  float lifted = smoothstep(0.0, 0.03, lift);
  float gs = dot(g, SUN2);
  float sh = uDark < 0.999 && s < 2.4 ? shadow(xy) : 1.0;
  // the light is wide: only the floor right at the plate goes fully dark
  sh = mix(sh, 1.0, 0.36 * smoothstep(0.0, 0.3, s) * (1.0 - 0.75 * smoothstep(0.12, 0.36, lift) * step(0.0, q.y)));
  // the seam where the plate lies in the floor: a fine groove with one lit ledge
  float sa = s + 0.004;
  float sb = sa + 0.03 * gs;
  float flush = 1.0 - lifted;
  float groove = exp(-sa * sa / 0.00008) * flush;
  float ledge = exp(-sb * sb / 0.00014) * flush;
  vec3 col;
  if (s < 0.0) {
    vec3 kx = hv(xy.y);
    float sx = xy.y > 0.0 ? 1.0 : -1.0;
    col = plateColor(xy, topLam(sx, kx), 1.0, sx * kx.x);
  } else {
    float f = strip(s, lift + 0.012);
    float facing = max(gs, 0.0);
    // light scene: soft shadow and a bounce off the wall
    vec3 lightCol = gLight * (AMB + (1.0 - AMB) * sh);
    vec3 bounceCol = (gGlow + vec3(0.25, 0.25, 0.25)) * gLight * 0.55;
    lightCol += bounceCol * f * lifted * (0.1 + facing);
    // dark scene: the wall lights the floor
    float tip = clamp(abs(q.y) - A, 0.0, 1.0);
    float raw = max(min(abs(q.y), L) * kq.x - 0.6 * TP, 0.0);
    float open = smoothstep(0.0, 0.02, raw);
    float sr = s / (0.34 + 0.95 * raw);
    float pool = 1.7 * strip(s, raw * mix(1.65, 1.0, tip) + 0.012) / (1.0 + sr * sr * sr) * open;
    vec3 deepCol = pow(gGlow, vec3(1.25));
    vec3 warmCol = gGlow * 0.09;
    vec3 darkCol = gShade * uDim + deepCol * pool + warmCol * pool * pool;
    vec3 hotCol = mix(vec3(0.8), gGlow, 0.5);
    darkCol += hotCol * 0.9 * exp(-s * 30.0) * smoothstep(0.01, 0.07, raw);
    col = mix(lightCol, darkCol, uDark);

    // side labels
    vec4 t = labels(xy, 0.0);
    vec3 inkCol = toLin(vec3(0.47, 0.47, 0.47));
    col = mix(mix(col, inkCol * (0.3 + 0.7 * sh), t.x), mix(col, gInk, t.y) + gInk * t.z * 0.22, uDark);

    // dotted line: small pits in the floor that fill with light
    float sp = (DY1 - DY0) / max(uDots - 1.0, 1.0);
    float di = clamp(floor((xy.y - DY0) / sp + 0.5), 0.0, uDots - 1.0);
    vec2 dv = xy - vec2(DX, DY0 + di * sp);
    float dd = length(dv);
    float disc = smoothstep(DR + pw, DR - pw, dd);
    float on = step(di + 0.5, uLit);
    float side = dot(dv, SUN2) / DR;
    vec3 pitLightCol = mix(gLight, toLin(vec3(0.6)), 0.5) * (0.9 - 0.42 * side) * (0.55 + 0.45 * sh);
    pitLightCol += gInk * 0.5 * sh * sh * smoothstep(0.55, 0.0, length(dv + SUN2 * DR * 0.4) / DR);
    vec3 pitDarkCol = gShade * uDim + gGlow * 0.14;
    vec3 offCol = mix(pitLightCol, pitDarkCol, uDark);
    vec3 onCol = gInk * 0.87;
    float ring = smoothstep(DR * 1.5, DR, dd) * (1.0 - disc) * (1.0 - uDark) * (1.0 - on);
    col *= 1.0 - 0.1 * ring * side;
    col = mix(col, mix(offCol, onCol, on), disc);
    col += gInk * on * 0.14 * exp(-max(dd - DR, 0.0) * 26.0) * (1.0 - disc) * (0.35 - 0.25 * uDark);
  }
  vec3 seamLightCol = col * (1.0 - 0.5 * groove) * (1.0 + 0.3 * ledge * abs(gs));
  // by night light leaks out all round the plate, lifted or not
  float sl = s - 0.008;
  vec3 seamDarkCol = col + gGlow * (0.42 * exp(-sl * sl / 0.0003) * (0.6 + 0.4 * abs(gs)) + 0.06 * exp(-abs(sl) / 0.04));
  return mix(seamLightCol, seamDarkCol, uDark);
}

void main(){
  gGlow = toLin(uGlow);
  gLight = toLin(uLight);
  gShade = toLin(uShade);
  gInk = toLin(uInk);
  float aOff = clamp(uPose, -0.08, 1.08) * TH;
  float aOn = clamp(1.0 - uPose, -0.08, 1.08) * TH;
  aOff = max(aOff, 0.0);
  aOn = max(aOn, 0.0);
  kOff = vec3(sin(aOff), cos(aOff), tan(aOff * 0.5));
  kOn = vec3(sin(aOn), cos(aOn), tan(aOn * 0.5));
  pw = 1.0 / (uCam.w * uScale);

  vec2 fc = (gl_FragCoord.xy - 0.5 * uRes) / uScale;
  float az = radians(uCam.x);
  float el = radians(uCam.y);
  float ro2 = radians(uTgt.z);
  vec3 rgt = vec3(cos(az), sin(az), 0.0);
  vec2 fwd = vec2(-sin(az), cos(az));
  vec3 back = vec3(-fwd * cos(el), sin(el));
  vec3 up = vec3(fwd * sin(el), cos(el));
  vec3 rr = rgt * cos(ro2) + up * sin(ro2);
  vec3 uu = up * cos(ro2) - rgt * sin(ro2);
  vec3 tgt = vec3(uTgt.xy, 0.0);
  vec3 ro = tgt + back * uCam.z;
  vec3 rd = normalize(tgt + (fc.x * rr + fc.y * uu) / uCam.w - ro);

  float tG = -ro.z / min(rd.z, -1e-4);
  float M = 0.8;
  vec3 bmin = vec3(-1.0 - M, -L - M, 0.0);
  vec3 bmax = vec3(1.0 + M, L + M, L * sin(TH) * 1.1 + M);
  vec3 inv = 1.0 / (abs(rd) + 1e-6) * sign(rd + 1e-9);
  vec3 t0 = (bmin - ro) * inv;
  vec3 t1 = (bmax - ro) * inv;
  vec3 ta = min(t0, t1);
  vec3 tb = max(t0, t1);
  float tN = max(max(ta.x, ta.y), max(ta.z, 0.0));
  float tF = min(min(tb.x, tb.y), min(tb.z, tG));

  gView = -rd;
  gTop = 0.0;
  float t = tN;
  bool hit = false;
  vec3 pL = ro;
  float dLamp = 1e3;
  float dBody = 1e3;
  float tBody = tN;
  if (tN < tF) {
    for (int i = 0; i < 72; i++) {
      vec3 p = ro + rd * t;
      float d = body(p);
      float dl = lamp(p);
      if (dl < dLamp) { dLamp = dl; pL = p; }
      if (d < dBody) { dBody = d; tBody = t; }
      if (d < 0.0006) { hit = true; break; }
      t += max(d, pw * 0.35);
      if (t > tF) break;
    }
  }

  vec3 pg = ro + rd * tG;
  vec3 ph = ro + rd * t;
  vec3 col;
  if (hit && ph.z > 0.003) {
    col = shadeBody(ph);
  } else {
    vec3 pq = hv(pg.y);
    bool under = sd2(pg.xy) < 0.0 && min(abs(pg.y), L) * pq.x > TP + 0.004;
    if (under) {
      // a grazing ray that slipped past the foot of the wall
      col = shadeBody(vec3(pg.xy, 0.002));
    } else {
      col = shadeGround(pg.xy);
      vec3 pb = ro + rd * tBody;
      float cov = clamp(1.0 - dBody / pw, 0.0, 1.0) * step(0.003, pb.z);
      if (cov > 0.0) col = mix(col, shadeBody(pb), cov);
    }
    if (!under) gTop = step(sd2(pg.xy), 0.0);
    float dl = lamp(vec3(pg.xy, 0.0));
    if (dl < dLamp) { dLamp = dl; pL = vec3(pg.xy, 0.0); }
  }

  // bloom: a tight one everywhere, a wide lens glare where the bare wall faces the lens, stronger up close
  float faces = max(dot(grad2(pL.xy), gView.xy), 0.0);
  float near = clamp((uCam.w - 120.0) / 180.0, 0.0, 1.0);
  // a slit of light throws no glare: it grows with the height of the wall nearest the ray
  vec3 kL = hv(pL.y);
  float tallL = smoothstep(0.0, 0.12, min(abs(pL.y) + pL.z * kL.z, L) * kL.x - TP);
  float wide = (0.04 * exp(-dLamp * 6.0) + (0.2 + 0.2 * near) * faces * faces * exp(-dLamp * 1.5)) * (1.0 - 0.97 * gTop) * tallL;
  float tight = 0.5 * (1.0 - 0.6 * near) * exp(-dLamp * mix(45.0, 150.0, gTop));
  col += pow(gGlow, vec3(1.25)) * uBloom * (tight + wide);

  // the close shot is exposed a little brighter in the light scene
  col *= mix(uTgt.w, 1.0, uDark);
  // soft shoulder so the lamp burns out to white while mid tones stay exact
  vec3 over = max(col - 0.8, 0.0);
  col = min(col, 0.8) + 0.2 * (1.0 - exp(-over / 0.2));
  col = pow(max(col, 0.0), vec3(1.0 / 2.2));
  float n = fract(sin(dot(gl_FragCoord.xy, vec2(12.9898, 78.233))) * 43758.5453);
  col += (n - 0.5) / 255.0;
  gl_FragColor = vec4(col, 1.0);
}
`;
