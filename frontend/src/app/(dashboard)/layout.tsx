import { DotTrail } from "@/components/shared/blinking-dot/dot-trail";
import { AppSidebar } from "@/components/shell/app-sidebar";
import { TopBar } from "@/components/shell/top-bar";
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar";
import { SessionProvider } from "@/features/auth/components/session-provider";
import { LiveUpdates } from "@/features/live/live-updates";
import { HandheldScanner } from "@/features/search/components/handheld-scanner";
import { SearchBar } from "@/features/search/components/search-bar";

export default function DashboardLayout({ children }: LayoutProps<"/">) {
  return (
    <SessionProvider>
      <SidebarProvider>
        <a
          href="#main"
          className="sr-only z-50 bg-background px-4 py-3 text-sm focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:ring-2 focus:ring-ring"
        >
          Skip to content
        </a>
        <AppSidebar />
        <SidebarInset className="min-w-0">
          <TopBar />
          <div id="main" className="mx-auto w-full max-w-7xl px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
            {children}
          </div>
        </SidebarInset>
        <DotTrail />
        <LiveUpdates />
        {/* The search bar and the handheld scanner work on every page (Phase 1). */}
        <SearchBar />
        <HandheldScanner />
      </SidebarProvider>
    </SessionProvider>
  );
}
