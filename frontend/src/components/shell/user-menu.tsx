"use client";

import { LogOut, RotateCcw, UserRound } from "lucide-react";
import Link from "next/link";

import { UserAvatar } from "@/components/shared/user-avatar";
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { useSignOut } from "@/features/auth/api/hooks";
import { ROLE_LABEL } from "@/features/auth/api/schemas";
import { useSession } from "@/features/auth/components/session-provider";
import { useForgetNews } from "@/features/news/api/hooks";

export { initials } from "@/components/shared/user-avatar";

/** Development only: every Blinking Dot comes back for this person, to try it again. */
function ShowDotsAgain() {
  const forget = useForgetNews();
  return (
    <DropdownMenuItem className="min-h-11 px-2 md:min-h-9" disabled={forget.isPending} onClick={() => forget.mutate()}>
      <RotateCcw aria-hidden strokeWidth={1.5} />
      {forget.isPending ? "Bringing the dots back" : "Show my dots again"}
    </DropdownMenuItem>
  );
}

/** Who is signed in, with a way to their account and out. */
export function UserMenu() {
  const { session } = useSession();
  const signOut = useSignOut();
  const { full_name, role, email, avatar_url } = session.user;

  return (
    <DropdownMenu onOpenChange={(open) => open && signOut.reset()}>
      <DropdownMenuTrigger
        aria-label={`Account menu for ${full_name}`}
        className="inline-flex min-h-11 min-w-11 items-center justify-center gap-2 px-1 text-sm text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring md:min-h-9"
      >
        <UserAvatar name={full_name} src={avatar_url} />
        {/* Hidden while the sidebar takes room from the top bar (md), the menu inside still names the person. */}
        <span className="hidden max-w-32 truncate sm:inline md:hidden lg:inline">{full_name}</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64 max-w-[calc(100vw-1rem)]">
        <DropdownMenuGroup>
          <DropdownMenuLabel className="flex items-center gap-3 px-2 py-2">
            <UserAvatar name={full_name} src={avatar_url} className="size-10 text-xs" />
            <span className="flex min-w-0 flex-col gap-0.5">
              <span className="truncate text-sm font-medium text-foreground">{full_name}</span>
              <span className="truncate text-xs font-normal text-muted-foreground">{email}</span>
              <span className="tracking-label mt-1 text-[0.6rem] font-normal uppercase text-muted-foreground">{ROLE_LABEL[role]}</span>
            </span>
          </DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem render={<Link href="/account" />} className="min-h-11 px-2 md:min-h-9">
          <UserRound aria-hidden strokeWidth={1.5} />
          Your account
        </DropdownMenuItem>
        {process.env.NODE_ENV === "development" ? <ShowDotsAgain /> : null}
        <DropdownMenuItem className="min-h-11 px-2 md:min-h-9" closeOnClick={false} disabled={signOut.isPending} onClick={() => signOut.mutate()}>
          <LogOut aria-hidden strokeWidth={1.5} />
          {signOut.isPending ? "Signing out" : "Sign out"}
        </DropdownMenuItem>
        {signOut.isError ? (
          <p role="alert" className="px-2 py-2 text-xs text-danger">
            We could not sign you out. Please try again.
          </p>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
