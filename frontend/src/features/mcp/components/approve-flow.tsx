"use client";

import { useQuery } from "@tanstack/react-query";
import { ShieldCheck, X } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useEffect, useState, useSyncExternalStore } from "react";

import { Button } from "@/components/ui/button";
import { ApiError, hardNavigate, loginUrl } from "@/lib/api/client";
import { formatClock } from "@/lib/format";
import { duration, ease } from "@/lib/motion";

import { sessionQueryFn, useStepUp } from "../../auth/api/hooks";
import { authKeys } from "../../auth/api/keys";
import { AuthCardSkeleton } from "../../auth/components/auth-card-skeleton";
import { signInMessage } from "../../auth/lib/messages";
import { type Approval, useApprovalCheck, useDecideApproval } from "../api";
import { Part, STAGGER } from "./card-part";
import { FreshProof, type Proof } from "./fresh-proof";

const KEY_STORE = "norave-approval";
const noChange = () => () => {};
const keyNow = () => window.location.hash.slice(1) || sessionStorage.getItem(KEY_STORE) || "";

/**
 * The key the app's link carries after #. It is kept for this tab only and taken out of the address at once, so it
 * never sits in the history, a screenshot or the sign in page's address (which reaches a server log).
 */
export function useApprovalKey(): string | null {
  const key = useSyncExternalStore(noChange, keyNow, () => null);
  useEffect(() => {
    if (!key || !window.location.hash) return;
    sessionStorage.setItem(KEY_STORE, key);
    window.history.replaceState(window.history.state, "", window.location.pathname);
  }, [key]);
  return key;
}

/**
 * The Approve page (Phase 18, F3a): an app asked for a step the screens guard with a fresh code, for example changing
 * a barcode once it is set. The same member reads the step here and approves it with their code, or says no.
 */
export function ApproveFlow() {
  const key = useApprovalKey();
  const session = useQuery({ queryKey: authKeys.session(), queryFn: sessionQueryFn, retry: false });
  const signedOut = session.error instanceof ApiError && session.error.status === 401;

  useEffect(() => {
    if (signedOut) hardNavigate(loginUrl("/approve"));
  }, [signedOut]);

  const check = useApprovalCheck(key ?? "", session.isSuccess && !!key);
  const gone = check.error instanceof ApiError && check.error.status === 404;
  useEffect(() => {
    if (gone) sessionStorage.removeItem(KEY_STORE);
  }, [gone]);
  if (key === null || session.isPending || signedOut || (session.isSuccess && !!key && check.isPending)) return <AuthCardSkeleton />;
  if (!key) return <Closed title="This page needs the app's link" message="Open the link the app gave you, or ask the app again for a new one." />;
  if (session.isError || check.isError || !check.data) {
    const msg = gone && check.error instanceof ApiError ? check.error.message : "Mission Control could not read this approval just now. Open the link again.";
    return <Closed title="Nothing to approve here" message={msg} />;
  }
  return <ApproveCard approvalKey={key} info={check.data} />;
}

function Closed({ title, message }: { title: string; message: string }) {
  return (
    <div className="flex flex-col gap-4 text-center">
      <h1 className="font-display text-2xl text-balance text-foreground">{title}</h1>
      <p className="text-sm text-muted-foreground">{message}</p>
      <p className="text-sm text-muted-foreground">You can close this tab.</p>
    </div>
  );
}

type Outcome = "approved" | "cancelled" | null;

/** What the page says once the step is no longer waiting. */
function outcomeWords(info: Approval, outcome: Outcome): string | null {
  if (outcome === "cancelled") return "Not approved, so nothing changed.";
  if (outcome === "approved" || info.state === "approved") return `Approved. Go back to ${info.app} within five minutes and say it is done, so it makes the change.`;
  if (info.state === "done") return `Done. ${info.app} has made this change.`;
  if (info.state === "expired") return `This approval has closed, so nothing changed. Ask ${info.app} again for a new one.`;
  return null;
}

