"use client";

import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import { animate, motion, useReducedMotion } from "motion/react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { useSession } from "@/features/auth/components/session-provider";
import { useSavePins } from "@/features/auth/api/hooks";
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
import { ApiError } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { MAX_PINS, NAV, activeHref, placeItems, togglePin, type NavItem } from "./nav";
import { PinButton } from "./nav-pins";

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
/** How the menu around a pinned or unpinned item makes room: the same speed with no bounce, so heights never overshoot. */
const MAKE_ROOM = { type: "spring", visualDuration: 0.4, bounce: 0 } as const;

type Pin = { pinned: boolean; full: boolean; play?: "in" | "out"; onToggle: () => void };

/** One menu link, with its news when it has any and its pin. A tab with news slides between New and home (`slide`). */
function NavLink({ item, lit, mark, slide, pin, onPick }: { item: NavItem & { href: string }; lit: boolean; mark?: Mark; slide: boolean; pin: Pin; onPick: () => void }) {
  const Icon = item.icon;
  const button = (
    <SidebarMenuButton isActive={lit} render={<Link href={item.href} onClick={onPick} />} className="h-10 md:h-9">
      <Icon strokeWidth={1.5} />
      <span>{item.title}</span>
      <TabNews mark={mark} />
    </SidebarMenuButton>
  );
  return (
    <SidebarMenuItem data-nav={item.href}>
      {/* Only tabs with news move this way, never every link in the menu. */}
      {mark && slide ? (
        <motion.div layoutId={`nav-${item.href}`} transition={SLIDE} data-news-slide>
          {button}
        </motion.div>
      ) : (
        button
      )}
      <PinButton title={item.title} href={item.href} lit={lit} {...pin} />
    </SidebarMenuItem>
  );
}

/** A pin being made or undone: which item, where it goes, and where it was, for the glide (null with reduced motion). */
type Moving = { href: string; toPinned: boolean; from: { item: DOMRect; home: DOMRect } | null };

function rowOf(href: string) {
  return document.querySelector<HTMLElement>(`[data-nav="${CSS.escape(href)}"]`);
}

