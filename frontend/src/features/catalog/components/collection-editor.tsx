"use client";

import { Layers } from "lucide-react";
import Link from "next/link";

import { EmptyState } from "@/components/shared/empty-state";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useCollection } from "../api/collection-hooks";
import { CollectionEditorBody } from "./collection-editor-body";

/** Loading look of the collection editor: header and a few boxes with fields of varied width. */
export function CollectionEditorSkeleton() {
  return (
    <div aria-busy aria-label="Loading the collection" className="flex flex-col gap-6">
      <div className="flex flex-col gap-3 border-b border-border pb-4">
        <Skeleton className="h-3 w-24" />
        <Skeleton className="h-8 w-1/2 max-w-sm" />
      </div>
      {Array.from({ length: 3 }, (_, s) => (
        <div key={s} className="border border-border p-4 sm:p-5">
          <Skeleton className="mb-5 h-5 w-32" />
          <div className="flex flex-col gap-4">
            {Array.from({ length: 2 }, (_, i) => (
              <div key={i} className="flex flex-col gap-2">
                <Skeleton className="h-3 w-24" />
                <Skeleton className={cn("h-9", skeletonWidth(s + i))} />
              </div>
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}

/** Loads one collection and shows its editor, or a calm message when it is missing or did not load. */
export function CollectionEditor({ id }: { id: string }) {
  const collection = useCollection(id);
  if (collection.isPending) return <CollectionEditorSkeleton />;
  if (collection.isError) {
    const missing = collection.error instanceof ApiError && collection.error.status === 404;
    return (
      <div className="border border-border">
        <EmptyState
          icon={Layers}
          title={missing ? "That collection was not found" : "The collection did not load"}
          text={missing ? "It may have been removed, or the link is wrong." : errorMessage(collection.error)}
          action={
            missing ? (
              <Link href="/collections" className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4 sm:h-9")}>
                Back to collections
              </Link>
            ) : (
              <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void collection.refetch()}>
                Try again
              </Button>
            )
          }
        />
      </div>
    );
  }
  return <CollectionEditorBody key={collection.data.id} collection={collection.data} />;
}
