import { ArrowUpRight } from "lucide-react";

import { MarkdownLine } from "@/components/shared/markdown";

import type { AnnouncementValues } from "../lib/announcement-form";

/**
 * The bar as shoppers will see it, above a sketch of the store's top bar. Hidden or empty, it says what the store
 * shows instead. Not the live store.
 */
export function AnnouncementPreview({ values }: { values: AnnouncementValues }) {
  const text = values.text.trim();
  const shown = values.on && text !== "";
  const outside = values.href.trim().startsWith("https://");
  return (
    <section aria-label="Announcement bar preview" className="grid gap-3 border border-border bg-background p-4 sm:p-5">
      <p className="tracking-label text-[0.62rem] uppercase text-muted-foreground">Announcement preview, not the live store</p>
      <div className="ring-1 ring-border" data-testid="announcement-preview">
        {text ? (
          <div className={shown ? "bg-badge text-background" : "bg-badge text-background opacity-40"}>
            <p className="tracking-label flex min-h-8 items-center justify-center gap-1 px-3 py-1.5 text-center text-[0.6rem] leading-relaxed text-balance uppercase">
              <span className={values.href.trim() ? "underline decoration-background/40 underline-offset-4" : undefined}>
                <MarkdownLine text={text} />
              </span>
              {outside ? <ArrowUpRight aria-hidden strokeWidth={1.5} className="size-2.5 shrink-0" /> : null}
            </p>
          </div>
        ) : null}
        <div className="flex h-9 items-center justify-center border-t border-border">
          <p className="font-display text-xs tracking-[0.3em] text-foreground uppercase">NORAVE</p>
        </div>
      </div>
      {!shown ? <p className="text-xs text-pretty text-muted-foreground">{text ? "Hidden. The store starts with its top bar." : "No bar. The store starts with its top bar."}</p> : null}
    </section>
  );
}
