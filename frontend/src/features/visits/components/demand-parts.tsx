import Link from "next/link";

import { useSession } from "@/features/auth/components/session-provider";
import { reviewsHref } from "@/features/reviews/components/reviews-link";
import { cn } from "@/lib/utils";

import { countOf, countText, isThin, thinNote } from "../lib/demand";

/** A number in a table cell. Greyed when the row has too few visits to say anything. */
export function Num({ value, thin }: { value: number; thin: boolean }) {
  return <span className={cn("text-sm tabular-nums", thin ? "text-muted-foreground" : "text-foreground")}>{countText(value)}</span>;
}

/** The stars on average in words, "4.7 on average", or "" when there are no reviews. */
export function starsText(stars: number | null): string {
  return stars === null ? "" : `${stars.toFixed(1)} on average`;
}

/**
 * The reviews the store shows on a product (Phase 8c) and their average stars, opening its shown reviews for someone
 * who may see the Reviews page.
 */
export function ReviewsCell({ id, reviews, stars, thin }: { id: string; reviews: number; stars: number | null; thin: boolean }) {
  const { can } = useSession();
  const body = (
    <span className="grid gap-0.5">
      <span className={cn("text-sm tabular-nums", thin ? "text-muted-foreground" : "text-foreground")}>{countText(reviews)}</span>
      {stars !== null ? <span className="text-xs tabular-nums text-muted-foreground">{starsText(stars)}</span> : null}
    </span>
  );
  if (reviews === 0 || !can("catalog.view")) return body;
  return (
    <Link href={reviewsHref("product", id, "shown")} aria-label={`Open the ${countOf(reviews, "shown review", "shown reviews")}${stars !== null ? `, ${starsText(stars)}` : ""}`} className="rounded-sm underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-ring">
      {body}
    </Link>
  );
}

/** A name in a table cell, greyed like the numbers when the row is thin. */
export function NameCell({ name, thin, note }: { name: string; thin: boolean; note?: string }) {
  return (
    <span className="grid gap-0.5">
      <span className={cn("font-medium", thin ? "text-muted-foreground" : "text-foreground")}>{name}</span>
      {note ? <span className="text-xs text-muted-foreground">{note}</span> : null}
    </span>
  );
}

/** The note under a table, shown once when any row is greyed. */
export function ThinNote({ rows, threshold }: { rows: readonly { visits: number }[]; threshold: number }) {
  if (!rows.some((r) => isThin(r.visits, threshold))) return null;
  return <p className="border-t border-border px-4 py-3 text-xs text-muted-foreground sm:px-5">{thinNote(threshold)}</p>;
}
