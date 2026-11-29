import { ArrowLeft } from "lucide-react";
import type { Metadata } from "next";
import { cookies } from "next/headers";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { Sculpture } from "@/components/brand/sculpture";
import { PageHeader } from "@/components/shared/page-header";
import { BuildsView } from "@/features/builds/components/builds-view";
import { SESSION_COOKIE } from "@/lib/auth-gate";

export const metadata: Metadata = { title: "Builds" };

const backLink = "inline-flex min-h-11 items-center gap-2 text-sm text-muted-foreground transition-colors hover:text-foreground";

/** Back to where the visitor came from: Mission Control when signed in, else the sign in page. */
async function BackLink() {
  const signedIn = (await cookies()).has(SESSION_COOKIE);
  return (
    <Link href={signedIn ? "/" : "/login"} className={backLink}>
      <ArrowLeft aria-hidden className="size-4" />
      {signedIn ? "Back to Mission Control" : "Back to sign in"}
    </Link>
  );
}

/**
 * GitHub builds of Mission Control and the store, live. A local tool: it exists only under
 * `next dev` on the owner's Mac, reached from the sign in screen or the sidebar.
 */
export default function BuildsPage() {
  if (process.env.NODE_ENV !== "development") notFound();
  return (
    <main id="main" className="mx-auto flex min-h-dvh w-full max-w-7xl flex-col px-4 py-6 sm:px-6 lg:px-8">
      <header className="mb-8 flex items-center justify-between gap-4">
        <Suspense
          fallback={
            <Link href="/" className={backLink}>
              <ArrowLeft aria-hidden className="size-4" />
              Back
            </Link>
          }
        >
          <BackLink />
        </Suspense>
        <div className="flex items-center gap-3">
          <Sculpture shape="diamond" scroll={false} className="size-7" />
          <div className="flex flex-col">
            <span className="tracking-wordmark font-display text-base uppercase text-ink">NORAVÉ</span>
            <span className="tracking-label text-[0.55rem] uppercase text-muted-foreground">Mission Control</span>
          </div>
        </div>
      </header>
      <PageHeader title="Builds" description="Every GitHub build of Mission Control and the store, as it happens on the team Mac." />
      <Suspense>
        <BuildsView />
      </Suspense>
    </main>
  );
}
