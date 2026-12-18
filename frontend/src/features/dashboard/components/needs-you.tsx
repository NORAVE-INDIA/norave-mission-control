"use client";

import { AlarmClock, Bell, CheckCheck, Handshake, Layers, LifeBuoy, type LucideIcon, Package, SquareKanban, TriangleAlert, Truck } from "lucide-react";
import { AnimatePresence, domAnimation, LazyMotion, m, useReducedMotion } from "motion/react";
import Link from "next/link";

import { BlinkingDot } from "@/components/shared/blinking-dot/blinking-dot";
import { IconBox } from "@/components/shared/icon-box";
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
import { duration, ease, easeInOut } from "@/lib/motion";

import { myCards, navItemFor, newsLines, partnerFigures } from "../lib/needs-you";

/** Live products in no category (E3c): the list it opens is the one it counts. */
const HOMELESS = { ...DEFAULT_FILTERS, collection: "none", status: "active" as const, size: 10 as const };

/** One thing that waits: its figure, what it is, a line about it, and why it does not open when the person may not open that page. */
type Line = { key: string; icon: LucideIcon; value: string; title: string; text: string; href?: string; refused?: string; mark?: Mark };

/** A one line note in a frame, for All clear and a failed load. */
const NOTE = "flex min-h-11 items-center gap-3 border border-border px-4 py-2 text-sm sm:px-5";

/** The grid of cards (E7a, after 21st.dev's Data Card: icon, figure, label, caption). Two across on a phone. */
const GRID = "grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-4";
/** Every card has one shape, loading cards included, so nothing jumps when it loads. */
const CARD = "flex h-full min-h-36 flex-col gap-3 border border-border bg-background p-4";

/** One card of Needs you: it opens its page, or says why not when the person may not open that page. */
function Tile({ line }: { line: Line }) {
  const { icon, value, title, text, href, refused, mark } = line;
  const body = (
    <>
      <span className="flex items-start justify-between gap-2">
        <IconBox icon={icon} />
        {mark ? <BlinkingDot loud={mark.loud} blinking={mark.blinking} label={dotLabel(mark)} at="tab" /> : null}
      </span>
      <span className="mt-auto grid min-w-0 gap-1">
        <span className="font-display text-2xl leading-none text-foreground tabular-nums">{value}</span>
        <span className="text-sm text-foreground">{title}</span>
        <span className="text-xs text-muted-foreground">{text}</span>
        {refused ? <span className="text-xs text-muted-foreground italic">{refused}</span> : null}
      </span>
    </>
  );
  return (
    <li className="min-w-0">
      {href ? (
        <Link
          href={href}
          className={`${CARD} transition-[background-color,transform] duration-150 ease-out hover:bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring active:scale-[0.98] motion-reduce:active:scale-100`}
        >
          {body}
        </Link>
      ) : (
        <div className={CARD}>{body}</div>
      )}
    </li>
  );
}

