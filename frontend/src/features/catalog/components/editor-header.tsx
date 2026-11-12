"use client";

import { ArrowLeft, Copy, MoreHorizontal, Trash2 } from "lucide-react";
import Link from "next/link";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";

import { SectionTabs } from "./section-nav";
import type { SectionId } from "../lib/readiness";

type Props = {
  name: string;
  inTrash: boolean;
  /** "Saved", "Unsaved changes" or "Saving". */
  indicator: string;
  /** Shows the Duplicate and Delete menu. */
  canManage: boolean;
  active: SectionId;
  onDuplicate: () => void;
  onDelete: () => void;
};

/**
 * The top of the editor: back link, name, Draft mark, whether it is saved, and the menu.
 * Sticks under the top bar, with the section tabs on phones.
 */
export function EditorHeader({ name, inTrash, indicator, canManage, active, onDuplicate, onDelete }: Props) {
  return (
    <div className="sticky top-14 z-20 -mx-4 border-b border-border bg-background/95 px-4 pt-3 backdrop-blur-md sm:-mx-6 sm:px-6 lg:-mx-8 lg:px-8 lg:pb-3">
      <Link href="/products" className="inline-flex min-h-8 items-center gap-1 text-xs text-muted-foreground hover:text-foreground focus-visible:text-foreground">
        <ArrowLeft aria-hidden strokeWidth={1.5} className="size-3.5" />
        Products
      </Link>
      <div className="flex items-center justify-between gap-3 pb-2 lg:pb-0">
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1">
          <h1 className="min-w-0 truncate font-display text-xl text-foreground sm:text-2xl">{name || "Untitled product"}</h1>
          <Badge variant="outline">{inTrash ? "In trash" : "Draft"}</Badge>
          <span role="status" aria-live="polite" className="text-xs text-muted-foreground">
            {indicator}
          </span>
        </div>
        {canManage && !inTrash ? (
          <DropdownMenu>
            <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label="More actions" className="size-11 shrink-0 md:size-9" />}>
              <MoreHorizontal aria-hidden strokeWidth={1.5} />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-48">
              <DropdownMenuItem className="min-h-11 px-2 md:min-h-9" onClick={onDuplicate}>
                <Copy aria-hidden strokeWidth={1.5} />
                Duplicate
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" className="min-h-11 px-2 md:min-h-9" onClick={onDelete}>
                <Trash2 aria-hidden strokeWidth={1.5} />
                Delete
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}
      </div>
      <SectionTabs active={active} />
    </div>
  );
}
