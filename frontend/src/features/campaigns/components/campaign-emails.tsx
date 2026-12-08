"use client";

import { memo, useMemo, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { peopleText } from "../api/people";
import { type CampaignEmail, type CampaignEmails as Data, EMAIL_LIMITS, NO_LOG, NO_SEND, NO_WRITE, useCallBackEmail, useCampaignEmails, useDeleteEmail, useStopEmail } from "../api/emails";
import { CampaignEmailEditor } from "./campaign-email-editor";
import { EmailLogDialog } from "./email-log-dialog";
import { EmailSendDialog, pacingText } from "./email-send-dialog";

/** Where an email is, in a line. */
export function stateText(e: CampaignEmail): string {
  switch (e.state) {
    case "draft":
      return "Draft";
    case "scheduled":
      return e.send_at ? `Goes ${formatStamp(e.send_at)}` : "Waits for its time";
    case "sent":
      return e.waiting > 0 ? `Going out since ${formatStamp(e.handed_at)}` : `Sent ${formatStamp(e.handed_at)}`;
    case "stopped":
      return `Stopped ${formatStamp(e.stopped_at)}`;
  }
}

/** What the store did with it so far: "Sent to 12 of 40. 28 waiting. 1 unsubscribed." */
export function progressText(e: CampaignEmail): string {
  if (e.state === "draft" || e.state === "scheduled") return "";
  const parts = [`Sent to ${e.sent.toLocaleString("en-IN")} of ${e.people.toLocaleString("en-IN")}.`];
  if (e.waiting) parts.push(`${e.waiting.toLocaleString("en-IN")} waiting.`);
  if (e.said_no) parts.push(`${e.said_no.toLocaleString("en-IN")} said no since.`);
  if (e.called_off) parts.push(`${e.called_off.toLocaleString("en-IN")} not sent after the stop.`);
  if (e.cannot) parts.push(`${e.cannot.toLocaleString("en-IN")} have no email to send to.`);
  if (e.failed) parts.push(`${e.failed.toLocaleString("en-IN")} refused by the mail service.`);
  if (e.unsubscribed) parts.push(`${e.unsubscribed.toLocaleString("en-IN")} unsubscribed.`);
  return parts.join(" ");
}

type Acts = { onEdit: (e: CampaignEmail) => void; onDelete: (e: CampaignEmail) => void; onSend: (e: CampaignEmail) => void; onCallBack: (e: CampaignEmail) => void; onStop: (e: CampaignEmail) => void; onLog: (e: CampaignEmail) => void };

const EmailRow = memo(function EmailRow({ e, data, busy, acts }: { e: CampaignEmail; data: Data; busy: boolean; acts: Acts }) {
  const progress = progressText(e);
  const BTN = "h-11 px-3 sm:h-9";
  return (
    <li className="flex flex-col gap-2 px-3 py-2.5">
      <div className="min-w-0">
        <p className="truncate text-sm font-medium">{e.subject}</p>
        <p className="text-xs text-muted-foreground">
          {stateText(e)}
          {e.sent_by && e.state !== "draft" ? `, by ${e.sent_by}` : ""}
        </p>
        {progress ? <p className="text-xs">{progress}</p> : null}
      </div>
      <div className="flex flex-wrap gap-2">
        {e.state === "draft" && data.can_edit ? (
          <>
            <Button type="button" variant="outline" className={BTN} disabled={busy} onClick={() => acts.onEdit(e)}>
              Edit
            </Button>
            <Button type="button" variant="ghost" className={BTN} disabled={busy} aria-label={`Delete ${e.subject}`} onClick={() => acts.onDelete(e)}>
              Delete
            </Button>
          </>
        ) : null}
        {e.state === "draft" && data.can_send ? (
          <Button type="button" className={BTN} disabled={busy} onClick={() => acts.onSend(e)}>
            Send
          </Button>
        ) : null}
        {e.state === "scheduled" && data.can_send ? (
          <Button type="button" variant="outline" className={BTN} disabled={busy} onClick={() => acts.onCallBack(e)}>
            Call back
          </Button>
        ) : null}
        {e.state === "sent" && e.waiting > 0 && data.can_send ? (
          <Button type="button" variant="outline" className={BTN} disabled={busy} onClick={() => acts.onStop(e)}>
            Stop sending
          </Button>
        ) : null}
        {(e.state === "sent" || e.state === "stopped") && data.can_see_log ? (
          <Button type="button" variant="ghost" className={BTN} onClick={() => acts.onLog(e)}>
            See who got it
          </Button>
        ) : null}
      </div>
    </li>
  );
});

export function CampaignEmailsSkeleton() {
  return (
    <div aria-hidden className="flex flex-col gap-3">
      {[0, 1, 2].map((i) => (
        <Skeleton key={i} className={`h-4 ${skeletonWidth(i)}`} />
      ))}
      <Skeleton className="h-11 w-36 sm:h-9" />
    </div>
  );
}

/** Why a role sees fewer buttons, in a line under the list. */
function limitsText(d: Data): string {
  if (!d.can_edit) return `${NO_WRITE} ${NO_SEND}`;
  if (!d.can_send) return `${NO_SEND} ${NO_LOG}`;
  return "";
}

/**
 * A saved campaign's emails (15d): who they reach, what came of them (visits and paid orders from its links), and each
 * email with where it is. Editors write and test; owners and admins send now or at a time, call back and stop.
 */
export function CampaignEmails({ campaignId }: { campaignId: string }) {
  const emails = useCampaignEmails(campaignId);
  const remove = useDeleteEmail(campaignId);
  const callBack = useCallBackEmail(campaignId);
  const stop = useStopEmail(campaignId);
  const [editing, setEditing] = useState<CampaignEmail | "new" | null>(null);
  const [deleting, setDeleting] = useState<CampaignEmail | null>(null);
  const [sending, setSending] = useState<CampaignEmail | null>(null);
  const [stopping, setStopping] = useState<CampaignEmail | null>(null);
  const [log, setLog] = useState<CampaignEmail | null>(null);
  const callBackNow = callBack.mutate;
  // Stable, so a row redraws only when its own email changes.
  const acts = useMemo<Acts>(() => ({ onEdit: setEditing, onDelete: setDeleting, onSend: setSending, onCallBack: (e) => callBackNow(e.id), onStop: setStopping, onLog: setLog }), [callBackNow]);

  if (emails.isPending) return <CampaignEmailsSkeleton />;
  if (emails.isError) {
    return (
      <div className="flex flex-wrap items-center gap-2">
        <p role="alert" className="text-sm text-danger">
          {errorMessage(emails.error)}
        </p>
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void emails.refetch()}>
          Try again
        </Button>
      </div>
    );
  }
  const d = emails.data;
  const busy = remove.isPending || callBack.isPending || stop.isPending;
  const limits = limitsText(d);
  const actionError = callBack.error ?? null;

  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm">
        {d.reach === 0 ? "Nobody on this campaign said yes to offers yet, so its emails reach nobody." : `Its emails reach ${peopleText(d.reach)} who said yes to offers.`}
        {d.left_out ? ` ${d.left_out === 1 ? "1 person who shops with NORAVÉ is" : `${peopleText(d.left_out)} who shop with NORAVÉ are`} left out: no yes to offers, or no email.` : ""}
      </p>
      <p className="text-xs text-muted-foreground">
        From its links: {d.results.visits.toLocaleString("en-IN")} {d.results.visits === 1 ? "visit" : "visits"}, {d.results.paid_orders.toLocaleString("en-IN")} paid {d.results.paid_orders === 1 ? "order" : "orders"}.
      </p>
      {d.emails.length ? (
        <ul className="divide-y divide-border border border-border">
          {d.emails.map((e) =>
            editing !== null && editing !== "new" && editing.id === e.id ? (
              <li key={e.id} className="p-0">
                <CampaignEmailEditor campaignId={campaignId} email={e} defaults={d.defaults} onClose={() => setEditing(null)} />
              </li>
            ) : (
              <EmailRow key={e.id} e={e} data={d} busy={busy} acts={acts} />
            ),
          )}
        </ul>
      ) : (
        <p className="text-sm text-muted-foreground">No emails yet.</p>
      )}
      {editing === "new" ? <CampaignEmailEditor campaignId={campaignId} email={null} defaults={d.defaults} onClose={() => setEditing(null)} /> : null}
      {d.can_edit && editing === null ? (
        d.emails.length < EMAIL_LIMITS.emails ? (
          <div>
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => setEditing("new")}>
              New email
            </Button>
          </div>
        ) : (
          <p className="text-xs text-muted-foreground">A campaign holds {EMAIL_LIMITS.emails} emails at most.</p>
        )
      ) : null}
      {actionError ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(actionError)}
        </p>
      ) : null}
      {limits ? <p className="text-xs text-muted-foreground">{limits}</p> : null}
      <p className="text-xs text-pretty text-muted-foreground">{pacingText(d.daily_share)}</p>

      <EmailSendDialog campaignId={campaignId} email={sending} reach={d.reach} dailyShare={d.daily_share} teamOnly={d.team_only} onOpenChange={(o) => !o && setSending(null)} />
      <EmailLogDialog campaignId={campaignId} email={log} onOpenChange={(o) => !o && setLog(null)} />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(o) => {
          if (o || remove.isPending) return;
          remove.reset();
          setDeleting(null);
        }}
        title={deleting ? `Delete ${deleting.subject}?` : ""}
        description="The draft is gone for good. Nobody got it."
        confirmLabel="Delete email"
        pendingLabel="Deleting"
        pending={remove.isPending}
        destructive
        error={remove.error ? errorMessage(remove.error) : null}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
      />
      <ConfirmDialog
        open={stopping !== null}
        onOpenChange={(o) => {
          if (o || stop.isPending) return;
          stop.reset();
          setStopping(null);
        }}
        title={stopping ? `Stop sending ${stopping.subject}?` : ""}
        description={stopping ? `${peopleText(stopping.waiting)} waiting will not get it. Those it reached already keep it. This cannot be undone.` : ""}
        confirmLabel="Stop sending"
        pendingLabel="Stopping"
        pending={stop.isPending}
        destructive
        error={stop.error ? errorMessage(stop.error) : null}
        onConfirm={() => stopping && stop.mutate(stopping.id, { onSuccess: () => setStopping(null) })}
      />
    </div>
  );
}
