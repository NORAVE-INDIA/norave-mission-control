"use client";

import { Button } from "@/components/ui/button";

export default function DashboardError({ error, retry }: { error: unknown; retry: () => void }) {
  const digest = error instanceof Error && "digest" in error && typeof error.digest === "string" ? error.digest : undefined;
  return (
    <div className="flex flex-col items-start gap-4 border border-border p-6">
      <h1 className="font-display text-2xl text-foreground">This page did not load.</h1>
      <p className="text-sm text-muted-foreground">Please try again. If it keeps happening, check the server terminal.</p>
      <Button className="h-11 px-5" onClick={() => retry()}>
        Try again
      </Button>
      {digest ? <p className="font-mono text-xs text-muted-foreground">Reference {digest}</p> : null}
    </div>
  );
}
