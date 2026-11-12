import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/** Mirrors the product view: a title, two sizes of lines, and the history column. */
export function CompareSkeleton() {
  return (
    <div aria-busy aria-label="Loading the comparison" className="grid gap-6">
      <div className="grid gap-2">
        <Skeleton className="h-9 w-64" />
        <Skeleton className="h-4 w-96 max-w-full" />
      </div>
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]">
        <div className="grid gap-4">
          {[0, 1].map((s) => (
            <div key={s} className="border border-border">
              <div className="border-b border-border px-5 py-3">
                <Skeleton className="h-4 w-32" />
              </div>
              {[0, 1, 2, 3, 4].map((i) => (
                <div key={i} className="grid grid-cols-3 gap-4 border-b border-border px-5 py-3 last:border-b-0">
                  <Skeleton className={cn("h-4", skeletonWidth(i))} />
                  <Skeleton className={cn("h-4", skeletonWidth(i + 1))} />
                  <Skeleton className={cn("h-4", skeletonWidth(i + 2))} />
                </div>
              ))}
            </div>
          ))}
        </div>
        <div className="grid content-start gap-2">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className={cn("h-16", skeletonWidth(i + 3))} />
          ))}
        </div>
      </div>
    </div>
  );
}
