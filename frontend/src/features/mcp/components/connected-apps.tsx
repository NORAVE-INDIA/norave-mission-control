"use client";

import { Bot, PlugZap, Unplug, UserRound, Users } from "lucide-react";
import { memo, useId, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { CopyButton } from "@/components/shared/copy-button";
import { EmptyState } from "@/components/shared/empty-state";
import { Panel } from "@/components/shared/panel";
import { Reveal } from "@/components/shared/reveal";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";

import { type ConnectedApp, useConnectedApps, useDisconnectApp, useSetAskFirst } from "../api";

type Whose = "mine" | "everyone";

/**
 * Whether this app asks before everyday changes. Only an owner turns it off, for their own app and with a fresh code;
 * everyone else reads why they cannot.
 */
function AskFirst({ app, canStop }: { app: ConnectedApp; canStop: boolean }) {
  const set = useSetAskFirst();
  const id = useId();
  const failed = set.isError && !(set.error instanceof ApiError && set.error.code === "STEP_UP_REQUIRED");
  return (
    <div className="flex basis-full items-start gap-3 sm:pl-8">
      <Switch
        aria-labelledby={`${id}-label`}
        aria-describedby={`${id}-help`}
        checked={set.isPending ? set.variables.askFirst : app.ask_first}
        disabled={!canStop || set.isPending}
        onCheckedChange={(askFirst) => set.mutate({ id: app.id, askFirst })}
      />
      <div className="grid min-w-0 gap-0.5">
        <p id={`${id}-label`} className="text-sm text-foreground">
          Ask me before everyday changes
        </p>
        <p id={`${id}-help`} className="text-xs text-muted-foreground">
          {canStop
            ? "Turn it off and photos, words, looks, prices, stock and publishing go through at once. Orders, money out, messages to shoppers, deleting, and opening or closing the store always ask."
            : "Only owners can turn this off."}
        </p>
        <Reveal show={failed}>
          <p role="alert" className="text-xs text-danger">
            {errorMessage(set.error)}
          </p>
        </Reveal>
      </div>
    </div>
  );
}

const AppRow = memo(function AppRow({
  app,
  showPerson,
  canStopAsking,
  onDisconnect,
}: {
  app: ConnectedApp;
  showPerson: boolean;
  canStopAsking: boolean;
  onDisconnect: (a: ConnectedApp) => void;
}) {
  const used = app.last_used_at ? formatDateTime(new Date(app.last_used_at)) : "not yet";
  return (
    <li className="flex flex-wrap items-start gap-3 px-4 py-4 sm:px-5">
      <Bot aria-hidden className="mt-0.5 size-5 shrink-0 text-muted-foreground" strokeWidth={1.25} />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
          {app.app}
          <Badge variant="outline">{app.look_and_change ? "Look and change" : "Look only"}</Badge>
        </p>
        <p className="text-xs text-muted-foreground">
          {showPerson ? `${app.person}, ` : ""}connected <span className="whitespace-nowrap">{formatDateTime(new Date(app.connected_at))}</span>, last used{" "}
          <span className="whitespace-nowrap">{used}</span>
          {app.yours || app.ask_first ? "" : ", makes everyday changes without asking"}
        </p>
      </div>
      <Button variant="outline" className="h-11 shrink-0 px-3 sm:h-9" onClick={() => onDisconnect(app)}>
        <Unplug aria-hidden strokeWidth={1.5} />
        Disconnect
      </Button>
      {app.yours && app.look_and_change ? <AskFirst app={app} canStop={canStopAsking} /> : null}
    </li>
  );
});

/** One line to copy: the address, or the Claude Code command that adds it. */
function CopyLine({ label, value, copyLabel }: { label: string; value: string; copyLabel: string }) {
  return (
    <div className="grid gap-1.5">
      <p className="text-xs text-muted-foreground">{label}</p>
      <div className="flex flex-col gap-2 sm:flex-row">
        <Input readOnly aria-label={label} value={value} onFocus={(e) => e.currentTarget.select()} className="h-11 min-w-0 flex-1 font-mono text-xs sm:h-9" />
        <CopyButton value={value} label={copyLabel} />
      </div>
    </div>
  );
}

/** Where an app connects: paste the address into Claude or ChatGPT, or run the command in Claude Code. */
function AppAddress({ address }: { address: string }) {
  return (
    <div className="grid gap-3 border-b border-border p-4 sm:px-5">
      <CopyLine label="Address for Claude or ChatGPT (add it as a custom connector)" value={address} copyLabel="Copy address" />
      <CopyLine label="Command for Claude Code (run it in the terminal)" value={`claude mcp add --transport http norave ${address}`} copyLabel="Copy command" />
      <p className="text-xs text-muted-foreground">The app then opens a NORAVÉ page where you sign in and approve it.</p>
    </div>
  );
}

/**
 * Apps such as Claude Code connected to this account (Phase 18), each with what it may do and a way to end it. Owners
 * also see every member's apps. A new password, the login code switched, a role change or leaving ends them by itself.
 */
export function ConnectedApps() {
  const [whose, setWhose] = useState<Whose>("mine");
  const apps = useConnectedApps(whose === "everyone");
  const disconnect = useDisconnectApp();
  const [one, setOne] = useState<ConnectedApp | null>(null);
  const items = apps.data?.items ?? [];

  return (
    <Panel
      title="Connected apps"
      icon={PlugZap}
      description="Apps such as Claude Code that act for you with your role. They stop the moment you disconnect them, change your password or switch your login code."
      className="[&>div]:p-0"
    >
      {apps.data ? <AppAddress address={apps.data.address} /> : null}
      {apps.data?.can_see_everyone ? (
        <div className="border-b border-border p-4 sm:px-5">
          <ChoiceToggle<Whose>
            label="Whose apps"
            value={whose}
            onChange={setWhose}
            className="sm:max-w-sm"
            options={[
              { value: "mine", label: "Your apps", icon: UserRound },
              { value: "everyone", label: "Everyone's apps", icon: Users },
            ]}
          />
        </div>
      ) : null}
      {apps.isPending ? (
        <div aria-busy aria-label="Loading" className="flex flex-col gap-5 p-4 sm:p-5">
          {[0, 1].map((i) => (
            <div key={i} className="flex flex-col gap-2">
              <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
              <Skeleton className={`h-3 ${skeletonWidth(i + 3)}`} />
            </div>
          ))}
        </div>
      ) : apps.isError ? (
        <EmptyState
          icon={Bot}
          title="Your connected apps did not load"
          text={errorMessage(apps.error)}
          action={
            <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void apps.refetch()}>
              Try again
            </Button>
          }
        />
      ) : items.length === 0 ? (
        <EmptyState icon={Bot} title="No apps connected" text="Copy the address or command above into Claude Code, Claude or ChatGPT to connect one." />
      ) : (
        <ul aria-label="Connected apps" className="divide-y divide-border">
          {items.map((a) => (
            <AppRow key={a.id} app={a} showPerson={whose === "everyone"} canStopAsking={apps.data.can_stop_asking} onDisconnect={setOne} />
          ))}
        </ul>
      )}

      <ConfirmDialog
        open={one !== null}
        onOpenChange={(open) => {
          if (!open) {
            setOne(null);
            disconnect.reset();
          }
        }}
        title="Disconnect this app?"
        description={one ? `${one.app} stops at once and has to be connected again to work.` : ""}
        confirmLabel="Disconnect"
        pendingLabel="Disconnecting"
        destructive
        pending={disconnect.isPending}
        error={disconnect.isError ? errorMessage(disconnect.error) : null}
        onConfirm={() => one && disconnect.mutate(one.id, { onSuccess: () => setOne(null) })}
      />
    </Panel>
  );
}
