"use client";

import { Check, ImageOff, X } from "lucide-react";
import { memo, useId, useState } from "react";

import { AiWordsMenu } from "@/components/shared/ai-words";
import { Input } from "@/components/ui/input";

import { describePhoto } from "../api/hooks";
import { formatBytes } from "../lib/files";
import { ALT_MAX, type UploadItem } from "../lib/upload-state";

type Props = {
  item: UploadItem;
  onAlt: (key: string, alt: string) => void;
  onRemove: (key: string) => void;
  /** True while the server is processing, so nothing can be changed. */
  locked: boolean;
};

function Status({ item }: { item: UploadItem }) {
  if (item.status === "failed") {
    return (
      <p role="alert" className="text-xs text-danger">
        {item.error}
      </p>
    );
  }
  if (item.status === "done") {
    return (
      <p className="flex items-center gap-1 text-xs text-foreground">
        <Check aria-hidden strokeWidth={1.5} className="size-3.5" />
        Added to the library
      </p>
    );
  }
  if (item.status === "processing") {
    return <p className="text-xs text-muted-foreground">Checking and preparing sizes. This can take a few seconds.</p>;
  }
  if (item.status === "uploading") {
    const pct = Math.round(item.progress * 100);
    return (
      <div className="flex items-center gap-2">
        <div
          role="progressbar"
          aria-label={`Uploading ${item.name}`}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={pct}
          className="h-0.5 flex-1 overflow-hidden bg-surface-strong"
        >
          <div className="h-full origin-left scale-x-(--p) bg-foreground transition-transform duration-150 ease-out motion-reduce:transition-none" style={{ "--p": item.progress } as React.CSSProperties} />
        </div>
        <span className="w-9 text-right text-xs text-muted-foreground tabular-nums">{pct}%</span>
      </div>
    );
  }
  if (item.error) {
    return (
      <p role="alert" className="text-xs text-danger">
        {item.error}
      </p>
    );
  }
  return <p className="text-xs text-muted-foreground">Uploaded</p>;
}

/**
 * The local preview. A file the browser cannot draw (for example a program renamed to .jpg)
 * shows the "no image" icon instead of the browser's broken picture.
 */
function Preview({ url }: { url?: string | null }) {
  const [broken, setBroken] = useState<string | null>(null);
  if (url && broken !== url) {
    // eslint-disable-next-line @next/next/no-img-element -- a local preview of a file that is not uploaded yet
    return <img src={url} alt="" width={80} height={80} onError={() => setBroken(url)} className="size-full object-cover" />;
  }
  return (
    <div className="flex size-full items-center justify-center">
      <ImageOff aria-hidden strokeWidth={1.25} className="size-5 text-muted-foreground" />
    </div>
  );
}

/** One file in the "Describe these images" dialog: preview, progress, a required description. */
export const UploadRow = memo(function UploadRow({ item, onAlt, onRemove, locked }: Props) {
  const altId = useId();
  const editable = item.status === "uploading" || item.status === "ready";
  const tooLong = item.alt.length > ALT_MAX;
  const assetId = item.assetId;
  return (
    <li className="flex gap-3 border-b border-border px-4 py-4 last:border-b-0 sm:px-5">
      <div className="size-16 shrink-0 overflow-hidden bg-surface-strong sm:size-20">
        <Preview url={item.previewUrl} />
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="truncate text-sm font-medium text-foreground">{item.name}</p>
            <p className="text-xs text-muted-foreground tabular-nums">{formatBytes(item.size)}</p>
          </div>
          <button
            type="button"
            aria-label={`Remove ${item.name}`}
            disabled={locked || item.status === "processing"}
            onClick={() => onRemove(item.key)}
            className="-mt-2 -mr-3 flex size-11 shrink-0 items-center justify-center text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground disabled:pointer-events-none disabled:opacity-40"
          >
            <X aria-hidden strokeWidth={1.5} className="size-4" />
          </button>
        </div>
        <Status item={item} />
        {editable ? (
          <div className="flex flex-col gap-1">
            <div className="flex flex-wrap items-center justify-between gap-x-2">
              <label htmlFor={altId} className="sr-only">
                {`Description of ${item.name}`}
              </label>
              <span aria-hidden className="text-xs text-muted-foreground">
                Description
              </span>
              {/* Written from the photo once it is up; the words can be reworked while it uploads. */}
              <AiWordsMenu
                label={`the description of ${item.name}`}
                ai={{
                  field: "media.alt",
                  value: item.alt,
                  onChange: (v) => onAlt(item.key, v),
                  disabled: locked,
                  fill: assetId ? () => describePhoto(assetId) : undefined,
                  fillFrom: "the photo",
                }}
              />
            </div>
            <Input
              id={altId}
              value={item.alt}
              maxLength={ALT_MAX + 50}
              aria-invalid={tooLong || undefined}
              placeholder="What is in this photo?"
              autoComplete="off"
              disabled={locked}
              onChange={(e) => onAlt(item.key, e.target.value)}
              className="h-11 text-base sm:text-sm"
            />
            {item.alt.length > ALT_MAX - 40 ? (
              <p className={tooLong ? "text-xs text-danger" : "text-xs text-muted-foreground"} aria-live="polite">
                {item.alt.length} of {ALT_MAX} characters
              </p>
            ) : null}
          </div>
        ) : null}
      </div>
    </li>
  );
});
