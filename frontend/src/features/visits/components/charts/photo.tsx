import { Package } from "lucide-react";

import { cn } from "@/lib/utils";

/** A product or collection photo in the Demand charts, with a quiet mark when it has none. Size comes from className. */
export function Photo({ src, className }: { src?: string | null; className?: string }) {
  return (
    <div className={cn("relative shrink-0 overflow-hidden bg-surface-strong ring-1 ring-border", className)}>
      {src ? (
        // Served from the media bucket, already resized.
        // eslint-disable-next-line @next/next/no-img-element
        <img src={src} alt="" width={320} height={320} loading="lazy" decoding="async" className="size-full object-cover" />
      ) : (
        <div className="flex size-full items-center justify-center">
          <Package aria-hidden strokeWidth={1.25} className="size-1/3 max-h-6 max-w-6 text-muted-foreground" />
        </div>
      )}
    </div>
  );
}
