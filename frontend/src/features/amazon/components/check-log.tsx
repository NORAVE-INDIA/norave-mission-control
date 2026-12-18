"use client";

import { History } from "lucide-react";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Pagination } from "@/components/shared/pagination";
import { formatStamp } from "@/lib/format";

import { useAmazonChecks } from "../api/hooks";
import type { AmazonCheck } from "../api/schemas";
import { sourceText } from "../lib/text";
import { useListParams } from "../lib/use-list-params";

function Result({ c }: { c: AmazonCheck }) {
  if (c.status === "failed") return <span className="text-sm text-danger">Failed. {c.error}</span>;
  return (
    <span className="text-sm">
      {c.differing} of {c.products} products need a look
    </span>
  );
}

const COLUMNS: Column<AmazonCheck>[] = [
  { id: "when", header: "When", cell: (c) => <span className="text-sm whitespace-nowrap">{formatStamp(c.created_at)}</span> },
  { id: "source", header: "Source", cell: (c) => <span className="text-sm wrap-anywhere">{sourceText(c)}</span> },
  { id: "by", header: "By", cell: (c) => <span className="text-sm text-muted-foreground">{c.created_by_name || "Automatic"}</span> },
  { id: "result", header: "Result", cell: (c) => <Result c={c} /> },
];

/** Every check, newest first, kept for 90 days. */
export function CheckLog() {
  const { page, size, go } = useListParams();
  const checks = useAmazonChecks(page, size);
  if (checks.isPending) return <EntityTableSkeleton columns={4} />;
  if (checks.error) return <LoadFailed icon={History} title="The check log did not load" error={checks.error} onRetry={() => void checks.refetch()} />;
  if (checks.data.items.length === 0) return <EmptyState icon={History} title="No checks yet" text="Each upload and each read from Amazon shows here for 90 days." />;
  return (
    <div className="grid gap-4">
      <EntityTable
        label="Amazon checks"
        columns={COLUMNS}
        rows={checks.data.items}
        rowKey={(c) => c.id}
        renderCard={(c) => (
          <div className="grid gap-1">
            <span className="text-sm font-medium">{formatStamp(c.created_at)}</span>
            <span className="text-sm text-muted-foreground wrap-anywhere">
              {sourceText(c)}
              {c.created_by_name ? `, by ${c.created_by_name}` : ""}
            </span>
            <Result c={c} />
          </div>
        )}
      />
      <Pagination page={page} size={size} total={checks.data.total} onPageChange={(p) => go({ page: String(p) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
    </div>
  );
}
