"use client";

import { History, ScrollText } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback } from "react";

import { AiReading } from "@/components/shared/ai-reading";
import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";

import { useAuditLog } from "../api/hooks";
import { DEFAULT_FILTERS, dateRangeBackwards, hasFilters, parseFilters, toSearch, type AuditFilters } from "../lib/filters";
import { auditFacts } from "../lib/sentence";
import { AuditFiltersBar } from "./audit-filters";
import { AuditListSkeleton, AuditRow } from "./audit-row";

/** Everything that changed in Mission Control. The address holds the page, size and filters. */
export function AuditView() {
  const { can } = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const filters = parseFilters(params);
  const log = useAuditLog(filters, can("audit.view"));

  const go = useCallback(
    (next: AuditFilters) => {
      const q = toSearch(next);
      router.replace(q ? `${pathname}?${q}` : pathname, { scroll: false });
    },
    [router, pathname],
  );
  // Changing a filter goes back to page one.
  const change = useCallback((patch: Partial<AuditFilters>) => go({ ...parseFilters(new URLSearchParams(window.location.search)), page: 1, ...patch }), [go]);
  const clear = useCallback(() => go({ ...DEFAULT_FILTERS, size: filters.size }), [go, filters.size]);

  const data = log.data;
  const pastEnd = data !== undefined && data.total > 0 && data.items.length === 0 && filters.page > 1;

  return (
    <>
      <PageHeader title="Audit log" description="Who changed what, and when. Nothing here can be edited or removed." />
      <Panel title="Activity" icon={History} description={data ? `${data.total} ${data.total === 1 ? "entry" : "entries"}` : undefined} className="[&>div]:p-0">
        <AuditFiltersBar filters={filters} onChange={change} onClear={clear} />
        {dateRangeBackwards(filters) ? (
          <EmptyState icon={ScrollText} title="Check the dates" text="The end date must not be before the start date." />
        ) : log.isPending ? (
          <AuditListSkeleton />
        ) : log.isError && !data ? (
          <EmptyState
            icon={ScrollText}
            title="The audit log did not load"
            text={errorMessage(log.error)}
            action={
              <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void log.refetch()}>
                Try again
              </Button>
            }
          />
        ) : data && data.items.length === 0 ? (
          pastEnd ? (
            <EmptyState
              icon={ScrollText}
              title="That page is past the end"
              action={
                <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ ...filters, page: 1 })}>
                  Go to the first page
                </Button>
              }
            />
          ) : hasFilters(filters) ? (
            <EmptyState
              icon={ScrollText}
              title="Nothing matches those filters"
              text="Try a different person, action or dates."
              action={
                <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={clear}>
                  Clear filters
                </Button>
              }
            />
          ) : (
            <EmptyState icon={ScrollText} title="Nothing has been recorded yet" text="Every sign in and every change will appear here." />
          )
        ) : data ? (
          <>
            <ul aria-label="Audit entries" aria-busy={log.isFetching} className={log.isFetching ? "opacity-70 transition-opacity" : "transition-opacity"}>
              {data.items.map((item) => (
                <AuditRow key={item.id} item={item} />
              ))}
            </ul>
            <Pagination page={filters.page} size={filters.size} total={data.total} onPageChange={(page) => go({ ...filters, page })} onSizeChange={(size) => go({ ...filters, size, page: 1 })} />
            <div className="border-t border-border p-4 sm:p-5">
              {/* While another page loads the old entries still show: nothing is read until the new ones arrive. */}
              <AiReading field="audit.read" facts={log.isPlaceholderData ? "" : auditFacts(data.items)} from="the entries above" intro="AI can say who did most and what changed on this page, from these entries only." />
            </div>
          </>
        ) : null}
      </Panel>
    </>
  );
}
