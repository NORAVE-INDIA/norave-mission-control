"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { motion, useReducedMotion } from "motion/react";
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

import { BrandLockup } from "@/components/brand/brand-lockup";
import { BlinkingDot } from "@/components/shared/blinking-dot/blinking-dot";
import { useMarkLooked, useNews } from "@/features/news/api/hooks";
import { dotLabel, tabMarks, type Mark } from "@/features/news/lib/news";

import { NAV, activeHref, type NavItem } from "./nav";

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

/** A tab's news, beside its name: the dot, how many, and the words a screen reader hears ("Orders, 2 new"). */
function TabNews({ mark }: { mark?: Mark }) {
  if (!mark) return null;
  return (
    <span className="ml-auto flex items-center gap-1.5">
      <span aria-hidden className="text-[0.7rem] tabular-nums text-muted-foreground">
        {mark.count > 99 ? "99+" : mark.count}
      </span>
      <BlinkingDot at="tab" loud={mark.loud} blinking={mark.blinking} />
      <span className="sr-only">{`, ${mark.count} new. ${dotLabel(mark)}`}</span>
    </span>
  );
}

/** How a tab slides between the New group and its home: a spring, settling with a small bounce. */
const SLIDE = { type: "spring", visualDuration: 0.4, bounce: 0.25 } as const;

/** One menu link, with its news when it has any. A tab with news slides between New and home (`slide`). */
function NavLink({ item, lit, mark, slide, onPick }: { item: NavItem & { href: string }; lit: boolean; mark?: Mark; slide: boolean; onPick: () => void }) {
  const Icon = item.icon;
  const button = (
    <SidebarMenuButton isActive={lit} render={<Link href={item.href} onClick={onPick} />} className="h-10 md:h-9">
      <Icon strokeWidth={1.5} />
      <span>{item.title}</span>
      <TabNews mark={mark} />
    </SidebarMenuButton>
  );
  return (
    <SidebarMenuItem>
      {/* Only tabs with news move, never every link in the menu. */}
      {mark && slide ? (
        <motion.div layoutId={`nav-${item.href}`} transition={SLIDE}>
          {button}
        </motion.div>
      ) : (
        button
      )}
    </SidebarMenuItem>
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
  // Blinking Dot (S10a1-4): a tab whose news this person has not looked at yet sits in the New group on top, the
  // newest first, and goes home once they open its page; a tab with news they have looked at keeps a steady dot.
  const news = tabMarks(useNews().data);
  const looked = useMarkLooked();
  const slide = !useReducedMotion();
  const lit =
    picked && picked.from === here ? picked.href : activeHref(groups.flatMap((g) => g.items.flatMap((i) => (i.href ? [i.href] : []))), pathname, hash);

  const fresh = [...news.entries()].filter(([, m]) => m.blinking).map(([tab]) => tab);
  const newItems = fresh.flatMap((tab) => groups.flatMap((g) => g.items).filter((i): i is NavItem & { href: string } => i.href === tab));
  const litBlinking = lit ? news.get(lit)?.blinking : false;
  useEffect(() => {
    // Opening a tab's page is looking at its list: its dots stop blinking and stay until each item is opened.
    if (lit && litBlinking) looked.mutate(lit);
    // looked.mutate is stable; this runs when the lit tab or its blinking changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lit, litBlinking]);
  const pick = (href: string) => () => {
    setPicked({ href, from: here });
    closeOnPhone();
  };

  return (
    <Sidebar>
      <SidebarHeader className="h-16 justify-center border-b border-sidebar-border px-4">
        <Link href="/" onClick={closeOnPhone} className="outline-none focus-visible:ring-2 focus-visible:ring-ring">
          <BrandLockup />
        </Link>
      </SidebarHeader>

      <SidebarContent className="py-2">
        {newItems.length > 0 ? (
          <SidebarGroup className="py-1.5" aria-labelledby="nav-new">
            <SidebarGroupLabel id="nav-new" className="tracking-label text-[0.6rem] uppercase text-foreground">
              New
            </SidebarGroupLabel>
            <SidebarMenu>
              {newItems.map((item) => (
                <NavLink key={item.href} item={item} lit={item.href === lit} mark={news.get(item.href)} slide={slide} onPick={pick(item.href)} />
              ))}
            </SidebarMenu>
          </SidebarGroup>
        ) : null}
        {groups.map((group) => (
          <SidebarGroup key={group.label} className="py-1.5">
            <SidebarGroupLabel className="tracking-label text-[0.6rem] uppercase text-muted-foreground">{group.label}</SidebarGroupLabel>
            <SidebarMenu>
              {group.items.map((item) =>
                // A tab in the New group is not shown at home too, so it can slide from one to the other.
                item.href && fresh.includes(item.href) ? null : item.href ? (
                  <NavLink key={item.title} item={{ ...item, href: item.href }} lit={item.href === lit} mark={news.get(item.href)} slide={slide} onPick={pick(item.href)} />
                ) : (
                  <SidebarMenuItem key={item.title}>
                    <SidebarMenuButton aria-disabled className="h-10 cursor-default opacity-100 md:h-9" title="Coming in a later step">
                      <item.icon strokeWidth={1.5} className="text-muted-foreground" />
                      <span className="text-muted-foreground">{item.title}</span>
                      <span className="tracking-label ml-auto text-[0.6rem] uppercase text-muted-foreground">Soon</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ),
              )}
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
