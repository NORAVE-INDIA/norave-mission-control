import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/** Loading look of the Pages list: one row per page, with a name, its address and a count. */
export function PagesListSkeleton() {
  return (
    <div aria-busy aria-label="Loading the pages" className="divide-y divide-border border border-border">
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="flex items-center gap-3 px-4 py-3">
          <div className="grid min-w-0 flex-1 gap-2">
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
            <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
          </div>
          <Skeleton className="h-9 w-16 shrink-0" />
        </div>
      ))}
    </div>
  );
}

/** Loading look of the page editor: the settings card, then the cards of the sections. */
export function PageEditorSkeleton() {
  return (
    <div aria-busy aria-label="Loading the page" className="grid gap-6">
      <div className="grid gap-5 border border-border p-4 sm:p-5">
        {[0, 1, 2].map((i) => (
          <div key={i} className="grid gap-2">
            <Skeleton className="h-3 w-24" />
            <Skeleton className={cn("h-9", skeletonWidth(i))} />
          </div>
        ))}
      </div>
      <div className="divide-y divide-border border border-border">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="flex items-center gap-3 px-4 py-3">
            <Skeleton className="size-8 shrink-0" />
            <div className="grid min-w-0 flex-1 gap-2">
              <Skeleton className="h-3 w-16" />
              <Skeleton className={cn("h-4", skeletonWidth(i + 1))} />
            </div>
            <Skeleton className="h-9 w-20 shrink-0" />
          </div>
        ))}
      </div>
    </div>
  );
}
