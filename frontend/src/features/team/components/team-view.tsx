"use client";

import { Plus, Users } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination, pageCount } from "@/components/shared/pagination";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { MarkAllSeen } from "@/features/news/components/news-bits";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";

import { useRenewInvite, useTeam } from "../api/hooks";
import type { InviteLink, Member } from "../api/schemas";
import { ChangeRoleDialog } from "./change-role-dialog";
import { DeleteMemberDialog } from "./delete-member-dialog";
import { InviteLinkDialog } from "./invite-link-dialog";
import { InviteMemberDialog } from "./invite-member-dialog";
import { MemberMenu, type MemberAction } from "./member-menu";
import { ResetPasswordDialog } from "./reset-password-dialog";
import { SetPasswordDialog } from "./set-password-dialog";
import { MemberCard, NameCell, RoleLabel, StatusBadge, TwoFactorLabel, lastSignIn } from "./member-parts";
import { ToggleMemberDialog } from "./toggle-member-dialog";

type Dialog = { kind: "invite" } | { kind: "role"; member: Member } | { kind: "reset"; member: Member } | { kind: "password"; member: Member } | { kind: "toggle"; member: Member; enable: boolean } | { kind: "delete"; member: Member } | null;

/** Everyone in the team, and for people who manage it, the ways to change it. */
export function TeamView() {
  const { session, can } = useSession();
  const canManage = can("team.manage");
  const team = useTeam(can("team.view"));
  const renew = useRenewInvite();
  const [dialog, setDialog] = useState<Dialog>(null);
  const [link, setLink] = useState<InviteLink | null>(null);
  const [notice, showNotice] = useTransientMessage();
  const [problem, setProblem] = useState<string | null>(null);
  const me = session.user;
  const { page, size, go } = useListParams();
  // shortcut: pages the whole team list in the browser, fine for a team of a few dozen; page on the server past that.
  const all = team.data?.items;
  const rows = useMemo(() => (all ?? []).slice((page - 1) * size, page * size), [all, page, size]);
  const lastPage = pageCount(all?.length ?? 0, size);
  // Past the last page (someone was deleted, or an old link): go to the last page instead of showing nobody.
  useEffect(() => {
    if (all && page > lastPage) go({ page: lastPage > 1 ? String(lastPage) : "" });
  }, [all, page, lastPage, go]);

  // Admins cannot touch owners, and nobody changes themselves.
  const manageable = useCallback((m: Member) => canManage && m.id !== me.id && (m.role !== "owner" || me.role === "owner"), [canManage, me.id, me.role]);

  const onAction = useCallback(
    (action: MemberAction, member: Member) => {
      setProblem(null);
      if (action === "role") setDialog({ kind: "role", member });
      else if (action === "reset") setDialog({ kind: "reset", member });
      else if (action === "password") setDialog({ kind: "password", member });
      else if (action === "disable" || action === "enable") setDialog({ kind: "toggle", member, enable: action === "enable" });
      else if (action === "delete") setDialog({ kind: "delete", member });
      else
        renew.mutate(member.id, {
          onSuccess: (out) =>
            setLink({ invite_url: out.invite_url, expires_at: out.expires_at, full_name: member.full_name, email: member.email, emailed: out.emailed, email_note: out.email_note }),
          onError: (e) => setProblem(errorMessage(e)),
        });
    },
    [renew],
  );

  const menuFor = useCallback((m: Member) => (manageable(m) ? <MemberMenu member={m} ownerView={me.role === "owner"} onAction={onAction} /> : null), [manageable, onAction, me.role]);

  const columns = useMemo<Column<Member>[]>(
    () => [
      { id: "name", header: "Name", cell: (m) => <NameCell member={m} isYou={m.id === me.id} /> },
      { id: "role", header: "Role", cell: (m) => <RoleLabel role={m.role} /> },
      { id: "status", header: "Status", cell: (m) => <StatusBadge status={m.status} /> },
      { id: "2fa", header: "2FA", cell: (m) => <TwoFactorLabel on={m.two_factor} /> },
      { id: "last", header: "Last sign in", cell: (m) => <span className="text-sm text-muted-foreground">{lastSignIn(m)}</span> },
      { id: "menu", header: "Actions", className: "w-14 text-right", cell: (m) => <div className="flex justify-end">{menuFor(m)}</div> },
    ],
    [me.id, menuFor],
  );

  return (
    <>
      <PageHeader
        title="Team"
        description="Everyone who can sign in to Mission Control, and what their role allows."
        action={
          <div className="flex flex-wrap items-center gap-2">
            <MarkAllSeen tab="/team" />
            {canManage ? (
              <Button className="h-11 w-full px-4 sm:h-9 sm:w-auto" onClick={() => setDialog({ kind: "invite" })}>
                <Plus aria-hidden strokeWidth={1.5} />
                Invite someone
              </Button>
            ) : null}
          </div>
        }
      />
      <p role="status" aria-live="polite" className={notice || problem || renew.isPending ? "mb-4 border border-border bg-surface px-4 py-3 text-sm text-foreground" : "sr-only"}>
        {problem ?? (renew.isPending ? "Creating a new invite link" : notice)}
      </p>
      <Panel title="Members" icon={Users} description={team.data ? `${team.data.items.length} in the team` : undefined} className="[&>div]:p-0">
        {team.isPending ? (
          <EntityTableSkeleton columns={5} wide />
        ) : team.isError ? (
          <EmptyState
            icon={Users}
            title="The team did not load"
            text={errorMessage(team.error)}
            action={
              <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void team.refetch()}>
                Try again
              </Button>
            }
          />
        ) : team.data.items.length === 0 ? (
          <EmptyState icon={Users} title="No one in the team yet" text={canManage ? "Invite the first person to get started." : undefined} />
        ) : (
          <>
            <EntityTable
              wide
              label="Team members"
              columns={columns}
              rows={rows}
              rowKey={(m) => m.id}
              renderCard={(m) => <MemberCard member={m} isYou={m.id === me.id} menu={menuFor(m)} />}
            />
            <Pagination page={page} size={size} total={team.data.items.length} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
          </>
        )}
      </Panel>

      <InviteMemberDialog
        open={dialog?.kind === "invite"}
        onOpenChange={(open) => !open && setDialog(null)}
        actorRole={me.role}
        onInvited={(l) => {
          setLink(l);
          showNotice(l.emailed ? `${l.full_name} is invited, and the link is in their email.` : `${l.full_name} is invited.`);
        }}
      />
      {dialog?.kind === "role" ? <ChangeRoleDialog key={dialog.member.id} member={dialog.member} actorRole={me.role} onClose={() => setDialog(null)} onChanged={showNotice} /> : null}
      {dialog?.kind === "reset" ? <ResetPasswordDialog key={dialog.member.id} member={dialog.member} onClose={() => setDialog(null)} onSent={showNotice} /> : null}
      {dialog?.kind === "password" ? <SetPasswordDialog key={dialog.member.id} member={dialog.member} onClose={() => setDialog(null)} onChanged={showNotice} /> : null}
      {dialog?.kind === "toggle" ? (
        <ToggleMemberDialog key={dialog.member.id} member={dialog.member} enable={dialog.enable} onClose={() => setDialog(null)} onChanged={showNotice} />
      ) : null}
      {dialog?.kind === "delete" ? <DeleteMemberDialog key={dialog.member.id} member={dialog.member} onClose={() => setDialog(null)} onChanged={showNotice} /> : null}
      <InviteLinkDialog link={link} onClose={() => setLink(null)} />
    </>
  );
}
