"use client";

import { Eye, MoreHorizontal, Pencil, StickyNote, Trash2 } from "lucide-react";
import { memo } from "react";

import { MaskedHint } from "@/components/shared/masked-hint";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { formatStamp } from "@/lib/format";

import type { VaultItem } from "../api/schemas";

type Props = {
  item: VaultItem;
  canReveal: boolean;
  canManage: boolean;
  onReveal: (item: VaultItem) => void;
  onEdit: (item: VaultItem) => void;
  onDelete: (item: VaultItem) => void;
};

/** "Changed by Akash on 12 Nov 2026, 3:45 PM". */
export function changedLine(item: Pick<VaultItem, "updated_at" | "updated_by_name">): string {
  const when = formatStamp(item.updated_at);
  return item.updated_by_name ? `Changed by ${item.updated_by_name}, ${when}` : `Changed ${when}`;
}

/** "Last shown to Akash, 12 Nov 2026, 3:45 PM", or "Never shown". */
export function revealedLine(item: Pick<VaultItem, "last_revealed_at" | "last_revealed_by_name">): string {
  if (!item.last_revealed_at) return "Never shown";
  const when = formatStamp(item.last_revealed_at);
  return item.last_revealed_by_name ? `Last shown to ${item.last_revealed_by_name}, ${when}` : `Last shown ${when}`;
}

/** One saved secret: name, masked hint, who changed it and who looked at it last, and its actions. */
export const VaultRow = memo(function VaultRow({ item, canReveal, canManage, onReveal, onEdit, onDelete }: Props) {
  return (
    <li className="flex flex-col gap-3 px-4 py-4 sm:px-5 md:flex-row md:items-center md:gap-6">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex items-center gap-2">
          <h3 className="min-w-0 truncate text-sm font-medium text-foreground">{item.name}</h3>
          {item.has_notes ? (
            <span className="inline-flex shrink-0 text-muted-foreground" title="Has notes">
              <StickyNote aria-hidden strokeWidth={1.5} className="size-3.5" />
              <span className="sr-only">Has notes</span>
            </span>
          ) : null}
        </div>
        <p className="text-xs text-muted-foreground">{changedLine(item)}</p>
        <p className="text-xs text-muted-foreground">{revealedLine(item)}</p>
      </div>
      <div className="flex items-center justify-between gap-3 md:justify-end">
        <MaskedHint hint={item.hint} className="min-w-20" />
        <div className="flex items-center gap-1">
          {canReveal ? (
            <Button variant="outline" className="h-11 px-3 sm:h-9" aria-label={`Reveal ${item.name}`} onClick={() => onReveal(item)}>
              <Eye aria-hidden strokeWidth={1.5} />
              Reveal
            </Button>
          ) : null}
          {canManage ? (
            <DropdownMenu>
              <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label={`Actions for ${item.name}`} className="size-11 md:size-9" />}>
                <MoreHorizontal aria-hidden strokeWidth={1.5} />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-44">
                <DropdownMenuItem className="min-h-11 px-2 md:min-h-9" onClick={() => onEdit(item)}>
                  <Pencil aria-hidden strokeWidth={1.5} />
                  Edit
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" className="min-h-11 px-2 md:min-h-9" onClick={() => onDelete(item)}>
                  <Trash2 aria-hidden strokeWidth={1.5} />
                  Delete
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}
        </div>
      </div>
    </li>
  );
});
