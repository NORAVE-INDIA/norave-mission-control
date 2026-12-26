"use client";

import { Check, FileText, Globe, House, Layers, Link2, Package, Search, TriangleAlert, type LucideIcon } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { memo, useId, useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useLinkTargets } from "@/features/site/api/hooks";
import { duration, ease } from "@/lib/motion";
import type { LinkTarget } from "@/features/site/api/schemas";
import { cn } from "@/lib/utils";

import { EmptyState, LoadFailed } from "./empty-state";
import type { fieldProps } from "./form-field";

const GROUPS: { kind: LinkTarget["kind"]; label: string; icon: LucideIcon }[] = [
  { kind: "page", label: "Store pages", icon: House },
  { kind: "content", label: "Pages", icon: FileText },
  { kind: "category", label: "Categories", icon: Layers },
  { kind: "product", label: "Products", icon: Package },
];
const ICON = Object.fromEntries(GROUPS.map((g) => [g.kind, g.icon])) as Record<LinkTarget["kind"], LucideIcon>;
const OUTSIDE = /^https:\/\/[^\s/]+\.[^\s]+$/;

/** The store page part of an address: no #part and no ?query, no slash at the end (the home page stays "/"). */
export function pagePath(href: string): string {
  const path = href.split(/[?#]/)[0];
  return path.length > 1 ? path.replace(/\/+$/, "") : path;
}

/** Which listed page an address leads to, if any. */
export function findTarget(targets: readonly LinkTarget[], href: string): LinkTarget | undefined {
  const path = pagePath(href);
  return targets.find((t) => t.href === path);
}

function Thumb({ target, icon: Icon }: { target?: LinkTarget; icon: LucideIcon }) {
  return (
    <span aria-hidden className="flex size-10 shrink-0 items-center justify-center overflow-hidden bg-surface-strong ring-1 ring-border">
      {target?.thumb_url ? (
        // Served from the media bucket, already resized.
        // eslint-disable-next-line @next/next/no-img-element
        <img src={target.thumb_url} alt="" width={40} height={40} loading="lazy" decoding="async" className="size-full object-cover" />
      ) : (
        <Icon strokeWidth={1.5} className="size-4 text-muted-foreground" />
      )}
    </span>
  );
}

type RowProps = { target: LinkTarget; chosen: boolean; plain: boolean; onPick: (href: string, label?: string) => void };

const Row = memo(function Row({ target, chosen, plain, onPick }: RowProps) {
  return (
    <li>
      <button
        type="button"
        aria-pressed={chosen}
        onClick={() => onPick(target.href, target.label)}
        className="flex min-h-14 w-full items-center gap-3 px-4 py-2 text-left outline-none transition-[background-color,transform] duration-150 ease-out hover:bg-surface focus-visible:bg-surface focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset active:scale-[0.99] sm:px-5"
      >
        <Thumb target={target} icon={ICON[target.kind]} />
        <span className="grid min-w-0 flex-1">
          <span className="truncate text-sm text-foreground">{target.label}</span>
          {plain ? null : <span className="truncate text-xs text-muted-foreground">{target.href}</span>}
        </span>
        {chosen ? <Check aria-label="Chosen" strokeWidth={2} className="size-4 shrink-0 text-foreground" /> : null}
      </button>
    </li>
  );
});

function ListSkeleton() {
  return (
    <div aria-busy aria-label="Loading the store pages" className="grid gap-1 p-4 sm:px-5">
      {Array.from({ length: 7 }, (_, i) => (
        <div key={i} className="flex items-center gap-3 py-2">
          <Skeleton className="size-10" />
          <div className="grid flex-1 gap-1.5">
            <Skeleton className={cn("h-3.5", skeletonWidth(i))} />
            <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
          </div>
        </div>
      ))}
    </div>
  );
}

type BodyProps = { value: string; optional: boolean; outside: boolean; products: boolean; onPick: (href: string, label?: string) => void };

/** What is inside the picker. Mounted only while open, so every opening starts with an empty search. */
function PickerBody({ value, optional, outside, products, onPick }: BodyProps) {
  const [q, setQ] = useState("");
  const [typed, setTyped] = useState(value.startsWith("https://") ? value : "");
  const ids = { search: useId(), outside: useId() };
  const list = useLinkTargets(true);
  const chosen = list.data ? findTarget(list.data.items, value)?.href : undefined;
  const groups = useMemo(() => {
    const words = q.trim().toLowerCase();
    const items = (list.data?.items ?? []).filter((t) => !words || t.label.toLowerCase().includes(words) || t.href.includes(words));
    return GROUPS.filter((g) => !products || g.kind === "product")
      .map((g) => ({ ...g, items: items.filter((t) => t.kind === g.kind) }))
      .filter((g) => g.items.length > 0);
  }, [list.data, q, products]);
  const outsideOK = OUTSIDE.test(typed.trim());

  return (
    <>
      <div className="border-b border-border p-4 sm:px-5">
        <label htmlFor={ids.search} className="sr-only">
          {products ? "Search the products" : "Search the store pages"}
        </label>
        <div className="relative">
          <Search aria-hidden strokeWidth={1.5} className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input id={ids.search} autoFocus value={q} onChange={(e) => setQ(e.target.value)} placeholder={products ? "Search products" : "Search products, categories and pages"} autoComplete="off" className="h-11 pl-9 text-base sm:h-9 sm:text-sm" />
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        {list.isPending ? (
          <ListSkeleton />
        ) : list.isError ? (
          <LoadFailed icon={Link2} title="The store pages did not load" error={list.error} onRetry={() => void list.refetch()} />
        ) : groups.length === 0 ? (
          <EmptyState icon={Search} title="Nothing matches" text={`No ${products ? "product on the store" : "store page"} is called "${q.trim()}".`} />
        ) : (
          <div className="grid gap-2 py-2">
            {groups.map((g) => (
              <section key={g.kind} aria-labelledby={`${ids.search}-${g.kind}`}>
                <h3 id={`${ids.search}-${g.kind}`} className="tracking-label px-4 pt-2 pb-1 text-[0.65rem] uppercase text-muted-foreground sm:px-5">
                  {g.label}
                </h3>
                <ul>
                  {g.items.map((t) => (
                    <Row key={t.href} target={t} chosen={t.href === chosen} plain={products} onPick={onPick} />
                  ))}
                </ul>
              </section>
            ))}
          </div>
        )}
      </div>
      {outside || optional ? (
        <footer className="grid gap-3 border-t border-border bg-background p-4 pb-[max(1rem,env(safe-area-inset-bottom))] sm:px-5">
          {outside ? (
            <form
              className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end"
              onSubmit={(e) => {
                e.preventDefault();
                // The dialog sits in a portal, but React still hands its submit to a form around the field.
                e.stopPropagation();
                if (outsideOK) onPick(typed.trim());
              }}
            >
              <div className="grid gap-1.5">
                <label htmlFor={ids.outside} className="text-sm text-foreground">
                  Or an address outside the store
                </label>
                <Input id={ids.outside} value={typed} onChange={(e) => setTyped(e.target.value)} placeholder="https://" inputMode="url" autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
              </div>
              <Button type="submit" variant="outline" className="h-11 px-4 sm:h-9" disabled={!outsideOK}>
                <Globe aria-hidden strokeWidth={1.5} />
                Use this address
              </Button>
            </form>
          ) : null}
          {optional && value ? (
            <Button type="button" variant="ghost" className="h-11 justify-self-start px-3 sm:h-9" onClick={() => onPick("")}>
              {products ? "No piece" : "No link"}
            </Button>
          ) : null}
        </footer>
      ) : null}
    </>
  );
}

type StoreLinkFieldProps = {
  /** id, aria-invalid and aria-describedby from fieldProps, so the field's label and error belong to the button. */
  field: ReturnType<typeof fieldProps>;
  value: string;
  disabled?: boolean;
  /** The link may be left empty (the announcement bar), so the picker offers No link. */
  optional?: boolean;
  /** An https address outside the store may be used (menu, footer, announcement). */
  outside?: boolean;
  /** The readiness list jumps here by this name. */
  dataField?: string;
  /** Only the products on the store are offered (a featured section), and the words say product, not page. */
  products?: boolean;
  /** The page's name comes along when one is picked from the list, so a link's text can fill itself. */
  onChange: (href: string, label?: string) => void;
};

/**
 * Where a link goes, picked from the store's own pages instead of typed: the field shows the chosen page with its
 * photo and address, and warns when that page is no longer on the store (publishing refuses it too). Choose opens a
 * searchable list of the store pages, the pages made in Pages, the categories and the products on the store.
 */
export function StoreLinkField({ field, value, disabled, optional = false, outside = false, dataField, products = false, onChange }: StoreLinkFieldProps) {
  const [open, setOpen] = useState(false);
  // Read with the page, so the chosen page shows its name and photo, and a page gone from the store is flagged.
  const list = useLinkTargets(value.startsWith("/"));
  const target = list.data ? findTarget(list.data.items, value) : undefined;
  const isOutside = value.startsWith("https://");
  const missing = value.startsWith("/") && list.data !== undefined && !target;
  const title = target?.label ?? (isOutside ? value.replace(/^https:\/\//, "").split("/")[0] : value ? (products ? "A piece not on the store now" : value) : products ? "Choose a product" : "Choose a page");
  const sub = target ? (products ? "On the store" : target.href) : isOutside ? value : value ? (products ? "Choose another piece" : "Not on the store now") : optional ? (products ? "No piece" : "No link") : products ? "Pick the piece it shows" : "Pick where this link goes";
  return (
    <div className="grid gap-1.5">
      <button
        type="button"
        {...field}
        data-site-field={dataField}
        disabled={disabled}
        onClick={() => setOpen(true)}
        className={cn(
          "flex min-h-11 w-full min-w-0 items-center gap-3 border bg-background px-2 py-1.5 text-left outline-none transition-[border-color,transform] duration-150 ease-out hover:border-border-strong focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.99] disabled:cursor-not-allowed disabled:opacity-50 sm:min-h-9",
          missing || field["aria-invalid"] ? "border-danger" : "border-input",
        )}
      >
        {/* A newly chosen page fades in, so the change is seen. */}
        <motion.span key={value} initial={{ opacity: 0 }} animate={{ opacity: 1 }} transition={{ duration: duration.fast, ease }} className="flex min-w-0 flex-1 items-center gap-3">
          <Thumb target={target} icon={target ? ICON[target.kind] : isOutside ? Globe : Link2} />
          <span className="grid min-w-0 flex-1">
            <span className={cn("truncate text-sm", value ? "text-foreground" : "text-muted-foreground")}>{title}</span>
            <span className={cn("truncate text-xs", missing ? "text-danger" : "text-muted-foreground")}>{sub}</span>
          </span>
        </motion.span>
        {disabled ? null : <span className="shrink-0 px-2 text-xs font-medium text-foreground">{value ? "Change" : "Choose"}</span>}
      </button>
      <AnimatePresence initial={false}>
        {missing ? (
          <motion.p key="missing" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: duration.fast, ease }} className="flex items-start gap-1.5 text-xs text-danger">
            <TriangleAlert aria-hidden strokeWidth={1.5} className="mt-px size-3.5 shrink-0" />
            {products ? (optional ? "This piece is not on the store now. Choose another piece." : "This piece is not on the store now, so the page cannot be published with it. Choose another piece.") : `${value} is not on the store now, so shoppers would land on a missing page. Choose another page.`}
          </motion.p>
        ) : null}
      </AnimatePresence>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          showCloseButton
          className="top-auto bottom-0 left-0 flex h-[88dvh] w-full max-w-full translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-b-none p-0 max-sm:data-closed:slide-out-to-bottom-8 max-sm:data-open:slide-in-from-bottom-8 sm:top-1/2 sm:bottom-auto sm:left-1/2 sm:h-[min(40rem,calc(100dvh-4rem))] sm:max-w-xl sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-xl"
        >
          <header className="border-b border-border px-4 py-3 pr-12 sm:px-5">
            <DialogTitle className="font-display text-lg leading-snug">{products ? "Choose the product" : "Where this link goes"}</DialogTitle>
            <DialogDescription>{products ? "Only pieces on the store are listed." : "Only pages on the store are listed, so the link always lands."}</DialogDescription>
          </header>
          {open ? (
            <PickerBody
              value={value}
              optional={optional}
              outside={outside}
              products={products}
              onPick={(href, label) => {
                onChange(href, label);
                setOpen(false);
              }}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </div>
  );
}
