/**
 * The bars of an EAN-13, as 95 modules (true is black), for drawing a barcode on screen exactly as the printed
 * sticker has it (S17c). The same standard tables the printer's encoder uses.
 */

const L = ["0001101", "0011001", "0010011", "0111101", "0100011", "0110001", "0101111", "0111011", "0110111", "0001011"];
const G = ["0100111", "0110011", "0011011", "0100001", "0011101", "0111001", "0000101", "0010001", "0001001", "0010111"];
const R = ["1110010", "1100110", "1101100", "1000010", "1011100", "1001110", "1010000", "1000100", "1001000", "1110100"];
const PARITY = ["LLLLLL", "LLGLGG", "LLGGLG", "LLGGGL", "LGLLGG", "LGGLLG", "LGGGLL", "LGLGLG", "LGLGGL", "LGGLGL"];

/** The 95 modules of a 13 digit code, or null for anything else. */
export function eanModules(code: string): boolean[] | null {
  if (!/^\d{13}$/.test(code)) return null;
  const first = Number(code[0]);
  let bits = "101";
  for (let i = 1; i <= 6; i++) bits += (PARITY[first][i - 1] === "L" ? L : G)[Number(code[i])];
  bits += "01010";
  for (let i = 7; i <= 12; i++) bits += R[Number(code[i])];
  bits += "101";
  return [...bits].map((b) => b === "1");
}

/** Runs of black modules as [start, width], for drawing each bar once. */
export function eanBars(code: string): [number, number][] {
  const m = eanModules(code);
  if (!m) return [];
  const out: [number, number][] = [];
  for (let i = 0; i < m.length; ) {
    if (!m[i]) {
      i++;
      continue;
    }
    let j = i;
    while (j < m.length && m[j]) j++;
    out.push([i, j - i]);
    i = j;
  }
  return out;
}
