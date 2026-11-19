import { Activity as ActivityIcon } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { formatDateIst, formatDateTime } from "@/lib/format";

import type { Activity } from "../api/schemas";
import { Fact } from "./fact";

/** "On 1 visit" or "On 3 visits". */
function visitsText(n: number): string {
  return n === 1 ? "On 1 visit" : `On ${n} visits`;
}

/** How active a person is on the store: their visits, when they were last there, the pages they saw and the products
 * they looked at most. Over the visits linked to them, so it can be fewer than they really made. */
export function ActivityPart({ activity }: { activity: Activity }) {
  return (
    <section aria-labelledby="activity-heading" className="border-b border-border p-4 sm:p-5">
      <h3 id="activity-heading" className="flex items-center gap-2 mb-3 text-sm font-medium text-foreground"><TitleIcon icon={ActivityIcon} />On the store</h3>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-4 sm:grid-cols-3">
        <Fact label="Visits" value={String(activity.visits)} />
        <Fact label="Last on the store" value={activity.last_seen_at ? formatDateTime(new Date(activity.last_seen_at)) : "Not yet"} />
        <Fact label="Pages seen" value={String(activity.pages)} />
      </dl>
      <h4 className="mt-5 mb-1 text-sm font-medium text-foreground">Looked at most</h4>
      {activity.products.length === 0 ? (
        <p className="text-sm text-muted-foreground">Has not opened a product on a visit linked to them.</p>
      ) : (
        <ul aria-label="Products this person looked at most">
          {activity.products.map((p) => (
            <li key={p.slug || p.name} className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 border-b border-border py-2.5 last:border-b-0">
              <span className="text-sm text-foreground">{p.name}</span>
              <span className="text-xs text-muted-foreground">
                {visitsText(p.visits)}, last {formatDateIst(new Date(p.last_at))}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
