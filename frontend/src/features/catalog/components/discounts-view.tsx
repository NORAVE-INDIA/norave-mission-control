"use client";

import { BadgePercent, LayoutGrid, Plus, Ticket, Users, X } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Button, buttonVariants } from "@/components/ui/button";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { MarkAllSeen, NewsElsewhere, RowDot } from "@/features/news/components/news-bits";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type DiscountCode, useDiscountCode, useDiscountCodes } from "../api/discounts";
import { codeCovers, codeFor, codeGives, codeLimits, codeState, codeUses, mailWords } from "../lib/discount";
import { CreatorsView } from "./creators-view";
import { DiscountSheet } from "./discount-sheet";

/** A code as the list names it: a batch by how its codes start (7e2). */
function codeName(c: DiscountCode): string {
  return c.batch_size ? `${c.code}-…` : c.code;
}

function StateCell({ code }: { code: DiscountCode }) {
  const s = codeState(code, new Date());
  return <span className={s.on ? "text-sm text-foreground" : "text-sm text-muted-foreground"}>{s.label}</span>;
}

const COLUMNS: Column<DiscountCode>[] = [
  {
    id: "code",
    header: "Code",
    cell: (c) => (
      <span className="inline-flex items-center gap-2 font-mono text-sm tracking-wide text-foreground">
        {codeName(c)}
        <RowDot tab="/discounts" row={c.id} />
      </span>
    ),
  },
  {
    id: "gives",
    header: "Gives",
    cell: (c) => (
      <span className="grid text-sm">
        {codeGives(c)}
        {c.for_person ? <span className="text-xs text-muted-foreground">{codeFor(c)}</span> : null}
      </span>
    ),
  },
  { id: "covers", header: "Covers", cell: (c) => <span className="text-sm">{codeCovers(c)}</span> },
  { id: "limits", header: "Limits", cell: (c) => <span className="text-sm">{codeLimits(c)}</span> },
  { id: "uses", header: "Used", cell: (c) => <span className="text-sm tabular-nums">{codeUses(c)}</span> },
  { id: "state", header: "Now", cell: (c) => <StateCell code={c} /> },
  { id: "creator", header: "Creator", cell: (c) => <span className="text-sm">{c.creator || "The house"}</span> },
];

/** A code on a phone: the whole card opens it (the table's rows do the same on wider screens). */
function CodeCard({ code, onOpen }: { code: DiscountCode; onOpen: () => void }) {
  return (
    <button type="button" onClick={onOpen} className="grid w-full gap-1 text-left">
      <span className="flex items-baseline justify-between gap-3">
        <span className="inline-flex items-center gap-2 font-mono text-sm tracking-wide text-foreground">
          {codeName(code)}
          <RowDot tab="/discounts" row={code.id} />
        </span>
        <StateCell code={code} />
      </span>
      <span className="text-sm text-foreground">{codeGives(code)}, {codeCovers(code).toLowerCase()}</span>
      <span className="text-xs text-muted-foreground">{codeUses(code)}{code.creator ? `, ${code.creator}` : ""}{code.for_person ? `. ${codeFor(code)}` : ""}</span>
    </button>
  );
}

/**
 * A code opened from the list: read again with what it covers, named, then edited. Keyed by the code only, so
 * switching it on or off (a new version) keeps what is typed and the next save goes over the new version.
 */
type OpenProps = { id: string; listed?: DiscountCode; editable: boolean; onClose: () => void; onSaved: (saved: DiscountCode) => void };

function OpenCode({ id, listed, editable, onClose, onSaved }: OpenProps) {
  const detail = useDiscountCode(id);
  if (detail.error) {
    // A link to a code that is not there (or not readable) says so, with a way back to the list.
    return (
      <p role="alert" className="mt-4 flex flex-wrap items-center gap-x-3 text-sm text-danger">
        {errorMessage(detail.error)}
        <Button type="button" variant="link" className="h-11 px-0 sm:h-9" onClick={onClose}>
          Back to the codes
        </Button>
      </p>
    );
  }
  // Waits for the list too, so the sheet never says "Not used yet" of a used code for a moment.
  if (!detail.data || !listed) return null;
  // Uses and sales come with the list; the code itself is read again with what it covers.
  const code = { ...detail.data, uses: listed?.uses ?? 0, sales_paise: listed?.sales_paise };
  return <DiscountSheet key={code.id} code={code} open editable={editable} onOpenChange={(o) => !o && onClose()} onSaved={onSaved} />;
}

/** After a save that kept a code for a shopper: whether they were emailed. Stays until closed, as a missed email needs
 * someone to tell them. */
