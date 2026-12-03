import { memo } from "react";

import { Badge } from "@/components/ui/badge";
import { ROLE_LABEL } from "@/features/auth/api/schemas";
import { RowDot } from "@/features/news/components/news-bits";
import { formatStamp } from "@/lib/format";

import type { Member, MemberStatus } from "../api/schemas";

const STATUS: Record<MemberStatus, { label: string; variant: "outline" | "secondary" | "destructive" }> = {
  active: { label: "Active", variant: "outline" },
  invited: { label: "Invited", variant: "secondary" },
  disabled: { label: "Disabled", variant: "destructive" },
};

export function StatusBadge({ status }: { status: MemberStatus }) {
  const s = STATUS[status];
  return <Badge variant={s.variant}>{s.label}</Badge>;
}

export function RoleLabel({ role }: { role: Member["role"] }) {
  return <span className="text-sm text-foreground">{ROLE_LABEL[role]}</span>;
}

export function TwoFactorLabel({ on }: { on: boolean }) {
  return <span className={on ? "text-sm text-foreground" : "text-sm text-muted-foreground"}>{on ? "On" : "Off"}</span>;
}

export function lastSignIn(m: Member): string {
  return m.last_login_at ? formatStamp(m.last_login_at) : "Never";
}

export function NameCell({ member, isYou }: { member: Member; isYou: boolean }) {
  return (
    <div className="flex min-w-0 flex-col">
      <span className="flex items-center gap-2 text-sm font-medium text-foreground">
        <span className="truncate">{member.full_name}</span>
        {isYou ? <Badge variant="ghost" className="text-muted-foreground">You</Badge> : null}
        {/* Sign in locked after many wrong tries (Blinking Dot, opening check 2). */}
        <RowDot tab="/team" row={member.id} />
      </span>
      <span className="truncate text-xs text-muted-foreground">{member.email}</span>
    </div>
  );
}

type CardProps = { member: Member; isYou: boolean; menu: React.ReactNode };

/** A team member as a card, for phones. */
export const MemberCard = memo(function MemberCard({ member, isYou, menu }: CardProps) {
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-start justify-between gap-2">
        <NameCell member={member} isYou={isYou} />
        {menu}
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <RoleLabel role={member.role} />
        <StatusBadge status={member.status} />
      </div>
      <dl className="grid grid-cols-2 gap-3 text-xs">
        <div className="flex flex-col gap-0.5">
          <dt className="text-muted-foreground">2FA</dt>
          <dd>
            <TwoFactorLabel on={member.two_factor} />
          </dd>
        </div>
        <div className="flex flex-col gap-0.5">
          <dt className="text-muted-foreground">Last sign in</dt>
          <dd className="text-foreground">{lastSignIn(member)}</dd>
        </div>
      </dl>
    </div>
  );
});
