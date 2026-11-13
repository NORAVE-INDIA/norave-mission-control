"use client";

import { useCallback, useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { MediaPicker } from "@/components/shared/media-picker";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { HANGS, useSaveRailPictures, type ClothingItem, type RailPicture, type RailPictures } from "../api/trending";
import { ProductThumb } from "./product-row-parts";
import { RailModelSlot, RailShowSwitch } from "./rail-model-slot";

type Side = "front" | "back" | "side";
const SIDES: { key: Side; label: string; note: string }[] = [
  { key: "front", label: "Front", note: "Needed. Shown on the rail and when a shopper lifts the piece." },
  { key: "back", label: "Back", note: "Optional. Shown when the piece turns round." },
  { key: "side", label: "Side", note: "Optional. Shown while it rests on the rail, turned away." },
];

type Pick = { asset_id: string; thumb_url: string | null } | null;

function Slot({ side, pick, error, disabled, onChoose, onRemove }: { side: (typeof SIDES)[number]; pick: Pick; error?: string; disabled: boolean; onChoose: () => void; onRemove: () => void }) {
  return (
    <div className="flex min-w-0 items-center gap-3">
      <div className="grid size-16 shrink-0 place-items-center overflow-hidden border border-border bg-surface">
        {pick ? <ProductThumb url={pick.thumb_url} size="size-16" /> : <span className="text-xs text-muted-foreground">None</span>}
      </div>
      <div className="grid min-w-0 flex-1 gap-0.5">
        <span className="text-sm font-medium text-foreground">{side.label}</span>
        <span className={cn("text-xs text-pretty", error ? "text-danger" : "text-muted-foreground")}>{error || (pick && !pick.thumb_url ? "Picked. It shows here once saved." : side.note)}</span>
      </div>
      <div className="flex shrink-0 flex-col gap-1.5 sm:flex-row">
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={disabled} onClick={onChoose} aria-label={`${pick ? "Change" : "Choose"} the ${side.label.toLowerCase()} picture`}>
          {pick ? "Change" : "Choose"}
        </Button>
        {pick ? (
          <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" disabled={disabled} onClick={onRemove} aria-label={`Remove the ${side.label.toLowerCase()} picture`}>
            Remove
          </Button>
        ) : null}
      </div>
    </div>
  );
}

const asPick = (p: RailPicture | null): Pick => (p ? { asset_id: p.asset_id, thumb_url: p.thumb_url } : null);

/**
 * The cut-outs a starred product hangs with on the clothing rail: what it hangs from, and a see-through front,
 * back and side. Saved together, live at once. A product without a front hangs as its normal photo in a frame.
 */
export function RailPicturesDialog({ item, open, onOpenChange, onSaved }: { item: ClothingItem; open: boolean; onOpenChange: (o: boolean) => void; onSaved: (msg: string) => void }) {
  const id = useId();
  const save = useSaveRailPictures(item.product_id);
  const [hang, setHang] = useState<RailPictures["hang"]>(item.pictures.hang);
  const [picks, setPicks] = useState<Record<Side, Pick>>({ front: asPick(item.pictures.front), back: asPick(item.pictures.back), side: asPick(item.pictures.side) });
  const [choosing, setChoosing] = useState<Side | null>(null);
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};
  const [modelBusy, setModelBusy] = useState(false);
  const onModelBusy = useCallback((b: boolean) => setModelBusy(b), []);
  const busy = save.isPending || modelBusy;
  const set = (side: Side, pick: Pick) => {
    if (save.error) save.reset();
    // Back and side need a front, so removing the front takes them too.
    setPicks((p) => (side === "front" && !pick ? { front: null, back: null, side: null } : { ...p, [side]: pick }));
  };
  const chosen = choosing ? picks[choosing] : null;
  return (
    <>
      <FormModal
        open={open}
        onOpenChange={(o) => {
          if (!o) save.reset();
          onOpenChange(o);
        }}
        title={`Rail pictures for ${item.name}`}
        description="Cut-outs with a see-through background, so the piece hangs on its own on the clothing rail. Without a front picture it hangs as its normal photo in a leather frame."
        submitLabel="Save pictures"
        pending={busy}
        savingLabel={modelBusy ? "Uploading" : "Saving"}
        error={save.error && Object.keys(fields).length === 0 ? errorMessage(save.error) : null}
        onSubmit={() =>
          save.mutateAsync({ hang, front: picks.front?.asset_id ?? "", back: picks.back?.asset_id ?? "", side: picks.side?.asset_id ?? "" }).then(
            () => {
              onOpenChange(false);
              onSaved(`Rail pictures for ${item.name} are saved.`);
            },
            () => undefined,
          )
        }
      >
        <div className="grid gap-5">
          <RailShowSwitch item={item} disabled={busy} />
          <div className="grid gap-1.5">
            <Label htmlFor={`${id}-hang`}>Hangs from</Label>
            <PxSelect id={`${id}-hang`} value={hang} onChange={(v) => setHang(v as RailPictures["hang"])} items={HANGS} disabled={busy} invalid={!!fields.hang} className="h-11 w-full sm:h-9" />
            {fields.hang ? <p className="text-xs text-danger">{fields.hang}</p> : null}
          </div>
          <div className="grid gap-4">
            {SIDES.map((side) => (
              <Slot
                key={side.key}
                side={side}
                pick={picks[side.key]}
                error={fields[side.key]}
                disabled={busy || (side.key !== "front" && !picks.front)}
                onChoose={() => setChoosing(side.key)}
                onRemove={() => set(side.key, null)}
              />
            ))}
          </div>
          <RailModelSlot item={item} onBusy={onModelBusy} onSaved={onSaved} />
        </div>
      </FormModal>
      <MediaPicker
        open={choosing !== null}
        onOpenChange={(o) => {
          if (!o) setChoosing(null);
        }}
        title={choosing ? `Choose the ${choosing} picture` : "Choose a picture"}
        confirmLabel="Use this picture"
        exclude={chosen ? [chosen.asset_id] : []}
        onPick={(ids) => {
          const picked = ids[0];
          if (choosing && picked) set(choosing, { asset_id: picked, thumb_url: null });
          setChoosing(null);
        }}
      />
    </>
  );
}
