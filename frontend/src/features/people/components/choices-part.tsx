"use client";

import { useState } from "react";
import { Mail } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { formatDateIst, formatDateTime } from "@/lib/format";

import type { Choices } from "../api/schemas";
import { Fact } from "./fact";

type Entry = Choices["history"][number];

/** How many lines of the choice record show before "Show all". */
const FIRST = 3;

const PLACE: Record<Entry["place"], string> = {
  account: "in their account",
  welcome: "on the welcome after signing up",
  notify: "with Notify me",
  signup: "on a signup form",
  email: "by the link in an email",
  order: "after placing an order",
};

/** "Yes, since 4 Dec 2026" or "No". */
function stateText(on: boolean, at: string | null): string {
  if (!on) return "No";
  return at ? `Yes, since ${formatDateIst(new Date(at))}` : "Yes";
}

const WHAT: Partial<Record<Entry["channel"], string>> = { new_batches: "new batches", offers: "offers", reviews: "review requests", birthday: "the birthday note" };

/** "Yes to new batches", "No to offers", "No to review requests", "Yes to Ranch Hat" (a Notify me yes for that piece only). */
export function choiceTitle(e: Entry): string {
  return `${e.yes ? "Yes" : "No"} to ${WHAT[e.channel] ?? (e.list_name || "a list that is gone")}`;
}

function ChoiceLine({ entry }: { entry: Entry }) {
  return (
    <li className="grid gap-1 border-b border-border py-2.5 last:border-b-0">
      <span className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5">
        <span className="text-sm text-foreground">{choiceTitle(entry)}</span>
        <span className="text-xs text-muted-foreground">
          {PLACE[entry.place]}, {formatDateTime(new Date(entry.at))}
        </span>
      </span>
      <q className="text-xs text-pretty text-muted-foreground">{entry.words}</q>
    </li>
  );
}

/**
 * What a person chose to hear about (Phase 6a): new batches, offers and review requests (8d) as they stand, then their choice record with
 * the words they were shown each time. Read only: only the shopper changes a choice, from their account. Order
 * updates are always sent, so they are not a choice.
 */
export function ChoicesPart({ choices }: { choices: Choices }) {
  const [all, setAll] = useState(false);
  const shown = all ? choices.history : choices.history.slice(0, FIRST);
  return (
    <section aria-labelledby="choices-heading" className="border-b border-border p-4 sm:p-5">
      <h3 id="choices-heading" className="mb-3 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={Mail} />
        Message choices
      </h3>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-4">
        <Fact label="New batches" value={stateText(choices.new_batches, choices.new_batches_at)} />
        <Fact label="Offers" value={stateText(choices.offers, choices.offers_at)} />
        <Fact label="Review requests" value={stateText(choices.reviews, choices.reviews_at)} />
      </dl>
      <p className="mt-2 text-xs text-muted-foreground">Only the shopper changes these, from their account. Order updates are always sent.</p>
      {choices.history.length === 0 ? (
        <p className="mt-4 text-sm text-muted-foreground">No choices recorded yet.</p>
      ) : (
        <>
          <ul aria-label="Choice history" className="mt-3">
            {shown.map((e) => (
              <ChoiceLine key={e.id} entry={e} />
            ))}
          </ul>
          {choices.history.length > FIRST ? (
            <button
              type="button"
              aria-expanded={all}
              onClick={() => setAll((v) => !v)}
              className="mt-1 inline-flex min-h-11 items-center text-sm text-muted-foreground underline underline-offset-4 transition-colors hover:text-foreground sm:min-h-9"
            >
              {all ? "Show fewer" : `Show all ${choices.history.length}`}
            </button>
          ) : null}
        </>
      )}
    </section>
  );
}
