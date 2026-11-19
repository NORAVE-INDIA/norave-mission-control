"use client";

import { Box, Images } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useRailShow, useRemoveRailModel, useUploadRailModel, type RailShow } from "../api/rail-model";
import type { ClothingItem } from "../api/trending";

const NOTE = "Optional. A real 3D piece the shopper can see turn. The store shows it instead of the cut-outs.";

function problemText(e: unknown): string {
  if (e instanceof DOMException && e.name === "AbortError") return "";
  if (e instanceof ApiError) return errorMessage(e);
  return e instanceof Error ? e.message : errorMessage(e);
}

/**
 * The 3D model row of the rail pictures dialog. Unlike the pictures, a model is saved the moment it is uploaded
 * or removed, because the file has to travel first.
 */
export function RailModelSlot({ item, onBusy, onSaved }: { item: ClothingItem; onBusy: (busy: boolean) => void; onSaved: (msg: string) => void }) {
  const upload = useUploadRailModel(item.product_id);
  const remove = useRemoveRailModel(item.product_id);
  const input = useRef<HTMLInputElement>(null);
  const abort = useRef<AbortController | null>(null);
  const [progress, setProgress] = useState(0);
  const busy = upload.isPending || remove.isPending;
  const model = item.model;

  useEffect(() => onBusy(busy), [busy, onBusy]);
  // Closing the dialog mid upload stops the upload.
  useEffect(() => () => abort.current?.abort(), []);

  const choose = (file: File | undefined) => {
    if (!file) return;
    remove.reset();
    abort.current = new AbortController();
    setProgress(0);
    upload.mutate(
      { file, signal: abort.current.signal, onProgress: setProgress },
      { onSuccess: () => onSaved(`The 3D model of ${item.name} is on the store.`) },
    );
  };
  const error = upload.error ? problemText(upload.error) : remove.error ? errorMessage(remove.error) : "";
  const status = upload.isPending
    ? progress < 1
      ? `Uploading, ${Math.round(progress * 100)}%`
      : "Checking the model"
    : remove.isPending
      ? "Taking it away"
      : model
        ? [model.name, model.credit].filter(Boolean).join(". ")
        : NOTE;

  return (
    <div className="flex min-w-0 items-center gap-3 border-t border-border pt-4">
      <div className={cn("grid size-16 shrink-0 place-items-center border border-border bg-surface", model ? "text-foreground" : "text-muted-foreground")}>
        <Box className="size-6" aria-hidden />
      </div>
      <div className="grid min-w-0 flex-1 gap-0.5">
        <span className="text-sm font-medium text-foreground">3D model</span>
        <span className={cn("text-xs text-pretty break-words", error ? "text-danger" : "text-muted-foreground")} role={error ? "alert" : undefined} aria-live="polite">
          {error || status}
        </span>
      </div>
      <div className="flex shrink-0 flex-col gap-1.5 sm:flex-row">
        <input
          ref={input}
          type="file"
          accept=".glb,model/gltf-binary"
          className="sr-only"
          tabIndex={-1}
          aria-hidden
          onChange={(e) => {
            choose(e.target.files?.[0]);
            e.target.value = "";
          }}
        />
        {upload.isPending ? (
          <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => abort.current?.abort()}>
            Cancel
          </Button>
        ) : (
          <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={busy} onClick={() => input.current?.click()} aria-label={`${model ? "Change" : "Upload"} the 3D model`}>
            {model ? "Change" : "Upload"}
          </Button>
        )}
        {model && !upload.isPending ? (
          <Button
            type="button"
            variant="ghost"
            className="h-11 px-3 sm:h-9"
            disabled={busy}
            aria-label="Remove the 3D model"
            onClick={() => remove.mutate(undefined, { onSuccess: () => onSaved(`${item.name} hangs with its pictures again.`) })}
          >
            Remove
          </Button>
        ) : null}
      </div>
    </div>
  );
}

/**
 * Which one the store shows for a piece: its pictures or its 3D model, never both. The 3D model can only be
 * picked once there is one; the one not shown is kept, ready to switch back to.
 */
export function RailShowSwitch({ item, disabled }: { item: ClothingItem; disabled: boolean }) {
  const save = useRailShow(item.product_id);
  const options = [
    { value: "pictures" as const, label: "Pictures", icon: Images, description: item.pictures.front ? "The cut-outs" : "The photo in a frame" },
    { value: "model" as const, label: "3D model", icon: Box, description: item.model ? "The real 3D piece" : "Upload one below first", disabled: !item.model },
  ];
  return (
    <div className="grid gap-1.5">
      <span id={`show-${item.product_id}`} className="text-sm font-medium text-foreground">
        Show on the store
      </span>
      <ChoiceToggle<RailShow> label="Show on the store" options={options} value={item.show} onChange={(v) => save.mutate(v)} disabled={disabled || save.isPending} />
      <p className={cn("text-xs text-pretty", save.error ? "text-danger" : "text-muted-foreground")} role={save.error ? "alert" : undefined}>
        {save.error ? `That did not switch. ${errorMessage(save.error)}` : "The store shows only the one switched on. The other is kept for later."}
      </p>
    </div>
  );
}
