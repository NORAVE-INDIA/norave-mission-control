import type { CSSProperties } from "react";
import { DM_Sans, EB_Garamond, Manrope, Playfair_Display, Source_Sans_3 } from "next/font/google";

// The store's font set (S6f), shown here so the owner sees each font before picking it. The keys match the server
// (backend internal/site/fonts.go) and the store (store frontend src/lib/fonts.ts). Gelasio, Inter and Cormorant
// Garamond are already loaded for Mission Control itself (app/layout.tsx); the others load only on this screen.
// Every font here has the rupee sign.

const playfair = Playfair_Display({ subsets: ["latin", "latin-ext"], display: "swap", preload: false });
const ebGaramond = EB_Garamond({ subsets: ["latin", "latin-ext"], display: "swap", preload: false });
const dmSans = DM_Sans({ subsets: ["latin", "latin-ext"], display: "swap", preload: false });
const manrope = Manrope({ subsets: ["latin", "latin-ext"], display: "swap", preload: false });
const sourceSans = Source_Sans_3({ subsets: ["latin", "latin-ext"], display: "swap", preload: false });

const SERIF = 'Georgia, "Times New Roman", serif';
const SANS = 'ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif';

/** One font of the set: what the server keeps, what people read, and how it is drawn. */
export type FontOption = { key: string; name: string; note?: string; headline: string; display: string };

const serif = (family: string) => `${family}, ${SERIF}`;
const sans = (family: string) => `${family}, ${SANS}`;
const same = (key: string, name: string, family: string): FontOption => ({ key, name, headline: family, display: family });

export const HEADING_FONTS: FontOption[] = [
  { key: "house", name: "House style", note: "Cormorant Garamond for big headlines, Gelasio for headings", headline: serif("var(--font-cormorant)"), display: serif("var(--font-gelasio)") },
  same("gelasio", "Gelasio", serif("var(--font-gelasio)")),
  same("cormorant", "Cormorant Garamond", serif("var(--font-cormorant)")),
  same("playfair", "Playfair Display", serif(playfair.style.fontFamily)),
  same("eb-garamond", "EB Garamond", serif(ebGaramond.style.fontFamily)),
];

export const BODY_FONTS: FontOption[] = [
  same("inter", "Inter", sans("var(--font-inter)")),
  same("dm-sans", "DM Sans", sans(dmSans.style.fontFamily)),
  same("manrope", "Manrope", sans(manrope.style.fontFamily)),
  same("source-sans", "Source Sans 3", sans(sourceSans.style.fontFamily)),
];

export const DEFAULT_FONTS = { heading: "house", body: "inter" } as const;

const find = (list: FontOption[], key: string) => list.find((f) => f.key === key) ?? list[0];

/** The font variables for a preview, so it draws the fonts being picked. The wordmark keeps Gelasio. */
export function previewFonts(fonts: { heading: string; body: string }): CSSProperties {
  const h = find(HEADING_FONTS, fonts.heading);
  return { "--font-display": h.display, "--font-headline": h.headline, "--font-body": find(BODY_FONTS, fonts.body).display } as CSSProperties;
}
