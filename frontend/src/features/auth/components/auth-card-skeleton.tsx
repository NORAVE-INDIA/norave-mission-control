import { Skeleton } from "@/components/ui/skeleton";

/** Stands in for an auth card's contents: a heading, a line of text and two fields. */
export function AuthCardSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="flex flex-col gap-5">
      <Skeleton className="h-7 w-[55%]" />
      <Skeleton className="h-3 w-[72%]" />
      <Skeleton className="h-11 w-full" />
      <Skeleton className="h-11 w-full" />
      <Skeleton className="h-11 w-full" />
    </div>
  );
}
