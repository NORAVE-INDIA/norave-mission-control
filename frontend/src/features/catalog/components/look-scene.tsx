"use client";

import { ChevronDown, Crop, ImagePlus, Images, X } from "lucide-react";
import { useId, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { MediaPicker } from "@/components/shared/media-picker";
import { PxSelect } from "@/components/shared/px-select";
import { Reveal } from "@/components/shared/reveal";
import { SortableList } from "@/components/shared/sortable-list";
import { Button } from "@/components/ui/button";
import { FocusPad } from "@/features/site/components/focus-pad";
import { useLateSave } from "@/hooks/use-late-save";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { MAX_SHOTS, useSetShots, useUpdateLook, type Look, type LookPin, type LookShot } from "../api/looks";

const BUTTON = "h-11 px-4 sm:h-9";

type CutProps = { url: string | null; x: number; y: number; className: string };

/** A photograph cut the way the store cuts it, following its focus point. */
function Cut({ url, x, y, className }: CutProps) {
  if (!url) return <span aria-hidden className={cn("block animate-pulse bg-surface-strong ring-1 ring-border motion-reduce:animate-none", className)} />;
  return (
    // Served from the media bucket, already resized.
    // eslint-disable-next-line @next/next/no-img-element
    <img src={url} alt="" decoding="async" className={cn("bg-surface-strong object-cover ring-1 ring-border transition-[object-position] duration-200 motion-reduce:transition-none", className)} style={{ objectPosition: `${x}% ${y}%` }} /* the point being placed */ />
  );
}

type Props = { look: Look; canEdit: boolean; onProblem: (m: string | null) => void };

/** Which part of a scene a phone keeps in view, as it shows a wide photo as a tall slice. Live at once. */
export function SceneFrame({ look, canEdit, onProblem }: Props) {
  const headingId = useId();
  const [open, setOpen] = useState(false);
  const { mutate } = useUpdateLook(look.id);
  const [at, move] = useLateSave({ x: look.focus_x, y: look.focus_y }, (to, done) => {
    onProblem(null);
    mutate({ focus_x: to.x, focus_y: to.y }, { onError: (e) => onProblem(`That did not save. ${errorMessage(e)}`), onSettled: done });
  });
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-3">
      <h2 id={headingId} className="flex items-center gap-2 font-display text-lg text-foreground">
        <TitleIcon icon={Crop} />
        On a phone
      </h2>
      <div className="flex items-end gap-4">
        <Cut url={look.image_url} x={at.x} y={at.y} className="aspect-[4/5] w-24 shrink-0" />
        <div className="flex min-w-0 flex-col items-start gap-2">
          <p className="text-xs text-pretty text-muted-foreground">A computer shows the whole photo. A phone shows this part of it.</p>
          {canEdit ? (
            <Button type="button" variant="outline" className={BUTTON} aria-expanded={open} onClick={() => setOpen((o) => !o)}>
              <ChevronDown aria-hidden strokeWidth={1.5} className={cn("transition-transform duration-(--duration-fast) motion-reduce:transition-none", open && "rotate-180")} />
              Choose the part
            </Button>
          ) : null}
        </div>
      </div>
      <Reveal show={open} className="-mx-1 px-1">
        <div role="group" aria-label="The part of the look a phone shows" className="grid gap-3 py-1">
          <FocusPad url={look.image_url} x={at.x} y={at.y} disabled={!canEdit} hint="Tap what must always stay in view, such as her face or the piece." onChange={(to) => move(to)} />
        </div>
      </Reveal>
    </section>
  );
}

type ShotRowProps = { shot: LookShot; number: number; pins: readonly LookPin[]; canEdit: boolean; open: boolean; onOpen: (id: string | null) => void; onChange: (id: string, patch: Partial<LookShot>, wait?: number) => void; onRemove: (id: string) => void };

