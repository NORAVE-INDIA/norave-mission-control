"use client";

import { Bot, PlugZap, Unplug, UserRound, Users } from "lucide-react";
import { memo, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { EmptyState } from "@/components/shared/empty-state";
import { Panel } from "@/components/shared/panel";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";

import { type ConnectedApp, useConnectedApps, useDisconnectApp } from "../api";

type Whose = "mine" | "everyone";

const AppRow = memo(function AppRow({ app, showPerson, onDisconnect }: { app: ConnectedApp; showPerson: boolean; onDisconnect: (a: ConnectedApp) => void }) {
  const used = app.last_used_at ? formatDateTime(new Date(app.last_used_at)) : "not yet";
  return (
    <li className="flex items-start gap-3 px-4 py-4 sm:px-5">
      <Bot aria-hidden className="mt-0.5 size-5 shrink-0 text-muted-foreground" strokeWidth={1.25} />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
          {app.app}
          <Badge variant="outline">{app.look_and_change ? "Look and change" : "Look only"}</Badge>
        </p>
        <p className="text-xs text-muted-foreground">
          {showPerson ? `${app.person}, ` : ""}connected <span className="whitespace-nowrap">{formatDateTime(new Date(app.connected_at))}</span>, last used{" "}
          <span className="whitespace-nowrap">{used}</span>
        </p>
      </div>
      <Button variant="outline" className="h-11 shrink-0 px-3 sm:h-9" onClick={() => onDisconnect(app)}>
        <Unplug aria-hidden strokeWidth={1.5} />
        Disconnect
      </Button>
    </li>
  );
});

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
        <EmptyState icon={Bot} title="No apps connected" text="Connect Claude Code, Claude or ChatGPT from the app itself; it brings you to a NORAVÉ page to approve it." />
      ) : (
        <ul aria-label="Connected apps" className="divide-y divide-border">
          {items.map((a) => (
            <AppRow key={a.id} app={a} showPerson={whose === "everyone"} onDisconnect={setOne} />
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
