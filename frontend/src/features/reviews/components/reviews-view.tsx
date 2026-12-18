"use client";

import { Check, Clock, EyeOff, Layers, MessageSquareQuote } from "lucide-react";
import { useEffect, useState } from "react";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { PillGroup } from "@/components/shared/pill-group";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { MarkAllSeen, NewsElsewhere } from "@/features/news/components/news-bits";
import { ApiError } from "@/lib/api/client";

import { useReviews } from "../api/hooks";
import { type ReviewTab, reviewsQuery, TABS } from "../api/schemas";
import { ReviewCard } from "./review-card";

const TAB_WORDS: Record<ReviewTab, string> = { waiting: "Waiting", shown: "Shown", hidden: "Hidden", all: "All" };
const TAB_ICONS = { waiting: Clock, shown: Check, hidden: EyeOff, all: Layers } as const;
const EMPTY: Record<ReviewTab, string> = {
  waiting: "When a buyer writes or changes a review, it waits here until someone reads it.",
  shown: "Approved reviews show here and on the store.",
  hidden: "Hidden reviews stay here, with the reason the buyer reads.",
  all: "Buyers write reviews from their order page once a piece is delivered.",
};

/** A review card while the page loads: stars, the piece, the words, the line under it. */
export function ReviewsSkeleton() {
  return (
    <div aria-hidden className="grid gap-3">
      {[0, 1, 2].map((i) => (
        <div key={i} className="grid gap-3 border border-border p-4 sm:p-5">
          <Skeleton className="h-4 w-24" />
          <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
          <Skeleton className={`h-4 ${skeletonWidth(i + 1)}`} />
          <Skeleton className={`h-4 ${skeletonWidth(i + 2)}`} />
          <Skeleton className={`h-3 ${skeletonWidth(i + 3)}`} />
        </div>
      ))}
    </div>
  );
}

/**
 * Reviews (Phase 8b): what buyers wrote about the pieces they bought, waiting ones first, oldest first, so nothing
 * sits unread. Opened from an order, a product or a person, the page shows only theirs. Every role reads; owners,
 * admins and editors approve, hide and reply.
 */
export function ReviewsView() {
  const { params, page, size, go } = useListParams();
  const raw = params.get("tab");
  const tab: ReviewTab = (TABS as readonly string[]).includes(raw ?? "") ? (raw as ReviewTab) : "waiting";
  const product = params.get("product");
  const order = params.get("order");
  const person = params.get("person");
  const reviews = useReviews(reviewsQuery({ tab, page, size, product, order, person }));
  const counts = reviews.data?.counts;
  const [done, setDone] = useState("");
  const narrowed = Boolean(product || order || person);
  const options = TABS.map((t) => ({ value: t, label: TAB_WORDS[t], icon: TAB_ICONS[t], count: counts?.[t] }));

  // News is a waiting review, and waiting ones run oldest first, so a new one sits on the last page of Waiting.
  const lastWaiting = Math.max(1, Math.ceil((counts?.waiting ?? 0) / size));
  const openNews = () => go({ tab: "", product: "", order: "", person: "", page: narrowed || lastWaiting === 1 ? "" : String(lastWaiting) });
  const pastEnd = Boolean(reviews.data) && !reviews.isPlaceholderData && reviews.data?.reviews.length === 0 && page > 1;
  useEffect(() => {
    if (pastEnd) go({ page: "" });
  }, [pastEnd, go]);

  return (
    <>
      <PageHeader
        title="Reviews"
        action={<MarkAllSeen tab="/reviews" />}
        description="What buyers wrote about the pieces they bought. Nothing shows on the store until it is approved; a hidden review tells the buyer why."
      />
      {narrowed ? (
        <div className="mb-4 flex flex-wrap items-center gap-2 border-l-2 border-foreground pl-3 text-sm">
          <span className="text-foreground">{order ? "Reviews of this order's pieces." : product ? "Reviews of this piece." : "Reviews this person wrote."}</span>
          <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" onClick={() => go({ product: "", order: "", person: "", page: "" })}>
            Clear filters
          </Button>
        </div>
      ) : null}
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <PillGroup label="Reviews by state" options={options} value={tab} onChange={(v) => { setDone(""); go({ tab: v === "waiting" ? "" : v, page: "" }); }} />
      </div>
      <p role="status" className={done ? "mb-4 border-l-2 border-foreground pl-3 text-sm text-foreground" : "sr-only"}>
        {done}
      </p>
      {reviews.data ? <NewsElsewhere tab="/reviews" shown={reviews.data.reviews.map((r) => r.id)} onOpen={openNews} /> : null}
      {reviews.isPending || pastEnd ? (
        <ReviewsSkeleton />
      ) : reviews.error instanceof ApiError && reviews.error.fields ? (
        // A broken link's own words ("That link is not right…"), not the general line.
        <p role="alert" className="text-sm text-danger">
          {Object.values(reviews.error.fields)[0]}
        </p>
      ) : reviews.error ? (
        <LoadFailed icon={MessageSquareQuote} title="The reviews did not load" error={reviews.error} onRetry={() => void reviews.refetch()} />
      ) : reviews.data.reviews.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={MessageSquareQuote} title={tab === "waiting" ? "Nothing waiting" : "No reviews here"} text={EMPTY[tab]} />
        </div>
      ) : (
        <>
          <ul aria-label="Reviews" className="grid gap-3">
            {reviews.data.reviews.map((r) => (
              <li key={r.id}>
                <ReviewCard review={r} onDone={setDone} />
              </li>
            ))}
          </ul>
          <div className="mt-3 border border-border">
            <Pagination page={page} size={size} total={counts?.[tab] ?? 0} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
          </div>
        </>
      )}
    </>
  );
}
