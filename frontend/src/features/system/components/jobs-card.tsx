"use client";

import { CalendarClock, ChevronDown, CircleCheck, CircleMinus, CircleX, RotateCw } from "lucide-react";
import { memo, useId, useRef, useState } from "react";

import { Pagination } from "@/components/shared/pagination";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { NewsElsewhere, NewsPart, RowDot } from "@/features/news/components/news-bits";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type JobRow, useJobs } from "../api/jobs";
import { EVERY_WORDS, jobsInOrder, lastRunText, nextText, schedulerText } from "../lib/job-text";

const SIZES = [10, 20, 50] as const;

const OUTCOME_ICON = { done: CircleCheck, failed: CircleX, skipped: CircleMinus, "": CircleMinus } as const;

/** One job: what it does, how often, its last run and when it runs next. Its news is seen once it is on screen. */
const JobItem = memo(function JobItem({ job }: { job: JobRow }) {
  const [open, setOpen] = useState(false);
  const whyId = useId();
  const Icon = OUTCOME_ICON[job.last_outcome];
  const failed = job.last_outcome === "failed";
  return (
    <li className="border-b border-border last:border-b-0">
      <NewsPart row={job.name} part="jobs" dot={false} className="py-3">
        <div className="grid gap-1 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] sm:gap-4">
          <div className="min-w-0">
            <p className="flex items-center gap-2 text-sm text-foreground">
              <span className="truncate">{job.title}</span>
              <RowDot tab="/system" row={job.name} />
            </p>
            <p className="text-xs text-muted-foreground">
              {EVERY_WORDS[job.every]}
              {nextText(job) ? `, ${nextText(job)}` : ""}
            </p>
          </div>
          <div className="min-w-0">
            <p className={cn("flex items-start gap-1.5 text-xs", failed ? "font-medium text-danger" : "text-muted-foreground")}>
              <Icon aria-hidden className="mt-px size-3.5 shrink-0" strokeWidth={1.5} />
              <span>{lastRunText(job)}</span>
            </p>
            {/* The count adds something only past the last run's own failure. */}
            {job.failed_day > (failed ? 1 : 0) ? (
              <p className="mt-0.5 text-xs text-danger">{job.failed_day === 1 ? "1 run did not finish in the last day" : `${job.failed_day} runs did not finish in the last day`}</p>
            ) : null}
            {/* A run that finished may carry a note (the store held campaign emails); its news says so in plain words. */}
            {job.last_reason && job.last_outcome !== "done" ? (
              <>
                <button
                  type="button"
                  aria-expanded={open}
                  aria-controls={whyId}
                  onClick={() => setOpen((v) => !v)}
                  className="-ml-1 inline-flex min-h-11 items-center gap-1 px-1 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-8"
                >
                  {open ? "Hide why" : "Show why"}
                  <ChevronDown aria-hidden className={cn("size-3.5 transition-transform motion-reduce:transition-none", open && "rotate-180")} strokeWidth={1.5} />
                </button>
                <p id={whyId} hidden={!open} className="text-xs break-words text-muted-foreground">
                  <span className="text-foreground">Technical note, for whoever fixes it: </span>
                  {job.last_reason}
                </p>
              </>
            ) : failed ? (
              <p className="text-xs text-muted-foreground">Owners and admins can see why.</p>
            ) : null}
          </div>
        </div>
      </NewsPart>
    </li>
  );
});

function JobsSkeleton() {
  return (
    <div role="status" aria-busy aria-label="Loading the jobs" className="grid gap-4">
      <Skeleton className="h-4 w-2/3" />
      {[0, 1, 2, 3, 4].map((i) => (
        <div key={i} className="grid gap-2 sm:grid-cols-2">
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className={cn("h-3", skeletonWidth(i + 2))} />
        </div>
      ))}
    </div>
  );
}

/** The worker's jobs (Phase 13a1): each one's last run, failures in the last day and next run, and whether the scheduler runs. */
export function JobsCard({ className }: { className?: string }) {
  const jobs = useJobs();
  const r = jobs.data;
  const scheduler = r ? schedulerText(r) : null;
  const [wanted, setPage] = useState(1);
  const [size, setSize] = useState<(typeof SIZES)[number]>(10);
  const all = r ? jobsInOrder(r.jobs) : [];
  const page = Math.min(wanted, Math.max(1, Math.ceil(all.length / size)));
  const shown = all.slice((page - 1) * size, page * size);
  const list = useRef<HTMLUListElement>(null);
  return (
    <Panel
      title="Jobs"
      icon={CalendarClock}
      description="The work that runs on its own, and how its last run went"
      className={className}
      action={
        <Button variant="ghost" size="icon" aria-label="Check the jobs again" title="Check again" disabled={jobs.isFetching} onClick={() => void jobs.refetch()} className="size-11 sm:size-9">
          <RotateCw aria-hidden className={cn("size-4", jobs.isFetching && "animate-spin motion-reduce:animate-none")} strokeWidth={1.5} />
        </Button>
      }
    >
      {jobs.isPending ? (
        <JobsSkeleton />
      ) : jobs.isError && !r ? (
        <div className="flex flex-col gap-3">
          <p className="text-sm text-foreground">Could not read the jobs.</p>
          <p className="text-xs text-muted-foreground">{errorMessage(jobs.error)}</p>
          <Button variant="outline" className="h-11 gap-2 self-start px-4" onClick={() => void jobs.refetch()}>
            <RotateCw aria-hidden className="size-4" strokeWidth={1.5} />
            Try again
          </Button>
        </div>
      ) : r && scheduler ? (
        <div className="grid gap-3">
          {jobs.isError ? <p role="status" className="text-xs text-muted-foreground">Could not check again just now, so this is the last answer. Try again with the button above.</p> : null}
          <NewsPart row="tick" part="jobs" dot={false}>
            <p className={cn("flex items-center gap-2 text-sm", scheduler.bad ? "font-medium text-danger" : "text-muted-foreground")}>
              {scheduler.text}
              <RowDot tab="/system" row="tick" />
            </p>
          </NewsPart>
          <NewsElsewhere
            tab="/system"
            within={all.map((j) => j.name)}
            shown={shown.map((j) => j.name)}
            title="Jobs on other pages"
            onOpen={(name) => {
              setPage(Math.floor(all.findIndex((j) => j.name === name) / size) + 1);
              // The button that was tapped leaves with its page: keep the keyboard on the list.
              requestAnimationFrame(() => list.current?.focus());
            }}
          />
          <ul ref={list} tabIndex={-1} aria-label="Jobs" className="outline-none">
            {shown.map((j) => (
              <JobItem key={j.name} job={j} />
            ))}
          </ul>
          <Pagination page={page} size={size} total={all.length} sizes={SIZES} onPageChange={setPage} onSizeChange={(n) => { setSize(n); setPage(1); }} />
        </div>
      ) : null}
    </Panel>
  );
}
