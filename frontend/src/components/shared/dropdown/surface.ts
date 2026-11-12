/**
 * The one look for every floating panel that drops from a button: selects,
 * action menus and the theme switch. Their motion is Motion, in `unfold.tsx`
 * (selects and menus) and `expanding-popup.tsx` (a button that grows into a panel).
 */
export const dropdownSurface = "isolate z-50 origin-(--transform-origin) rounded-lg border border-border bg-popover text-popover-foreground shadow-lg outline-none";

/** Rows inside a dropdown. The pixel highlight draws the hover and keyboard state, so rows stay flat. */
export const dropdownRow =
  "relative flex min-h-11 w-full cursor-pointer items-center gap-2 px-3 py-2 text-sm outline-none select-none sm:min-h-8 data-disabled:pointer-events-none data-disabled:opacity-50";
