"use client";

import { useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { useSession } from "@/features/auth/components/session-provider";
import { ThemeSwitch } from "@/components/shared/theme-switch";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar";

import { NAV, activeHref } from "./nav";

function onHashMove(change: () => void) {
  window.addEventListener("hashchange", change);
  window.addEventListener("popstate", change);
  return () => {
    window.removeEventListener("hashchange", change);
    window.removeEventListener("popstate", change);
  };
}

/** The #part of the address, so a link to a part of a page (Navigation is /site#menu) can be the lit one. */
function useHash() {
  return useSyncExternalStore(
    onHashMove,
    () => window.location.hash,
    () => "",
  );
}

export function AppSidebar() {
  const pathname = usePathname();
  const hash = useHash();
  // The link just tapped is lit at once, before its page has loaded; it gives way when the address moves on.
  const [picked, setPicked] = useState<{ href: string; from: string } | null>(null);
  const { isMobile, setOpenMobile } = useSidebar();
  const { can } = useSession();
  const groups = NAV.map((g) => ({ ...g, items: g.items.filter((i) => !i.permission || can(i.permission)) })).filter((g) => g.items.length > 0);
  const closeOnPhone = () => {
    if (isMobile) setOpenMobile(false);
  };
  const here = pathname + hash;
  const lit =
    picked && picked.from === here ? picked.href : activeHref(groups.flatMap((g) => g.items.flatMap((i) => (i.href ? [i.href] : []))), pathname, hash);

  return (
    <Sidebar>
      <SidebarHeader className="h-16 justify-center border-b border-sidebar-border px-4">
        <Link href="/" onClick={closeOnPhone} className="flex items-center gap-3 outline-none focus-visible:ring-2 focus-visible:ring-ring">
          <span aria-hidden className="size-2 rotate-45 bg-ink" />
          <span className="flex flex-col leading-none">
            <span className="tracking-wordmark font-display text-sm uppercase text-ink">NORAVÉ</span>
            <span className="tracking-label mt-1.5 text-[0.55rem] uppercase text-muted-foreground">Mission Control</span>
          </span>
        </Link>
      </SidebarHeader>

      <SidebarContent className="py-2">
        {groups.map((group) => (
          <SidebarGroup key={group.label} className="py-1.5">
            <SidebarGroupLabel className="tracking-label text-[0.6rem] uppercase text-muted-foreground">{group.label}</SidebarGroupLabel>
            <SidebarMenu>
              {group.items.map(({ title, icon: Icon, href }) => (
                <SidebarMenuItem key={title}>
                  {href ? (
                    <SidebarMenuButton
                      isActive={href === lit}
                      render={
                        <Link
                          href={href}
                          onClick={() => {
                            setPicked({ href, from: here });
                            closeOnPhone();
                          }}
                        />
                      }
                      className="h-10 md:h-9"
                    >
                      <Icon strokeWidth={1.5} />
                      <span>{title}</span>
                    </SidebarMenuButton>
                  ) : (
                    <SidebarMenuButton aria-disabled className="h-10 cursor-default opacity-100 md:h-9" title="Coming in a later step">
                      <Icon strokeWidth={1.5} className="text-muted-foreground" />
                      <span className="text-muted-foreground">{title}</span>
                      <span className="tracking-label ml-auto text-[0.6rem] uppercase text-muted-foreground">Soon</span>
                    </SidebarMenuButton>
                  )}
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroup>
        ))}
      </SidebarContent>

      <SidebarFooter className="border-t border-sidebar-border p-3">
        <ThemeSwitch withLabels stretch side="top" align="start" />
      </SidebarFooter>
    </Sidebar>
  );
}
