import type { Card } from "@/features/board/api/board";
import type { Standing } from "@/features/finance/api/expenses";
import { tabMarks, type Mark } from "@/features/news/lib/news";
import type { NewsFeed } from "@/features/news/api/schemas";
import { countText } from "@/features/visits/lib/demand";
import { NAV, type NavItem } from "@/components/shell/nav";
import { formatPaise } from "@/lib/money";

/** The menu item a news tab belongs to: the exact page, else the closest one above it (/invoices for /invoices/x). */
export function navItemFor(tab: string, groups = NAV): NavItem | undefined {
  const items = groups.flatMap((g) => g.items).filter((i) => i.href);
  return items.find((i) => i.href === tab) ?? items.filter((i) => tab.startsWith(`${i.href}/`)).sort((a, b) => b.href!.length - a.href!.length)[0];
}

/** "5 new, 2 waiting on us": news not seen yet, and how many of it wait on the team (the loud ones). */
export function newsText(total: number, waiting: number): string {
  if (waiting === 0) return `${countText(total)} new`;
  return waiting === total ? `${countText(waiting)} waiting on us` : `${countText(total)} new, ${countText(waiting)} waiting on us`;
}

export type NewsLine = { tab: string; mark: Mark; text: string };

/** One line per page with news for this person: pages with something waiting on us first, then the newest. */
export function newsLines(feed: NewsFeed | undefined): NewsLine[] {
  if (!feed) return [];
  const loud = new Map<string, number>();
  for (const i of feed.items) if (i.loud) loud.set(i.tab, (loud.get(i.tab) ?? 0) + 1);
  const lines = [...tabMarks(feed)].map(([tab, mark]) => ({ tab, mark, text: newsText(mark.count, loud.get(tab) ?? 0) }));
  // tabMarks keeps the order the news came in; a stable sort keeps it within each group.
  return lines.sort((a, b) => Number(b.mark.loud) - Number(a.mark.loud));
}

/** "3 open, 1 late" for this person's own cards not yet done, or null when there are none. */
export function cardsText(cards: Card[], me: string): string | null {
  const mine = cards.filter((c) => c.for_id === me && c.lane !== "done");
  if (mine.length === 0) return null;
  const late = mine.filter((c) => c.late).length;
  return [`${countText(mine.length)} open`, late > 0 ? `${countText(late)} late` : ""].filter(Boolean).join(", ");
}

/** What this partner should pay or be paid, one line each ("You owe Harman ₹1,200"); none when square or not a partner. */
export function partnerLines(s: Standing | undefined): string[] {
  const me = s?.balances.find((b) => b.me)?.partner_id;
  if (!s || !me) return [];
  return s.payments.flatMap((p) => {
    if (p.from_id === me) return [`You owe ${p.to_name} ${formatPaise(p.amount_paise)}`];
    if (p.to_id === me) return [`${p.from_name} owes you ${formatPaise(p.amount_paise)}`];
    return [];
  });
}
