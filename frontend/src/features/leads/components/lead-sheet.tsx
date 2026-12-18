"use client";

import { CalendarCheck, CircleDot, CircleOff, ExternalLink, Factory, Globe, Handshake, MessageCircle, MessageSquareReply, Phone, Send, Shapes, Store } from "lucide-react";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { DateField } from "@/components/shared/date-field";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField } from "@/components/shared/form-field";
import { LabelRow } from "@/components/shared/restore-default";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { useVendorFromLead } from "@/features/finance/api/vendors";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { useDeleteLead, useUpdateLead } from "../api/hooks";
import { LEAD_KINDS, LEAD_STATUSES, type Lead } from "../api/schemas";
import { leadFacts, ratingText, telHref, webHref, whatsappHref } from "../lib/contact";

/** Where a lead stands and what it is, one tap each (E8e). */
const STATUS_ICONS = { new: CircleDot, contacted: Send, replied: MessageSquareReply, visiting: CalendarCheck, partner: Handshake, not_interested: CircleOff } as const;
const KIND_ICONS = { supplier: Factory, shop: Store, other: Shapes } as const;
const STATUS_CHOICES = LEAD_STATUSES.map((o) => ({ ...o, icon: STATUS_ICONS[o.value] }));
const KIND_CHOICES = LEAD_KINDS.map((o) => ({ ...o, icon: KIND_ICONS[o.value] }));

const LINK = "inline-flex min-h-11 items-center gap-2 border border-border px-3 text-sm text-foreground transition-colors hover:bg-surface sm:min-h-9";

function ContactLinks({ lead }: { lead: Lead }) {
  const tel = telHref(lead.phone);
  const wa = whatsappHref(lead.phone);
  const web = webHref(lead.website);
  const map = webHref(lead.maps_url);
  if (!tel && !web && !map) return <p className="text-sm text-muted-foreground">No phone, website or map link saved.</p>;
  return (
    <div className="flex flex-wrap gap-2">
      {tel ? (
        <a href={tel} className={LINK}>
          <Phone aria-hidden className="size-4" strokeWidth={1.5} />
          Call
        </a>
      ) : null}
      {wa ? (
        <a href={wa} target="_blank" rel="noopener noreferrer" className={LINK}>
          <MessageCircle aria-hidden className="size-4" strokeWidth={1.5} />
          WhatsApp
        </a>
      ) : null}
      {web ? (
        <a href={web} target="_blank" rel="noopener noreferrer" className={LINK}>
          <Globe aria-hidden className="size-4" strokeWidth={1.5} />
          Website
        </a>
      ) : null}
      {map ? (
        <a href={map} target="_blank" rel="noopener noreferrer" className={LINK}>
          <ExternalLink aria-hidden className="size-4" strokeWidth={1.5} />
          Open in Maps
        </a>
      ) : null}
    </div>
  );
}

function Facts({ lead }: { lead: Lead }) {
  const rows: [string, string][] = [
    ["Phone", lead.phone],
    ["Category", lead.category],
    ["Address", lead.address],
    ["Rating", ratingText(lead.rating, lead.reviews)],
    ["Added", `${formatStamp(lead.created_at)}${lead.created_by_name ? ` by ${lead.created_by_name}` : ""}, ${lead.source === "csv" ? "from a CSV" : lead.source === "places" ? "from Google" : "by hand"}`],
  ];
  return (
    <dl className="grid gap-2 text-sm sm:grid-cols-[7rem_1fr]">
      {rows
        .filter(([, v]) => v)
        .map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-muted-foreground">{k}</dt>
            <dd className="text-foreground [overflow-wrap:anywhere]">{v}</dd>
          </div>
        ))}
    </dl>
  );
}

/** A first WhatsApp message (E8e): written by AI from the lead as it is on screen, never saved, sent from the person's own WhatsApp. */
function FirstMessage({ lead }: { lead: Lead }) {
  const id = useId();
  const [text, setText] = useState("");
  const send = whatsappHref(lead.phone, text);
  return (
    <div className="grid gap-1.5 border-t border-border pt-4">
      <LabelRow htmlFor={id} label="First message" className="text-sm" ai={{ field: "lead.message", value: text, onChange: setText, facts: leadFacts(lead), fillFrom: "the lead and its notes", verb: "send" }} />
      <Textarea id={id} value={text} maxLength={600} rows={4} onChange={(e) => setText(e.target.value)} aria-describedby={`${id}-hint`} />
      <p id={`${id}-hint`} className="text-xs text-muted-foreground">Not saved. {send ? "WhatsApp opens with it typed in, ready to send." : "No mobile number is saved, so copy it from here."}</p>
      {send && text.trim() ? (
        <a href={send} target="_blank" rel="noopener noreferrer" className={`${LINK} w-fit`}>
          <MessageCircle aria-hidden className="size-4" strokeWidth={1.5} />
          Send on WhatsApp
        </a>
      ) : null}
    </div>
  );
}

type FormState = { kind: string; status: string; notes: string; next_follow_up: string };

