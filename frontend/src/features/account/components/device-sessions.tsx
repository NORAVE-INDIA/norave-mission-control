"use client";

import { Laptop, MonitorSmartphone, Smartphone } from "lucide-react";
import { memo, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { EmptyState } from "@/components/shared/empty-state";
import { Panel } from "@/components/shared/panel";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useDeviceSessions, useRevokeDevice, useRevokeOtherDevices } from "@/features/auth/api/hooks";
import type { DeviceSession } from "@/features/auth/api/schemas";
import { errorMessage } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";

import { describeDevice } from "../lib/device";

const PHONE = /iPhone|iPad|Android/;

const DeviceRow = memo(function DeviceRow({ device, onSignOut }: { device: DeviceSession; onSignOut: (d: DeviceSession) => void }) {
  const Icon = PHONE.test(device.user_agent ?? "") ? Smartphone : Laptop;
  const seen = new Date(device.last_seen_at);
  return (
    <li className="flex items-start gap-3 px-4 py-4 sm:px-5">
      <Icon aria-hidden className="mt-0.5 size-5 shrink-0 text-muted-foreground" strokeWidth={1.25} />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-foreground">
          {describeDevice(device.user_agent)}
          {device.current ? <Badge variant="outline">This device</Badge> : null}
        </p>
        <p className="text-xs text-muted-foreground">
          {device.ip ? `${device.ip}, ` : ""}last active{" "}
          <span className="whitespace-nowrap">{Number.isNaN(seen.getTime()) ? "at an unknown time" : formatDateTime(seen)}</span>
        </p>
      </div>
      {device.current ? null : (
        <Button variant="outline" className="h-11 shrink-0 px-3 sm:h-9" onClick={() => onSignOut(device)}>
          Sign out
        </Button>
      )}
    </li>
  );
});

/** Where this person is signed in, with a way to end any of them. */
export function DeviceSessions() {
  const devices = useDeviceSessions();
  const revokeOne = useRevokeDevice();
  const revokeOthers = useRevokeOtherDevices();
  const [one, setOne] = useState<DeviceSession | null>(null);
  const [others, setOthers] = useState(false);
  const items = devices.data?.items ?? [];
  const otherCount = items.filter((d) => !d.current).length;

  return (
    <Panel
      title="Where you are signed in" icon={MonitorSmartphone}
      description="Sign out any you do not recognise."
      className="[&>div]:p-0"
      action={
        otherCount > 0 ? (
          <Button variant="outline" className="h-11 px-3 sm:h-9" onClick={() => setOthers(true)}>
            Sign out everywhere else
          </Button>
        ) : undefined
      }
    >
      {devices.isPending ? (
        <div aria-busy aria-label="Loading" className="flex flex-col gap-5 p-4 sm:p-5">
          {[0, 1, 2].map((i) => (
            <div key={i} className="flex flex-col gap-2">
              <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
              <Skeleton className={`h-3 ${skeletonWidth(i + 3)}`} />
            </div>
          ))}
        </div>
      ) : devices.isError ? (
        <EmptyState
          icon={Laptop}
          title="Your devices did not load"
          text={errorMessage(devices.error)}
          action={
            <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void devices.refetch()}>
              Try again
            </Button>
          }
        />
      ) : (
        <ul aria-label="Devices" className="divide-y divide-border">
          {items.map((d) => (
            <DeviceRow key={d.id} device={d} onSignOut={setOne} />
          ))}
        </ul>
      )}

      <ConfirmDialog
        open={one !== null}
        onOpenChange={(open) => {
          if (!open) {
            setOne(null);
            revokeOne.reset();
          }
        }}
        title="Sign out this device?"
        description={one ? `${describeDevice(one.user_agent)} will be asked to sign in again.` : ""}
        confirmLabel="Sign out"
        pendingLabel="Signing out"
        destructive
        pending={revokeOne.isPending}
        error={revokeOne.isError ? errorMessage(revokeOne.error) : null}
        onConfirm={() => one && revokeOne.mutate(one.id, { onSuccess: () => setOne(null) })}
      />
      <ConfirmDialog
        open={others}
        onOpenChange={(open) => {
          if (!open) {
            setOthers(false);
            revokeOthers.reset();
          }
        }}
        title="Sign out everywhere else?"
        description="Every other device is signed out. This device stays signed in."
        confirmLabel="Sign out the others"
        pendingLabel="Signing out"
        destructive
        pending={revokeOthers.isPending}
        error={revokeOthers.isError ? errorMessage(revokeOthers.error) : null}
        onConfirm={() => revokeOthers.mutate(undefined, { onSuccess: () => setOthers(false) })}
      />
    </Panel>
  );
}
