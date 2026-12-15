"use client";

import { ImagePlus, X } from "lucide-react";
import Link from "next/link";
import { memo, useCallback, useEffect, useRef, useState } from "react";

import { MediaPicker } from "@/components/shared/media-picker";
import { SortableList } from "@/components/shared/sortable-list";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";

import { useSetImages } from "../api/hooks";
import type { Product, ProductImage } from "../api/schemas";
import { EditorSection } from "./editor-section";

export const MAX_IMAGES = 10;

type TileProps = { image: ProductImage; main: boolean; disabled: boolean; onRemove: (id: string) => void };

const Tile = memo(function Tile({ image, main, disabled, onRemove }: TileProps) {
  const src = image.url_orig_640 ?? image.thumb_url;
  return (
    <div className="flex flex-col gap-1.5">
      <div className="relative aspect-square w-full overflow-hidden bg-surface-strong ring-1 ring-border">
        {src ? (
          // Served from the media bucket, already resized.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={src} alt="" width={640} height={640} loading="lazy" decoding="async" className="size-full object-cover" />
        ) : null}
        {main ? (
          <Badge variant="default" className="absolute top-1.5 left-1.5">
            Main
          </Badge>
        ) : null}
        <Button type="button" variant="secondary" size="icon" aria-label={`Remove image: ${image.alt_text}`} disabled={disabled} onClick={() => onRemove(image.asset_id)} className="absolute top-0.5 right-0.5 size-11 bg-background/90 sm:size-8">
          <X aria-hidden strokeWidth={1.5} />
        </Button>
      </div>
      <p className="line-clamp-2 text-xs leading-snug text-muted-foreground">{image.alt_text}</p>
      <Link href={`/media?asset=${image.asset_id}`} className="text-xs text-foreground underline underline-offset-4">
        Edit in Media
      </Link>
    </div>
  );
});

/**
 * Up to 10 images. The first is the main one. Every change saves at once: reordering and removing
 * show straight away and roll back with a message if the server refuses.
 */
export const ImagesSection = memo(function ImagesSection({ product, disabled }: { product: Product; disabled: boolean }) {
  const save = useSetImages(product.id);
  const [shown, setShown] = useState<ProductImage[] | null>(null);
  const [picking, setPicking] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const images = shown ?? product.images;
  const busy = save.isPending;
  // The newest list, read by the callbacks below so they can keep one identity and the tiles are not redrawn for nothing.
  const latest = useRef(images);
  useEffect(() => {
    latest.current = images;
  });

  const { mutate } = save;
  const apply = useCallback((next: ProductImage[]) => {
    setProblem(null);
    setShown(next);
    mutate(
      next.map((i) => i.asset_id),
      {
        onError: (e) => setProblem(`The images were not saved. ${errorMessage(e)}`),
        onSettled: () => setShown(null),
      },
    );
  }, [mutate]);

  const reorder = useCallback((ids: string[]) => apply(ids.map((id) => latest.current.find((i) => i.asset_id === id)).filter((i): i is ProductImage => i !== undefined)), [apply]);
  const remove = useCallback((id: string) => apply(latest.current.filter((i) => i.asset_id !== id)), [apply]);
  const add = (assetIds: string[]) => {
    setProblem(null);
    save.mutate([...images.map((i) => i.asset_id), ...assetIds], { onError: (e) => setProblem(`The images were not added. ${errorMessage(e)}`) });
  };

  const room = MAX_IMAGES - images.length;
  return (
    <EditorSection
      id="images"
      title="Images"
      description={`Up to ${MAX_IMAGES}. The first one is the main image. Drag a picture by its handle or use the arrows to change the order. Changes here save straight away.`}
      action={
        disabled ? undefined : (
          <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={busy || room <= 0} onClick={() => setPicking(true)}>
            <ImagePlus aria-hidden strokeWidth={1.5} />
            Add images
          </Button>
        )
      }
    >
      {images.length === 0 ? (
        <p className="py-6 text-center text-sm text-muted-foreground">No images yet. The first image is the main one.</p>
      ) : (
        <SortableList items={images} getId={(i) => i.asset_id} getLabel={(i) => i.alt_text} label="Product images, in display order" layout="tiles" draggable dragLimit={MAX_IMAGES + 1} disabled={disabled} pending={busy} onReorder={reorder} renderItem={(image, index) => <Tile image={image} main={index === 0} disabled={disabled || busy} onRemove={remove} />} />
      )}
      <p role="status" aria-live="polite" className={problem ? "mt-3 text-sm text-danger" : "sr-only"}>
        {problem ?? (busy ? "Saving images" : "")}
      </p>
      {room <= 0 && !disabled ? <p className="mt-3 text-xs text-muted-foreground">That is the most, {MAX_IMAGES} images. Remove one to add another.</p> : null}
      <MediaPicker open={picking} onOpenChange={setPicking} title="Add images" multiple max={Math.max(room, 0)} exclude={images.map((i) => i.asset_id)} onPick={add} />
    </EditorSection>
  );
});
