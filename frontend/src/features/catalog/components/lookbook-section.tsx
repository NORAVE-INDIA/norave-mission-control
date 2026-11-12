"use client";

import { ImagePlus, Plus, X } from "lucide-react";
import Link from "next/link";
import { memo, useCallback, useEffect, useId, useRef, useState } from "react";

import { MediaPicker } from "@/components/shared/media-picker";
import { SortableList } from "@/components/shared/sortable-list";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { errorMessage } from "@/lib/api/client";

import { useSetLookbook } from "../api/hooks";
import type { Look, LookbookInput, Product } from "../api/schemas";
import { AddProductsDialog } from "./add-products-dialog";
import { EditorSection } from "./editor-section";

export const MAX_LOOKS = 12;
export const MAX_LOOK_PIECES = 6;

/** A checkerboard behind a look, so see-through pixels are visible. */
const CHECKER =
  "bg-surface bg-[linear-gradient(45deg,var(--color-surface-strong)_25%,transparent_25%,transparent_75%,var(--color-surface-strong)_75%),linear-gradient(45deg,var(--color-surface-strong)_25%,transparent_25%,transparent_75%,var(--color-surface-strong)_75%)] bg-[length:16px_16px] bg-[position:0_0,8px_8px]";

function toInput(enabled: boolean, looks: readonly Look[]): LookbookInput {
  return { enabled, looks: looks.map((l) => ({ asset_id: l.asset_id, piece_product_ids: l.pieces.map((p) => p.id) })) };
}

type TileProps = {
  look: Look;
  index: number;
  disabled: boolean;
  onRemove: (assetId: string) => void;
  onRemovePiece: (assetId: string, pieceId: string) => void;
  onAddPieces: (assetId: string) => void;
};

const Tile = memo(function Tile({ look, index, disabled, onRemove, onRemovePiece, onAddPieces }: TileProps) {
  const src = look.url_orig_640 ?? look.thumb_url;
  const room = MAX_LOOK_PIECES - look.pieces.length;
  return (
    <div className="flex flex-col gap-1.5">
      <div className={`relative aspect-[2/3] w-full overflow-hidden ring-1 ring-border ${CHECKER}`}>
        {src ? (
          // Served from the media bucket, already resized.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={src} alt="" width={640} height={960} loading="lazy" decoding="async" className="size-full object-contain" />
        ) : null}
        <Badge variant="default" className="absolute top-1.5 left-1.5">
          Look {index + 1}
        </Badge>
        <Button type="button" variant="secondary" size="icon" aria-label={`Remove look ${index + 1}: ${look.alt_text}`} disabled={disabled} onClick={() => onRemove(look.asset_id)} className="absolute top-0.5 right-0.5 size-11 bg-background/90 sm:size-8">
          <X aria-hidden strokeWidth={1.5} />
        </Button>
      </div>
      <p className="line-clamp-2 text-xs leading-snug text-muted-foreground">{look.alt_text}</p>
      <ul aria-label={`Pieces in look ${index + 1}`} className="flex flex-wrap gap-1">
        {look.pieces.map((p) => (
          <li key={p.id} className="inline-flex max-w-full items-center gap-1 border border-border px-2 py-0.5 text-xs text-foreground">
            <span className="truncate">{p.name}</span>
            {disabled ? null : (
              <button type="button" aria-label={`Remove ${p.name} from look ${index + 1}`} onClick={() => onRemovePiece(look.asset_id, p.id)} className="-mr-1 inline-flex size-6 items-center justify-center text-muted-foreground hover:text-foreground">
                <X aria-hidden className="size-3" strokeWidth={1.5} />
              </button>
            )}
          </li>
        ))}
        {!disabled && room > 0 ? (
          <li>
            <button type="button" onClick={() => onAddPieces(look.asset_id)} className="inline-flex min-h-6 items-center gap-1 border border-dashed border-border px-2 py-0.5 text-xs text-muted-foreground hover:text-foreground">
              <Plus aria-hidden className="size-3" strokeWidth={1.5} />
              {look.pieces.length === 0 ? "Pieces in this look" : "Add"}
            </button>
          </li>
        ) : null}
      </ul>
      <Link href={`/media?asset=${look.asset_id}`} className="text-xs text-foreground underline underline-offset-4">
        Edit in Media
      </Link>
    </div>
  );
});

/**
 * The runway lookbook: a switch and up to 12 see-through looks of the model, each with the pieces worn in it.
 * Every change saves at once, like the images, and goes live when the product is published.
 */
