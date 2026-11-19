import { ArrowLeft } from "lucide-react";
import Link from "next/link";

export default function NotFound() {
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-5 px-6 text-center">
      <span aria-hidden className="size-2 rotate-45 bg-ink" />
      <h1 className="font-display text-3xl text-foreground">This page is not here.</h1>
      <p className="max-w-sm text-sm text-muted-foreground">It may not be built yet, or the link may be wrong.</p>
      <Link href="/" className="inline-flex min-h-11 items-center gap-2 border border-foreground px-6 text-sm hover:bg-foreground hover:text-background">
        <ArrowLeft aria-hidden className="size-4" strokeWidth={1.5} />
        Back to the dashboard
      </Link>
    </main>
  );
}
