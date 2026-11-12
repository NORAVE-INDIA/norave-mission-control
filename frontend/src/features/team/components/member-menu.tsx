"use client";

import { KeyRound, MoreHorizontal, ShieldCheck, UserCheck, UserX } from "lucide-react";
import { memo } from "react";

import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";

import type { Member } from "../api/schemas";

export type MemberAction = "role" | "disable" | "enable" | "invite";

type Props = { member: Member; onAction: (action: MemberAction, member: Member) => void };

/** What can be done to a member, by their status. */
export function actionsFor(member: Member): MemberAction[] {
  const out: MemberAction[] = ["role"];
  if (member.status === "invited") out.push("invite");
  out.push(member.status === "disabled" ? "enable" : "disable");
  return out;
}

const LABEL: Record<MemberAction, { text: string; icon: typeof KeyRound }> = {
  role: { text: "Change role", icon: ShieldCheck },
  invite: { text: "New invite link", icon: KeyRound },
  disable: { text: "Disable", icon: UserX },
  enable: { text: "Enable", icon: UserCheck },
};

/** The row menu. Role changes, disabling and enabling ask for a fresh 2FA code when chosen. */
export const MemberMenu = memo(function MemberMenu({ member, onAction }: Props) {
  const actions = actionsFor(member);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label={`Actions for ${member.full_name}`} className="size-11 md:size-9" />}>
        <MoreHorizontal aria-hidden strokeWidth={1.5} />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-52">
        {actions.map((a, i) => {
          const { text, icon: Icon } = LABEL[a];
          const destructive = a === "disable";
          return (
            <span key={a} className="contents">
              {destructive && i > 0 ? <DropdownMenuSeparator /> : null}
              <DropdownMenuItem variant={destructive ? "destructive" : "default"} className="min-h-11 px-2 md:min-h-9" onClick={() => onAction(a, member)}>
                <Icon aria-hidden strokeWidth={1.5} />
                {text}
              </DropdownMenuItem>
            </span>
          );
        })}
      </DropdownMenuContent>
    </DropdownMenu>
  );
});