function ApproveCard({ approvalKey, info }: { approvalKey: string; info: Approval }) {
  const [failures, setFailures] = useState(0);
  const [outcome, setOutcome] = useState<Outcome>(null);
  const stepUp = useStepUp();
  const approve = useDecideApproval(true);
  const cancel = useDecideApproval(false);
  const reduce = useReducedMotion();
  const busy = stepUp.isPending || approve.isPending || cancel.isPending;
  const settled = outcomeWords(info, outcome);
  const production = info.environment === "Production";

  const confirm = (proof: Proof) => {
    if (busy || settled) return;
    stepUp.mutate(proof, {
      onSuccess: () => approve.mutate(approvalKey, { onSuccess: () => setOutcome("approved"), onError: () => setFailures((n) => n + 1) }),
      onError: () => setFailures((n) => n + 1),
    });
  };

  const sayNo = () => {
    if (busy || settled) return;
    cancel.mutate(approvalKey, { onSuccess: () => setOutcome("cancelled") });
  };

  // A decided step is over: the tab forgets its key when the page closes, so a later bare visit asks for the app's link
  // again. Not at once: the page reads its key from storage on every render, and the answer must stay on screen while
  // the person goes back to the app. Saying no is only ever the button, never a stray key press.
  const over = settled !== null;
  useEffect(() => (over ? () => sessionStorage.removeItem(KEY_STORE) : undefined), [over]);

  const failure = stepUp.error ?? approve.error ?? cancel.error;
  const error = failure ? signInMessage(failure) : null;

  return (
    <motion.div initial="hidden" animate="show" variants={STAGGER} className="flex flex-col gap-6">
      <Part className="flex flex-col items-center gap-1.5 text-center">
        <p className="text-[0.7rem] tracking-[0.25em] text-muted-foreground uppercase">Approve a step</p>
        <h1 className="font-display text-2xl text-balance text-foreground">{info.app} asks to make a change</h1>
        <p className={production ? "border-b border-foreground pb-0.5 text-sm font-medium text-foreground" : "text-sm text-muted-foreground"}>{info.environment}</p>
      </Part>

      <Part className="flex flex-col gap-2 border-y border-border py-4 text-sm">
        <p className="text-[0.7rem] tracking-[0.25em] text-muted-foreground uppercase">The step</p>
        <p className="text-foreground">{info.action.replace(` (${info.environment})`, "")}</p>
        <p className="text-muted-foreground">
          Asked at {formatClock(new Date(info.asked_at))}. Open until {formatClock(new Date(info.expires_at))}.
        </p>
      </Part>

      <Part>
        <AnimatePresence mode="wait" initial={false}>
          {settled ? (
            <motion.p
              key="settled"
              initial={reduce ? { opacity: 0 } : { opacity: 0, y: 6 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: duration.base, ease }}
              role="status"
              className="text-center text-sm text-foreground"
            >
              {settled}
            </motion.p>
          ) : (
            <motion.div key="ask" exit={{ opacity: 0 }} transition={{ duration: duration.fast }}>
              <FreshProof
                twoFactorOn={info.two_factor_on}
                busy={busy}
                failures={failures}
                error={error}
                label="Your code to approve"
                action="Approve"
                busyWord={cancel.isPending ? "Saying no" : "Approving"}
                icon={ShieldCheck}
                onProof={confirm}
              />
            </motion.div>
          )}
        </AnimatePresence>
      </Part>

      <Part>
        {settled ? (
          <p className="text-center text-sm text-muted-foreground">You can close this tab.</p>
        ) : (
          <Button type="button" variant="outline" className="h-11 w-full" disabled={busy} onClick={sayNo}>
            <X aria-hidden strokeWidth={1.5} />
            {cancel.isPending ? "Saying no" : "Do not approve"}
          </Button>
        )}
      </Part>
    </motion.div>
  );
}
