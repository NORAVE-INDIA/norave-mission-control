"use client";

import { Check, Clock, EyeOff, ImageOff, Star } from "lucide-react";
import Link from "next/link";
import { memo } from "react";

import { StateMark } from "@/components/shared/state-mark";
import { useSession } from "@/features/auth/components/session-provider";
import { NewsPart } from "@/features/news/components/news-bits";
import { TestMark } from "@/features/orders/components/order-parts";
import { apiUrl } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import { buyerText, fitText, pieceText, type Review, reviewStateText } from "../api/schemas";
import { ReviewActions } from "./review-actions";

export type Done = (message: string) => void;

/** Where a review stands as a mark, with the same icons as the tabs: waiting needs a look, shown is good, hidden is quiet (E10e). */
function ReviewStateMark({ r }: { r: Review }) {
  const text = reviewStateText(r);
  if (r.state === "waiting") return <StateMark icon={Clock} tone="look">{text}</StateMark>;
  if (r.state === "hidden") return <StateMark icon={EyeOff} tone="off">{text}</StateMark>;
  return <StateMark icon={r.photos > 0 && !r.photos_shown ? ImageOff : Check} tone="good">{text}</StateMark>;
}

/** The stars, filled up to the review's own, with their count for screen readers. */
export function Stars({ n }: { n: number }) {
  return (
    <span role="img" aria-label={`${n} of 5 stars`} className="inline-flex gap-0.5">
      {[1, 2, 3, 4, 5].map((i) => (
        <Star key={i} aria-hidden strokeWidth={1.5} className={cn("size-4", i <= n ? "fill-foreground text-foreground" : "text-border-strong")} />
      ))}
    </span>
  );
}

/** The buyer's photos, each opening full size. Dimmed when the review shows (or, shown again, would show) without them. */
function Photos({ review: r }: { review: Review }) {
  if (r.photos === 0) return null;
  const off = r.state !== "waiting" && !r.photos_shown;
  return (
    <div className="grid gap-1.5">
      <ul aria-label="The buyer's photos" className="flex flex-wrap gap-2">
        {Array.from({ length: r.photos }, (_, i) => i + 1).map((n) => {
          const src = apiUrl(`/v1/reviews/${encodeURIComponent(r.id)}/photos/${n}`);
          return (
            <li key={n}>
              <a href={src} target="_blank" rel="noreferrer" className="block w-fit focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none">
                {/* eslint-disable-next-line @next/next/no-img-element -- a private picture from the API, never optimised */}
                <img src={src} alt={`Photo ${n} of ${r.photos} from the buyer`} loading="lazy" className={cn("size-20 border border-border object-cover sm:size-24", off && "opacity-40 grayscale")} />
              </a>
            </li>
          );
        })}
      </ul>
      {off ? (
        <p className="text-xs text-muted-foreground">
          {r.state === "hidden" ? "Shown again, the store shows the words only, not these photos." : "The store shows the words only, not these photos."}
        </p>
      ) : null}
    </div>
  );
}

/**
 * One review as the team reads it: the stars and where it stands, the piece and its order, the buyer's words and
 * photos, the reply, and the answers this person may give. It is the news part a review's dot leads to.
 */
export const ReviewCard = memo(function ReviewCard({ review: r, onDone }: { review: Review; onDone: Done }) {
  const { can } = useSession();
  return (
    <NewsPart row={r.id} part="review" className="border border-border">
      <article aria-label={`Review of ${r.piece || "a piece"}${r.number ? `, ${r.number}` : ""}`} className="grid gap-3 p-4 sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 pr-6">
          <Stars n={r.stars} />
          <ReviewStateMark r={r} />
        </div>
        <p className="flex flex-wrap items-center gap-2 text-sm">
          {r.product_id ? (
            <Link href={`/products/${encodeURIComponent(r.product_id)}`} className="font-medium text-foreground underline-offset-4 hover:underline">
              {pieceText(r)}
            </Link>
          ) : (
            <span className="font-medium text-foreground">{pieceText(r)}</span>
          )}
          {r.test ? <TestMark /> : null}
        </p>
        {r.fit ? <p className="text-xs tracking-wide text-muted-foreground uppercase">{fitText(r)}</p> : null}
        {r.body ? <p className="text-sm whitespace-pre-line text-foreground">{r.body}</p> : <p className="text-sm text-muted-foreground">Stars only, no words.</p>}
        <Photos review={r} />
        <p className="text-xs text-muted-foreground">
          {buyerText(r)}, written {formatStamp(r.written_at)}
          {r.number ? (
            <>
              {", "}
              {can("orders.view") && r.order_id ? (
                <Link href={`/orders?open=${encodeURIComponent(r.order_id)}`} className="text-foreground underline underline-offset-4">
                  order {r.number}
                </Link>
              ) : (
                `order ${r.number}`
              )}
            </>
          ) : null}
        </p>
        {r.went_back ? <p className="border-l-2 border-border pl-3 text-xs text-muted-foreground">This piece went back to us, so the store does not show this review whatever is chosen here.</p> : null}
        {r.reply ? (
          <div className="grid gap-1 border-l-2 border-foreground pl-3">
            <p className="tracking-label text-[0.6rem] text-muted-foreground uppercase">Our reply</p>
            <p className="text-sm whitespace-pre-line text-foreground">{r.reply}</p>
          </div>
        ) : null}
        {can("reviews.manage") ? <ReviewActions review={r} onDone={onDone} /> : <p className="text-xs text-muted-foreground">Only owners, admins and editors answer reviews.</p>}
      </article>
    </NewsPart>
  );
});
