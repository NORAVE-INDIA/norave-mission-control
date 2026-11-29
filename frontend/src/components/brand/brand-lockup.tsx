/** The NORAVÉ lockup: the solid diamond beside the wordmark, with Mission Control under it. Sidebar and Builds use it. */
export function BrandLockup() {
  return (
    <span className="flex items-center gap-3">
      <span aria-hidden className="size-2 rotate-45 bg-ink" />
      <span className="flex flex-col leading-none">
        <span className="tracking-wordmark font-display text-sm uppercase text-ink">NORAVÉ</span>
        <span className="tracking-label mt-1.5 text-[0.55rem] uppercase text-muted-foreground">Mission Control</span>
      </span>
    </span>
  );
}
