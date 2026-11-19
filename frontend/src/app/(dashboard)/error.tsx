"use client";

import { ArrowLeft, TriangleAlert } from "lucide-react";
import Link from "next/link";

import { EmptyState } from "@/components/shared/empty-state";
import { Button, buttonVariants } from "@/components/ui/button";

export default function DashboardError({ error, retry }: { error: unknown; retry: () => void }) {
  const digest = error instanceof Error && "digest" in error && typeof error.digest === "string" ? error.digest : undefined;
  return (
    <div className="border border-border">
      <EmptyState
        icon={TriangleAlert}
        title="This page did not load."
        text={digest ? `Please try again. If it keeps happening, send the owner this reference: ${digest}` : "Please try again. If it keeps happening, tell the owner which page it was."}
        action={
          <div className="flex flex-wrap justify-center gap-2">
            <Button className="h-11 px-5" onClick={() => retry()}>
              Try again
            </Button>
            <Link href="/" className={buttonVariants({ variant: "outline", className: "h-11 px-5" })}>
              <ArrowLeft aria-hidden strokeWidth={1.5} />
              Back to the dashboard
            </Link>
          </div>
        }
      />
    </div>
  );
}
