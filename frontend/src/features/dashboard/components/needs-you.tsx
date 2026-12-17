"use client";

import { AlarmClock, Bell, CheckCheck, Handshake, Layers, LifeBuoy, type LucideIcon, Package, SquareKanban, TriangleAlert, Truck } from "lucide-react";
import Link from "next/link";

import { BlinkingDot } from "@/components/shared/blinking-dot/blinking-dot";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useBoard } from "@/features/board/api/board";
import { useProducts } from "@/features/catalog/api/hooks";
import { DEFAULT_FILTERS, toSearch } from "@/features/catalog/lib/product-filters";
import { useTicketCounts } from "@/features/complaints/api/hooks";
import { complaintsHint } from "@/features/complaints/api/schemas";
import { useBalances } from "@/features/finance/api/expenses";
import { useNews } from "@/features/news/api/hooks";
import { dotLabel, type Mark } from "@/features/news/lib/news";
import { useOrdersToday } from "@/features/orders/api/hooks";
import { waited } from "@/features/orders/lib/orders";
import { countText } from "@/features/visits/lib/demand";

import { cardsText, navItemFor, newsLines, partnerLines } from "../lib/needs-you";

/** Live products in no category (E3c): the list it opens is the one it counts. */
const HOMELESS = { ...DEFAULT_FILTERS, collection: "none", status: "active" as const, size: 10 as const };

type Line = { key: string; icon: LucideIcon; title: string; text: string; href?: string; mark?: Mark };

/** Every line of the card has one height and spacing, loading lines included, so nothing jumps when it loads. */
const ROW = "flex min-h-11 items-center gap-3 px-4 py-2 sm:px-5";

/** One line of Needs you: it opens its page, or stays plain text when the person may not open that page. */
function Row({ line }: { line: Line }) {
  const { icon: Icon, title, text, href, mark } = line;
  const body = (
    <>
      <Icon aria-hidden className="size-4 shrink-0 text-muted-foreground" strokeWidth={1.5} />
      <span className="min-w-0 flex-1">
        <span className="text-sm text-foreground">{title}</span>
        <span className="text-sm text-muted-foreground">{` · ${text}`}</span>
      </span>
      {mark ? <BlinkingDot loud={mark.loud} blinking={mark.blinking} label={dotLabel(mark)} at="tab" /> : null}
    </>
  );
  return (
    <li className="border-b border-border last:border-b-0">
      {href ? (
        <Link href={href} className={`${ROW} transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring`}>
          {body}
        </Link>
      ) : (
        <div className={ROW}>{body}</div>
      )}
    </li>
  );
}

/** A loading line shaped like a real one: an icon and words of varied width. */
function SkeletonRow({ i, label }: { i: number; label?: string }) {
  return (
    <li aria-label={label} className={`${ROW} border-b border-border last:border-b-0`}>
      <Skeleton className="size-4" />
      <Skeleton className={`h-3 ${skeletonWidth(i)}`} />
    </li>
  );
}

/**
 * Needs you (D2): what waits on this person now. Their own news grouped by page (the same feed as the menu dots, so
 * the two always agree, and nothing is marked seen here), the standing counts that are not zero, their own cards on
 * the board, and what they owe or are owed between partners. Each line opens its page; "All clear" when empty.
 */
export function NeedsYou() {
  const { can } = useSession();
  const orders = can("orders.view");
  const partners = can("expenses.view");
  const news = useNews();
  const today = useOrdersToday(orders);
  const tickets = useTicketCounts(orders);
  const board = useBoard(can("board.view"));
  const balances = useBalances(partners);
  const manage = can("catalog.manage");
  const homeless = useProducts(HOMELESS, manage);
  // The counts, cards and balances come quickly; the news can take a few seconds, so its lines fill in where they belong.
  const loading = (orders && (today.isPending || tickets.isPending)) || (can("board.view") && board.isPending) || (partners && balances.isPending) || (manage && homeless.isPending);

  const cards = board.data ? cardsText(board.data.cards, board.data.me) : null;
  const lines: Line[] = [];
  let boardNews: Mark | undefined;
  for (const n of newsLines(news.data)) {
    // A card given to this person is board news and one of their cards: one line, Your cards, carries its dot.
    if (n.tab === "/board" && cards) {
      boardNews = n.mark;
      continue;
    }
    const item = navItemFor(n.tab);
    lines.push({ key: `news${n.tab}`, icon: item?.icon ?? Bell, title: item?.title ?? "New", text: n.text, href: n.tab, mark: n.mark });
  }
  const t = today.data;
  if (t && t.to_pack > 0) lines.push({ key: "pack", icon: Package, title: "To pack", text: `${countText(t.to_pack)}, the oldest paid ${waited(t.oldest_wait_days)}`, href: "/orders?status=paid" });
  if (t && t.late > 0) lines.push({ key: "late", icon: AlarmClock, title: "Late", text: `${countText(t.late)} past their leave-by day`, href: "/orders?status=paid" });
  if (t && t.on_road_long > 0) lines.push({ key: "road", icon: Truck, title: "Long on the road", text: `${countText(t.on_road_long)} over ${t.road_days} days`, href: "/orders?status=shipped" });
  const c = tickets.data;
  if (c && c.open > 0) {
    lines.push({ key: "complaints", icon: LifeBuoy, title: "Open complaints", text: `${countText(c.open)}, ${complaintsHint(c).toLowerCase()}`, href: can("support.view") ? "/complaints" : undefined });
  }
  const h = homeless.data?.total ?? 0;
  if (h > 0) lines.push({ key: "homeless", icon: Layers, title: "Live, in no category", text: `${countText(h)} to put in a category`, href: `/products?${toSearch({ ...HOMELESS, size: DEFAULT_FILTERS.size })}` });
  if (cards) lines.push({ key: "cards", icon: SquareKanban, title: "Your cards", text: cards, href: "/board", mark: boardNews });
  for (const [i, text] of partnerLines(balances.data).entries()) {
    lines.push({ key: `partner${i}`, icon: Handshake, title: "Between partners", text, href: "/expenses?view=balances" });
  }

  return (
    <section aria-labelledby="needs-you" className="mb-6 grid gap-3">
      <h2 id="needs-you" className="scroll-mt-20 font-display text-lg text-foreground">
        Needs you
      </h2>
      <div className="border border-border">
        {loading ? (
          <ul role="status" aria-busy aria-label="Loading what needs you">
            {[0, 1, 2].map((i) => (
              <SkeletonRow key={i} i={i} />
            ))}
          </ul>
        ) : lines.length > 0 || news.isPending ? (
          <ul aria-busy={news.isPending || undefined}>
            {news.isPending ? [0, 1].map((i) => <SkeletonRow key={i} i={i + 3} label={i === 0 ? "Loading your news" : undefined} />) : null}
            {lines.map((l) => (
              <Row key={l.key} line={l} />
            ))}
          </ul>
        ) : news.isError ? null : (
          <p className={`${ROW} text-sm text-muted-foreground`}>
            <CheckCheck aria-hidden className="size-4" strokeWidth={1.5} />
            All clear. Nothing waits on you right now.
          </p>
        )}
        {news.isError && !loading ? (
          <p role="alert" className={`${ROW} border-t border-border text-sm text-danger first:border-t-0`}>
            <TriangleAlert aria-hidden className="size-4" strokeWidth={1.5} />
            Your news could not load. The dots in the menu try again on their own.
          </p>
        ) : null}
      </div>
    </section>
  );
}
