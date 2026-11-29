import { open, stat } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";

import { type LogStep, parseLog } from "../lib/parse-log";

/**
 * Live log of the job the team Mac is running now. GitHub's public API hands a log over only once
 * the job ends, so the runner also prints every line to its own output file
 * (ACTIONS_RUNNER_PRINT_LOG_TO_STDOUT in ~/actions-runner/.env). The clean up empties the file after
 * each job, so it only ever holds the current job.
 */
export const RUNNER_OUT = join(homedir(), "Library", "Logs", "actions.runner.NORAVE-INDIA.norave-mac", "stdout.log");

// Plenty for one job's log; a runaway job's oldest lines are dropped rather than read whole.
const MAX_BYTES = 8 * 1024 * 1024;
const LOG_LINE = /^﻿?\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z /;
const RUNNING = /: Running job: (.+)$/;

/** The log lines of the job named `job`, split into steps, when it is the one the Mac runs now. */
export function liveSteps(output: string, job: string): LogStep[] | null {
  const lines = output.split(/\r?\n/);
  let from = -1;
  for (let i = lines.length - 1; i >= 0; i--) {
    const m = RUNNING.exec(lines[i]!);
    if (m) {
      if (m[1]!.trim() !== job) return null; // the Mac is on another job
      from = i + 1;
      break;
    }
  }
  if (from < 0) return null;
  return parseLog(lines.slice(from).filter((l) => LOG_LINE.test(l)).join("\n"));
}

export async function readLive(job: string): Promise<LogStep[] | null> {
  const size = await stat(RUNNER_OUT).then((s) => s.size).catch(() => 0);
  if (size === 0) return null;
  const file = await open(RUNNER_OUT, "r");
  try {
    const length = Math.min(size, MAX_BYTES);
    const buf = Buffer.alloc(length);
    await file.read(buf, 0, length, size - length);
    return liveSteps(buf.toString("utf8"), job);
  } finally {
    await file.close();
  }
}
