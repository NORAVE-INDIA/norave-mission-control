"use client";

import { Crop, Minus, Plus, RotateCcw } from "lucide-react";
import { useId, useMemo, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsPanel, TabsTab } from "@/components/ui/tabs";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useUpdateMedia } from "../api/hooks";
import type { CropRect, MediaAsset } from "../api/schemas";
import { RATIOS, centredCrop, cropForApi, sameCrop, scaleCrop, startingCrop, type RatioId, type Size } from "../lib/crop";
import { CropFrame } from "./crop-frame";
import { previewUrl } from "../lib/variants";

export const CROP_TOO_SMALL = "The crop is too small. Make it larger and save again.";

/** The sentence under the crop buttons for a failed save. */
function cropProblem(e: unknown): string {
  return e instanceof ApiError && e.code === "CROP_TOO_SMALL" ? CROP_TOO_SMALL : errorMessage(e);
}

type Drafts = Partial<Record<RatioId, CropRect>>;

/**
 * Square, portrait and wide crops. Edits are kept per shape and saved together. `only` shows one shape (a campaign's
 * 16:9 thumbnail); `onSaved` hears when new crops are saved, so a screen showing the crop can read it again.
 */
export function CropSection({ asset, only, onSaved }: { asset: MediaAsset; only?: RatioId; onSaved?: () => void }) {
  const hintId = useId();
  const update = useUpdateMedia();
  const [ratioId, setRatioId] = useState<RatioId>(only ?? "1x1");
  const shapes = only ? RATIOS.filter((r) => r.id === only) : RATIOS;
  const [drafts, setDrafts] = useState<Drafts>({});
  const [problem, setProblem] = useState<string | null>(null);
  const [savedNote, setSavedNote] = useState(false);

  const img = useMemo<Size | null>(() => (asset.width && asset.height ? { w: asset.width, h: asset.height } : null), [asset.width, asset.height]);
  const src = previewUrl(asset);
  const saved = asset.crops ?? {};

  const baseFor = (id: RatioId, size: Size): CropRect => startingCrop(saved[id], size, RATIOS.find((r) => r.id === id)?.ratio ?? 1);
  const dirty = img ? shapes.filter((r) => drafts[r.id] && !sameCrop(drafts[r.id] as CropRect, baseFor(r.id, img))) : [];

  if (!img || !src) return null;

  const current = shapes.find((r) => r.id === ratioId) ?? shapes[0];
  const rect = drafts[current.id] ?? baseFor(current.id, img);
  const setRect = (next: CropRect) => {
    setSavedNote(false);
    setDrafts((d) => ({ ...d, [current.id]: next }));
  };

  const save = async () => {
    setProblem(null);
    const crops: Record<string, CropRect> = {};
    for (const r of dirty) crops[r.id] = cropForApi(drafts[r.id] as CropRect);
    try {
      await update.mutateAsync({ id: asset.id, crops });
      setDrafts({});
      setSavedNote(true);
      onSaved?.();
    } catch (e) {
      setProblem(cropProblem(e));
    }
  };

  const saving = update.isPending;

  return (
    <section aria-labelledby={`${hintId}-title`} className="flex flex-col gap-3 border-t border-border px-4 py-5 sm:px-5">
      <div>
        <h3 id={`${hintId}-title`} className="flex items-center gap-2 text-sm font-medium text-foreground"><TitleIcon icon={Crop} />
          {only ? "Crop" : "Crops"}
        </h3>
        <p id={hintId} className="mt-0.5 text-xs text-muted-foreground">
          {only ? "Place the frame over the part to show." : "Pick a shape and place the frame. The store uses these crops where a shape is needed."} Arrow keys move the frame, plus and minus resize it.
        </p>
      </div>
      <Tabs value={current.id} onValueChange={(v) => setRatioId(v as RatioId)}>
        <TabsList aria-label="Crop shape" className={only ? "sr-only" : "w-full justify-between sm:w-fit sm:justify-start"}>
          {shapes.map((r) => (
            <TabsTab key={r.id} value={r.id} className="flex-1 sm:flex-none">
              {r.label}
              {drafts[r.id] && dirty.some((d) => d.id === r.id) ? (
                <>
                  <span className="sr-only"> (unsaved changes)</span>
                  <span aria-hidden className="ml-1.5 size-1.5 rounded-full bg-foreground" />
                </>
              ) : null}
            </TabsTab>
          ))}
        </TabsList>
        {shapes.map((r) => (
          <TabsPanel key={r.id} value={r.id}>
            <CropFrame
              src={src}
              img={img}
              ratio={r.ratio}
              rect={rect}
              onChange={setRect}
              label={`${r.label} crop frame`}
              hintId={hintId}
              disabled={saving}
            />
          </TabsPanel>
        ))}
      </Tabs>
      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={saving} onClick={() => setRect(centredCrop(img, current.ratio))}>
          <RotateCcw aria-hidden strokeWidth={1.5} />
          Reset to centre
        </Button>
        <Button type="button" variant="outline" size="icon" aria-label="Make the frame smaller" className="size-11 sm:size-9" disabled={saving} onClick={() => setRect(scaleCrop(rect, 1 / 1.1, img, current.ratio))}>
          <Minus aria-hidden strokeWidth={1.5} />
        </Button>
        <Button type="button" variant="outline" size="icon" aria-label="Make the frame bigger" className="size-11 sm:size-9" disabled={saving} onClick={() => setRect(scaleCrop(rect, 1.1, img, current.ratio))}>
          <Plus aria-hidden strokeWidth={1.5} />
        </Button>
        <Button type="button" className="ml-auto h-11 px-4 sm:h-9" disabled={saving || dirty.length === 0} onClick={() => void save()}>
          {saving ? "Saving" : only ? "Save crop" : "Save crops"}
        </Button>
      </div>
      <div aria-live="polite" className="min-h-4 text-xs">
        {saving ? <p className="text-muted-foreground">Preparing the new sizes. This can take a few seconds.</p> : null}
        {problem ? (
          <p role="alert" className="text-danger">
            {problem}
          </p>
        ) : null}
        {savedNote && !saving && !problem ? <p className="text-foreground">{only ? "Crop saved." : "Crops saved."}</p> : null}
      </div>
    </section>
  );
}