export const LookbookSection = memo(function LookbookSection({ product, disabled }: { product: Product; disabled: boolean }) {
  const save = useSetLookbook(product.id);
  const [shown, setShown] = useState<{ enabled: boolean; looks: Look[] } | null>(null);
  const [picking, setPicking] = useState(false);
  const [piecesFor, setPiecesFor] = useState<string | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const current = shown ?? product.lookbook;
  const { enabled, looks } = current;
  const busy = save.isPending;
  const switchId = useId();
  const latest = useRef(current);
  useEffect(() => {
    latest.current = current;
  });

  const { mutate } = save;
  const apply = useCallback(
    (next: { enabled: boolean; looks: Look[] }, failed: string) => {
      setProblem(null);
      setShown(next);
      mutate(toInput(next.enabled, next.looks), {
        onError: (e) => setProblem(`${failed} ${errorMessage(e)}`),
        onSettled: () => setShown(null),
      });
    },
    [mutate],
  );

  const reorder = useCallback((ids: string[]) => {
    const now = latest.current;
    apply({ enabled: now.enabled, looks: ids.map((id) => now.looks.find((l) => l.asset_id === id)).filter((l): l is Look => l !== undefined) }, "The looks were not reordered.");
  }, [apply]);
  const remove = useCallback((id: string) => {
    const now = latest.current;
    apply({ enabled: now.enabled, looks: now.looks.filter((l) => l.asset_id !== id) }, "The look was not removed.");
  }, [apply]);
  const removePiece = useCallback((assetId: string, pieceId: string) => {
    const now = latest.current;
    apply({ enabled: now.enabled, looks: now.looks.map((l) => (l.asset_id === assetId ? { ...l, pieces: l.pieces.filter((p) => p.id !== pieceId) } : l)) }, "The piece was not removed.");
  }, [apply]);
  const addPieces = (ids: string[]) => {
    const now = latest.current;
    // Names arrive with the saved product; until then the piece shows by its id only for a moment.
    apply({ enabled: now.enabled, looks: now.looks.map((l) => (l.asset_id === piecesFor ? { ...l, pieces: [...l.pieces, ...ids.map((id) => ({ id, name: "" }))] } : l)) }, "The pieces were not added.");
  };
  const add = (assetIds: string[]) => {
    setProblem(null);
    const input = toInput(enabled, looks);
    input.looks.push(...assetIds.map((asset_id) => ({ asset_id, piece_product_ids: [] })));
    save.mutate(input, { onError: (e) => setProblem(`The looks were not added. ${errorMessage(e)}`) });
  };
  const toggle = (on: boolean) => apply({ enabled: on, looks }, "The switch was not saved.");

  const room = MAX_LOOKS - looks.length;
  const pieceLook = looks.find((l) => l.asset_id === piecesFor);
  const state = enabled
    ? looks.length >= 2
      ? `On. Shoppers see ${looks.length} looks on the product page.`
      : "On, but it needs at least 2 looks before the product can be published."
    : "Off. Shoppers do not see the lookbook.";

  return (
    <EditorSection
      id="lookbook"
      title="Lookbook"
      description="A runway of the model wearing this product. Looks are see-through PNGs, portrait, at least 1200 pixels tall. Changes here save straight away."
      action={
        disabled ? undefined : (
          <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={busy || room <= 0} onClick={() => setPicking(true)}>
            <ImagePlus aria-hidden strokeWidth={1.5} />
            Add looks
          </Button>
        )
      }
    >
      <div className="mb-4 flex items-center gap-3">
        <Switch id={switchId} checked={enabled} disabled={disabled || busy} onCheckedChange={toggle} aria-describedby={`${switchId}-state`} />
        <label htmlFor={switchId} className="text-sm font-medium text-foreground">
          Show the lookbook on the store
        </label>
      </div>
      <p id={`${switchId}-state`} className="mb-4 text-sm text-muted-foreground">
        {state}
      </p>
      {looks.length === 0 ? (
        <p className="py-6 text-center text-sm text-muted-foreground">No looks yet. Add see-through pictures of the model wearing this product.</p>
      ) : (
        <SortableList items={looks} getId={(l) => l.asset_id} getLabel={(l) => l.alt_text} label="Looks, in runway order" layout="tiles" disabled={disabled} pending={busy} onReorder={reorder} renderItem={(look, index) => <Tile look={look} index={index} disabled={disabled || busy} onRemove={remove} onRemovePiece={removePiece} onAddPieces={setPiecesFor} />} />
      )}
      <p role="status" aria-live="polite" className={problem ? "mt-3 text-sm text-danger" : "sr-only"}>
        {problem ?? (busy ? "Saving the lookbook" : "")}
      </p>
      {room <= 0 && !disabled ? <p className="mt-3 text-xs text-muted-foreground">That is the most, {MAX_LOOKS} looks. Remove one to add another.</p> : null}
      <MediaPicker open={picking} onOpenChange={setPicking} title="Add looks" multiple max={Math.max(room, 0)} exclude={looks.map((l) => l.asset_id)} onPick={add} />
      <AddProductsDialog
        open={pieceLook !== undefined}
        onOpenChange={(open) => { if (!open) setPiecesFor(null); }}
        exclude={pieceLook?.pieces.map((p) => p.id) ?? []}
        onPick={addPieces}
        title="Pieces in this look"
        description="Tick the products the model wears in this look. They show beside it with their prices."
        alreadyText="Already in this look"
        max={MAX_LOOK_PIECES}
      />
    </EditorSection>
  );
});
