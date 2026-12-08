"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Crop, ImageOff, ImageUp, X } from "lucide-react";
import { useEffect, useRef, useState, type DragEvent, type ReactNode } from "react";

import { MediaPicker } from "@/components/shared/media-picker";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { useMediaAsset } from "@/features/media/api/hooks";
import { mediaKeys } from "@/features/media/api/keys";
import type { MediaAsset } from "@/features/media/api/schemas";
import { CropSection } from "@/features/media/components/crop-section";
import { ACCEPT, checkFile } from "@/features/media/lib/files";
import { uploadOne } from "@/features/media/lib/upload-one";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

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

function carriesFiles(e: DragEvent): boolean {
  return Array.from(e.dataTransfer?.types ?? []).includes("Files");
}

/** The words a picture uploaded from here is saved with; the media library keeps them and anyone can improve them there. */
export function altFor(title: string): string {
  const t = title.trim();
  return t ? `Picture for the ${t} campaign` : "Campaign picture";
}

/** Plain words for a failed upload: the API's own sentence, or the sentence the upload step wrote. */
function reason(e: unknown): string {
  return e instanceof Error && !(e instanceof ApiError) && e.name !== "TypeError" ? e.message : errorMessage(e);
}

type Sending = { preview: string; progress: number };

/** An underlined word that acts, inside a sentence. Its tap area is taller on phones without moving the lines around it. */
function InlineAction({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="-my-3.5 inline py-3.5 font-medium text-foreground underline decoration-border-strong underline-offset-4 transition-colors hover:decoration-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:my-0 sm:py-0"
    >
      {children}
    </button>
  );
}

/** The picture on its way: the photo faded, a line of progress, and what is happening in words. */
function SendingView({ sending }: { sending: Sending }) {
  const pct = Math.round(sending.progress * 100);
  return (
    <>
      {/* A local preview of the chosen file. */}
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src={sending.preview} alt="" className="size-full object-cover opacity-50" />
      <div className="absolute inset-x-0 bottom-0 grid gap-2 bg-background/85 px-3 py-2">
        <p role="status" className="text-xs text-foreground">
          {sending.progress >= 1 ? "Getting the picture ready" : "Uploading the picture"}
        </p>
        <div role="progressbar" aria-label="Uploading the picture" aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct} className="h-0.5 overflow-hidden bg-surface-strong">
          <div className="h-full origin-left scale-x-(--p) bg-foreground transition-transform duration-150 ease-out motion-reduce:transition-none" style={{ "--p": sending.progress } as React.CSSProperties} />
        </div>
      </div>
    </>
  );
}

type Props = {
  assetId: string;
  /** The campaign's saved picture address, shown while the chosen image loads. */
  savedUrl: string | null;
  /** The campaign's title, for the words a new upload is saved with. */
  title: string;
  disabled: boolean;
  error?: string;
  onChange: (assetId: string) => void;
};

/**
 * A campaign's 16:9 thumbnail (15b): dropped onto the frame or browsed for (it goes into the media library), or chosen
 * from the library. The wide crop is the image's own, so adjusting it here changes it everywhere the image is used
 * wide, and the original stays. A picture of another shape opens the crop at once after it arrives.
 */
