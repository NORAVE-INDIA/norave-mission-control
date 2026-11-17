"use client";

import { ImagePlus } from "lucide-react";
import { memo, useState } from "react";

import { MediaPicker } from "@/components/shared/media-picker";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";

import { useUpdateCollection } from "../api/collection-hooks";
import type { Collection } from "../api/collection-schemas";
import { ProductThumb } from "./product-row-parts";

/**
 * The cover picture. Choosing or removing it saves at once. The collection's version moves on,
 * but nothing typed in the other fields is touched, so the Save bar keeps working.
 */
export const CollectionCover = memo(function CollectionCover({ collection, disabled }: { collection: Collection; disabled: boolean }) {
  const update = useUpdateCollection(collection.id);
  const [picking, setPicking] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const set = (assetId: string | null) => {
    setProblem(null);
    update.mutate({ version: collection.version, cover_asset_id: assetId }, { onError: (e) => setProblem(`The cover was not saved. ${errorMessage(e)}`) });
  };
  const cover = collection.cover;
  return (
    <div className="grid gap-3">
      <div className="flex items-center gap-4">
        <ProductThumb url={cover?.thumb_url} size="size-24" />
        <div className="flex flex-col gap-2">
          <p className="text-sm text-muted-foreground">{cover ? (cover.alt_text ?? "Cover image") : "No cover picture yet."}</p>
          {disabled ? null : (
            <div className="flex flex-wrap gap-2">
              <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={update.isPending} onClick={() => setPicking(true)}>
                <ImagePlus aria-hidden strokeWidth={1.5} />
                {cover ? "Change cover" : "Choose cover"}
              </Button>
              {cover ? (
                <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" disabled={update.isPending} onClick={() => set(null)}>
                  Remove cover
                </Button>
              ) : null}
            </div>
          )}
        </div>
      </div>
      <p role="status" aria-live="polite" className={problem ? "text-sm text-danger" : "sr-only"}>
        {problem ?? (update.isPending ? "Saving the cover" : "")}
      </p>
      <MediaPicker open={picking} onOpenChange={setPicking} title="Choose a cover" confirmLabel="Use as cover" exclude={cover ? [cover.asset_id] : []} onPick={(ids) => set(ids[0] ?? null)} />
    </div>
  );
});
