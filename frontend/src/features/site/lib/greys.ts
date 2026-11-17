// The store's greys (S6f), shown here so the owner sees each set before picking it. The keys and values match the
// server (backend internal/site/theme.go) and the store (store frontend src/lib/greys.ts). Only the six grey tokens
// change; background, text, ink and the badge never do. Every set keeps small grey text at 4.5:1 or more on the
// background and on both surfaces, light and dark.

/** The six grey steps of one theme. */
export type GreySteps = { brandGrey: string; surface: string; surfaceStrong: string; muted: string; border: string; borderStrong: string };

/** One set of greys: what the server keeps, what people read, and its steps in light and dark. */
export type GreyOption = { key: string; name: string; note: string; light: GreySteps; dark: GreySteps };

export const GREY_SETS: GreyOption[] = [
  {
    key: "neutral",
    name: "Neutral",
    note: "Today's greys, even and quiet.",
    light: { brandGrey: "#7a7a7a", surface: "#f7f7f7", surfaceStrong: "#eeeeee", muted: "#6b6b6b", border: "#e5e5e5", borderStrong: "#cfcfcf" },
    dark: { brandGrey: "#8f8f8f", surface: "#141414", surfaceStrong: "#1f1f1f", muted: "#a3a3a3", border: "#262626", borderStrong: "#3a3a3a" },
  },
  {
    key: "warm",
    name: "Warm",
    note: "A touch of leather brown.",
    light: { brandGrey: "#7d776f", surface: "#f8f6f3", surfaceStrong: "#efebe5", muted: "#6b645b", border: "#e7e2db", borderStrong: "#d1cac0" },
    dark: { brandGrey: "#948c82", surface: "#161412", surfaceStrong: "#211e1b", muted: "#a9a196", border: "#29251f", borderStrong: "#3d3831" },
  },
  {
    key: "cool",
    name: "Cool",
    note: "A touch of slate blue.",
    light: { brandGrey: "#767a7e", surface: "#f5f7f8", surfaceStrong: "#ebeef0", muted: "#62676c", border: "#e2e6e9", borderStrong: "#cbd0d4" },
    dark: { brandGrey: "#8c9196", surface: "#121416", surfaceStrong: "#1c1f22", muted: "#a0a6ab", border: "#24282c", borderStrong: "#373c41" },
  },
];

export const DEFAULT_GREYS = "neutral";

const tokens = (s: GreySteps) =>
  `--brand-grey:${s.brandGrey};--surface:${s.surface};--surface-strong:${s.surfaceStrong};--muted-foreground:${s.muted};--border:${s.border};--border-strong:${s.borderStrong}`;

/**
 * CSS that shows the picked greys inside `scope` only (the store previews), following Mission Control's own light
 * or dark theme. Empty for neutral, which is what Mission Control already uses, and for a key not in the list.
 */
export function previewGreys(key: string, scope: string): string {
  const set = key === DEFAULT_GREYS ? undefined : GREY_SETS.find((g) => g.key === key);
  if (!set) return "";
  return `${scope}{${tokens(set.light)}}:root[data-theme="dark"] ${scope}{${tokens(set.dark)}}@media (prefers-color-scheme: dark){:root:not([data-theme]) ${scope}{${tokens(set.dark)}}}`;
}