export function CampaignThumb({ assetId, savedUrl, title, disabled, error, onChange }: Props) {
  const qc = useQueryClient();
  const asset = useMediaAsset(assetId || null);
  const [picking, setPicking] = useState(false);
  const [cropping, setCropping] = useState(false);
  // The image just picked or uploaded: when it is not 16:9 the crop opens by itself, once.
  const [justPicked, setJustPicked] = useState<string | null>(null);
  const [sending, setSending] = useState<Sending | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const depth = useRef(0);
  const input = useRef<HTMLInputElement>(null);
  const controller = useRef<AbortController | null>(null);
  // Leaving the sheet stops an upload on its way; the server throws the half done one away.
  useEffect(() => () => controller.current?.abort(), []);

  const data = asset.data && asset.data.id === assetId ? asset.data : null;
  const url = data ? wideUrl(data) : savedUrl;
  const autoCrop = Boolean(data && justPicked === assetId && !isWide(data));
  const closeCrop = () => {
    setCropping(false);
    setJustPicked(null);
  };
  const choose = (id: string) => {
    setProblem(null);
    setJustPicked(id);
    onChange(id);
  };

  const send = async (file: File | undefined) => {
    if (!file || controller.current) return;
    const bad = checkFile(file);
    if (bad) {
      setProblem(bad);
      return;
    }
    setProblem(null);
    const c = new AbortController();
    controller.current = c;
    const preview = URL.createObjectURL(file);
    setSending({ preview, progress: 0 });
    try {
      const saved = await uploadOne(file, altFor(title), { signal: c.signal, onProgress: (progress) => setSending((s) => (s ? { ...s, progress } : s)) });
      qc.setQueryData(mediaKeys.detail(saved.id), saved);
      void qc.invalidateQueries({ queryKey: mediaKeys.lists() });
      choose(saved.id);
    } catch (e) {
      if (!c.signal.aborted) setProblem(reason(e));
    } finally {
      URL.revokeObjectURL(preview);
      controller.current = null;
      if (!c.signal.aborted) setSending(null);
    }
  };

  const browse = () => input.current?.click();
  const open = !disabled && !sending;
  const dropProps = open
    ? {
        onDragEnter: (e: DragEvent) => {
          if (!carriesFiles(e)) return;
          e.preventDefault();
          depth.current += 1;
          setDragging(true);
        },
        onDragOver: (e: DragEvent) => {
          if (!carriesFiles(e)) return;
          e.preventDefault();
          e.dataTransfer.dropEffect = "copy";
        },
        onDragLeave: () => {
          depth.current = Math.max(0, depth.current - 1);
          if (depth.current === 0) setDragging(false);
        },
        onDrop: (e: DragEvent) => {
          if (!carriesFiles(e)) return;
          e.preventDefault();
          depth.current = 0;
          setDragging(false);
          void send(e.dataTransfer.files[0]);
        },
      }
    : {};

  let frame: ReactNode;
  if (sending) frame = <SendingView sending={sending} />;
  else if (assetId && !url && asset.isPending) frame = <Skeleton className="size-full" />;
  else if (url)
    // Served from the media bucket, already resized.
    // eslint-disable-next-line @next/next/no-img-element
    frame = <img src={url} alt={data?.alt_text ?? ""} width={960} height={540} className="size-full object-cover" />;
  else if (disabled || assetId)
    frame = (
      <div className="flex size-full flex-col items-center justify-center gap-2 text-muted-foreground">
        <ImageOff aria-hidden strokeWidth={1.25} className="size-6" />
        <span className="text-xs">{assetId ? "The picture did not load." : "No picture yet"}</span>
      </div>
    );
  else
    frame = (
      <div className="flex size-full flex-col items-center justify-center gap-1 px-4 text-center">
        <span aria-hidden className="mb-2 flex size-11 items-center justify-center rounded-full border border-border bg-background text-muted-foreground">
          <ImageUp strokeWidth={1.5} className="size-4" />
        </span>
        <p className="text-sm font-medium text-foreground">Drop the picture here</p>
        <p className="text-xs text-muted-foreground">
          <InlineAction onClick={browse}>Browse</InlineAction> or drag it here
        </p>
        <p className="text-xs text-muted-foreground">
          or <InlineAction onClick={() => setPicking(true)}>choose from the media library</InlineAction>
        </p>
      </div>
    );

  return (
    <div className="grid gap-2">
      <div
        {...dropProps}
        data-dragging={dragging || undefined}
        className={cn(
          "relative aspect-video w-full max-w-xs overflow-hidden border bg-surface-strong transition-colors",
          open && !url && !assetId ? "border-dashed border-border-strong" : "border-border",
          "data-[dragging=true]:border-dashed data-[dragging=true]:border-foreground",
        )}
      >
        {frame}
        {dragging ? (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-background/80">
            <p className="text-sm font-medium text-foreground">Let go to use this picture</p>
          </div>
        ) : null}
      </div>
      {open ? (
        <input
          ref={input}
          type="file"
          accept={ACCEPT}
          hidden
          tabIndex={-1}
          aria-hidden
          onChange={(e) => {
            void send(e.target.files?.[0]);
            e.target.value = "";
          }}
        />
      ) : null}
      {open && (url || assetId) ? (
        <div className="grid gap-2">
          <p className="text-xs text-muted-foreground">
            Drag a new picture onto it, <InlineAction onClick={browse}>browse</InlineAction> or{" "}
            <InlineAction onClick={() => setPicking(true)}>choose from the media library</InlineAction>.
          </p>
          <div className="flex flex-wrap gap-2">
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
        </div>
      ) : null}
      {problem || error ? (
        <p role="alert" className="text-xs text-danger">
          {problem ?? error}
        </p>
      ) : null}
      <MediaPicker
        open={picking}
        onOpenChange={setPicking}
        title="Choose the campaign picture"
        confirmLabel="Use this picture"
        exclude={assetId ? [assetId] : []}
        onPick={(ids) => {
          if (ids[0]) choose(ids[0]);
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
