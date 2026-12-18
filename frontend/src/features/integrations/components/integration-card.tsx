"use client";

import { Check, TriangleAlert } from "lucide-react";
import { type ReactNode, useState } from "react";

import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { useSaveIntegration, useTestIntegration } from "../api/hooks";
import type { Integration } from "../api/schemas";
import { isDirty, integrationState, missingFields, saveBody, stateLabel, stepLabel, storeUsesLine } from "../lib/state";
import { PublicField, SecretField } from "./integration-field";
import { IntegrationStatusBadge, serviceIcon } from "./integration-status";

type Props = {
  integration: Integration;
  canManage: boolean;
  /** More settings under the keys, such as the payments switch on the Razorpay card. */
  extra?: ReactNode;
};

/** Cloudflare turned the typed secret down, so nothing was saved. Shown on the secret field. */
export const TURNSTILE_SECRET_REJECTED = "Cloudflare says this secret key is wrong, so it was not saved.";

type Outcome = { ok: boolean; message: string } | null;

/** "Last tested 12 Nov 2026, 3:45 PM. It worked." */
export function lastTestLine(i: Pick<Integration, "last_tested_at" | "last_test_ok">): string {
  if (!i.last_tested_at) return "Not tested yet.";
  const result = i.last_test_ok === true ? "It worked." : i.last_test_ok === false ? "It failed." : "";
  return `Last tested ${formatStamp(i.last_tested_at)}. ${result}`.trim();
}

/**
 * One integration: what it is for, its settings, Save (with a fresh code) and Test connection.
 * Later integrations are listed but locked, with the step that switches them on.
 */
export function IntegrationCard({ integration, canManage, extra }: Props) {
  const later = integration.status === "later";
  const editable = canManage && !later;
  const save = useSaveIntegration(integration.key);
  const test = useTestIntegration(integration.key);
  const [pub, setPub] = useState<Record<string, string>>(() => Object.fromEntries(integration.fields.filter((f) => !f.secret).map((f) => [f.key, f.value ?? ""])));
  const [secret, setSecret] = useState<Record<string, string>>({});
  const [replacing, setReplacing] = useState<Record<string, boolean>>({});
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [outcome, setOutcome] = useState<Outcome>(null);

  const typed = { public: pub, secret };
  const dirty = isDirty(integration, typed);
  const state = integrationState(integration);
  const usesLine = storeUsesLine(integration.store_uses);
  const busy = save.isPending || test.isPending;

  const onSave = () => {
    const missing = missingFields(integration, typed);
    setErrors(missing);
    setOutcome(null);
    if (Object.keys(missing).length > 0) return;
    save.mutate(saveBody(integration, typed), {
      onSuccess: () => {
        setSecret({});
        setReplacing({});
        setOutcome({ ok: true, message: `${integration.name} is saved.` });
      },
      onError: (e) => {
        if (e instanceof ApiError && e.code === "VALIDATION" && e.fields) setErrors(e.fields);
        else if (e instanceof ApiError && e.code === "TURNSTILE_SECRET_REJECTED") setErrors({ secret_key: TURNSTILE_SECRET_REJECTED });
        else setOutcome({ ok: false, message: errorMessage(e) });
      },
    });
  };

  const onTest = () => {
    setOutcome(null);
    test.mutate(undefined, {
      onSuccess: (r) => setOutcome({ ok: r.ok, message: r.message }),
      onError: (e) => setOutcome({ ok: false, message: errorMessage(e) }),
    });
  };

  const stepNote = later
    ? `Switches on in step ${stepLabel(integration.available_in_step) || "a later step"}.`
    : null;

  return (
    <Panel title={integration.name} icon={serviceIcon(integration.key)} description={integration.description} action={<IntegrationStatusBadge integration={integration} />}>
      <form
        noValidate
        aria-label={`${integration.name} settings`}
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (editable && !busy) onSave();
        }}
      >
        {integration.fields.length === 0 ? <p className="text-sm text-muted-foreground">{stateLabel(state, integration.available_in_step)}.</p> : null}
        {integration.fields.map((f) =>
          f.secret ? (
            <SecretField
              key={f.key}
              field={f}
              value={secret[f.key] ?? ""}
              replacing={!!replacing[f.key]}
              onChange={(v) => setSecret((s) => ({ ...s, [f.key]: v }))}
              onReplace={(on) => setReplacing((r) => ({ ...r, [f.key]: on }))}
              disabled={busy}
              canEdit={editable}
              error={errors[f.key]}
            />
          ) : (
            <PublicField key={f.key} field={f} value={pub[f.key] ?? ""} onChange={(v) => setPub((p) => ({ ...p, [f.key]: v }))} disabled={busy || !editable} error={errors[f.key]} />
          ),
        )}

        {usesLine && !later ? <p className="text-xs text-muted-foreground">{usesLine}</p> : null}
        {stepNote ? <p className="text-sm text-muted-foreground">{stepNote}</p> : null}
        {!canManage && !later ? <p className="text-xs text-muted-foreground">Only an owner can change these settings.</p> : null}

        <div role="status" aria-live="polite" className={outcome ? "flex items-start gap-2 text-sm" : "sr-only"}>
          {outcome ? (
            <>
              {outcome.ok ? (
                <Check aria-hidden strokeWidth={1.75} className="mt-0.5 size-4 shrink-0 text-foreground" />
              ) : (
                <TriangleAlert aria-hidden strokeWidth={1.75} className="mt-0.5 size-4 shrink-0 text-danger" />
              )}
              <span className={outcome.ok ? "text-foreground" : "text-danger"}>{outcome.message}</span>
            </>
          ) : null}
        </div>

        {!later ? <p className="text-xs text-muted-foreground">{lastTestLine(integration)}</p> : null}

        {editable ? (
          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <Button
              type="button"
              variant="outline"
              className="h-11 px-4 sm:h-9"
              disabled={busy || dirty || state === "not_set_up"}
              onClick={onTest}
            >
              {test.isPending ? "Testing" : "Test connection"}
            </Button>
            <Button type="submit" className="h-11 px-4 sm:h-9" disabled={busy || !dirty}>
              {save.isPending ? "Saving" : "Save"}
            </Button>
          </div>
        ) : later ? (
          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled>
              Test connection
            </Button>
            <Button type="button" className="h-11 px-4 sm:h-9" disabled>
              Save
            </Button>
          </div>
        ) : null}
      </form>
      {extra}
    </Panel>
  );
}
