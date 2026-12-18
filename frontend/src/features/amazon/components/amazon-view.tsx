"use client";

import { MarkAllSeen } from "@/features/news/components/news-bits";
import { CircleCheck, CircleOff, ListChecks, RefreshCw, TriangleAlert, Upload } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";

import { LoadFailed } from "@/components/shared/empty-state";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { useAmazonSummary, useCheckNow } from "../api/hooks";
import { sourceText } from "../lib/text";
import { AmazonProducts } from "./amazon-products";
import { CheckLog } from "./check-log";
import { UploadReportDialog } from "./upload-report-dialog";

const BUTTON = "h-11 px-4 sm:h-9";

/** The Amazon page: how the store compares with Amazon.in, product by product, and every check made. */
export function AmazonView() {
  const { can } = useSession();
  const canCheck = can("amazon.check");
  const summary = useAmazonSummary();
  const checkNow = useCheckNow();
  const [uploading, setUploading] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const tab = params.get("tab") === "checks" ? "checks" : "products";

  // Amazon is read again when the last read is over 6 hours old and this person may run a check.
  const autoRan = useRef(false);
  const stale = summary.data?.stale === true;
  useEffect(() => {
    if (!stale || !canCheck || autoRan.current) return;
    autoRan.current = true;
    checkNow.mutate();
  }, [stale, canCheck, checkNow]);

  const s = summary.data;
  const last = s?.last_check;
  const connected = s?.connected === true;

  return (
    <>
      <PageHeader
        title="Amazon"
        description="The store next to your Amazon.in listings, size by size. Nothing on Amazon changes from here."
        action={
          canCheck ? (
            <div className="flex flex-wrap gap-2">
              <MarkAllSeen tab="/amazon" />
              <Button variant="outline" className={BUTTON} onClick={() => setUploading(true)}>
                <Upload aria-hidden /> Upload report
              </Button>
              {connected ? (
                <Button className={BUTTON} disabled={checkNow.isPending} onClick={() => checkNow.mutate(undefined, { onSuccess: (c) => setNotice(`Checked. ${c.differing} of ${c.products} products need a look.`) })}>
                  <RefreshCw aria-hidden />
                  {checkNow.isPending ? "Reading Amazon" : "Check now"}
                </Button>
              ) : null}
            </div>
          ) : (
            <MarkAllSeen tab="/amazon" />
          )
        }
      />

      <div className="mb-5 grid gap-1 text-sm" aria-live="polite">
        {checkNow.isPending ? <p className="text-foreground">Reading your listings from Amazon. This takes a few seconds.</p> : null}
        {checkNow.error ? <p className="text-danger">{errorMessage(checkNow.error)}</p> : null}
        {notice ? <p className="text-foreground">{notice}</p> : null}
        {s ? (
          <p className="text-muted-foreground">
            {last ? `Last check ${formatStamp(last.created_at)}, ${sourceText(last, true)}${last.created_by_name ? ` by ${last.created_by_name}` : ""}.` : "No check yet."}{" "}
            {connected ? "Amazon is connected and read every 6 hours when this page is opened." : (
              <>
                Amazon is not connected yet, so checks come from an uploaded report.{" "}
                {can("integrations.view") ? (
                  <Link href="/integrations" className="text-foreground underline underline-offset-4">
                    Connect it in Integrations
                  </Link>
                ) : null}
              </>
            )}
          </p>
        ) : null}
      </div>

      {/* A summary that did not load says so, never tiles or a list reading "No check yet". */}
      {summary.error && !s ? (
        <LoadFailed icon={TriangleAlert} title="The Amazon check did not load" error={summary.error} onRetry={() => void summary.refetch()} />
      ) : (
        <>
          <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
            {summary.isPending ? (
              [0, 1, 2, 3].map((i) => <KpiTileSkeleton key={i} />)
            ) : (
              <>
                <KpiTile label="Products checked" icon={ListChecks} value={last ? String(s?.products ?? 0) : null} emptyText="No check yet" href={last ? "/amazon" : undefined} />
                <KpiTile label="Differ from Amazon" icon={TriangleAlert} value={last ? String(s?.differs ?? 0) : null} emptyText="No check yet" href={last ? "/amazon?state=differs" : undefined} />
                <KpiTile label="Match Amazon" icon={CircleCheck} value={last ? String(s?.match ?? 0) : null} emptyText="No check yet" href={last ? "/amazon?state=match" : undefined} />
                <KpiTile label="Not on Amazon" icon={CircleOff} value={last ? String(s?.not_on_amazon ?? 0) : null} emptyText="No check yet" href={last ? "/amazon?state=not_on_amazon" : undefined} />
              </>
            )}
          </div>
          <Tabs value={tab} onValueChange={(v) => router.replace(v === "checks" ? `${pathname}?tab=checks` : pathname, { scroll: false })}>
            <TabsList aria-label="Amazon views" className="mb-4">
              <TabsTab value="products">Products</TabsTab>
              <TabsTab value="checks">Check log</TabsTab>
            </TabsList>
          </Tabs>
          {tab === "checks" ? <CheckLog /> : <AmazonProducts hasCheck={Boolean(last)} canCheck={canCheck} onUpload={() => setUploading(true)} />}
        </>
      )}

      <UploadReportDialog open={uploading} onOpenChange={setUploading} onDone={(n) => setNotice(n === 0 ? "Report compared. Every product matches." : `Report compared. ${n} ${n === 1 ? "product needs" : "products need"} a look.`)} />
    </>
  );
}
