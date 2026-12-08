"use client";

import { PackagePlus, X } from "lucide-react";
import { memo, useState } from "react";

import { Button } from "@/components/ui/button";
import { AddProductsDialog } from "@/features/catalog/components/add-products-dialog";
import { ProductThumb } from "@/features/catalog/components/product-row-parts";

import type { Piece } from "../api/campaigns";

export const MAX_PIECES = 12;

const PieceRow = memo(function PieceRow({ piece, disabled, onRemove }: { piece: Piece; disabled: boolean; onRemove: (id: string) => void }) {
  return (
    <li className="flex min-h-14 items-center gap-3 py-2">
      <ProductThumb url={piece.image_url} />
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm text-foreground">{piece.name}</span>
        <span className="block truncate text-xs text-muted-foreground">{piece.status === "active" ? "On the store" : "Not on the store yet"}</span>
      </span>
      {disabled ? null : (
        <Button type="button" variant="ghost" size="icon" aria-label={`Remove ${piece.name}`} className="size-11 shrink-0 sm:size-9" onClick={() => onRemove(piece.product_id)}>
          <X aria-hidden strokeWidth={1.5} />
        </Button>
      )}
    </li>
  );
});

/** The pieces a campaign is about (15b), up to 12, in the order added. The bot reads them for the photo prompt. */
export function CampaignPieces({ pieces, disabled, error, onChange }: { pieces: Piece[]; disabled: boolean; error?: string; onChange: (pieces: Piece[]) => void }) {
  const [adding, setAdding] = useState(false);
  const remove = (id: string) => onChange(pieces.filter((p) => p.product_id !== id));
  return (
    <div className="grid gap-2">
      {pieces.length ? (
        <ul aria-label="Pieces" className="divide-y divide-border border-y border-border">
          {pieces.map((p) => (
            <PieceRow key={p.product_id} piece={p} disabled={disabled} onRemove={remove} />
          ))}
        </ul>
      ) : (
        <p className="text-sm text-muted-foreground">No pieces yet. Add the hats, belts or boots this campaign is about.</p>
      )}
      {disabled ? null : (
        <Button type="button" variant="outline" className="h-11 w-fit gap-2 px-3 sm:h-9" disabled={pieces.length >= MAX_PIECES} onClick={() => setAdding(true)}>
          <PackagePlus aria-hidden strokeWidth={1.5} />
          {pieces.length >= MAX_PIECES ? `${MAX_PIECES} pieces, the most` : "Add pieces"}
        </Button>
      )}
      {error ? (
        <p role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : null}
      <AddProductsDialog
        open={adding}
        onOpenChange={setAdding}
        exclude={pieces.map((p) => p.product_id)}
        max={MAX_PIECES}
        title="Add pieces"
        description="Tick the pieces this campaign is about."
        alreadyText="Already in this campaign"
        onPick={(_, products) =>
          onChange([...pieces, ...products.map((p) => ({ product_id: p.id, name: p.name, slug: p.slug, status: p.status, image_url: p.image_url ?? null }))])
        }
      />
    </div>
  );
}
