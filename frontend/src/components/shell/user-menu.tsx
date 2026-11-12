"use client";

import { LogOut, UserRound } from "lucide-react";
import Link from "next/link";

import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { useSignOut } from "@/features/auth/api/hooks";
import { ROLE_LABEL } from "@/features/auth/api/schemas";
import { useSession } from "@/features/auth/components/session-provider";

export function initials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean);
  const letters = parts.length > 1 ? [parts[0], parts[parts.length - 1]] : parts.slice(0, 1);
  return letters.map((p) => p[0]?.toUpperCase() ?? "").join("");
}

/** Who is signed in, with a way to their account and out. */
export function UserMenu() {
  const { session } = useSession();
  const signOut = useSignOut();
  const { full_name, role, email } = session.user;

  return (
    <DropdownMenu onOpenChange={(open) => open && signOut.reset()}>
      <DropdownMenuTrigger
        aria-label={`Account menu for ${full_name}`}
        className="inline-flex min-h-11 items-center gap-2 px-1 text-sm text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring md:min-h-9"
      >
        <span aria-hidden className="inline-flex size-8 items-center justify-center border border-border-strong text-[0.7rem] font-medium tracking-wide">
          {initials(full_name)}
        </span>
        <span className="hidden max-w-32 truncate sm:inline">{full_name}</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64 max-w-[calc(100vw-1rem)]">
        <DropdownMenuGroup>
          <DropdownMenuLabel className="flex flex-col gap-0.5 px-2 py-2">
            <span className="truncate text-sm font-medium text-foreground">{full_name}</span>
            <span className="truncate text-xs font-normal text-muted-foreground">{email}</span>
            <span className="tracking-label mt-1 text-[0.6rem] font-normal uppercase text-muted-foreground">{ROLE_LABEL[role]}</span>
          </DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem render={<Link href="/account" />} className="min-h-11 px-2 md:min-h-9">
          <UserRound aria-hidden strokeWidth={1.5} />
          Your account
        </DropdownMenuItem>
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
