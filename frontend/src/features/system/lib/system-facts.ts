// What the System page shows, as plain lines for Read it for me (E8g).

import type { JobsReport } from "../api/jobs";
import type { SystemStatus } from "../api/schemas";
import type { ServicesReport } from "../api/services";

import { dbLabel } from "../components/system-status-card";

import { lastRunText, schedulerText } from "./job-text";
import { serviceText, STATE_WORDS } from "./service-text";

type Check<T> = { data?: T; failed: boolean };
type Outbox = { pending: number; dead: number; needs_attention: boolean };

/**
 * One line per check, the same words the cards show; "" until every check has answered or failed, so a half loaded
 * page is never read. Job reasons are left out: they can hold raw error text and only audit readers see them.
 */
export function systemFacts(status: Check<SystemStatus>, services: Check<ServicesReport>, jobs: Check<JobsReport>, outbox: Check<Outbox>): string {
  if ([status, services, jobs, outbox].some((c) => !c.data && !c.failed)) return "";
  const out: string[] = [];
  out.push(status.data ? `Server: answering. Database: ${dbLabel[status.data.database].text}.` : "Server: could not be checked.");
  if (services.data) for (const s of services.data.services) out.push(`${s.name}: ${STATE_WORDS[s.state]}. ${serviceText(s)}`);
  else out.push("Outside services: could not be checked.");
  if (jobs.data) {
    out.push(`Scheduled jobs: ${schedulerText(jobs.data).text}`);
    // Only the jobs with a problem by name, so the facts stay short however many jobs there are.
    const bad = jobs.data.jobs.filter((j) => j.last_outcome === "failed" || j.failed_day > 0);
    for (const j of bad) out.push(`${j.title}: ${lastRunText(j)}${j.failed_day > 0 ? `. Did not finish ${j.failed_day === 1 ? "once" : `${j.failed_day} times`} in the last day` : ""}.`);
    const rest = jobs.data.jobs.length - bad.length;
    if (rest > 0) out.push(`${bad.length ? "The other " : ""}${rest === 1 ? "1 job has" : `${rest} jobs have`} no problem.`);
  } else out.push("Scheduled jobs: could not be checked.");
  out.push(
    outbox.data
      ? `Store updates: ${outbox.data.pending} waiting, ${outbox.data.dead} stopped trying${outbox.data.needs_attention ? ", needs a look" : ""}.`
      : "Store updates: could not be checked.",
  );
  return out.join("\n");
}
