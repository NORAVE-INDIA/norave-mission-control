"use client";

import { CornerDownRight, ScanBarcode, Search as SearchIcon, X, type LucideIcon } from "lucide-react";
import { usePathname, useRouter } from "next/navigation";
import { memo, useEffect, useId, useMemo, useRef, useState, type ReactNode } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { NAV } from "@/components/shell/nav";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { findResult, lookupBarcode } from "@/features/catalog/lib/find-barcode";
import { useDebouncedValue } from "@/hooks/use-debounced-value";
import { ApiError, errorMessage } from "@/lib/api/client";
import { groupedBarcode, readBarcode } from "@/lib/barcode";
import { cn } from "@/lib/utils";

import { useSearch } from "../api/hooks";
import { iconForHref, KIND_ICON } from "../lib/icons";
import { SEARCH_EVENT, openSearch, type SearchAsk } from "../lib/open-search";
import { keyboardOrder, searchPages, type HerePart, type SearchRow } from "../lib/page-search";

const W = ["w-[55%]", "w-[70%]", "w-[48%]", "w-[65%]"];
const BARCODE_ROW = "barcode";

/** The cards of the page open now, read from the page: any section with its own heading is found without a list. */
function partsHere(): HerePart[] {
  return [...document.querySelectorAll<HTMLElement>("section[id][aria-labelledby]")]
    .map((s) => ({ id: s.id, title: document.getElementById(s.getAttribute("aria-labelledby") ?? "")?.textContent?.trim() ?? "" }))
    .filter((p) => p.title);
}

type Group = { kind: string; label: string; rows: SearchRow[] };

/**
 * The search bar (Phase 1): Ctrl or Cmd K, the top bar's Search, or a handheld scanner opens it. It finds pages and the
 * cards inside them, and every kind of record the person may see, close spellings included, each record with the
 * parts of it that matched nested under it. A barcode typed or scanned opens its product.
 */
