import { cn } from "@/lib/utils";

/** Varied widths so a loading list looks like real text (rule W = 55, 70, 48, 65, 58, 72). */
export const W = ["w-[55%]", "w-[70%]", "w-[48%]", "w-[65%]", "w-[58%]", "w-[72%]"] as const;

/** Picks a varied width for the i-th placeholder line. */
export function skeletonWidth(i: number): string {
  return W[i % W.length];
}

function Skeleton({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="skeleton"
      aria-hidden
      className={cn("animate-pulse bg-surface-strong motion-reduce:animate-none", className)}
      {...props}
    />
  );
}

export { Skeleton };
