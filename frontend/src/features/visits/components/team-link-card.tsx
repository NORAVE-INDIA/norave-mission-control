"use client";

import { useId, useState } from "react";
import { EyeOff } from "lucide-react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { CopyButton } from "@/components/shared/copy-button";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";

import { useMakeTeamLink, useRotateTeamKey } from "../api/hooks";

const NAME_MAX = 40;

/** Makes the link that leaves one phone or laptop out of the counts. Owner and admin only. */
export function TeamLinkCard() {
  const { session, can } = useSession();
  const role = session.user.role;
  const nameId = useId();
  const [label, setLabel] = useState("");
  const [url, setUrl] = useState<string | null>(null);
  const [asking, setAsking] = useState(false);
  const [done, showDone] = useTransientMessage(5000);
  const make = useMakeTeamLink();
  const rotate = useRotateTeamKey();
  // The server checks again: making links needs the manage right, changing the key is the owner's alone.
  if (!can("analytics.manage")) return null;

  const name = label.trim();
  const error = make.error ? errorMessage(make.error) : undefined;

  return (
    <Panel title="Do not count this device" icon={EyeOff} description="Visits from your own phone or laptop would blur the numbers. Make a link and open it on that device.">
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!name) return;
          make.mutate(name, { onSuccess: (r) => setUrl(r.url) });
        }}
      >
        <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
          <div className="min-w-0 flex-1 sm:max-w-sm">
            <FormField id={nameId} label="Device name" error={error} hint="Plain letters, numbers, spaces, - or _.">
              <Input {...fieldProps(nameId, error, true)} value={label} maxLength={NAME_MAX} disabled={make.isPending} placeholder="Harman phone" onChange={(e) => { setLabel(e.target.value); setUrl(null); }} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
            </FormField>
          </div>
          <Button type="submit" className="h-11 px-4 sm:h-9" disabled={!name || make.isPending}>
            {make.isPending ? "Making" : "Make link"}
          </Button>
        </div>
        {url ? (
          <div className="grid gap-2">
            <div className="flex flex-col gap-2 sm:flex-row">
              <Input readOnly aria-label="The link for this device" value={url} onFocus={(e) => e.currentTarget.select()} className="h-11 min-w-0 flex-1 font-mono text-xs sm:h-9" />
              <CopyButton value={url} label="Copy link" />
            </div>
            <p className="text-sm text-muted-foreground">Open this link on the phone or laptop you want left out.</p>
          </div>
        ) : null}
      </form>
      {role === "owner" ? (
        <div className="mt-5 flex flex-col gap-2 border-t border-border pt-4 sm:flex-row sm:items-center sm:justify-between">
          <p className="text-sm text-muted-foreground">Lost a device, or no longer trust the links? Changing the key stops every link working.</p>
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => { rotate.reset(); setAsking(true); }}>
            Change the key
          </Button>
        </div>
      ) : null}
      <p className="mt-3 min-h-5 text-sm text-foreground" aria-live="polite">{done}</p>
      <ConfirmDialog
        open={asking}
        onOpenChange={(o) => !o && !rotate.isPending && setAsking(false)}
        title="Change the key?"
        description="Every device marked so far will be counted again until it is marked with a new link. Links you made before stop working."
        confirmLabel="Change the key"
        pendingLabel="Changing"
        pending={rotate.isPending}
        destructive
        error={rotate.error ? errorMessage(rotate.error) : null}
        onConfirm={() =>
          rotate.mutate(undefined, {
            onSuccess: () => {
              setAsking(false);
              setUrl(null);
              showDone("The key is changed. Make a new link for each device.");
            },
          })
        }
      />
    </Panel>
  );
}