/** A loading card shaped like a real one: the icon box, a figure and words of varied width. */
function SkeletonTile({ i, label }: { i: number; label?: string }) {
  return (
    <li aria-label={label} className={CARD}>
      <Skeleton className="size-9" />
      <span className="mt-auto grid gap-2">
        <Skeleton className="h-6 w-12" />
        <Skeleton className={`h-3 ${skeletonWidth(i)}`} />
        <Skeleton className={`h-3 ${skeletonWidth(i + 1)}`} />
      </span>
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
  const still = useReducedMotion() ?? false;
  // The grid swaps as a whole (loading, the cards, All clear), fading in and quicker out; never card by card.
  const fade = {
    initial: { opacity: 0 },
    animate: { opacity: 1, transition: { duration: still ? 0 : duration.base, ease } },
    exit: { opacity: 0, transition: { duration: still ? 0 : duration.base * 0.6, ease: easeInOut } },
  };
  const loading = (orders && (today.isPending || tickets.isPending)) || (can("board.view") && board.isPending) || (partners && balances.isPending) || (manage && homeless.isPending);

  const cards = board.data ? myCards(board.data.cards, board.data.me) : null;
  const lines: Line[] = [];
  let boardNews: Mark | undefined;
  for (const n of newsLines(news.data)) {
    // A card given to this person is board news and one of their cards: one line, Your cards, carries its dot.
    if (n.tab === "/board" && cards) {
      boardNews = n.mark;
      continue;
    }
    const item = navItemFor(n.tab);
    lines.push({ key: `news${n.tab}`, icon: item?.icon ?? Bell, value: countText(n.mark.count), title: item?.title ?? "New", text: n.words, href: n.tab, mark: n.mark });
  }
  const t = today.data;
  if (t && t.to_pack > 0) lines.push({ key: "pack", icon: Package, value: countText(t.to_pack), title: "To pack", text: `The oldest paid ${waited(t.oldest_wait_days)}`, href: "/orders?status=paid" });
  if (t && t.late > 0) lines.push({ key: "late", icon: AlarmClock, value: countText(t.late), title: "Late", text: "Past their leave-by day", href: "/orders?status=paid" });
  if (t && t.on_road_long > 0) lines.push({ key: "road", icon: Truck, value: countText(t.on_road_long), title: "Long on the road", text: `Over ${t.road_days} days`, href: "/orders?status=shipped" });
  const c = tickets.data;
  if (c && c.open > 0) {
    const open = can("support.view");
    lines.push({ key: "complaints", icon: LifeBuoy, value: countText(c.open), title: "Open complaints", text: complaintsHint(c), href: open ? "/complaints" : undefined,
      refused: open ? undefined : "Owners, admins, operations and finance open complaints." });
  }
  const h = homeless.data?.total ?? 0;
  if (h > 0) lines.push({ key: "homeless", icon: Layers, value: countText(h), title: "Live, in no category", text: "To put in a category", href: `/products?${toSearch({ ...HOMELESS, size: DEFAULT_FILTERS.size })}` });
  if (cards) lines.push({ key: "cards", icon: SquareKanban, value: countText(cards.open), title: "Your cards", text: cards.late > 0 ? `Open, ${countText(cards.late)} late` : "Open", href: "/board", mark: boardNews });
  for (const [i, f] of partnerFigures(balances.data).entries()) {
    lines.push({ key: `partner${i}`, icon: Handshake, value: f.value, title: "Between partners", text: f.text, href: "/expenses?view=balances" });
  }

  return (
    <section aria-labelledby="needs-you" className="mb-6 grid gap-3">
      <h2 id="needs-you" className="scroll-mt-20 font-display text-lg text-foreground">
        Needs you
      </h2>
      <LazyMotion features={domAnimation}>
        <AnimatePresence mode="wait" initial={false}>
          {loading ? (
            <m.ul key="loading" {...fade} role="status" aria-busy aria-label="Loading what needs you" className={GRID}>
              {[0, 1, 2, 3].map((i) => (
                <SkeletonTile key={i} i={i} />
              ))}
            </m.ul>
          ) : lines.length > 0 || news.isPending ? (
            <m.ul key="lines" {...fade} aria-busy={news.isPending || undefined} className={GRID}>
              {news.isPending ? [0, 1].map((i) => <SkeletonTile key={i} i={i + 3} label={i === 0 ? "Loading your news" : undefined} />) : null}
              {lines.map((l) => (
                <Tile key={l.key} line={l} />
              ))}
            </m.ul>
          ) : news.isError ? null : (
            <m.p key="clear" {...fade} className={`${NOTE} text-muted-foreground`}>
              <CheckCheck aria-hidden className="size-4" strokeWidth={1.5} />
              All clear. Nothing waits on you right now.
            </m.p>
          )}
        </AnimatePresence>
      </LazyMotion>
      {news.isError && !loading ? (
        <p role="alert" className={`${NOTE} text-danger`}>
          <TriangleAlert aria-hidden className="size-4" strokeWidth={1.5} />
          Your news could not load. The dots in the menu try again on their own.
        </p>
      ) : null}
    </section>
  );
}
