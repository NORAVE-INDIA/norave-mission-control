"use client";

import { BadgePercent, Plus } from "lucide-react";
import { useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";

import { type DiscountCode, useDiscountCode, useDiscountCodes } from "../api/discounts";
import { codeCovers, codeGives, codeLimits, codeState } from "../lib/discount";
import { DiscountSheet } from "./discount-sheet";

function StateCell({ code }: { code: DiscountCode }) {
  const s = codeState(code, new Date());
  return <span className={s.on ? "text-sm text-foreground" : "text-sm text-muted-foreground"}>{s.label}</span>;
}

const COLUMNS: Column<DiscountCode>[] = [
  { id: "code", header: "Code", cell: (c) => <span className="font-mono text-sm tracking-wide text-foreground">{c.code}</span> },
  { id: "gives", header: "Gives", cell: (c) => <span className="text-sm">{codeGives(c)}</span> },
  { id: "covers", header: "Covers", cell: (c) => <span className="text-sm">{codeCovers(c)}</span> },
  { id: "limits", header: "Limits", cell: (c) => <span className="text-sm">{codeLimits(c)}</span> },
  { id: "state", header: "Now", cell: (c) => <StateCell code={c} /> },
  { id: "creator", header: "Creator", cell: (c) => <span className="text-sm">{c.creator || "The house"}</span> },
];

/** A code on a phone: the whole card opens it (the table's rows do the same on wider screens). */
function CodeCard({ code, onOpen }: { code: DiscountCode; onOpen: () => void }) {
  return (
    <button type="button" onClick={onOpen} className="grid w-full gap-1 text-left">
      <span className="flex items-baseline justify-between gap-3">
        <span className="font-mono text-sm tracking-wide text-foreground">{code.code}</span>
        <StateCell code={code} />
      </span>
      <span className="text-sm text-foreground">{codeGives(code)}, {codeCovers(code).toLowerCase()}</span>
      <span className="text-xs text-muted-foreground">{codeLimits(code)}{code.creator ? `, ${code.creator}` : ""}</span>
    </button>
  );
}

/**
 * A code opened from the list: read again with what it covers, named, then edited. Keyed by the code only, so
 * switching it on or off (a new version) keeps what is typed and the next save goes over the new version.
 */
function OpenCode({ id, editable, onClose }: { id: string; editable: boolean; onClose: () => void }) {
  const detail = useDiscountCode(id);
  if (!detail.data) return null;
  return <DiscountSheet key={detail.data.id} code={detail.data} open editable={editable} onOpenChange={(o) => !o && onClose()} />;
}

/**
 * Discounts (Phase 7, step 7a): redeem codes, a percent or an amount off the pieces they cover. Live when saved,
 * switched off at once, never deleted. Owners and admins change them; everyone else reads.
 */
export function DiscountsView() {
  const { can } = useSession();
  const editable = can("price.change");
  const codes = useDiscountCodes();
  const [open, setOpen] = useState<string | null>(null);
  const [making, setMaking] = useState(0);
  return (
    <>
      <PageHeader
        title="Discounts"
        description="Codes shoppers type in the bag or arrive with in a link. A code is live as soon as it is saved, and stops the moment it is switched off."
        action={
          editable ? (
            <Button type="button" className="h-11 gap-2 sm:h-9" onClick={() => setMaking((n) => n + 1)}>
              <Plus aria-hidden strokeWidth={1.5} />
              New code
            </Button>
          ) : null
        }
      />
      {!editable ? <p className="mb-4 text-sm text-muted-foreground">Only owners and admins change prices and codes.</p> : null}
      {codes.isPending ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={COLUMNS.length} />
        </div>
      ) : codes.error ? (
        <p role="alert" className="text-sm text-danger">{errorMessage(codes.error)}</p>
      ) : codes.data.items.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={BadgePercent} title="No codes yet" text={editable ? "Make the first with New code: a percent or an amount off, for every product or chosen ones." : "Codes appear here once an owner or admin makes one."} />
        </div>
      ) : (
        <EntityTable label="Codes" columns={COLUMNS} rows={codes.data.items} rowKey={(c) => c.id} renderCard={(c) => <CodeCard code={c} onOpen={() => setOpen(c.id)} />} onRowClick={(c) => setOpen(c.id)} />
      )}
      {open ? <OpenCode id={open} editable={editable} onClose={() => setOpen(null)} /> : null}
      {making > 0 ? <DiscountSheet key={`new-${making}`} code={null} open editable={editable} onOpenChange={(o) => !o && setMaking(0)} /> : null}
    </>
  );
}
