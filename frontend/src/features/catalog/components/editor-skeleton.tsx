import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/** Loading look of the product editor: header, the four facts, section list, and a few sections with fields of varied width. */
export function EditorSkeleton() {
  return (
    <div aria-busy aria-label="Loading the product" className="flex flex-col gap-6">
      <div className="flex flex-col gap-3 border-b border-border pb-4">
        <Skeleton className="h-3 w-20" />
        <Skeleton className="h-8 w-2/3 max-w-md" />
      </div>
      <div className="grid grid-cols-2 gap-px border border-border bg-border lg:grid-cols-4">
        {Array.from({ length: 4 }, (_, i) => (
          <div key={i} className="flex flex-col gap-3 bg-background p-4">
            <Skeleton className="h-2.5 w-16" />
            <Skeleton className={cn("h-6", skeletonWidth(i))} />
            <Skeleton className={cn("h-2.5", skeletonWidth(i + 2))} />
          </div>
        ))}
      </div>
      <div className="flex gap-2 overflow-hidden lg:hidden">
        {Array.from({ length: 5 }, (_, i) => (
          <Skeleton key={i} className="h-9 w-20 shrink-0" />
        ))}
      </div>
      <div className="lg:grid lg:grid-cols-[12rem_1fr] lg:gap-8">
        <div className="hidden flex-col gap-3 lg:flex">
          {Array.from({ length: 8 }, (_, i) => (
            <Skeleton key={i} className={cn("h-4", skeletonWidth(i))} />
          ))}
        </div>
        <div className="flex flex-col gap-6">
          {Array.from({ length: 3 }, (_, s) => (
            <div key={s} className="border border-border p-4 sm:p-5">
              <Skeleton className="mb-5 h-5 w-32" />
              <div className="flex flex-col gap-4">
                {Array.from({ length: 3 }, (_, i) => (
                  <div key={i} className="flex flex-col gap-2">
                    <Skeleton className="h-3 w-24" />
                    <Skeleton className={cn("h-9", skeletonWidth(s + i))} />
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
