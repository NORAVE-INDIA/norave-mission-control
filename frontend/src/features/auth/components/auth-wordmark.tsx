/**
 * The logo lockup above every auth card: the diamond above the serif, uppercase, wide tracked NORAVÉ.
 */
export function AuthWordmark() {
  return (
    <div className="mb-8 flex flex-col items-center gap-2 text-center">
      <span aria-hidden className="text-2xl leading-none text-ink sm:text-3xl">◆</span>
      <span className="tracking-wordmark font-display text-2xl uppercase text-ink sm:text-3xl">NORAVÉ</span>
      <span className="tracking-label text-[0.6rem] uppercase text-muted-foreground">Mission Control</span>
    </div>
  );
}
