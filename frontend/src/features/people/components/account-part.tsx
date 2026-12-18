"use client";

import { useState } from "react";
import { UserRound } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { ApiError, apiUrl, errorMessage } from "@/lib/api/client";
import { formatDateIst, formatDateTime } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import { type AccountAction, useAccountAction } from "../api/hooks";
import type { Account, BagLine, Device } from "../api/schemas";
import { aboutText, ACCOUNT_ACTIONS_REFUSED, methodText, piecesText, pictureOf, waysInText } from "../lib/people";
import { Fact } from "./fact";

const ASK: Record<AccountAction, { title: string; description: string; confirm: string; pending: string; done: string }> = {
  "sign-out": {
    title: "Sign this shopper out everywhere?",
    description: "They are signed out on every device. Their bag stays with the account, and they can sign in again.",
    confirm: "Sign out everywhere",
    pending: "Signing out",
    done: "Signed out on every device.",
  },
  block: {
    title: "Block this shopper's sign in?",
    description: "They are signed out on every device now and cannot sign in until you unblock them. They can still look around the store and use a bag without an account.",
    confirm: "Block sign in",
    pending: "Blocking",
    done: "Sign in blocked.",
  },
  unblock: {
    title: "Unblock this shopper's sign in?",
    description: "They can sign in again in any of their ways.",
    confirm: "Unblock",
    pending: "Unblocking",
    done: "Sign in unblocked.",
  },
};

/** Answers that mean the sheet was out of date, not that something broke. */
const STALE = new Set(["ALREADY_BLOCKED", "NOT_BLOCKED", "NO_ACCOUNT"]);

/** The picture the account shows on the store (a NORAVÉ picture, their own photo or Google's), or the first letter of
 * the name or email in a circle. A photo loads without telling Google which page asked for it. */
function Avatar({ photo, name }: { photo: string | null; name: string }) {
  const [broken, setBroken] = useState("");
  if (photo && broken !== photo) {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={photo} alt="" referrerPolicy="no-referrer" onError={() => setBroken(photo)} className="size-10 shrink-0 rounded-full border border-border object-cover" />;
  }
  return (
    <span aria-hidden className="grid size-10 shrink-0 place-items-center rounded-full border border-border bg-muted font-display text-base text-foreground uppercase">
      {name.trim().charAt(0) || "?"}
    </span>
  );
}

/** One piece in the bag: its name, then size, colour and how many at today's price. */
function BagLineItem({ line }: { line: BagLine }) {
  const what = [line.size && `Size ${line.size}`, line.colour].filter(Boolean).join(", ");
  const price = line.price_paise === null ? "No longer on the store" : `${line.quantity} × ${formatPaise(line.price_paise)}`;
  return (
    <li className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 border-b border-border py-2.5 last:border-b-0">
      <span className="grid">
        <span className="text-sm text-foreground">{line.name}</span>
        {what ? <span className="text-xs text-muted-foreground">{what}</span> : null}
      </span>
      <span className="text-xs text-muted-foreground tabular-nums">{price}</span>
    </li>
  );
}

function DeviceLine({ device }: { device: Device }) {
  return (
    <li className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 border-b border-border py-2.5 last:border-b-0">
      <span className="text-sm text-foreground">{device.name}</span>
      <span className="text-xs text-muted-foreground">
        Signed in {formatDateIst(new Date(device.signed_in_at))}, last used {formatDateTime(new Date(device.last_seen_at))}
      </span>
    </li>
  );
}

/** The account part of a person's sheet (S8b-4): who they are, how they sign in, where they are signed in now and
 * their bag. Owners and admins can sign them out everywhere and block or unblock their sign in; everyone else sees
 * why they cannot. */
