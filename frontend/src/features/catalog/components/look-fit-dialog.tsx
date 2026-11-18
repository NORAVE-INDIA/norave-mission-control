"use client";

import { useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Slider } from "@/components/ui/slider";
import { errorMessage } from "@/lib/api/client";

import { useFitAndCreateLook, useLookFit, type Look, type LookFit } from "../api/looks";
import { aspectOf, resizePlace, sizeLabel, toServer, type LookPlace } from "../lib/look-fit";
import { LookFitFrame } from "./look-fit-frame";

/** Loading look of the frame: the tall frame, the size slider and the hint. */
export function LookFitSkeleton() {
  return (
    <div aria-busy aria-label="Loading the look frame" className="grid gap-4">
      <Skeleton className="mx-auto aspect-[2/3] h-[min(40dvh,26rem)] sm:h-[min(48dvh,26rem)]" />
      <Skeleton className="h-4 w-[55%]" />
      <Skeleton className="h-3 w-[70%]" />
    </div>
  );
}

type Props = {
  /** The photo to fit, or null when the dialog is closed. */
  assetId: string | null;
  /** Why the photo is not on the look frame yet, from the server. */
  reason: string;
  onClose: () => void;
  onAdded: (look: Look) => void;
};

/**
 * Fit a cut-out to the look frame. Opens when a photo picked for a look is cut out close round the model or is
 * not the tall look shape. The model starts at the house place, so most photos only need "Add look".
 */
export function LookFitDialog({ assetId, reason, onClose, onAdded }: Props) {
  const fit = useLookFit(assetId);
  const save = useFitAndCreateLook();
  const [placed, setPlaced] = useState<{ id: string; place: LookPlace } | null>(null);
  const [error, setError] = useState<string | null>(null);

  const data = fit.data;
  const place = placed && placed.id === assetId ? placed.place : (data?.place ?? null);
  const close = () => {
    setPlaced(null);
    setError(null);
    onClose();
  };
  const submit = () => {
    if (!assetId || !place) return;
    setError(null);
    save.mutate({ assetId, place: toServer(place) }, { onSuccess: (look) => { setPlaced(null); onAdded(look); }, onError: (e) => setError(errorMessage(e)) });
  };

  return (
    <FormModal
      open={assetId !== null}
      onOpenChange={(open) => (open ? undefined : close())}
      title="Place on the look frame"
      description={`${reason} Place the model, then add the look. Nothing is cut off and the original photo is kept.`}
      submitLabel="Add look"
      savingLabel="Adding"
      pending={save.isPending}
      submitDisabled={!data || !place}
      error={error}
      onSubmit={submit}
    >
      {fit.isPending ? (
        <LookFitSkeleton />
      ) : data && place && assetId ? (
        <FitControls fit={data} place={place} disabled={save.isPending} onChange={(p) => setPlaced({ id: assetId, place: p })} />
      ) : (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(fit.error)}
        </p>
      )}
    </FormModal>
  );
}

type ControlsProps = { fit: LookFit; place: LookPlace; disabled: boolean; onChange: (p: LookPlace) => void };

/** The frame, the model's size and the way back to the house place. */
function FitControls({ fit, place, disabled, onChange }: ControlsProps) {
  const hintId = useId();
  const aspect = aspectOf(fit.subject);
  const home = place.height === fit.place.height && place.x === fit.place.x && place.y === fit.place.y;
  return (
    <div className="grid gap-3">
      <LookFitFrame fit={fit} place={place} onChange={onChange} hintId={hintId} disabled={disabled} />
      <div className="grid gap-1">
        <div className="flex items-baseline justify-between text-sm">
          <span className="font-medium text-foreground">Model size</span>
          <span className="text-muted-foreground tabular-nums">{sizeLabel(place.height)}</span>
        </div>
        <Slider
          label="Model size"
          valueText={(v) => `${Math.round(v * 100)} percent of the frame's height`}
          value={place.height}
          min={fit.min_height}
          max={fit.max_height}
          step={0.005}
          disabled={disabled}
          onValueChange={(v) => onChange(resizePlace(place, v, aspect, fit))}
        />
      </div>
      <div className="flex items-start justify-between gap-3">
        <p id={hintId} className="text-xs text-muted-foreground">
          Drag the model to move it, or use the arrow keys. The dashed lines show where every look&apos;s head and feet stand.
        </p>
        <Button type="button" variant="outline" className="h-11 shrink-0 px-4 sm:h-9" disabled={disabled || home} onClick={() => onChange(fit.place)}>
          Reset
        </Button>
      </div>
    </div>
  );
}
