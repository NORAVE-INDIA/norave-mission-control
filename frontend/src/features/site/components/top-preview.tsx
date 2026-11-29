import { ArrowUpRight } from "lucide-react";

import { MarkdownLine } from "@/components/shared/markdown";

import type { AnnouncementValues } from "../lib/announcement-form";
import type { MenuValues } from "../lib/menu-form";

type Props = { announcement: AnnouncementValues; menu: MenuValues; brand: { name: string; tagline: string } };

/**
 * The top of every store page as shoppers will see it: the announcement bar, then the wordmark and its line with the menu links
 * that are on, in order. A hidden or empty bar says what the store shows instead. Not the live store.
 */
export function TopPreview({ announcement, menu, brand }: Props) {
  const text = announcement.text.trim();
  const shown = announcement.on && text !== "";
  const outside = announcement.href.trim().startsWith("https://");
  const links = menu.filter((l) => l.on && l.label.trim());
  return (
    <section aria-label="Top of the store preview" className="grid gap-3 border border-border bg-background p-4 sm:p-5">
      <p className="tracking-label text-[0.62rem] uppercase text-muted-foreground">Top of the store, not the live store</p>
      <div className="ring-1 ring-border" data-testid="announcement-preview">
        {text ? (
          <div className={shown ? "bg-badge text-background" : "bg-badge text-background opacity-40"}>
            <p className="tracking-label flex min-h-8 items-center justify-center gap-1 px-3 py-1.5 text-center text-[0.6rem] leading-relaxed text-balance uppercase [&_strong]:font-semibold">
              <span className={announcement.href.trim() ? "underline decoration-background/40 underline-offset-4" : undefined}>
                <MarkdownLine text={text} />
              </span>
              {outside ? <ArrowUpRight aria-hidden strokeWidth={1.5} className="size-2.5 shrink-0" /> : null}
            </p>
          </div>
        ) : null}
        <div className="grid justify-items-center gap-2 border-t border-border px-3 py-2.5" data-testid="menu-preview">
          <div className="grid justify-items-center gap-0.5" data-testid="brand-preview">
            <p className="font-wordmark text-xs tracking-[0.3em] text-foreground uppercase">{brand.name.trim() || "NORAVÉ"}</p>
            {brand.tagline.trim() ? <p className="tracking-label text-[0.5rem] uppercase text-muted-foreground">{brand.tagline.trim()}</p> : null}
          </div>
          {links.length > 0 ? (
            <ul className="flex flex-wrap justify-center gap-x-5 gap-y-1">
              {links.map((l) => (
                <li key={l.key} className="tracking-label inline-flex items-center gap-0.5 text-[0.55rem] uppercase text-foreground">
                  {l.label.trim()}
                  {l.href.trim().startsWith("https://") ? <ArrowUpRight aria-hidden strokeWidth={1.5} className="size-2" /> : null}
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      </div>
      {!shown ? <p className="text-xs text-pretty text-muted-foreground">{text ? "Hidden. The store starts with its top bar." : "No bar. The store starts with its top bar."}</p> : null}
    </section>
  );
}
