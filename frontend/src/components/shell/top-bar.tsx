import { ArrowUpRight } from "lucide-react";

import { UserMenu } from "@/components/shell/user-menu";
import { ThemeSwitch } from "@/components/shared/theme-switch";
import { SidebarTrigger } from "@/components/ui/sidebar";
import { MenuNews } from "@/features/news/components/news-bits";
import { env } from "@/lib/env";

export function TopBar() {
  return (
    <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-border bg-background/90 px-2 backdrop-blur-md sm:px-4">
      <span className="relative">
        <SidebarTrigger aria-label="Open or close the menu" className="size-11 md:size-9" />
        <MenuNews />
      </span>
      <span className="tracking-wordmark font-display text-xs uppercase text-ink md:hidden">NORAVÉ</span>
      <div className="ml-auto flex items-center gap-2">
        <a
          href={env.NEXT_PUBLIC_STORE_URL}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex min-h-11 items-center gap-1.5 px-2 text-sm text-muted-foreground hover:text-foreground md:min-h-9"
        >
          View store
          <ArrowUpRight aria-hidden className="size-4" strokeWidth={1.5} />
        </a>
        <ThemeSwitch className="hidden sm:inline-flex" />
        <UserMenu />
      </div>
    </header>
  );
}