export function AccountPart({ personId, name, account }: { personId: string; name: string; account: Account }) {
  const { can } = useSession();
  const action = useAccountAction(personId);
  const [asking, setAsking] = useState<AccountAction | null>(null);
  const [done, showDone] = useTransientMessage(6000);
  const blocked = account.blocked_at !== null;
  const last = account.last_sign_in_at ? `${formatDateTime(new Date(account.last_sign_in_at))} ${methodText(account.last_method)}`.trim() : "Not yet";
  const ask = asking ? ASK[asking] : null;
  const about = aboutText(account.about);

  return (
    <section aria-labelledby="account-heading" className="border-b border-border p-4 sm:p-5">
      <div className="mb-4 flex items-center gap-3">
        <Avatar photo={pictureOf(account, apiUrl(`/v1/people/${encodeURIComponent(personId)}/photo`))} name={name} />
        <div className="grid min-w-0">
          <h3 id="account-heading" className="flex items-center gap-2 truncate text-sm font-medium text-foreground"><TitleIcon icon={UserRound} />{name || "Account"}</h3>
          <p className={blocked ? "text-xs font-medium text-danger" : "text-xs text-muted-foreground"}>
            {blocked && account.blocked_at ? `Sign in blocked since ${formatDateIst(new Date(account.blocked_at))}` : "Has an account"}
          </p>
        </div>
      </div>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-4">
        <Fact label="Signed up" value={formatDateTime(new Date(account.signed_up_at))} />
        <Fact label="Last sign in" value={last} />
        <Fact label="Signs in with" value={waysInText(account)} />
        <Fact label="Bag now" value={account.bag ? `${piecesText(account.bag.pieces)}${account.bag.value_paise > 0 ? `, ${formatPaise(account.bag.value_paise)}` : ""}` : "Empty"} />
        {account.terms_accepted_at ? <Fact label="Terms accepted" value={formatDateIst(new Date(account.terms_accepted_at))} /> : null}
        <Fact label="Birthday" value={about.birthday} />
        <Fact label="Age" value={about.age} />
        <Fact label="Gender" value={about.gender} />
      </dl>
      {account.bag && account.bag.lines.length > 0 ? (
        <>
          <h4 className="mt-5 mb-1 text-sm font-medium text-foreground">In the bag</h4>
          <ul aria-label="Pieces in this shopper's bag">
            {account.bag.lines.map((l, i) => (
              <BagLineItem key={i} line={l} />
            ))}
          </ul>
        </>
      ) : null}
      <h4 className="mt-5 mb-1 text-sm font-medium text-foreground">Signed in on</h4>
      {account.devices.length === 0 ? (
        <p className="text-sm text-muted-foreground">Not signed in on any device now.</p>
      ) : (
        <ul aria-label="Devices this shopper is signed in on">
          {account.devices.map((d) => (
            <DeviceLine key={d.id} device={d} />
          ))}
        </ul>
      )}
      {can("people.manage") ? (
        <div className="mt-4 flex flex-wrap gap-2">
          {!blocked && account.devices.length > 0 ? (
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => { action.reset(); setAsking("sign-out"); }}>
              Sign out everywhere
            </Button>
          ) : null}
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => { action.reset(); setAsking(blocked ? "unblock" : "block"); }}>
            {blocked ? "Unblock sign in" : "Block sign in"}
          </Button>
        </div>
      ) : (
        <p className="mt-4 text-sm text-muted-foreground">{ACCOUNT_ACTIONS_REFUSED}</p>
      )}
      <p role="status" aria-live="polite" className="mt-2 text-sm text-muted-foreground empty:hidden">{done}</p>
      <ConfirmDialog
        open={asking !== null}
        onOpenChange={(o) => !o && !action.isPending && setAsking(null)}
        title={ask?.title ?? ""}
        description={ask?.description ?? ""}
        confirmLabel={ask?.confirm ?? ""}
        pendingLabel={ask?.pending}
        pending={action.isPending}
        destructive={asking === "block"}
        error={action.error ? errorMessage(action.error) : null}
        onConfirm={() =>
          asking &&
          action.mutate(asking, {
            onSuccess: () => { showDone(ASK[asking].done); setAsking(null); },
            // Someone else already blocked or unblocked them: the sheet refreshes, so close and say what happened.
            onError: (e) => { if (e instanceof ApiError && STALE.has(e.code)) { showDone(e.message); setAsking(null); } },
          })
        }
      />
    </section>
  );
}
