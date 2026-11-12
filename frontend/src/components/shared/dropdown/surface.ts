/**
 * The one look for every floating panel that drops from a button: selects,
 * action menus and the theme switch. The panel unfolds away from its button
 * (down, or up when it opens above) and fades out on close.
 */
export const dropdownSurface =
  "isolate z-50 origin-(--transform-origin) rounded-lg border border-border bg-popover text-popover-foreground shadow-lg outline-none " +
  "data-open:animate-[dropdown-unfold-down_var(--duration-menu)_var(--ease-soft)] data-[side=top]:data-open:animate-[dropdown-unfold-up_var(--duration-menu)_var(--ease-soft)] " +
  "data-closed:animate-out data-closed:fade-out-0 data-closed:duration-(--duration-fast)";

/** Rows inside a dropdown. The pixel highlight draws the hover and keyboard state, so rows stay flat. */
export const dropdownRow =
  "relative flex min-h-10 w-full cursor-pointer items-center gap-2 px-3 py-2 text-sm outline-none select-none sm:min-h-8 data-disabled:pointer-events-none data-disabled:opacity-50";
