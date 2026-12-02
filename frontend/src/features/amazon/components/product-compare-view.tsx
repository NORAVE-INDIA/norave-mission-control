"use client";

import { NewsPart } from "@/features/news/components/news-bits";
import { ArrowLeft, PackageSearch } from "lucide-react";
import Link from "next/link";
import { useCallback, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { useAmazonProduct } from "../api/hooks";
import type { AmazonSize } from "../api/schemas";
import { sourceText } from "../lib/text";
import { useListParams } from "../lib/use-list-params";
import { AmazonSkuDialog } from "./amazon-sku-dialog";
import { CompareSkeleton } from "./compare-skeleton";
import { CheckHistory, shortCode } from "./check-history";
import { SizeCompare } from "./size-compare";

/** One product next to Amazon, size by size, with the history of checks beside it. The address holds the check. */
export function ProductCompareView({ id }: { id: string }) {
  const { can } = useSession();
  const { params, go } = useListParams();
  const check = params.get("check") ?? "";
  const view = useAmazonProduct(id, check);
  const [editing, setEditing] = useState<AmazonSize | null>(null);
  const pick = useCallback((c: string) => go({ check: c }), [go]);

  const back = (
    <Link href="/amazon" className="mb-4 inline-flex min-h-11 items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground">
      <ArrowLeft aria-hidden className="size-4" /> Amazon
    </Link>
  );
  if (view.isPending) return <>{back}<CompareSkeleton /></>;
  if (view.error) {
    const missing = view.error instanceof ApiError && view.error.status === 404;
    return (
      <>
        {back}
        <EmptyState icon={PackageSearch} title={missing ? "Not checked yet" : "Could not load"} text={missing ? "This product was not in a check yet. Publish it, then run a check from the Amazon page." : errorMessage(view.error)} />
      </>
    );
  }
  const v = view.data;
  const latest = v.history[0]?.check_id === v.check.id;
  return (
    <>
      {back}
      <PageHeader title={v.name} description={`Check ${shortCode(v.check.id)}, ${formatStamp(v.check.created_at)}, ${sourceText(v.check, true)}${v.check.created_by_name ? ` by ${v.check.created_by_name}` : ""}.`} />
      {!latest ? (
        <p className="mb-4 border border-border bg-surface px-4 py-3 text-sm" role="status">
          You are looking at an older check.{" "}
          <button type="button" className="min-h-11 underline underline-offset-4" onClick={() => go({ check: "" })}>
            Show the latest
          </button>
        </p>
      ) : null}
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]">
        <NewsPart row={id} part="differences" className="grid min-w-0 content-start gap-4">
          {v.sizes.map((s) => (
            <SizeCompare key={s.sku} size={s} canEdit={can("catalog.manage")} onEditSku={setEditing} />
          ))}
        </NewsPart>
        <CheckHistory rows={v.history} current={v.check.id} onPick={pick} />
      </div>
      {editing ? <AmazonSkuDialog size={editing} onClose={() => setEditing(null)} /> : null}
    </>
  );
}
