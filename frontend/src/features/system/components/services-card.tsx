"use client";

import { ArrowRight, PlugZap, RotateCw } from "lucide-react";
import Link from "next/link";

import { Panel } from "@/components/shared/panel";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type ServiceRow, useServices } from "../api/services";
import { STATE_WORDS, serviceText } from "../lib/service-text";

/** One service: its name, its state in a word beside the house diamond, and the fact behind it. */
function Service({ s }: { s: ServiceRow }) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <dt className="tracking-label text-[0.62rem] uppercase text-muted-foreground">{s.name}</dt>
      <dd className="flex min-w-0 flex-col gap-0.5">
        <span className={cn("flex items-center gap-2 text-sm", s.state === "problem" ? "font-medium text-danger" : "text-foreground")}>
          {s.state === "ok" || s.state === "problem" ? (
            <span aria-hidden className={cn("size-1.5 shrink-0 rotate-45", s.state === "ok" ? "bg-success" : "bg-danger")} />
          ) : null}
          {STATE_WORDS[s.state]}
        </span>
        <span className="text-xs break-words text-muted-foreground">{serviceText(s)}</span>
      </dd>
    </div>
  );
}

function ServicesSkeleton() {
  return (
    <div role="status" aria-busy aria-label="Loading the services" className="grid grid-cols-1 gap-x-6 gap-y-5 sm:grid-cols-2 lg:grid-cols-3">
      {[0, 1, 2, 3, 4, 5].map((i) => (
        <div key={i} className="flex flex-col gap-2">
          <Skeleton className="h-2.5 w-16" />
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
        </div>
      ))}
    </div>
  );
}

/** The outside services the business runs on (Phase 13a2), from what was last seen of each; a visit calls none of them. */
export function ServicesCard({ className }: { className?: string }) {
  const services = useServices();
  const r = services.data;
  const fix = r?.services.some((s) => s.state !== "ok");
  return (
    <Panel
      title="Services"
      icon={PlugZap}
      description="The outside services the business runs on, from what was last seen of each"
      className={className}
      action={
        <Button variant="ghost" size="icon" aria-label="Check the services again" title="Check again" disabled={services.isFetching} onClick={() => void services.refetch()} className="size-11 sm:size-9">
          <RotateCw aria-hidden className={cn("size-4", services.isFetching && "animate-spin motion-reduce:animate-none")} strokeWidth={1.5} />
        </Button>
      }
    >
      {services.isPending ? (
        <ServicesSkeleton />
      ) : services.isError && !r ? (
        <div className="flex flex-col gap-3">
          <p className="text-sm text-foreground">Could not read the services.</p>
          <p className="text-xs text-muted-foreground">{errorMessage(services.error)}</p>
          <Button variant="outline" className="h-11 gap-2 self-start px-4" onClick={() => void services.refetch()}>
            <RotateCw aria-hidden className="size-4" strokeWidth={1.5} />
            Try again
          </Button>
        </div>
      ) : r ? (
        <div className="grid gap-4">
          {services.isError ? <p role="status" className="text-xs text-muted-foreground">Could not check again just now, so this is the last answer. Try again with the button above.</p> : null}
          <dl className="grid grid-cols-1 gap-x-6 gap-y-5 sm:grid-cols-2 lg:grid-cols-3">
            {r.services.map((s) => (
              <Service key={s.key} s={s} />
            ))}
          </dl>
          {fix ? (
            r.can_fix ? (
              // A link that looks like a button, so screen readers still hear a link.
              <Link href="/integrations" className={cn(buttonVariants({ variant: "outline" }), "h-11 w-fit gap-2 sm:h-9")}>
                Open Integrations to set up or test them
                <ArrowRight aria-hidden className="size-4" strokeWidth={1.5} />
              </Link>
            ) : (
              <p className="text-xs text-muted-foreground">Owners and admins set up and test these on Integrations.</p>
            )
          ) : null}
        </div>
      ) : null}
    </Panel>
  );
}
