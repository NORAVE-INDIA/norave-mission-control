"use client";

import { useState } from "react";
import { Footprints, ListChecks } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { deviceLabel, pagesText } from "@/features/visits/lib/visits";
import { VisitSheet } from "@/features/visits/components/visit-sheet";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateIst, formatDateTime } from "@/lib/format";

import { useTransientMessage } from "@/hooks/use-transient-message";

import { usePerson, useRemovePerson } from "../api/hooks";
import type { Join, PersonVisit } from "../api/schemas";
import { REMOVED_TEXT, signupText, whoText } from "../lib/people";
import { AccountPart } from "./account-part";
import { ActivityPart } from "./activity-part";
import { ChoicesPart } from "./choices-part";
import { ComplaintsPart } from "./complaints-part";
import { MergeDialog, mergedText } from "./merge-dialog";
import { OrdersPart } from "./orders-part";
import { Fact } from "./fact";
import { ReviewsLink } from "@/features/reviews/components/reviews-link";

/** "Agreed to be contacted, changed 18 Nov 2026", with the day only when the shopper changed it from their account. */
function contactText(ok: boolean, at: string | null): string {
  const base = ok ? "Agreed to be contacted" : "Has not agreed to be contacted";
  return at ? `${base}, changed ${formatDateIst(new Date(at))}` : base;
}

function ListLine({ join }: { join: Join }) {
  return (
    <li className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 border-b border-border py-2.5 last:border-b-0">
      <span className="text-sm text-foreground">{join.name}</span>
      <span className="text-xs text-muted-foreground">
        Joined {formatDateIst(new Date(join.joined_at))}, {join.told_at ? `told ${formatDateIst(new Date(join.told_at))}` : "not told yet"}
      </span>
    </li>
  );
}

function VisitLine({ visit, onOpen }: { visit: PersonVisit; onOpen: (id: string) => void }) {
  return (
    <li className="border-b border-border last:border-b-0">
      <button type="button" onClick={() => onOpen(visit.id)} className="grid min-h-11 w-full gap-0.5 py-2.5 text-left transition-colors hover:text-foreground focus-visible:text-foreground">
        <span className="text-sm text-foreground">{formatDateTime(new Date(visit.started_at))}</span>
        <span className="text-xs text-muted-foreground">
          {[visit.city, deviceLabel(visit.device), pagesText(visit.pages)].filter(Boolean).join(", ")}
        </span>
      </button>
    </li>
  );
}

export function PersonSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-5 p-4 sm:p-5">
      <div className="grid grid-cols-2 gap-4">
        {Array.from({ length: 4 }, (_, i) => (
          <div key={i} className="grid gap-1.5">
            <Skeleton className="h-2.5 w-16" />
            <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
          </div>
        ))}
      </div>
      {Array.from({ length: 3 }, (_, i) => (
        <Skeleton key={i} className={`h-4 ${skeletonWidth(i + 2)}`} />
      ))}
    </div>
  );
}

