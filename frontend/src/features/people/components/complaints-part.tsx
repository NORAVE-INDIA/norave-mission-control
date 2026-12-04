import Link from "next/link";
import { LifeBuoy } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { TOPIC_WORDS } from "@/features/complaints/api/schemas";
import { formatDateIst } from "@/lib/format";

import type { PersonTicket } from "../api/schemas";

/** How a complaint stands, in the words of the Complaints screen. */
function stateWords(state: string): string {
  if (state === "closed") return "Closed";
  return state === "answered" ? "Answered" : "Waiting for us";
}

/**
 * A person's complaints (Phase 6c): Help with an order on their orders, newest first, each opening on Complaints.
 * Shown only to a role that may look at complaints; the server leaves them out for anyone else.
 */
export function ComplaintsPart({ complaints }: { complaints: PersonTicket[] }) {
  return (
    <section aria-labelledby="complaints-heading" className="border-b border-border p-4 sm:p-5">
      <h3 id="complaints-heading" className="mb-1 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={LifeBuoy} />
        Complaints
      </h3>
      {complaints.length === 0 ? (
        <p className="text-sm text-muted-foreground">No complaints.</p>
      ) : (
        <ul aria-label="Complaints of this person">
          {complaints.map((t) => (
            <li key={t.id} className="border-b border-border last:border-b-0">
              <Link
                href={`/complaints?open=${encodeURIComponent(t.id)}`}
                className="flex min-h-11 flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 py-2.5 transition-colors hover:text-foreground"
              >
                <span className="text-sm text-foreground">
                  {t.number || "Complaint"}, {TOPIC_WORDS[t.topic] ?? t.topic}
                </span>
                <span className="text-xs text-muted-foreground">
                  {[stateWords(t.state), t.order_number ? `order ${t.order_number}` : null, formatDateIst(new Date(t.opened_at))].filter(Boolean).join(", ")}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
