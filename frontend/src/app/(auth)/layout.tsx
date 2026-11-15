import { DepthPlate } from "@/components/brand/depth-plate";
import { AuthWordmark } from "@/features/auth/components/auth-wordmark";

/** Sign in pages: the desert plate on one side (a band on phones), the form on a stitched card on the other. */
export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <main id="main" className="grid min-h-dvh lg:grid-cols-[1.15fr_1fr]">
      <DepthPlate
        src="/brand/desert.webp"
        plate="No. 00"
        eyebrow="Mission Control"
        title="The house of NORAVÉ, run from one quiet room."
        subtitle="Hats, belts, boots and wallets, and everything behind them."
        className="h-72 sm:h-80 lg:sticky lg:top-0 lg:h-dvh"
        priority
        focus="50% 68%"
        mark="none"
        hover="zoom"
      />
      <div className="relative flex flex-col items-center justify-center overflow-hidden px-3 py-10 sm:px-6">
        <span aria-hidden className="horse-mark pointer-events-none absolute -right-24 -bottom-16 size-[30rem] text-foreground opacity-[0.035]" />
        <AuthWordmark />
        <div className="stitched-frame relative w-full max-w-md border border-border bg-background p-5 text-foreground duration-500 animate-in fade-in-0 slide-in-from-bottom-2 motion-reduce:animate-none sm:p-8">
          {children}
        </div>
        <p className="mt-6 text-center text-xs text-muted-foreground">Private to the NORAVE team.</p>
      </div>
    </main>
  );
}
