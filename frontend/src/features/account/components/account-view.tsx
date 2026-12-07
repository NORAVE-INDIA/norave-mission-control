"use client";

import { Bell, KeyRound, UserRound } from "lucide-react";
import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { PageHeader } from "@/components/shared/page-header";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { useRenewRecoveryCodes } from "@/features/auth/api/hooks";
import { ROLE_HINT, ROLE_LABEL } from "@/features/auth/api/schemas";
import { useSession } from "@/features/auth/components/session-provider";
import { ConnectedApps } from "@/features/mcp/components/connected-apps";
import { errorMessage } from "@/lib/api/client";

import { AvatarField } from "./avatar-field";
import { ChangePassword } from "./change-password";
import { DeviceSessions } from "./device-sessions";
import { LoginCodeSwitch } from "./login-code-switch";
import { NewCodesDialog } from "./new-codes-dialog";
import { OrderAlertsSwitch } from "./order-alerts-switch";
import { Passkeys } from "./passkeys";

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5 py-3 first:pt-0 last:pb-0 sm:grid sm:grid-cols-[10rem_1fr] sm:gap-4">
      <dt className="text-xs text-muted-foreground sm:pt-0.5">{label}</dt>
      <dd className="min-w-0 text-sm text-foreground">{children}</dd>
    </div>
  );
}

/** Your own details, your sign in safety and the places you are signed in. */
export function AccountView() {
  const { session, can } = useSession();
  const { user } = session;
  const renew = useRenewRecoveryCodes();
  const [confirm, setConfirm] = useState(false);
  const [codes, setCodes] = useState<string[] | null>(null);

  return (
    <>
      <PageHeader title="Your account" description="Your details and how you sign in." />
      <div className="grid gap-4 lg:grid-cols-2">
        <Panel title="You" icon={UserRound}>
          <dl className="divide-y divide-border">
            <Row label="Photo">
              <AvatarField />
            </Row>
            <Row label="Name">{user.full_name}</Row>
            <Row label="Email">
              <span className="break-all">{user.email}</span>
            </Row>
            <Row label="Role">
              {ROLE_LABEL[user.role]}
              <span className="block text-xs text-muted-foreground">{ROLE_HINT[user.role]}</span>
            </Row>
          </dl>
        </Panel>

        <Panel title="Signing in" icon={KeyRound} description="Your password, and whether signing in also asks for a code from your authenticator app.">
          <div className="flex flex-col gap-5">
            <ChangePassword />
            <div className="border-t border-border pt-5">
              <LoginCodeSwitch />
            </div>
            {user.two_factor ? (
              <div className="flex flex-col gap-2 border-t border-border pt-5">
                <h3 className="text-sm font-medium text-foreground">Recovery codes</h3>
                <p className="text-xs text-muted-foreground">Each code lets you in once if you lose your phone. Making new codes stops the old ones working. You will be asked for a fresh code first.</p>
                <Button variant="outline" className="mt-1 h-11 w-full px-4 sm:h-9 sm:w-fit" onClick={() => setConfirm(true)}>
                  <KeyRound aria-hidden strokeWidth={1.5} />
                  Make new recovery codes
                </Button>
              </div>
            ) : null}
          </div>
        </Panel>
      </div>

      <div className="mt-4">
        <Passkeys />
      </div>

      {can("orders.view") ? (
        <div className="mt-4">
          <Panel title="Order alerts" icon={Bell} description="An email when a shopper pays for an order, so nobody has to keep Mission Control open.">
            <OrderAlertsSwitch />
          </Panel>
        </div>
      ) : null}

      <div className="mt-4">
        <DeviceSessions />
      </div>

      <div className="mt-4">
        <ConnectedApps />
      </div>

      <ConfirmDialog
        open={confirm}
        onOpenChange={(open) => {
          if (!open) {
            setConfirm(false);
            renew.reset();
          }
        }}
        title="Make new recovery codes?"
        description="Your old unused codes stop working straight away. The new ones are shown once."
        confirmLabel="Make new codes"
        pendingLabel="Making"
        pending={renew.isPending}
        error={renew.isError ? errorMessage(renew.error) : null}
        onConfirm={() =>
          renew.mutate(undefined, {
            onSuccess: (out) => {
              setConfirm(false);
              setCodes(out.recovery_codes);
            },
          })
        }
      />
      <NewCodesDialog codes={codes} email={user.email} onClose={() => setCodes(null)} />
    </>
  );
}
