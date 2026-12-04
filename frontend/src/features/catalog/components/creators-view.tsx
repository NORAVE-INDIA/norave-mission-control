"use client";

import { Sparkles } from "lucide-react";

import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, type Column } from "@/components/shared/entity-table";
import { Button } from "@/components/ui/button";
import { RowDot } from "@/features/news/components/news-bits";
import { formatPaise } from "@/lib/money";

import type { DiscountCode } from "../api/discounts";
import { type Creator, creatorsOf } from "../lib/discount";

/** A creator's codes as small buttons: each opens its code. */
function CodeChips({ codes, onOpen }: { codes: DiscountCode[]; onOpen: (id: string) => void }) {
  return (
    <span className="flex flex-wrap gap-1.5">
      {codes.map((c) => (
        <button
          key={c.id}
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onOpen(c.id);
          }}
          className="inline-flex min-h-9 items-center gap-1.5 rounded-full border border-border px-3 font-mono text-xs tracking-wide text-foreground hover:border-foreground focus-visible:outline-2 focus-visible:outline-ring"
        >
          {c.code}
          <RowDot tab="/discounts" row={c.id} />
          {!c.active ? <span className="font-sans text-muted-foreground">off</span> : null}
        </button>
      ))}
    </span>
  );
}

function usesWords(n: number): string {
  return n === 0 ? "Not used yet" : n === 1 ? "Once" : `${n} times`;
}

function columns(money: boolean, onOpen: (id: string) => void): Column<Creator>[] {
  const cols: Column<Creator>[] = [
    { id: "name", header: "Creator", cell: (c) => <span className="text-sm text-foreground">{c.name}</span> },
    { id: "codes", header: "Codes", cell: (c) => <CodeChips codes={c.codes} onOpen={onOpen} /> },
    { id: "uses", header: "Used", cell: (c) => <span className="text-sm tabular-nums">{usesWords(c.uses)}</span> },
  ];
  if (money) cols.push({ id: "sales", header: "Sales", cell: (c) => <span className="text-sm tabular-nums">{formatPaise(c.salesPaise ?? 0)}</span> });
  return cols;
}

/** A creator on a phone: name, their codes, and how they did. */
function CreatorCard({ creator, money, onOpen }: { creator: Creator; money: boolean; onOpen: (id: string) => void }) {
  return (
    <div className="grid gap-2">
      <span className="flex items-baseline justify-between gap-3">
        <span className="text-sm text-foreground">{creator.name}</span>
        <span className="text-xs tabular-nums text-muted-foreground">
          {usesWords(creator.uses)}
          {money ? `, ${formatPaise(creator.salesPaise ?? 0)}` : ""}
        </span>
      </span>
      <CodeChips codes={creator.codes} onOpen={onOpen} />
    </div>
  );
}

/**
 * Creators (Phase 7e): everyone codes are made for, from the Creator box on each code (one row however the name was
 * typed), with their codes, how often they were used on paid orders and, for roles that see money, what those orders
 * came to after refunds. only narrows the list to one creator (from search); onShowAll widens it again.
 */
export function CreatorsView({ codes, money, only, onOpen, onShowAll }: { codes: DiscountCode[]; money: boolean; only: string; onOpen: (id: string) => void; onShowAll: () => void }) {
  const all = creatorsOf(codes);
  const rows = only ? all.filter((c) => c.name.toLowerCase() === only.toLowerCase()) : all;
  if (all.length === 0) {
    return (
      <div className="border border-border">
        <EmptyState icon={Sparkles} title="No creators yet" text="Name a creator on a code (the Creator box) and they appear here with how their codes do." />
      </div>
    );
  }
  return (
    <div className="grid gap-3">
      {only ? (
        <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
          {rows.length ? `Showing ${rows[0].name}.` : `No creator is called ${only}.`}
          <Button type="button" variant="link" className="h-11 px-0 sm:h-9" onClick={onShowAll}>
            Every creator
          </Button>
        </p>
      ) : null}
      {!money ? <p className="text-sm text-muted-foreground">Sales show for owners, admins and finance.</p> : null}
      {rows.length ? (
        <EntityTable label="Creators" columns={columns(money, onOpen)} rows={rows} rowKey={(c) => c.name.toLowerCase()} renderCard={(c) => <CreatorCard creator={c} money={money} onOpen={onOpen} />} />
      ) : null}
    </div>
  );
}