/** One person: how to reach them, their lists with told dates and their visits. Each visit opens as its timeline. */
export function PersonSheet({ id, onClose, onOpen }: { id: string | null; onClose: () => void; onOpen?: (id: string) => void }) {
  const { can } = useSession();
  const detail = usePerson(id);
  const remove = useRemovePerson();
  const [asking, setAsking] = useState(false);
  const [merging, setMerging] = useState(false);
  const [visit, setVisit] = useState<string | null>(null);
  const [done, showDone] = useTransientMessage(6000);
  const person = detail.data?.person;
  const removeError = remove.error instanceof ApiError && remove.error.code === "HAS_ORDERS" ? remove.error.message : remove.error ? errorMessage(remove.error) : null;

  return (
    <>
      <DetailSheet
        open={id !== null}
        onOpenChange={(o) => !o && onClose()}
        title={person ? person.name || whoText(person) : "Person"}
        description={person ? `Joined ${formatDateTime(new Date(person.joined_at))}` : undefined}
        footer={
          person && can("people.manage") ? (
            <div className="flex flex-wrap gap-2">
              {/* A record without an account (a number left on Notify me) can join the account of the same person. */}
              {detail.data && !detail.data.account && onOpen ? (
                <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => setMerging(true)}>
                  Merge into an account
                </Button>
              ) : null}
              <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => { remove.reset(); setAsking(true); }}>
                Remove this person
              </Button>
            </div>
          ) : person ? (
            <p className="text-sm text-muted-foreground">Only owners and admins merge or remove people.</p>
          ) : undefined
        }
      >
        {person ? (
          <>
            <dl className="grid grid-cols-2 gap-x-4 gap-y-4 border-b border-border p-4 sm:p-5">
              {person.phone ? <Fact label="Mobile number" value={person.phone} /> : null}
              {person.email ? <Fact label="Email" value={person.email} /> : null}
              <Fact label="Contact" value={contactText(person.contact_ok, detail.data?.contact_ok_at ?? null)} />
              <Fact label="First came from" value={person.source || "Not known"} />
              <Fact label="Place" value={person.city || "Not known"} />
            </dl>
            {detail.data?.account ? <AccountPart personId={person.id} name={person.name || person.email} account={detail.data.account} /> : null}
            {detail.data ? <OrdersPart orders={detail.data.orders} /> : null}
            {detail.data?.complaints ? <ComplaintsPart complaints={detail.data.complaints} /> : null}
            {detail.data && detail.data.orders.count > 0 ? <ReviewsLink of="person" id={person.id} /> : null}
            {detail.data ? <ActivityPart activity={detail.data.activity} /> : null}
            {detail.data ? <ChoicesPart choices={detail.data.choices} /> : null}
            <div className="border-b border-border p-4 sm:p-5">
              <h3 className="flex items-center gap-2 mb-1 text-sm font-medium text-foreground"><TitleIcon icon={ListChecks} />Lists</h3>
              {person.signup_page ? <p className="text-sm text-foreground">{signupText(person.signup_page)}</p> : null}
              {person.lists.length === 0 ? (
                person.signup_page ? null : <p className="text-sm text-muted-foreground">Not on any list.</p>
              ) : (
                <ul aria-label="Lists this person is on">
                  {person.lists.map((j) => (
                    <ListLine key={`${j.kind}:${j.id}`} join={j} />
                  ))}
                </ul>
              )}
            </div>
            <div className="p-4 sm:p-5">
              <h3 className="flex items-center gap-2 mb-1 text-sm font-medium text-foreground"><TitleIcon icon={Footprints} />Visits</h3>
              {detail.data?.visits.length ? (
                <ul aria-label="Visits of this person">
                  {detail.data.visits.map((v) => (
                    <VisitLine key={v.id} visit={v} onOpen={setVisit} />
                  ))}
                </ul>
              ) : (
                <p className="text-sm text-muted-foreground">No visits are linked to this person.</p>
              )}
            </div>
          </>
        ) : detail.error ? (
          <p role="alert" className="p-4 text-sm text-danger sm:p-5">{errorMessage(detail.error)}</p>
        ) : (
          <PersonSkeleton />
        )}
      </DetailSheet>
      <VisitSheet id={visit} onClose={() => setVisit(null)} hidePersonLink />
      {person && onOpen ? (
        <MergeDialog
          person={person}
          open={merging}
          onOpenChange={setMerging}
          onMerged={(into, done) => {
            setMerging(false);
            showDone(mergedText(done));
            onOpen(into);
          }}
        />
      ) : null}
      <p role="status" aria-live="polite" className="sr-only">{done}</p>
      <ConfirmDialog
        open={asking}
        onOpenChange={(o) => !o && !remove.isPending && setAsking(false)}
        title="Remove this person?"
        description={
          detail.data?.account
            ? "Their details, account, lists and bag are deleted, and they are signed out everywhere. Their visits stay without a name, so the day's numbers do not change. This cannot be undone."
            : "Their details, lists and device link are deleted. Their visits stay without a name, so the day's numbers do not change. This cannot be undone."
        }
        confirmLabel="Remove"
        pendingLabel="Removing"
        pending={remove.isPending}
        destructive
        error={removeError}
        onConfirm={() => id && remove.mutate(id, { onSuccess: () => { showDone(REMOVED_TEXT); setAsking(false); onClose(); } })}
      />
    </>
  );
}
