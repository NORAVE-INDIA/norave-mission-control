import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";

/** Stands in for the whole shell while the session is checked. Mirrors the sidebar, top bar and a page. */
export function ShellSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="flex min-h-dvh">
      <aside className="hidden w-64 shrink-0 flex-col gap-3 border-r border-sidebar-border bg-sidebar p-4 md:flex">
        <Skeleton className="mb-4 h-9 w-36" />
        {Array.from({ length: 9 }, (_, i) => (
          <Skeleton key={i} className={`h-4 ${skeletonWidth(i)}`} />
        ))}
      </aside>
      <div className="min-w-0 flex-1">
        <div className="flex h-14 items-center gap-3 border-b border-border px-4">
          <Skeleton className="size-8" />
          <Skeleton className="ml-auto h-4 w-24" />
        </div>
        <div className="mx-auto w-full max-w-7xl px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
          <Skeleton className="mb-2 h-7 w-40" />
          <Skeleton className="mb-8 h-3 w-64 max-w-full" />
          <Skeleton className="h-64 w-full" />
        </div>
      </div>
    </div>
  );
}
