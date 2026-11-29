import { ArrowUpRight } from "lucide-react";

import { Markdown } from "@/components/shared/markdown";

import { NETWORKS, type FooterValues } from "../lib/footer-form";

/**
 * The footer as shoppers will see it, laid out like the store's footer: the wordmark, the social links, the
 * columns with only the links that are on, and the note. A column whose links are all off is left out, as on
 * the store. Not the live store.
 */
export function FooterPreview({ values, brandName }: { values: FooterValues; brandName: string }) {
  const columns = values.columns
    .map((c) => ({ ...c, links: c.links.filter((l) => l.on && l.label.trim()) }))
    .filter((c, i) => c.title.trim() && (c.links.length > 0 || values.columns[i].links.length === 0));
  const social = values.social.filter((s) => s.href.trim());
  const empty = !values.note.trim() && social.length === 0 && columns.length === 0;
  return (
    <section aria-label="Footer preview" className="grid gap-3 border border-border bg-background p-4 sm:p-5">
      <p className="tracking-label text-[0.62rem] uppercase text-muted-foreground">Footer preview, not the live store</p>
      <div className="ring-1 ring-border" data-testid="footer-preview">
        {empty ? (
          <p className="p-4 text-sm text-muted-foreground">The footer shows only the wordmark until you add a note or links.</p>
        ) : null}
        <div className="grid gap-5 p-4">
          <div className="grid gap-2">
            <p className="font-wordmark text-sm tracking-[0.3em] text-foreground uppercase">{brandName.trim() || "NORAVÉ"}</p>
            {social.length > 0 ? (
              <ul className="flex flex-wrap gap-x-4 gap-y-1">
                {social.map((s) => (
                  <li key={s.key} className="tracking-label inline-flex items-center gap-1 text-[0.6rem] uppercase text-muted-foreground">
                    {NETWORKS.find((n) => n.value === s.network)?.label ?? s.network}
                    <ArrowUpRight aria-hidden strokeWidth={1.5} className="size-2.5" />
                  </li>
                ))}
              </ul>
            ) : null}
          </div>
          {columns.length > 0 ? (
            <div className="grid grid-cols-2 gap-4">
              {columns.map((c) => (
                <div key={c.key} className="grid content-start gap-1.5">
                  <p className="tracking-label text-[0.6rem] uppercase text-muted-foreground">{c.title}</p>
                  {c.links.map((l) => (
                    <p key={l.key} className="truncate text-xs text-foreground">
                      {l.label}
                    </p>
                  ))}
                </div>
              ))}
            </div>
          ) : null}
        </div>
        {values.note.trim() ? <Markdown text={values.note} className="border-t border-border px-4 py-3 text-[0.65rem] text-pretty text-muted-foreground" /> : null}
      </div>
    </section>
  );
}