export function SearchBar() {
  const router = useRouter();
  const pathname = usePathname();
  const { can } = useSession();
  const listId = useId();
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [active, setActive] = useState(0);
  const [said, setSaid] = useState("");
  const [scanning, setScanning] = useState(false);
  const [here, setHere] = useState<{ path: string; parts: HerePart[] }>({ path: "", parts: [] });
  const latest = useRef(0);
  // Opened straight to the camera (the top bar's Scan): closing the camera closes everything, not an empty search.
  const scanOnly = useRef(false);
  const q = useDebouncedValue(text, 140);
  const records = useSearch(q);

  const go = (href: string) => {
    setOpen(false);
    router.push(href);
  };
  // A barcode opens its product; one that opens nothing says why, in the bar. Only the latest look up may act.
  const findCode = async (code: string) => {
    const mine = ++latest.current;
    setSaid("Looking up the barcode");
    try {
      const r = findResult(await lookupBarcode(code));
      if (mine !== latest.current) return;
      if ("open" in r) go(r.open);
      else setSaid(r.say);
    } catch (e) {
      if (mine !== latest.current) return;
      setSaid(e instanceof ApiError && e.status === 404 ? "No size has this barcode yet." : errorMessage(e));
    }
  };
  const findRef = useRef(findCode);
  useEffect(() => {
    findRef.current = findCode;
  });

  useEffect(() => {
    const onAsk = (e: Event) => {
      const ask = (e as CustomEvent<SearchAsk>).detail ?? {};
      latest.current++;
      setHere({ path: window.location.pathname, parts: partsHere() });
      setText(ask.code ?? ask.text ?? "");
      setActive(0);
      setSaid(ask.note ?? "");
      scanOnly.current = !!ask.scan;
      setScanning(!!ask.scan);
      setOpen(true);
      if (ask.code) void findRef.current(ask.code);
    };
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && !e.altKey && e.key.toLowerCase() === "k") {
        e.preventDefault();
        openSearch();
      }
    };
    window.addEventListener(SEARCH_EVENT, onAsk);
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener(SEARCH_EVENT, onAsk);
      window.removeEventListener("keydown", onKey);
    };
  }, []);
  // Leaving the page (Back, a link) closes the bar, so it never covers the page it opened.
  const [openedOn, setOpenedOn] = useState(pathname);
  if (openedOn !== pathname) {
    setOpenedOn(pathname);
    if (open) setOpen(false);
  }

  const code = useMemo(() => {
    const t = text.trim();
    return /^[\d\s-]{12,}$/.test(t) ? readBarcode(t).code : "";
  }, [text]);
  // Both the box and the paused text, so a reopened bar never shows the last search for a moment.
  const typed = text.trim().length >= 2 && q.trim().length >= 2;
  const groups = useMemo(() => {
    const out: Group[] = [];
    if (code) out.push({ kind: BARCODE_ROW, label: "Barcode", rows: [{ id: BARCODE_ROW, title: `Open the size with barcode ${groupedBarcode(code)}`, subtitle: "Products", href: "", children: [] }] });
    const pages = typed ? searchPages(q, NAV, can, here) : [];
    if (pages.length) out.push({ kind: "pages", label: "Pages", rows: pages });
    if (typed) for (const g of records.data?.groups ?? []) out.push({ kind: g.kind, label: g.label, rows: g.hits });
    return out;
  }, [code, typed, q, can, here, records.data]);
  const { flat, places } = useMemo(() => keyboardOrder(groups), [groups]);
  const at = Math.min(active, Math.max(flat.length - 1, 0));

  const choose = (row: SearchRow) => {
    if (row.id === BARCODE_ROW) void findCode(code);
    else go(row.href);
  };
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (!flat.length) return;
      const next = (at + (e.key === "ArrowDown" ? 1 : -1) + flat.length) % flat.length;
      setActive(next);
      document.getElementById(`${listId}-${next}`)?.scrollIntoView?.({ block: "nearest" });
    } else if (e.key === "Enter" && flat[at]) {
      e.preventDefault();
      choose(flat[at]);
    }
  };

  // Still loading this text, or showing the last text's answer while it loads: never "nothing matches" yet.
  const waiting = typed && (records.isPending || records.isPlaceholderData);
  return (
    <>
      <Dialog open={open && !scanning} onOpenChange={(o) => !o && setOpen(false)}>
        <DialogContent
          showCloseButton={false}
          className="top-3 max-h-[min(36rem,calc(100dvh-1.5rem))] translate-y-0 grid-rows-[auto_auto_minmax(0,1fr)_auto] gap-0 overflow-hidden p-0 data-open:animate-none data-closed:animate-none sm:top-[12vh] sm:max-w-xl"
        >
          <DialogTitle className="sr-only">Search Mission Control</DialogTitle>
          <div className="flex items-center gap-2 border-b border-border pl-4 pr-1">
            <SearchIcon aria-hidden className="size-4 shrink-0 text-muted-foreground" strokeWidth={1.5} />
            <input
              autoFocus
              role="combobox"
              aria-expanded={flat.length > 0}
              aria-controls={listId}
              aria-activedescendant={flat.length ? `${listId}-${at}` : undefined}
              aria-label="Search products, orders, people or pages"
              placeholder="Search products, orders, people or pages"
              value={text}
              onChange={(e) => {
                setText(e.target.value);
                setActive(0);
                setSaid("");
              }}
              onKeyDown={onKeyDown}
              className="h-14 min-w-0 flex-1 bg-transparent text-base text-foreground outline-none placeholder:text-muted-foreground sm:h-12 sm:text-sm"
            />
            <button
              type="button"
              onClick={() => {
                scanOnly.current = false;
                setScanning(true);
              }}
              className="inline-flex size-11 shrink-0 items-center justify-center text-muted-foreground hover:text-foreground"
              aria-label="Scan a barcode"
            >
              <ScanBarcode aria-hidden className="size-5" strokeWidth={1.5} />
            </button>
            {/* A visible way out: Esc works too, but a phone has no Esc and no hint. */}
            <button
              type="button"
              onClick={() => setOpen(false)}
              className="inline-flex size-11 shrink-0 items-center justify-center text-muted-foreground hover:text-foreground"
              aria-label="Close search"
            >
              <X aria-hidden className="size-5" strokeWidth={1.5} />
            </button>
          </div>
          <p role="status" aria-live="polite" className={cn("px-4 text-sm text-foreground", said && "border-b border-border py-3")}>
            {said}
          </p>
          <div id={listId} role="listbox" aria-label="Results" className="min-h-0 overflow-y-auto overscroll-contain py-2">
            {records.isError && typed ? (
              <Hint>Search could not reach Mission Control just now. Try again in a moment.</Hint>
            ) : !typed && !code ? (
              <Hint>Type a name, an order number, a SKU or a barcode. Close spellings are found too.</Hint>
            ) : waiting && !groups.length ? (
              <SearchSkeleton />
            ) : !groups.length && !records.data?.incomplete ? (
              <Hint>Nothing matches &ldquo;{q.trim()}&rdquo;.</Hint>
            ) : !groups.length ? (
              <Hint>Nothing found yet. Some lists were slow to answer, so try again in a moment.</Hint>
            ) : (
              groups.map((g, gi) => (
                <div key={g.kind} role="group" aria-label={g.label} className="pb-1">
                  <p className="px-4 pt-2 pb-1 text-[11px] font-medium tracking-[0.18em] text-muted-foreground uppercase">{g.label}</p>
                  {g.rows.map((r, ri) => {
                    const place = places[gi][ri];
                    const icon = g.kind === "pages" ? iconForHref(r.href) : (KIND_ICON[g.kind] ?? SearchIcon);
                    return (
                      <div key={r.id}>
                        <Row id={`${listId}-${place.at}`} row={r} icon={icon} lit={place.at === at} onPick={choose} onHover={() => setActive(place.at)} />
                        {r.children.map((c, ci) => (
                          <Row key={c.id} id={`${listId}-${place.children[ci]}`} row={c} icon={CornerDownRight} nested lit={place.children[ci] === at} onPick={choose} onHover={() => setActive(place.children[ci])} />
                        ))}
                      </div>
                    );
                  })}
                </div>
              ))
            )}
          </div>
          {typed && records.data?.incomplete ? (
            <p className="border-t border-border px-4 py-2 text-xs text-muted-foreground">Some lists were slow to answer, so this may not be everything. Try again in a moment.</p>
          ) : null}
          <p className="hidden border-t border-border px-4 py-2 text-xs text-muted-foreground sm:block">↑ ↓ to move · Enter to open · Esc to close</p>
        </DialogContent>
      </Dialog>
      <BarcodeScanner
        open={scanning}
        title="Find by barcode"
        onClose={() => {
          setScanning(false);
          if (scanOnly.current) setOpen(false);
        }}
        onRead={(c) => {
          scanOnly.current = false;
          setScanning(false);
          setText(c);
          void findCode(c);
        }}
      />
    </>
  );
}

