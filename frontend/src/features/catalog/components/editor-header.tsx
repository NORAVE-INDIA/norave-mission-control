"use client";

import { ArrowLeft, Copy, MoreHorizontal, Trash2 } from "lucide-react";
import Link from "next/link";

import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";

import { SectionMenu } from "./section-nav";
import type { SECTIONS, SectionId } from "../lib/readiness";

type Props = {
  name: string;
  inTrash: boolean;
  /** The status badge, the Publish button and the publish menu rows, built by the editor from the shared publish pieces. */
  statusBadge: React.ReactNode;
  publishButton?: React.ReactNode;
  publishItems?: React.ReactNode;
  /** The star for the trending rail, live at once. */
  star?: React.ReactNode;
  /** "Saved", "Unsaved changes" or "Saving". */
  indicator: string;
  /** Shows the Duplicate and Delete menu. */
  canManage: boolean;
  active: SectionId;
  sections: typeof SECTIONS;
  onDuplicate: () => void;
  onDelete: () => void;
};

/**
 * The top of the editor: back link, name, Draft mark, whether it is saved, and the menu.
 * Sticks under the top bar, with the section tabs on phones.
 */
export function EditorHeader({ name, inTrash, statusBadge, publishButton, publishItems, star, indicator, canManage, active, sections, onDuplicate, onDelete }: Props) {
  return (
    <div data-sticky-top className="sticky top-14 z-20 -mx-4 border-b border-border bg-background/95 px-4 pt-3 backdrop-blur-md sm:-mx-6 sm:px-6 lg:-mx-8 lg:px-8 lg:pb-3">
      <Link href="/products" className="inline-flex min-h-8 items-center gap-1 text-xs text-muted-foreground hover:text-foreground focus-visible:text-foreground">
        <ArrowLeft aria-hidden strokeWidth={1.5} className="size-3.5" />
        Products
      </Link>
      {/* On a phone the status has its own line under the name and the buttons, so it never slides under the star. */}
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 pb-2 sm:flex-nowrap lg:pb-0">
        <div className="contents min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1 sm:flex">
          <h1 className="min-w-0 flex-1 truncate font-display text-xl text-foreground sm:flex-none sm:text-2xl">{name || "Untitled product"}</h1>
          <div className="order-1 flex w-full items-center gap-3 sm:order-none sm:w-auto">
            {statusBadge}
            <span role="status" aria-live="polite" className="text-xs text-muted-foreground">
              {indicator}
            </span>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-2">
        {star}
        {publishButton}
        {(canManage && !inTrash) || publishItems ? (
          <DropdownMenu>
            <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label="More actions" className="size-11 shrink-0 md:size-9" />}>
              <MoreHorizontal aria-hidden strokeWidth={1.5} />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-52">
              {publishItems}
              {canManage && !inTrash ? (
                <>
                  {publishItems ? <DropdownMenuSeparator /> : null}
                  <DropdownMenuItem className="min-h-11 px-2 md:min-h-9" onClick={onDuplicate}>
                    <Copy aria-hidden strokeWidth={1.5} />
                    Duplicate
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem variant="destructive" className="min-h-11 px-2 md:min-h-9" onClick={onDelete}>
                    <Trash2 aria-hidden strokeWidth={1.5} />
                    Delete
                  </DropdownMenuItem>
                </>
              ) : null}
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}
        </div>
      </div>
      <SectionMenu active={active} sections={sections} />
    </div>
  );
}