/** One lead: ways to reach them, the facts, and the follow up (state, notes, next date). */
function LeadForm({ lead, canManage, onClose }: { lead: Lead; canManage: boolean; onClose: (text?: string) => void }) {
  const ids = { status: useId(), kind: useId(), date: useId(), notes: useId() };
  const [form, setForm] = useState<FormState>({ kind: lead.kind, status: lead.status, notes: lead.notes, next_follow_up: lead.next_follow_up });
  const [confirming, setConfirming] = useState(false);
  const update = useUpdateLead(lead.id);
  const remove = useDeleteLead();
  const dirty = form.kind !== lead.kind || form.status !== lead.status || form.notes !== lead.notes || form.next_follow_up !== lead.next_follow_up;
  const set = (patch: Partial<FormState>) => setForm((f) => ({ ...f, ...patch }));
  const { can } = useSession();
  const router = useRouter();
  const makeVendor = useVendorFromLead();
  const vendorErr = makeVendor.error instanceof ApiError ? makeVendor.error : null;

  return (
    <>
      <div className="grid gap-5 p-4 sm:p-5">
        <ContactLinks lead={lead} />
        <Facts lead={lead} />
        {!canManage ? <p className="text-sm text-muted-foreground">Owners, admins and operations change leads and write to them. You can read this one.</p> : null}
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id={ids.status} label="Where it stands" className="sm:col-span-2">
            <ChoiceToggle label="Where it stands" options={STATUS_CHOICES} value={form.status} onChange={(v) => set({ status: v })} disabled={!canManage} className="grid-cols-2 sm:grid-cols-3" />
          </FormField>
          <FormField id={ids.kind} label="Kind" className="sm:col-span-2">
            <ChoiceToggle label="Kind" options={KIND_CHOICES} value={form.kind} onChange={(v) => set({ kind: v })} disabled={!canManage} className="grid-cols-1 sm:grid-cols-3" />
          </FormField>
          <FormField id={ids.date} label="Next follow up">
            <DateField id={ids.date} label="Next follow up" placeholder="Not set" clearable value={form.next_follow_up} onChange={(v) => set({ next_follow_up: v })} disabled={!canManage} />
          </FormField>
        </div>
        <FormField id={ids.notes} label="Notes" hint="What they make, prices, minimum order, who to ask for.">
          <Textarea id={ids.notes} value={form.notes} maxLength={2000} rows={5} onChange={(e) => set({ notes: e.target.value })} disabled={!canManage} />
        </FormField>
        {update.error ? <p role="alert" className="text-sm text-danger">{errorMessage(update.error)}</p> : null}
        {canManage ? <FirstMessage lead={{ ...lead, kind: form.kind, notes: form.notes }} /> : null}
        {/* Phase 11a: a lead NORAVÉ buys from becomes a vendor; a second tap opens the one already made. */}
        <div className="grid gap-2 border-t border-border pt-4">
          {can("vendors.manage") ? (
            <>
              <Button
                type="button"
                variant="outline"
                className="h-11 w-fit sm:h-9"
                disabled={makeVendor.isPending}
                onClick={() => makeVendor.mutate(lead.id, { onSuccess: (v) => router.push(`/vendors?vendor=${encodeURIComponent(v.id)}`) })}
              >
                {makeVendor.isPending ? "Making the vendor" : "Make a vendor"}
              </Button>
              <p className="text-xs text-muted-foreground">Once you buy from them. Vendors keeps what is spent with them.</p>
            </>
          ) : (
            <p className="text-xs text-muted-foreground">Owners and admins make a lead a vendor once NORAVÉ buys from them.</p>
          )}
          {makeVendor.error ? (
            <p role="alert" className="flex flex-wrap items-center gap-x-3 text-sm text-danger">
              {/* A vendor with this name already: say so plainly and offer it, rather than a form error with no form. */}
              {vendorErr?.fields?.name ?? errorMessage(makeVendor.error)}
              {vendorErr?.fields?.other_id ? (
                <Button type="button" variant="link" className="h-11 px-0 sm:h-9" onClick={() => router.push(`/vendors?vendor=${encodeURIComponent(vendorErr.fields?.other_id ?? "")}`)}>
                  Open that vendor
                </Button>
              ) : null}
            </p>
          ) : null}
        </div>
      </div>
      {canManage ? (
        <footer className="sticky bottom-0 flex flex-wrap items-center gap-2 border-t border-border bg-background p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:px-5">
          <Button type="button" variant="ghost" className="mr-auto h-11 px-3 text-danger sm:h-9" onClick={() => setConfirming(true)}>
            Delete
          </Button>
          <Button type="button" className="h-11 px-4 sm:h-9" disabled={!dirty || update.isPending} onClick={() => update.mutate(form, { onSuccess: () => onClose("Lead saved.") })}>
            {update.isPending ? "Saving" : "Save"}
          </Button>
        </footer>
      ) : null}
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={`Delete ${lead.name}?`}
        description="The lead and its notes are removed for good. Searching Google again can bring the place back."
        confirmLabel="Delete lead"
        pendingLabel="Deleting"
        destructive
        pending={remove.isPending}
        error={remove.error ? errorMessage(remove.error) : null}
        onConfirm={() => remove.mutate(lead.id, { onSuccess: () => { setConfirming(false); onClose("Lead deleted."); } })}
      />
    </>
  );
}

export function LeadSheet({ lead, canManage, onClose }: { lead: Lead | null; canManage: boolean; onClose: (text?: string) => void }) {
  return (
    <DetailSheet open={lead !== null} onOpenChange={(o) => { if (!o) onClose(); }} title={lead?.name ?? "Lead"} description={lead ? [lead.category, lead.city].filter(Boolean).join(", ") : undefined}>
      {lead ? <LeadForm key={lead.id + lead.updated_at} lead={lead} canManage={canManage} onClose={onClose} /> : null}
    </DetailSheet>
  );
}
