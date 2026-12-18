import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/** Loading look of the Site page: the hub's cards, or in a part the form on the left and the preview on the right. */
export function SiteSkeleton({ hub = false }: { hub?: boolean }) {
  if (hub) {
    return (
      <ul aria-busy aria-label="Loading the site" className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
        {Array.from({ length: 9 }, (_, i) => (
          <li key={i} className="flex min-h-24 items-start gap-3 border border-border p-4 sm:p-5">
            <Skeleton className="size-5 shrink-0" />
            <div className="grid flex-1 gap-2">
              <Skeleton className={cn("h-5", skeletonWidth(i))} />
              <Skeleton className={cn("h-3.5", skeletonWidth(i + 2))} />
              <Skeleton className={cn("h-3", skeletonWidth(i + 4))} />
            </div>
          </li>
        ))}
      </ul>
    );
  }
  return (
    <div aria-busy aria-label="Loading the site content" className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,20rem)] xl:grid-cols-[minmax(0,1fr)_minmax(0,28rem)]">
      <div className="grid gap-5 border border-border p-4 sm:p-5">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="grid gap-2">
            <Skeleton className="h-3 w-24" />
            <Skeleton className={cn(i === 2 ? "h-24" : "h-9", skeletonWidth(i))} />
          </div>
        ))}
        <Skeleton className="h-40 w-full max-w-md" />
      </div>
      <div className="grid content-start gap-3 border border-border p-4 sm:p-5">
        <Skeleton className="h-3 w-40" />
        <Skeleton className="aspect-video w-full" />
        <Skeleton className="aspect-[4/5] w-44" />
      </div>
    </div>
  );
}
