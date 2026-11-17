import { Sculpture } from "@/components/brand/sculpture";

/**
 * The logo wordmark above every auth card: serif, uppercase, wide tracking. It reads NORAVÉ like the logo
 * (owner decision 2026-11-10); plain text elsewhere says NORAVE. The diamond turns slowly in 3D.
 */
export function AuthWordmark() {
  return (
    <div className="mb-8 flex flex-col items-center gap-2 text-center">
      <Sculpture shape="diamond" scroll={false} className="size-12" />
      <span className="tracking-wordmark font-display text-2xl uppercase text-ink sm:text-3xl">NORAVÉ</span>
      <span className="tracking-label text-[0.6rem] uppercase text-muted-foreground">Mission Control</span>
    </div>
  );
}
