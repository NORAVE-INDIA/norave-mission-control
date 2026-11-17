import { crumbs, searchPreview, storeBase } from "@/lib/seo";
import { cn } from "@/lib/utils";

type Props = {
  seoTitle: string;
  seoDescription: string;
  /** Used when the title is empty. */
  name: string;
  /** Used when the description is empty. */
  description: string;
  slug: string;
  section: "products" | "collections";
};

/** One search result as a phone shows it (narrow) and as a desktop shows it (wide). */
function Result({ crumb, title, description, narrow }: { crumb: string; title: string; description: string; narrow?: boolean }) {
  return (
    <div className={cn("min-w-0 border border-border bg-background p-4", narrow ? "max-w-[22rem]" : "max-w-[40rem]")}>
      <p className="truncate text-xs text-success">{crumb}</p>
      <p className="mt-1 text-lg leading-snug text-search-link">{title || "Untitled"}</p>
      <p className={cn("mt-1 text-sm text-muted-foreground", narrow ? "line-clamp-3" : "line-clamp-2")}>{description || "No description yet."}</p>
    </div>
  );
}

/** What the page would look like in a search result, from what is typed right now. Shared by products and collections. */
export function SearchPreview(props: Props) {
  const p = searchPreview({ seoTitle: props.seoTitle, seoDescription: props.seoDescription, name: props.name, description: props.description });
  const crumb = crumbs(storeBase(), props.section, props.slug);
  return (
    <div className="flex min-w-0 flex-col gap-3" aria-label="Search result preview" role="group">
      <div className="flex flex-col gap-4 lg:flex-row lg:flex-wrap">
        <div className="flex min-w-0 flex-col gap-1.5">
          <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">On a computer</p>
          <Result crumb={crumb} title={p.title} description={p.description} />
        </div>
        <div className="flex min-w-0 flex-col gap-1.5">
          <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">On a phone</p>
          <Result crumb={crumb} title={p.title} description={p.description} narrow />
        </div>
      </div>
      {p.titleFallback || p.descriptionFallback ? (
        <p className="text-xs text-muted-foreground">
          {p.titleFallback && p.descriptionFallback
            ? "Nothing is filled in, so the name and the start of the description are used."
            : p.titleFallback
              ? "No title is filled in, so the name is used."
              : "No description is filled in, so the start of the description is used."}
        </p>
      ) : null}
    </div>
  );
}