type RowProps = { id: string; row: SearchRow; icon: LucideIcon; nested?: boolean; lit: boolean; onPick: (r: SearchRow) => void; onHover: () => void };

/** One result. A nested row (a size of a product, a card of a page) sits indented under its parent on a thin rule. */
const Row = memo(function Row({ id, row, icon: Icon, nested, lit, onPick, onHover }: RowProps) {
  return (
    <div
      id={id}
      role="option"
      aria-selected={lit}
      onMouseMove={onHover}
      onClick={() => onPick(row)}
      className={cn("flex min-h-11 cursor-pointer items-center gap-3 py-1.5 pr-4 text-sm text-foreground", nested ? "ml-6 border-l border-border pl-3" : "pl-4", lit && "bg-muted")}
    >
      <Icon aria-hidden className="size-4 shrink-0 text-muted-foreground" strokeWidth={1.5} />
      <span className="grid min-w-0 flex-1">
        <span className="truncate">{row.title}</span>
        {row.subtitle ? <span className="truncate text-xs text-muted-foreground">{row.subtitle}</span> : null}
      </span>
      {lit ? <span aria-hidden className="hidden text-xs text-muted-foreground sm:inline">Enter</span> : null}
    </div>
  );
});

function Hint({ children }: { children: ReactNode }) {
  return <p className="px-4 py-6 text-center text-sm text-muted-foreground">{children}</p>;
}

/** Loading rows shaped like the results: a group label, then rows with a title and a line under it. */
export function SearchSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-3 px-4 py-2">
      <Skeleton className="h-3 w-16" />
      {W.map((w) => (
        <div key={w} className="flex items-center gap-3">
          <Skeleton className="size-4 shrink-0" />
          <div className="grid flex-1 gap-1.5">
            <Skeleton className={cn("h-3.5", w)} />
            <Skeleton className="h-3 w-[40%]" />
          </div>
        </div>
      ))}
    </div>
  );
}
