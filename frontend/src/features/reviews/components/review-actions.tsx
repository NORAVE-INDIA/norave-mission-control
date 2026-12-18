"use client";

import { useId, useRef, useState } from "react";

import { LabelRow } from "@/components/shared/restore-default";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { FormModal } from "@/components/shared/form-modal";
import { LetterCount } from "@/components/shared/letter-count";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { type Errors, errorsOf, FieldNote } from "@/features/orders/components/order-parts";
import { ApiError } from "@/lib/api/client";

import { type ReviewAnswer, useAnswerReview } from "../api/hooks";
import { replyFacts } from "../lib/reply-facts";
import { HIDE_REASONS, MAX_REPLY, type Review, type ReviewAction } from "../api/schemas";
import type { Done } from "./review-card";

const BUTTON = "h-11 px-4 sm:h-9";

/** What each answer did, said once it went through. */
const DONE_WORDS: Record<Exclude<ReviewAction, "reply">, string> = {
  approve: "The review shows on the store.",
  approve_words: "The review shows on the store, without its photos.",
  hide: "The review is hidden. The buyer sees why on their order page.",
};

/** Why a review may be hidden, as the store names them. */
function HideForm({ review, onClose, onDone, onChanged }: { review: Review; onClose: () => void; onDone: Done; onChanged: (message: string) => void }) {
  const id = useId();
  const [reason, setReason] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const answer = useAnswerReview();
  const submit = () => {
    setErrors({});
    if (!reason) {
      setErrors({ reason: "Choose why it is hidden." });
      return;
    }
    answer.mutate(
      { id: review.id, action: "hide", reason, seen: review.updated_at },
      {
        onSuccess: () => {
          onClose();
          onDone(DONE_WORDS.hide);
        },
        // The buyer changed it since it was read: close, so the new words are read on the card before answering again.
        onError: (err) => (err instanceof ApiError && err.code === "REVIEW_CHANGED" ? onChanged(err.message) : setErrors(errorsOf(err))),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && onClose()}
      title="Hide this review"
      description="It leaves the store, or never reaches it. The buyer reads the reason you choose on their order page and may change their words."
      submitLabel="Hide the review"
      savingLabel="Hiding"
      pending={answer.isPending}
      error={errors.form}
      onSubmit={submit}
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-r`}>Why it is hidden</Label>
        <PxSelect id={`${id}-r`} label="Why it is hidden" value={reason} onChange={setReason} items={HIDE_REASONS} placeholder="Choose a reason" disabled={answer.isPending} invalid={!!errors.reason} describedBy={`${id}-rn`} />
        <FieldNote id={`${id}-rn`} error={errors.reason} hint="Only the reasons our published review rules name." />
      </div>
    </FormModal>
  );
}

/** One reply from NORAVÉ, under the review on the store. Saved empty, it is removed. */
function ReplyForm({ review, onClose, onDone }: { review: Review; onClose: () => void; onDone: Done }) {
  const id = useId();
  const [text, setText] = useState(review.reply);
  const [errors, setErrors] = useState<Errors>({});
  const answer = useAnswerReview();
  const letters = [...text.trim()].length;
  const submit = () => {
    setErrors({});
    if (letters > MAX_REPLY) {
      setErrors({ reply: `Write up to ${MAX_REPLY} letters.` });
      return;
    }
    answer.mutate(
      { id: review.id, action: "reply", reply: text, seen: review.updated_at },
      {
        onSuccess: () => {
          onClose();
          onDone(letters === 0 ? "The reply is removed." : review.state === "shown" ? "Your reply shows under the review on the store." : "Your reply is saved. It shows once the review does.");
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && onClose()}
      title={review.reply ? "Change your reply" : "Reply to this review"}
      description="Every shopper reads it under the review, so keep it short, warm and about the piece."
      submitLabel="Save reply"
      savingLabel="Saving"
      pending={answer.isPending}
      submitDisabled={!review.reply && letters === 0}
      error={errors.form}
      onSubmit={submit}
    >
      <div className="grid gap-1.5">
        <LabelRow htmlFor={`${id}-t`} label="Your reply" ai={{ field: "review.reply", value: text, onChange: setText, disabled: answer.isPending, facts: replyFacts(review) }} />
        <Textarea id={`${id}-t`} value={text} rows={5} disabled={answer.isPending} aria-invalid={!!errors.reply} aria-describedby={`${id}-tn`} onChange={(e) => setText(e.target.value)} />
        <p id={`${id}-tn`} className={errors.reply ? "text-xs text-danger" : "text-xs text-muted-foreground"}>
          {errors.reply || (
            <>
              {review.reply ? "Empty it and save to remove the reply. " : ""}
              <LetterCount n={letters} max={MAX_REPLY} />
            </>
          )}
        </p>
      </div>
    </FormModal>
  );
}

/**
 * The answers on one review, for owners, admins and editors. Waiting: approve with or without its photos, or hide it.
 * Shown: hide it, or show or drop its photos. Hidden: show it again. A reply can be written, changed or removed on any
 * review that is not hidden. Each answer carries the version read, so words the buyer changed since are read first.
 */
export function ReviewActions({ review: r, onDone }: { review: Review; onDone: Done }) {
  const answer = useAnswerReview();
  const [open, setOpen] = useState<"hide" | "reply" | "remove" | null>(null);
  const [problem, setProblem] = useState("");
  // A double tap lands before the buttons turn off, so the second one is dropped here, not sent and audited twice.
  const sending = useRef(false);
  const send = (body: Omit<ReviewAnswer, "id" | "seen">, done: string) => {
    if (sending.current) return;
    sending.current = true;
    setProblem("");
    answer.mutate(
      { id: r.id, seen: r.updated_at, ...body },
      {
        onSettled: () => {
          sending.current = false;
        },
        onSuccess: () => {
          setOpen(null);
          onDone(done);
        },
        onError: (err) => setProblem(errorsOf(err).form || "That did not go through. Try again."),
      },
    );
  };
  const busy = answer.isPending;
  const working = answer.variables?.action;
  return (
    <div className="grid gap-2">
      <div className="flex flex-wrap gap-2">
        {r.state === "waiting" ? (
          <>
            <Button type="button" className={BUTTON} disabled={busy} onClick={() => send({ action: "approve" }, DONE_WORDS.approve)}>
              {busy && working === "approve" ? "Approving" : "Approve"}
            </Button>
            {r.photos > 0 ? (
              <Button type="button" variant="outline" className={BUTTON} disabled={busy} onClick={() => send({ action: "approve_words" }, DONE_WORDS.approve_words)}>
                {busy && working === "approve_words" ? "Approving" : "Approve without photos"}
              </Button>
            ) : null}
          </>
        ) : null}
        {r.state === "shown" && r.photos > 0 ? (
          r.photos_shown ? (
            <Button type="button" variant="outline" className={BUTTON} disabled={busy} onClick={() => send({ action: "approve_words" }, "The store shows the words only now.")}>
              {busy && working === "approve_words" ? "Saving" : "Show words only"}
            </Button>
          ) : (
            <Button type="button" variant="outline" className={BUTTON} disabled={busy} onClick={() => send({ action: "approve" }, "The store shows the photos too now.")}>
              {busy && working === "approve" ? "Saving" : "Show the photos too"}
            </Button>
          )
        ) : null}
        {r.state === "hidden" ? (
          <Button
            type="button"
            className={BUTTON}
            disabled={busy}
            onClick={() => send({ action: r.photos_shown ? "approve" : "approve_words" }, "The review shows on the store again.")}
          >
            {busy && (working === "approve" || working === "approve_words") ? "Showing" : "Show again"}
          </Button>
        ) : null}
        {r.state !== "hidden" ? (
          <Button type="button" variant="outline" className={BUTTON} disabled={busy} onClick={() => setOpen("reply")}>
            {r.reply ? "Change reply" : "Reply"}
          </Button>
        ) : null}
        {r.state !== "hidden" && r.reply ? (
          <Button type="button" variant="outline" className={BUTTON} disabled={busy} onClick={() => setOpen("remove")}>
            Remove reply
          </Button>
        ) : null}
        {r.state !== "hidden" ? (
          <Button type="button" variant="outline" className={`${BUTTON} text-danger`} disabled={busy} onClick={() => setOpen("hide")}>
            Hide
          </Button>
        ) : null}
      </div>
      {problem && open !== "remove" ? (
        <p role="alert" className="text-sm text-danger">
          {problem}
        </p>
      ) : null}
      {open === "hide" ? <HideForm review={r} onClose={() => setOpen(null)} onDone={onDone} onChanged={(m) => { setOpen(null); setProblem(m); }} /> : null}
      {open === "reply" ? <ReplyForm review={r} onClose={() => setOpen(null)} onDone={onDone} /> : null}
      <ConfirmDialog
        open={open === "remove"}
        onOpenChange={(v) => !v && !busy && setOpen(null)}
        title="Remove your reply?"
        description="It leaves the store at once. You can write a new one any time."
        confirmLabel="Remove reply"
        pendingLabel="Removing"
        pending={busy}
        destructive
        error={open === "remove" ? problem : null}
        onConfirm={() => send({ action: "reply", reply: "" }, "The reply is removed.")}
      />
    </div>
  );
}
