import { useMemo, useSyncExternalStore } from "react";
import { vi } from "vitest";

// A stand-in for next/navigation whose push and replace really change the address, so a page that switches views
// by its address (the Site's ?part=) re-renders in a test. Use it as
//   vi.mock("next/navigation", async () => (await import("@/test/next-nav")).nav);
// and goTo("/site?part=menu") before render to open a view.

// The address the hooks read. jsdom's own history is left out: a page's leave guard steps it back after a test ends,
// which must not move the next test's view.
let at = new URL(window.location.href);
const listeners = new Set<() => void>();
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};

/** Moves the address and tells every hook reading it. */
export function goTo(href: string) {
  at = new URL(href, at);
  window.history.replaceState(null, "", at.pathname + at.search + at.hash);
  listeners.forEach((l) => l());
}

export const push = vi.fn((href: string) => goTo(href));
export const replace = vi.fn((href: string) => goTo(href));

export const nav = {
  useRouter: () => ({ push, replace }),
  usePathname: () => useSyncExternalStore(subscribe, () => at.pathname),
  useSearchParams: () => {
    const search = useSyncExternalStore(subscribe, () => at.search);
    return useMemo(() => new URLSearchParams(search), [search]);
  },
};
