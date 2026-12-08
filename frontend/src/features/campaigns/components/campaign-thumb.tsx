"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Crop, ImageOff, ImagePlus, X } from "lucide-react";
import { useState } from "react";

import { MediaPicker } from "@/components/shared/media-picker";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { useMediaAsset } from "@/features/media/api/hooks";
import type { MediaAsset } from "@/features/media/api/schemas";
import { CropSection } from "@/features/media/components/crop-section";

import { campaignKeys } from "../api/campaigns";

/** The 16:9 picture of an image (the media library's own crop) near 960 wide, or null. */
export function wideUrl(asset: Pick<MediaAsset, "variants">): string | null {
  const wide = asset.variants.filter((v) => v.ratio === "16x9").sort((a, b) => a.width - b.width);
  return (wide.find((v) => v.width >= 960) ?? wide[wide.length - 1])?.url ?? null;
}

/** Whether the photo itself is about 16:9, so its wide crop shows all of it. */
function isWide(asset: Pick<MediaAsset, "width" | "height">): boolean {
  return Boolean(asset.width && asset.height && Math.abs(asset.width / asset.height - 16 / 9) < 0.03);
}

type Props = {
  assetId: string;
  /** The campaign's saved picture address, shown while the chosen image loads. */
  savedUrl: string | null;
  disabled: boolean;
  error?: string;
  onChange: (assetId: string) => void;
};

/**
 * A campaign's 16:9 thumbnail (15b): picked from the media library (or uploaded there), shown at 16:9. The wide crop
 * is the image's own, so adjusting it here changes it everywhere the image is used wide, and the original stays.
 * A picture of another shape opens the crop at once after it is picked.
 */
export function CampaignThumb({ assetId, savedUrl, disabled, error, onChange }: Props) {
  const qc = useQueryClient();
  const asset = useMediaAsset(assetId || null);
  const [picking, setPicking] = useState(false);
  const [cropping, setCropping] = useState(false);
  // The image just picked: when it is not 16:9 the crop opens by itself, once.
  const [justPicked, setJustPicked] = useState<string | null>(null);
  const data = asset.data && asset.data.id === assetId ? asset.data : null;
  const url = data ? wideUrl(data) : savedUrl;
  const autoCrop = Boolean(data && justPicked === assetId && !isWide(data));
  const closeCrop = () => {
    setCropping(false);
    setJustPicked(null);
  };
  return (
    <div className="grid gap-2">
      <div className="relative aspect-video w-full overflow-hidden border border-border bg-surface-strong">
        {assetId && !url && asset.isPending ? (
          <Skeleton className="size-full" />
        ) : url ? (
          // Served from the media bucket, already resized.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={url} alt={data?.alt_text ?? ""} width={960} height={540} className="size-full object-cover" />
        ) : (
          <div className="flex size-full flex-col items-center justify-center gap-2 text-muted-foreground">
            <ImageOff aria-hidden strokeWidth={1.25} className="size-6" />
            <span className="text-xs">{assetId ? "The picture did not load." : "No picture yet"}</span>
          </div>
        )}
      </div>
      {disabled ? null : (
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-9" onClick={() => setPicking(true)}>
            <ImagePlus aria-hidden strokeWidth={1.5} />
            {assetId ? "Change picture" : "Choose picture"}
          </Button>
          {data ? (
            <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-9" onClick={() => setCropping(true)}>
              <Crop aria-hidden strokeWidth={1.5} />
              Adjust the crop
            </Button>
          ) : null}
          {assetId ? (
            <Button type="button" variant="ghost" className="h-11 gap-2 px-3 sm:h-9" onClick={() => onChange("")}>
              <X aria-hidden strokeWidth={1.5} />
              Remove
            </Button>
          ) : null}
        </div>
      )}
      {error ? (
        <p role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : null}
      <MediaPicker
        open={picking}
        onOpenChange={setPicking}
        title="Choose the campaign picture"
        confirmLabel="Use this picture"
        exclude={assetId ? [assetId] : []}
        onPick={(ids) => {
          if (!ids[0]) return;
          setJustPicked(ids[0]);
          onChange(ids[0]);
        }}
      />
      <Dialog open={cropping || autoCrop} onOpenChange={(o) => !o && closeCrop()}>
        <DialogContent className="max-h-[92dvh] w-full max-w-[calc(100%-1rem)] gap-0 overflow-y-auto p-0 sm:max-w-2xl">
          <header className="px-4 pt-4 sm:px-5">
            <DialogTitle className="font-display text-lg leading-snug">Crop the picture to 16:9</DialogTitle>
            <DialogDescription>The campaign shows this part of the photo. The photo stays whole, and this wide crop is used wherever the photo shows wide.</DialogDescription>
          </header>
          {data ? (
            <CropSection
              key={data.id}
              asset={data}
              only="16x9"
              onSaved={() => {
                void qc.invalidateQueries({ queryKey: campaignKeys.all });
              }}
            />
          ) : null}
          <div className="flex justify-end border-t border-border p-3 sm:px-5">
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={closeCrop}>
              Done
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
