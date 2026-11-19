"use client";

import { RefreshCw } from "lucide-react";

import "./globals.css";

export default function GlobalError({ retry }: { error: unknown; retry: () => void }) {
  return (
    <html lang="en-IN">
      <body className="flex min-h-dvh flex-col items-center justify-center gap-5 px-6 text-center">
        <span aria-hidden className="size-2 rotate-45 bg-ink" />
        <h1 className="font-display text-3xl text-ink">Mission Control hit a problem.</h1>
        <button type="button" onClick={() => retry()} className="inline-flex min-h-11 items-center gap-2 border border-foreground px-6 text-sm">
          <RefreshCw aria-hidden className="size-4" strokeWidth={1.5} />
          Try again
        </button>
      </body>
    </html>
  );
}