function MailNote({ code, onClose }: { code: DiscountCode | null; onClose: () => void }) {
  return (
    <div role="status" aria-live="polite" className={code ? cn("mb-4 flex items-start gap-2 border bg-surface py-1 pl-4 pr-1 text-sm", code.email_problem ? "border-danger" : "border-border") : "sr-only"}>
      {code ? (
        <>
          <p className="flex-1 py-2">{mailWords(code)}</p>
          <Button type="button" variant="ghost" size="icon" aria-label="Close the note" className="size-11 shrink-0 sm:size-8" onClick={onClose}>
            <X aria-hidden strokeWidth={1.5} />
          </Button>
        </>
      ) : null}
    </div>
  );
}

const VIEWS = [
  { value: "codes", label: "Codes", icon: Ticket },
  { value: "creators", label: "Creators", icon: Users },
] as const;

/**
 * Discounts (Phase 7, steps 7a and 7e): redeem codes, a percent or an amount off the pieces they cover, with how often
 * each was used; and Creators, the people codes are made for. Live when saved, switched off at once, never deleted.
 * Owners and admins change them; everyone else reads. The open code and the view live in the address (replaced, not
 * added, as every list setting is), so search and links can open them.
 */
export function DiscountsView() {
  const { can } = useSession();
  const editable = can("price.change");
  const money = can("money.view");
  const codes = useDiscountCodes();
  const { params, go } = useListParams();
  const open = params.get("code");
  const view = params.get("view") === "creators" ? "creators" : "codes";
  const only = params.get("creator") ?? "";
  const setOpen = (id: string | null) => go({ code: id ?? "" });
  const [making, setMaking] = useState(0);
  const [mailed, setMailed] = useState<DiscountCode | null>(null);
  const saved = (c: DiscountCode) => setMailed(c.emailed_to || c.email_problem ? c : null);
  const items = codes.data?.items ?? [];
  return (
    <>
      <PageHeader
        title="Discounts"
        description="Codes shoppers type in the bag or arrive with in a link. A code is live as soon as it is saved, and stops the moment it is switched off."
        action={
          <div className="flex flex-wrap items-center gap-2">
            <MarkAllSeen tab="/discounts" />
            {editable ? (
              <Button type="button" className="h-11 gap-2 sm:h-9" onClick={() => setMaking((n) => n + 1)}>
                <Plus aria-hidden strokeWidth={1.5} />
                New code
              </Button>
            ) : null}
            {editable ? (
              <Link href="/discounts/by-product" className={buttonVariants({ variant: "outline", className: "h-11 gap-2 sm:h-9" })}>
                  <LayoutGrid aria-hidden strokeWidth={1.5} />
                  Code by product
                </Link>
            ) : null}
          </div>
        }
      />
      <ChoiceToggle label="Show" options={VIEWS} value={view} onChange={(v) => go({ view: v === "codes" ? "" : v, creator: "", code: "" })} className="mb-4 max-w-xs" />
      {!editable ? <p className="mb-4 text-sm text-muted-foreground">Only owners and admins change prices and codes.</p> : null}
      <MailNote code={mailed} onClose={() => setMailed(null)} />
      {codes.isPending ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={COLUMNS.length} />
        </div>
      ) : codes.error ? (
        <div className="border border-border">
          <LoadFailed icon={BadgePercent} title="The codes did not load" error={codes.error} onRetry={() => void codes.refetch()} />
        </div>
      ) : view === "creators" ? (
        <CreatorsView codes={items} money={money} only={only} onOpen={setOpen} onShowAll={() => go({ creator: "" })} />
      ) : codes.data.items.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={BadgePercent} title="No codes yet" text={editable ? "Make the first with New code: a percent or an amount off, for every product or chosen ones." : "Codes appear here once an owner or admin makes one."} action={editable ? <Button className="h-11 px-4 sm:h-9" onClick={() => setMaking((n) => n + 1)}>New code</Button> : undefined} />
        </div>
      ) : (
        <>
          <NewsElsewhere tab="/discounts" shown={items.map((c) => c.id)} onOpen={setOpen} />
          <EntityTable label="Codes" columns={COLUMNS} rows={codes.data.items} rowKey={(c) => c.id} renderCard={(c) => <CodeCard code={c} onOpen={() => setOpen(c.id)} />} onRowClick={(c) => setOpen(c.id)} />
        </>
      )}
      {open ? <OpenCode id={open} listed={items.find((c) => c.id === open)} editable={editable} onClose={() => setOpen(null)} onSaved={saved} /> : null}
      {making > 0 ? <DiscountSheet key={`new-${making}`} code={null} open editable={editable} onOpenChange={(o) => !o && setMaking(0)} onSaved={saved} /> : null}
    </>
  );
}
