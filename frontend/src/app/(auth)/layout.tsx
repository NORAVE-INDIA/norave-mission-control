import { Hammer } from "lucide-react";
import Link from "next/link";

import { DepthPlate } from "@/components/brand/depth-plate";
import { HOUSE_PHOTOS } from "@/components/brand/house-photos";
import { AuthWordmark } from "@/features/auth/components/auth-wordmark";

/** Sign in pages: the NORAVÉ photographs in turn on one side (a band on phones), the form on a stitched card on the other. */
export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <main id="main" className="grid min-h-dvh lg:grid-cols-[1.15fr_1fr]">
      <DepthPlate
        src={HOUSE_PHOTOS[0].src}
        photos={HOUSE_PHOTOS}
        eyebrow="Mission Control"
        title="The house of NORAVÉ, run from one quiet room."
        subtitle="Luxurious leather and accessories, and everything behind them."
        className="h-72 sm:h-80 lg:sticky lg:top-0 lg:h-dvh"
        priority
        mark="none"
        hover="zoom"
      />
      <div className="relative flex flex-col items-center justify-center overflow-hidden px-3 py-10 sm:px-6">
        {process.env.NODE_ENV === "development" ? (
          // Local only: the GitHub builds page, never on staging or the live site.
          <Link
            href="/builds"
            className="absolute top-3 right-3 z-10 inline-flex min-h-11 items-center gap-2 border border-border bg-background px-3 text-xs text-muted-foreground transition-[color,border-color,transform] duration-150 hover:border-foreground hover:text-foreground active:scale-[0.97] sm:top-5 sm:right-5"
          >
            <Hammer aria-hidden className="size-3.5" />
            Builds
          </Link>
        ) : null}
        <span aria-hidden className="horse-mark pointer-events-none absolute -right-24 -bottom-16 size-[30rem] text-foreground opacity-[0.035]" />
        <AuthWordmark />
        <div className="stitched-frame relative w-full max-w-md border border-border bg-background p-5 text-foreground duration-500 animate-in fade-in-0 slide-in-from-bottom-2 motion-reduce:animate-none sm:p-8">
          {children}
        </div>
        <p className="mt-6 text-center text-xs text-muted-foreground">Private to the NORAVÉ team.</p>
      </div>
    </main>
  );
}