/** One closer photo: how it is cut, the piece it is about, and its focus point one tap away. */
function ShotRow({ shot, number, pins, canEdit, open, onOpen, onChange, onRemove }: ShotRowProps) {
  const pieceId = useId();
  // A piece taken off the look stays named here until another is chosen.
  const gone = shot.product_id && !pins.some((p) => p.product_id === shot.product_id);
  const pieces = [
    { value: "", label: "No piece in particular" },
    ...pins.map((p) => ({ value: p.product_id, label: p.name })),
    ...(gone ? [{ value: shot.product_id ?? "", label: `${shot.product_name || "A piece"}, not tagged here` }] : []),
  ];
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <div className="flex min-w-0 items-center gap-3">
        <Cut url={shot.image_url} x={shot.focus_x} y={shot.focus_y} className="aspect-[3/4] w-14 shrink-0" />
        <div className="grid min-w-0 flex-1 gap-1.5">
          <label htmlFor={pieceId} className="text-xs text-muted-foreground">
            The piece it shows
          </label>
          <PxSelect id={pieceId} value={shot.product_id ?? ""} items={pieces} disabled={!canEdit} onChange={(v) => onChange(shot.asset_id, { product_id: v || null, product_name: pins.find((p) => p.product_id === v)?.name ?? "" }, 0)} />
        </div>
        {canEdit ? (
          <span className="flex shrink-0 self-end">
            <Button type="button" variant="ghost" size="icon" aria-expanded={open} aria-label={`Choose the part closer photo ${number} shows`} title="Choose the part it shows" className="size-11 sm:size-9" onClick={() => onOpen(open ? null : shot.asset_id)}>
              <Crop aria-hidden strokeWidth={1.5} />
            </Button>
            <Button type="button" variant="ghost" size="icon" aria-label={`Remove closer photo ${number}`} title="Remove" className="size-11 sm:size-9" onClick={() => onRemove(shot.asset_id)}>
              <X aria-hidden strokeWidth={1.5} />
            </Button>
          </span>
        ) : null}
      </div>
      <Reveal show={open} className="-mx-1 px-1">
        <div role="group" aria-label={`The part closer photo ${number} shows`} className="grid gap-3 py-1">
          <FocusPad url={shot.image_url} x={shot.focus_x} y={shot.focus_y} disabled={!canEdit} hint="Tap what must always stay in view." onChange={(at) => onChange(shot.asset_id, { focus_x: at.x, focus_y: at.y })} className="max-w-56" />
        </div>
      </Reveal>
    </div>
  );
}

/** The closer photos beside a scene, each about one of its pieces. Every change is live at once. */
export function CloserPhotos({ look, canEdit, onProblem }: Props) {
  const headingId = useId();
  const [picking, setPicking] = useState(false);
  const [open, setOpen] = useState<string | null>(null);
  const save = useSetShots(look.id);
  const { mutate } = save;
  const [shots, change] = useLateSave<readonly LookShot[]>(look.shots, (next, done) => {
    onProblem(null);
    mutate(next, { onError: (e) => onProblem(`The closer photos were not saved. ${errorMessage(e)}`), onSettled: done });
  });
  const patch = (id: string, p: Partial<LookShot>, wait?: number) => change(shots.map((s) => (s.asset_id === id ? { ...s, ...p } : s)), wait);
  const room = MAX_SHOTS - shots.length;
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-2">
      <div className="flex items-baseline justify-between gap-3">
        <h2 id={headingId} className="flex items-center gap-2 font-display text-lg text-foreground">
          <TitleIcon icon={Images} />
          Closer photos
        </h2>
        <span className="text-xs text-muted-foreground tabular-nums">{`${shots.length} of ${MAX_SHOTS}`}</span>
      </div>
      <p className="text-xs text-pretty text-muted-foreground">Small photos beside the look, each about one piece. A shopper who taps one opens that piece.</p>
      {shots.length === 0 ? (
        <p className="border border-dashed border-border px-4 py-6 text-center text-sm text-muted-foreground">No closer photos yet.</p>
      ) : (
        <SortableList
          items={shots}
          getId={(s) => s.asset_id}
          getLabel={(s) => s.product_name || `closer photo ${shots.indexOf(s) + 1}`}
          label="Closer photos, in order"
          layout="stacked"
          draggable
          readOnly={!canEdit}
          onReorder={(ids) => change(ids.map((id) => shots.find((s) => s.asset_id === id)).filter((s): s is LookShot => s !== undefined), 0)}
          renderItem={(s, i) => <ShotRow shot={s} number={i + 1} pins={look.pins} canEdit={canEdit} open={open === s.asset_id} onOpen={setOpen} onChange={patch} onRemove={(id) => change(shots.filter((x) => x.asset_id !== id), 0)} />}
        />
      )}
      {canEdit ? (
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" variant="outline" className={BUTTON} disabled={room <= 0 || save.isPending} onClick={() => setPicking(true)}>
            <ImagePlus aria-hidden strokeWidth={1.5} />
            Add closer photos
          </Button>
          {room <= 0 ? <p className="text-xs text-muted-foreground">{`A look has room for ${MAX_SHOTS}. Remove one to add another.`}</p> : null}
        </div>
      ) : null}
      <MediaPicker
        open={picking}
        onOpenChange={setPicking}
        title="Add closer photos"
        multiple
        max={room}
        exclude={shots.map((s) => s.asset_id)}
        onPick={(ids) => change([...shots, ...ids.map((asset_id) => ({ asset_id, product_id: null, product_name: "", image_url: null, alt_text: "", focus_x: 50, focus_y: 50 }))], 0)}
      />
    </section>
  );
}
