import { MessageSquareQuote } from "lucide-react";
import Link from "next/link";

import { TitleIcon } from "@/components/shared/title-icon";

import type { ReviewTab } from "../api/schemas";

const WORDS = {
  order: { text: "See the reviews of this order's pieces", query: "order" },
  product: { text: "See the reviews of this piece", query: "product" },
  person: { text: "See the reviews this person wrote", query: "person" },
} as const;

/** The Reviews page narrowed to an order's pieces, a product or a person, every state at once (Phase 8b) or one tab. */
export function reviewsHref(of: keyof typeof WORDS, id: string, tab: ReviewTab = "all"): string {
  return `/reviews?tab=${tab}&${WORDS[of].query}=${encodeURIComponent(id)}`;
}

/** A part of an order, product or person that opens their reviews. */
export function ReviewsLink({ of, id, className = "border-b border-border p-4 sm:p-5" }: { of: keyof typeof WORDS; id: string; className?: string }) {
  return (
    <section aria-label="Reviews" className={className}>
      <h3 className="mb-1 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={MessageSquareQuote} />
        Reviews
      </h3>
      <Link href={reviewsHref(of, id)} className="inline-flex min-h-11 items-center text-sm text-foreground underline underline-offset-4 sm:min-h-9">
        {WORDS[of].text}
      </Link>
    </section>
  );
}
