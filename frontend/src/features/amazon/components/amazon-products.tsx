"use client";

import { NewsElsewhere, RowDot } from "@/features/news/components/news-bits";
import { PackageSearch } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { memo, useCallback, useMemo } from "react";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Pagination } from "@/components/shared/pagination";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";

import { useAmazonProducts } from "../api/hooks";
import type { AmazonProductRow } from "../api/schemas";
import { sizesText } from "../lib/text";
import { useListParams } from "../lib/use-list-params";
import { StateBadge } from "./state-badge";

const STATES = [
  { value: "", label: "All" },
  { value: "differs", label: "Differs" },
  { value: "match", label: "Matches" },
  { value: "not_on_amazon", label: "Not on Amazon" },
] as const;

const Differences = memo(function Differences({ row }: { row: AmazonProductRow }) {
  if (row.differences.length === 0) return <span className="text-sm text-muted-foreground">{sizesText(row.differing_sizes, row.missing_sizes)}</span>;
  return (
    <span className="flex flex-wrap gap-1.5">
      {row.differences.map((d) => (
        <span key={d.key} className="border border-danger/40 px-1.5 py-0.5 text-xs text-danger">
          {d.label}
        </span>
      ))}
    </span>
  );
});

function NameLink({ row }: { row: AmazonProductRow }) {
  return (
    <span className="flex items-center gap-2">
      <Link href={`/amazon/products/${row.product_id}`} className="font-medium text-foreground underline-offset-4 hover:underline">
        {row.name}
      </Link>
      <RowDot tab="/amazon" row={row.product_id} />
    </span>
  );
}

/** The products of the latest check, filtered by what they found. The address holds the filter and page. */
export function AmazonProducts({ hasCheck, canCheck, onUpload }: { hasCheck: boolean; canCheck: boolean; onUpload: () => void }) {
  const router = useRouter();
  const { params, page, size, go } = useListParams();
  const state = STATES.some((s) => s.value === params.get("state")) ? (params.get("state") ?? "") : "";
  const list = useAmazonProducts(state, page, size);
  const open = useCallback((r: AmazonProductRow) => router.push(`/amazon/products/${r.product_id}`), [router]);

  const columns = useMemo<Column<AmazonProductRow>[]>(
    () => [
      { id: "name", header: "Product", cell: (r) => <NameLink row={r} /> },
      { id: "state", header: "State", cell: (r) => <StateBadge state={r.state} /> },
      { id: "diff", header: "What differs", cell: (r) => <Differences row={r} /> },
      { id: "sizes", header: "Sizes", className: "text-right tabular-nums", cell: (r) => <span className="text-sm">{r.sizes}</span> },
    ],
    [],
  );

  if (!hasCheck && !list.isPending) {
    return (
      <EmptyState
        icon={PackageSearch}
        title="No check yet"
        text="Upload the All Listings Report from Seller Central, or connect Amazon in Integrations, to see how the store compares."
        action={canCheck ? <Button className="h-11 px-4 sm:h-9" onClick={onUpload}>Upload report</Button> : undefined}
      />
    );
  }

  return (
    <div className="grid gap-4">
      <Tabs value={state} onValueChange={(v) => go({ state: v, page: "" })}>
        <TabsList aria-label="Products by what the check found">
          {STATES.map((s) => (
            <TabsTab key={s.value} value={s.value}>
              {s.label}
            </TabsTab>
          ))}
        </TabsList>
      </Tabs>
      {list.data ? <NewsElsewhere tab="/amazon" shown={list.data.items.map((r) => r.product_id)} onOpen={(id) => router.push(`/amazon/products/${id}`)} /> : null}
      {list.isPending ? (
        <EntityTableSkeleton columns={4} />
      ) : list.error ? (
        <LoadFailed icon={PackageSearch} title="The products did not load" error={list.error} onRetry={() => void list.refetch()} />
      ) : list.data.items.length === 0 ? (
        <EmptyState
          icon={PackageSearch}
          title="Nothing here"
          text="No product of the last check is in this group."
          action={
            state ? (
              <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ state: "", page: "" })}>
                Show every product
              </Button>
            ) : undefined
          }
        />
      ) : (
        <>
          <EntityTable
            label="Products compared with Amazon"
            columns={columns}
            rows={list.data.items}
            rowKey={(r) => r.product_id}
            onRowClick={open}
            renderCard={(r) => (
              <div className="grid gap-2">
                <NameLink row={r} />
                <StateBadge state={r.state} className="w-fit" />
                <Differences row={r} />
              </div>
            )}
          />
          <Pagination page={page} size={size} total={list.data.total} onPageChange={(p) => go({ page: String(p) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </>
      )}
    </div>
  );
}
