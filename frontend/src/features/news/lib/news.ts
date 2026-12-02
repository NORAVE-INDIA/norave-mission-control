import type { NewsFeed, NewsItem } from "../api/schemas";

/** What a tab, row or part shows: how many, whether any is loud, and whether it still blinks. */
export type Mark = { count: number; loud: boolean; blinking: boolean; lines: string[] };

const NONE: Mark = { count: 0, loud: false, blinking: false, lines: [] };

/** A dot blinks until its person has looked at the tab's list after it arrived; then it stays steady. */
function mark(items: NewsItem[], lookedAt: string | undefined): Mark {
  if (items.length === 0) return NONE;
  const looked = lookedAt ? Date.parse(lookedAt) : 0;
  return {
    count: items.length,
    loud: items.some((i) => i.loud),
    blinking: items.some((i) => Date.parse(i.at) > looked),
    lines: items.map((i) => i.line),
  };
}

/** Each tab with news, in the order its newest news came. */
export function tabMarks(feed: NewsFeed | undefined): Map<string, Mark> {
  const out = new Map<string, Mark>();
  if (!feed) return out;
  const tabs = [...new Set(feed.items.map((i) => i.tab))];
  for (const tab of tabs) out.set(tab, mark(feed.items.filter((i) => i.tab === tab), feed.looked[tab]));
  return out;
}

/** The news on one row of a tab's list, every part included. */
export function rowMark(feed: NewsFeed | undefined, tab: string, row: string): Mark {
  if (!feed) return NONE;
  return mark(feed.items.filter((i) => i.tab === tab && i.row === row), feed.looked[tab]);
}

/** The news on one part of a row's sheet ("" is the row itself). */
export function partItems(feed: NewsFeed | undefined, row: string, part: string): NewsItem[] {
  return feed ? feed.items.filter((i) => i.row === row && i.part === part) : [];
}

/** The words a screen reader hears for a dot. */
export function dotLabel(m: Mark): string {
  if (m.count === 0) return "";
  const first = m.lines[0] ?? "Something new";
  const more = m.count > 1 ? `, and ${m.count - 1} more` : "";
  return `New: ${first}${more}${m.loud ? ", waiting on us" : ""}`;
}
