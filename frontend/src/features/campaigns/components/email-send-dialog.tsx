"use client";

import { CalendarClock, Send } from "lucide-react";
import { useState } from "react";

import { type ChoiceOption, ChoiceToggle } from "@/components/shared/choice-toggle";
import { DateTimeField } from "@/components/shared/date-time-field";
import { FormField } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { ApiError, errorMessage } from "@/lib/api/client";

import { peopleText } from "../api/people";
import { type CampaignEmail, useSendEmail } from "../api/emails";

type When = "now" | "later";
const WHEN: readonly ChoiceOption<When>[] = [
  { value: "now", label: "Now", icon: Send },
  { value: "later", label: "At a time", icon: CalendarClock },
];

/** The store's rules, in a line: why a big send takes days. */
export function pacingText(dailyShare: number): string {
  return `The store sends at most ${dailyShare.toLocaleString("en-IN")} a day, one email a person a day, never between 9 PM and 9 AM, so a big list takes a few days.`;
}

type Props = {
  campaignId: string;
  email: CampaignEmail | null;
  reach: number;
  dailyShare: number;
  teamOnly: boolean;
  onOpenChange: (open: boolean) => void;
};

/** Sending a draft now or at a time (15d), to the campaign's people who said yes to offers. Owners and admins. */
export function EmailSendDialog({ campaignId, email, reach, dailyShare, teamOnly, onOpenChange }: Props) {
  const [when, setWhen] = useState<When>("now");
  const [at, setAt] = useState("");
  const send = useSendEmail(campaignId);
  const fieldError = send.error instanceof ApiError ? send.error.fields?.send_at : undefined;
  const close = (o: boolean) => {
    if (send.isPending) return;
    if (!o) {
      send.reset();
      setWhen("now");
      setAt("");
    }
    onOpenChange(o);
  };

  return (
    <FormModal
      open={email !== null}
      onOpenChange={close}
      title={email ? `Send ${email.subject}?` : ""}
      description={`It goes to ${peopleText(reach)} who said yes to offers. The store checks each yes again just before sending.`}
      submitLabel={when === "now" ? "Send now" : "Send later"}
      savingLabel="Sending"
      pending={send.isPending}
      submitDisabled={reach === 0 || (when === "later" && !at)}
      error={send.error && !fieldError ? errorMessage(send.error) : null}
      onSubmit={() => email && send.mutate({ emailId: email.id, sendAt: when === "later" ? at : undefined }, { onSuccess: () => close(false) })}
    >
      <ChoiceToggle label="When" options={WHEN} value={when} disabled={send.isPending} onChange={setWhen} />
      {when === "later" ? (
        <FormField id="email-send-at" label="Goes on" error={fieldError} hint="Up to 90 days ahead.">
          <DateTimeField id="email-send-at" label="Goes on" value={at} onChange={setAt} disabled={send.isPending} invalid={Boolean(fieldError)} describedBy={fieldError ? "email-send-at-error" : "email-send-at-hint"} />
        </FormField>
      ) : null}
      <p className="text-xs text-pretty text-muted-foreground">{pacingText(dailyShare)}</p>
      {teamOnly ? <p className="text-xs text-pretty text-muted-foreground">This is not the live store, so only the team&apos;s addresses get it.</p> : null}
      {reach === 0 ? <p className="text-sm text-danger">Nobody on this campaign said yes to offers yet.</p> : null}
    </FormModal>
  );
}
