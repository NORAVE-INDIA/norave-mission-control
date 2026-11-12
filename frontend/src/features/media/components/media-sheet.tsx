"use client";

import { ArchiveRestore, ImageOff, Trash2 } from "lucide-react";
import { useState } from "react";

import { CopyButton } from "@/components/shared/copy-button";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { EmptyState } from "@/components/shared/empty-state";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useMediaAsset, useRestoreMedia } from "../api/hooks";
import type { MediaAsset } from "../api/schemas";
import { linkUrl, previewUrl } from "../lib/variants";
import { AltTextForm } from "./alt-text-form";
import { CropSection } from "./crop-section";
import { DeleteMediaDialog } from "./delete-media-dialog";
import { MediaInfo, UsedIn } from "./media-info";

type Props = {
  /** The image to show. Kept after closing so the panel does not go blank while it slides away. */
  id: string;
  open: boolean;
  canManage: boolean;
  onClose: () => void;
  onNotice: (text: string) => void;
};

function Preview({ asset }: { asset: MediaAsset }) {
  const src = previewUrl(asset);
  const trashed = !!asset.deleted_at;
  return (
    <div className="flex items-center justify-center bg-surface px-4 py-5 sm:px-5">
      {src ? (
        // eslint-disable-next-line @next/next/no-img-element -- a size from the media bucket
        <img
          src={src}
          alt={asset.alt_text}
          width={asset.width ?? undefined}
          height={asset.height ?? undefined}
          className={cn("block h-auto max-h-[min(50dvh,26rem)] w-auto max-w-full object-contain ring-1 ring-border", trashed && "opacity-60 grayscale")}
        />
      ) : (
        <div className="flex aspect-square w-40 items-center justify-center bg-surface-strong">
          <ImageOff aria-hidden strokeWidth={1.25} className="size-6 text-muted-foreground" />
        </div>
      )}
    </div>
  );
}

/** Loading look of the sheet: the preview block, a few lines and the details rows. */
export function MediaSheetSkeleton() {
  return (
    <div aria-busy aria-label="Loading">
      <div className="bg-surface px-4 py-5 sm:px-5">
        <Skeleton className="mx-auto aspect-[4/3] w-full max-w-sm" />
      </div>
      <div className="flex flex-col gap-3 px-4 py-5 sm:px-5">
        <Skeleton className="h-3.5 w-24" />
        <Skeleton className="h-20 w-full" />
      </div>
      <div className="flex flex-col gap-3 border-t border-border px-4 py-5 sm:px-5">
        {Array.from({ length: 5 }, (_, i) => (
          <Skeleton key={i} className={cn("h-3.5", skeletonWidth(i))} />
        ))}
      </div>
    </div>
  );
}

/** Everything about one image: preview, description, crops, details, where it is used, copy link and delete. */
export function MediaSheet({ id, open, canManage, onClose, onNotice }: Props) {
  const query = useMediaAsset(id || null);
  const restore = useRestoreMedia();
  const [confirming, setConfirming] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const asset = query.data;
  const trashed = !!asset?.deleted_at;
  const link = asset ? linkUrl(asset) : null;

  const onRestore = async () => {
    if (!asset) return;
    setProblem(null);
    try {
      await restore.mutateAsync(asset.id);
      onNotice("Image restored to the library.");
      onClose();
    } catch (e) {
      setProblem(errorMessage(e));
    }
  };

  const footer = asset ? (
    <>
      {link ? <CopyButton value={link} label="Copy image link" /> : null}
      {canManage ? (
        trashed ? (
          <Button type="button" className="ml-auto h-11 px-4 sm:h-9" disabled={restore.isPending} onClick={() => void onRestore()}>
            <ArchiveRestore aria-hidden strokeWidth={1.5} />
            {restore.isPending ? "Restoring" : "Restore"}
          </Button>
        ) : (
          <Button type="button" variant="destructive" className="ml-auto h-11 px-4 sm:h-9" onClick={() => setConfirming(true)}>
            <Trash2 aria-hidden strokeWidth={1.5} />
            Delete
          </Button>
        )
      ) : null}
    </>
  ) : undefined;

  return (
    <>
      <DetailSheet open={open} onOpenChange={(next) => (next ? undefined : onClose())} title="Image details" description={asset?.original_filename} footer={footer}>
        {query.isPending && id ? (
          <MediaSheetSkeleton />
        ) : query.error instanceof ApiError && query.error.status === 404 ? (
          // Trying again cannot bring back an image that is not there, so this only offers a way out.
          <EmptyState
            icon={ImageOff}
            title="This image is not here"
            text="The link may be wrong or out of date."
            action={
              <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={onClose}>
                Close
              </Button>
            }
          />
        ) : query.isError || !asset ? (
          <EmptyState
            icon={ImageOff}
            title="This image did not load"
            text={query.isError ? errorMessage(query.error) : "It may have been removed."}
            action={
              <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void query.refetch()}>
                Try again
              </Button>
            }
          />
        ) : (
          <>
            <Preview asset={asset} />
            {problem ? (
              <p role="alert" className="px-4 pt-4 text-sm text-danger sm:px-5">
                {problem}
              </p>
            ) : null}
            {/* Keyed by image so opening another one starts each form fresh; the prefixes keep sibling keys unique. */}
            <AltTextForm key={`alt-${asset.id}`} asset={asset} canEdit={canManage && !trashed} />
            {canManage && !trashed ? <CropSection key={`crops-${asset.id}`} asset={asset} /> : null}
            <MediaInfo asset={asset} />
            <UsedIn asset={asset} />
          </>
        )}
      </DetailSheet>
      {asset && canManage ? (
        <DeleteMediaDialog
          id={asset.id}
          open={confirming}
          onOpenChange={setConfirming}
          places={asset.usages.map((u) => u.label)}
          onDeleted={() => {
            setConfirming(false);
            onNotice("Image moved to Trash.");
            onClose();
          }}
        />
      ) : null}
    </>
  );
}
