import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/** Loading look of the Site content page: the form on the left, the preview on the right. */
export function SiteSkeleton() {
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
