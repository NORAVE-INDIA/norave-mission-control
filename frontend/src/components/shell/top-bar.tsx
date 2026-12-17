"use client";

import { ArrowUpRight, ScanBarcode, Search } from "lucide-react";
import { useSyncExternalStore } from "react";

import { UserMenu } from "@/components/shell/user-menu";
import { ThemeSwitch } from "@/components/shared/theme-switch";
import { SidebarTrigger } from "@/components/ui/sidebar";
import { MenuNews } from "@/features/news/components/news-bits";
import { openSearch } from "@/features/search/lib/open-search";
import { env } from "@/lib/env";

const noChange = () => () => {};
const onMac = () => /Mac|iPhone|iPad/.test(navigator.platform);

/** The bar above every page: the menu, Search (Ctrl or Cmd K), Scan, the store link, theme and account. */
export function TopBar() {
  // The shortcut is the same everywhere (Ctrl or Cmd K); the hint shows the key this computer has.
  const mac = useSyncExternalStore(noChange, onMac, () => false);
  return (
    <header data-sticky-top className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-border bg-background/90 px-2 backdrop-blur-md sm:px-4">
      <span className="relative">
        <SidebarTrigger aria-label="Open or close the menu" className="size-11 md:size-9" />
        <MenuNews />
      </span>
      <span className="tracking-wordmark font-display text-xs uppercase text-ink lg:hidden">NORAVÉ</span>
      <button
        type="button"
        onClick={() => openSearch()}
        aria-label={mac ? "Search, or press Command K" : "Search, or press Control K"}
        className="ml-1 hidden h-9 w-full max-w-xs items-center gap-2 border border-border px-3 text-sm text-muted-foreground hover:border-foreground/30 hover:text-foreground md:flex"
      >
        <Search aria-hidden className="size-4" strokeWidth={1.5} />
        <span className="flex-1 text-left">Search</span>
        <kbd className="font-sans text-xs">{mac ? "⌘ K" : "Ctrl K"}</kbd>
      </button>
      <div className="ml-auto flex items-center gap-1 sm:gap-2">
        <button type="button" onClick={() => openSearch()} aria-label="Search" className="inline-flex size-11 items-center justify-center text-muted-foreground hover:text-foreground md:hidden">
          <Search aria-hidden className="size-5" strokeWidth={1.5} />
        </button>
        <button type="button" onClick={() => openSearch({ scan: true })} aria-label="Scan a barcode" className="inline-flex size-11 items-center justify-center gap-1.5 text-sm text-muted-foreground hover:text-foreground md:h-9 md:w-auto md:px-2">
          <ScanBarcode aria-hidden className="size-5 md:size-4" strokeWidth={1.5} />
          <span className="hidden md:inline">Scan</span>
        </button>
        <a
          href={env.NEXT_PUBLIC_STORE_URL}
          target="_blank"
          rel="noopener noreferrer"
          aria-label="View store"
          className="inline-flex min-h-11 items-center gap-1.5 px-2 text-sm whitespace-nowrap text-muted-foreground hover:text-foreground md:min-h-9"
        >
          {/* The narrowest phones have room for one word. */}
          <span className="min-[380px]:hidden">Store</span>
          <span className="hidden min-[380px]:inline">View store</span>
          <ArrowUpRight aria-hidden className="hidden size-4 sm:block" strokeWidth={1.5} />
        </a>
        <ThemeSwitch className="hidden sm:inline-flex" />
        <UserMenu />
      </div>
    </header>
  );
}
