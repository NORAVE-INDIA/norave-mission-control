"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import { StepUpDialog, type StepUpPayload } from "@/components/shared/step-up-dialog";
import { setStepUpHandler } from "@/lib/api/client";

import { useStepUp } from "../api/hooks";
import { stepUpMessage } from "../lib/messages";

type Waiting = { promise: Promise<boolean>; settle: (ok: boolean) => void };

/**
 * Lets the API client ask for a fresh 2FA code. When a request answers
 * STEP_UP_REQUIRED the dialog opens, and the request is retried once the
 * code is accepted. Cancelling lets the original error reach the screen.
 */
export function StepUpProvider({ children }: { children: React.ReactNode }) {
  const waiting = useRef<Waiting | null>(null);
  const [open, setOpen] = useState(false);
  const [failures, setFailures] = useState(0);
  const [usedCode, setUsedCode] = useState(true);
  const verify = useStepUp();

  useEffect(() => {
    setStepUpHandler(() => {
      if (waiting.current) return waiting.current.promise;
      let settle: (ok: boolean) => void = () => undefined;
      const promise = new Promise<boolean>((resolve) => {
        settle = resolve;
      });
      waiting.current = { promise, settle };
      setFailures(0);
      setOpen(true);
      return promise;
    });
    return () => setStepUpHandler(null);
  }, []);

  const finish = useCallback(
    (ok: boolean) => {
      waiting.current?.settle(ok);
      waiting.current = null;
      setOpen(false);
      verify.reset();
    },
    [verify],
  );

  const submit = (payload: StepUpPayload) => {
    setUsedCode("code" in payload);
    verify.mutate(payload, {
      onSuccess: () => finish(true),
      onError: () => setFailures((n) => n + 1),
    });
  };

  return (
    <>
      {children}
      {open ? (
        <StepUpDialog
          open
          pending={verify.isPending}
          error={verify.isError ? stepUpMessage(verify.error, usedCode) : null}
          failures={failures}
          onSubmit={submit}
          onCancel={() => finish(false)}
        />
      ) : null}
    </>
  );
}
