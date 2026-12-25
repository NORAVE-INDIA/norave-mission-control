"use client";

import { AnimatePresence, motion } from "motion/react";
import { ExternalLink, FileText, List, Search } from "lucide-react";
import { useMemo } from "react";

import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Panel } from "@/components/shared/panel";
import { PillGroup } from "@/components/shared/pill-group";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { env } from "@/lib/env";
import { duration, ease, easeInOut } from "@/lib/motion";

import type { GoogleRow } from "../api/schemas";
import { countOf, countText, pageRows } from "../lib/demand";
import { listOf, placeWords, rowHref, type GoogleList } from "../lib/google";
import { PanelPager, usePanelPage } from "./demand-tables";

const LIST_PILLS = [
  { value: "searches", label: "Searches", icon: Search },
  { value: "pages", label: "Pages", icon: FileText },
] as const;

const EMPTY: Record<GoogleList, string> = {
  searches: "Google keeps every search in these days private, because too few people typed them.",
  pages: "Google named no page in these days.",
};

/** A search or a page, opening Google's results for it or the page itself. */
function RowName({ list, row }: { list: GoogleList; row: GoogleRow }) {
  const href = rowHref(list, row, env.NEXT_PUBLIC_STORE_URL);
  if (!href) return <span className="block break-words text-sm text-foreground">{row.name}</span>;
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex min-h-11 min-w-0 max-w-full items-center gap-1.5 text-sm text-foreground underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-ring md:min-h-0"
    >
      <span className="min-w-0 break-words">{row.name}</span>
      <ExternalLink aria-hidden className="size-3.5 shrink-0 text-muted-foreground" strokeWidth={1.5} />
      <span className="sr-only">{list === "searches" ? "(opens Google)" : "(opens the store)"}</span>
    </a>
  );
}

const Figure = ({ children }: { children: React.ReactNode }) => <span className="text-sm tabular-nums text-foreground">{children}</span>;

function columnsOf(list: GoogleList): Column<GoogleRow>[] {
  return [
    { id: "name", header: list === "searches" ? "Search" : "Page", className: "w-1/2 max-w-[24rem]", cell: (r) => <RowName list={list} row={r} /> },
    { id: "shown", header: "Times shown", cell: (r) => <Figure>{countText(r.shown)}</Figure> },
    { id: "clicks", header: "Clicks", cell: (r) => <Figure>{countText(r.clicks)}</Figure> },
    { id: "place", header: "Average place", cell: (r) => <Figure>{placeWords(r.place)}</Figure> },
  ];
}

/** Every search and page Google named, most shown first, eight at a time. */
export function GoogleSearchTable({ searches, pages }: { searches: GoogleRow[] | undefined; pages: GoogleRow[] | undefined }) {
  const { params, go } = useListParams();
  const list = listOf(params.get("show"));
  const rows = list === "searches" ? searches : pages;
  const { page, setPage } = usePanelPage("gpage", rows?.length ?? 0);
  const columns = useMemo(() => columnsOf(list), [list]);
  return (
    <Panel
      id="google-list"
      title="Searches and pages"
      icon={List}
      stackAction
      description="Most shown first. Place 1 is the top of Google's first page."
      className="scroll-mt-20"
      action={<PillGroup label="List to show" options={LIST_PILLS} value={list} onChange={(v) => go({ show: v === "pages" ? v : "", gpage: "" })} />}
    >
      <div className="-m-4 sm:-m-5">
        <AnimatePresence mode="wait" initial={false}>
          <motion.div
            key={rows ? list : "loading"}
            initial={{ opacity: 0 }}
            animate={{ opacity: 1, transition: { duration: duration.menu, ease } }}
            exit={{ opacity: 0, transition: { duration: duration.fast, ease: easeInOut } }}
          >
            {!rows ? (
              <EntityTableSkeleton columns={4} />
            ) : rows.length === 0 ? (
              <p className="px-4 py-8 text-sm text-muted-foreground sm:px-5">{EMPTY[list]}</p>
            ) : (
              <EntityTable
                label={list === "searches" ? "Searches people typed" : "Pages Google showed"}
                columns={columns}
                rows={pageRows(rows, page)}
                rowKey={(r) => r.key}
                renderCard={(r) => (
                  <div className="grid gap-1">
                    <RowName list={list} row={r} />
                    <span className="flex flex-wrap gap-x-4 gap-y-1 text-xs tabular-nums text-muted-foreground">
                      <span>{`Shown ${countOf(r.shown, "time", "times")}`}</span>
                      <span>{countOf(r.clicks, "click", "clicks")}</span>
                      <span>{`Place ${placeWords(r.place)}`}</span>
                    </span>
                  </div>
                )}
              />
            )}
          </motion.div>
        </AnimatePresence>
        <PanelPager page={page} total={rows?.length ?? 0} onPage={setPage} />
      </div>
    </Panel>
  );
}