export function AppSidebar() {
  const pathname = usePathname();
  const hash = useHash();
  // The link just tapped is lit at once, before its page has loaded; it gives way when the address moves on.
  const [picked, setPicked] = useState<{ href: string; from: string } | null>(null);
  const { isMobile, setOpenMobile } = useSidebar();
  const { can, session } = useSession();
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

  // What is said after a pin (always in the page, so screen readers hear it); a refusal or a failure is shown too.
  const [said, setSaid] = useState<{ text: string; shown: boolean } | null>(null);
  // Pinned pages: the latest choice shows at once while it saves; the server's list otherwise.
  const save = useSavePins((e) => {
    const changed = e instanceof ApiError && e.code === "PINS_CHANGED";
    setSaid({ text: changed ? "Your pins changed in another tab. Here they are now." : "The pin was not saved. Try again.", shown: true });
  });
  const pins = (save.isPending ? save.variables?.pins : undefined) ?? session.pins;
  const fresh = [...news.entries()].filter(([, m]) => m.blinking).map(([tab]) => tab);
  const placed = placeItems(groups, pins, fresh);
  const pinnedSet = new Set(placed.pinned.map((i) => i.href));
  const full = placed.pinned.length >= MAX_PINS;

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

  useEffect(() => {
    if (!said) return;
    const t = window.setTimeout(() => setSaid(null), 5000);
    return () => window.clearTimeout(t);
  }, [said]);

  const home = useRef<HTMLDivElement>(null);
  const [moving, setMoving] = useState<Moving | null>(null);
  const toggle = (item: NavItem & { href: string }) => () => {
    const next = togglePin(groups, pins, item.href);
    if (!next) {
      setSaid({ text: "Eight pinned already. Unpin one first.", shown: true });
      return;
    }
    const row = rowOf(item.href);
    const toPinned = next.includes(item.href);
    setMoving({ href: item.href, toPinned, from: slide && row && home.current ? { item: row.getBoundingClientRect(), home: home.current.getBoundingClientRect() } : null });
    // A quiet confirmation never hides a refusal or failure still on show.
    setSaid((was) => (was?.shown ? was : { text: `${item.title} ${toPinned ? "pinned" : "unpinned"}`, shown: false }));
    save.mutate({ pins: next });
  };

  // The glide, before the browser paints: the moved item starts where it was and travels to its new place, the rest of
  // the menu glides by the room the Pinned group took or gave, and the row it lands in opens as it arrives. Focus
  // follows the pin, which now sits in its new place.
  useLayoutEffect(() => {
    if (!moving) return;
    const row = rowOf(moving.href);
    if (document.activeElement === document.body || !document.activeElement) {
      row?.querySelector<HTMLElement>("[data-pin]")?.focus({ preventScroll: true });
    }
    const from = moving.from;
    if (!from || !row || !home.current) return;
    const homeShift = from.home.top - home.current.getBoundingClientRect().top;
    const stops: { complete: () => void }[] = [];
    if (homeShift) stops.push(animate(home.current, { y: [homeShift, 0] }, MAKE_ROOM));
    const to = row.getBoundingClientRect();
    if (!moving.toPinned) {
      // Landing at home: the row opens from nothing, so the rows under it do not jump.
      row.style.height = "0px";
      stops.push(animate(row, { height: [0, to.height] }, { ...MAKE_ROOM, onComplete: () => row.style.removeProperty("height") }));
    }
    // A tab with news flies on its own (layoutId); every other item is glided here.
    if (!row.querySelector("[data-news-slide]")) {
      const dy = from.item.top - to.top - (moving.toPinned ? 0 : homeShift);
      stops.push(animate(row, { x: [from.item.left - to.left, 0], y: [dy, 0] }, SLIDE));
    }
    const homeEl = home.current;
    // A glide cut short by the next pin leaves nothing behind: no squashed row, no row or menu out of place.
    return () => {
      // Jump each glide to its end (a stopped one can still write a frame after this), then drop what it set.
      stops.forEach((s) => s.complete());
      row.style.removeProperty("height");
      row.style.removeProperty("transform");
      homeEl.style.removeProperty("transform");
    };
  }, [moving]);
  useEffect(() => {
    if (!moving) return;
    const t = window.setTimeout(() => setMoving(null), 1000);
    return () => window.clearTimeout(t);
  }, [moving]);

  const pinOf = (item: NavItem & { href: string }): Pin => ({
    pinned: pinnedSet.has(item.href),
    full,
    play: moving?.href === item.href ? (moving.toPinned ? "in" : "out") : undefined,
    onToggle: toggle(item),
  });
  const link = (item: NavItem & { href: string }) => (
    <NavLink key={item.href} item={item} lit={item.href === lit} mark={news.get(item.href)} slide={slide} pin={pinOf(item)} onPick={pick(item.href)} />
  );
  // The row a pinned item left closes as the item flies up, so the rows under it stay still.
  const gap = (href: string) =>
    moving?.from && moving.toPinned && moving.href === href ? (
      <motion.li key={`gap-${href}`} aria-hidden initial={{ height: moving.from.item.height }} animate={{ height: 0 }} transition={MAKE_ROOM} />
    ) : null;

  return (
    <Sidebar>
      <SidebarHeader className="h-16 justify-center border-b border-sidebar-border px-4">
        <Link href="/" onClick={closeOnPhone} className="outline-none focus-visible:ring-2 focus-visible:ring-ring">
          <BrandLockup />
        </Link>
      </SidebarHeader>

      <SidebarContent className="py-2">
        <p role="status" aria-live="polite" className={cn("px-4 text-xs text-muted-foreground", said?.shown ? "sticky top-0 z-10 bg-sidebar py-2" : "sr-only")}>
          {said?.text ?? ""}
        </p>
        {placed.pinned.length > 0 ? (
          <SidebarGroup role="group" className="py-1.5" aria-labelledby="nav-pinned">
            <SidebarGroupLabel id="nav-pinned" className="tracking-label text-[0.6rem] uppercase text-foreground">
              {/* The label fades in with the first pin, never on page load. */}
              <motion.span initial={moving?.toPinned && placed.pinned.length === 1 && slide ? { opacity: 0 } : false} animate={{ opacity: 1 }}>
                Pinned
              </motion.span>
            </SidebarGroupLabel>
            <SidebarMenu>{placed.pinned.map(link)}</SidebarMenu>
          </SidebarGroup>
        ) : null}
        <div ref={home}>
          {placed.fresh.length > 0 ? (
            <SidebarGroup role="group" className="py-1.5" aria-labelledby="nav-new">
              <SidebarGroupLabel id="nav-new" className="tracking-label text-[0.6rem] uppercase text-foreground">
                New
              </SidebarGroupLabel>
              <SidebarMenu>{placed.fresh.map(link)}</SidebarMenu>
            </SidebarGroup>
          ) : null}
          {groups.map((group) =>
            // A group whose items all sit in Pinned or New shows no empty heading (kept while one is still moving out).
            group.items.every((i) => i.href && placed.away.has(i.href) && i.href !== moving?.href) ? null : (
            <SidebarGroup key={group.label} className="py-1.5">
              <SidebarGroupLabel className="tracking-label text-[0.6rem] uppercase text-muted-foreground">{group.label}</SidebarGroupLabel>
              <SidebarMenu>
                {group.items.map((item) =>
                  // An item in Pinned or New is not shown at home too, so it can move from one to the other.
                  item.href && placed.away.has(item.href) ? (
                    gap(item.href)
                  ) : item.href ? (
                    link({ ...item, href: item.href })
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
            ),
          )}
        </div>
      </SidebarContent>

      <SidebarFooter className="border-t border-sidebar-border p-3">
        <ThemeSwitch withLabels stretch side="top" align="start" />
      </SidebarFooter>
    </Sidebar>
  );
}
