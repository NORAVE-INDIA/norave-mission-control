import { cn } from "@/lib/utils";

/** A saddle stitched rule with the NORAVE diamond at its centre. Colour follows the text colour. */
export function BrandRule({ className }: { className?: string }) {
  return (
    <div aria-hidden className={cn("flex w-full items-center gap-3", className)}>
      <span className="saddle-stitch flex-1" />
      <span className="size-1.5 shrink-0 rotate-45 bg-current" />
      <span className="saddle-stitch flex-1" />
    </div>
  );
}
