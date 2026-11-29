/** One line of a job log, without GitHub's timestamp. A "section" is a small heading inside a step. */
export type LogLine = { text: string; kind: "plain" | "command" | "error" | "warning" | "notice" | "section" };
/** One step of a job as it appears in the log. `title` matches the step name GitHub's API gives. */
export type LogStep = { title: string; lines: LogLine[]; errors: number };

const STAMP = /^﻿?\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z ?/;
// Terminal colour and cursor codes some tools print; the page draws its own colours.
const ANSI = new RegExp(String.raw`\u001b\[[0-9;?]*[A-Za-z]`, "g");
const MARKS: [string, LogLine["kind"]][] = [
  ["##[error]", "error"],
  ["##[warning]", "warning"],
  ["##[notice]", "notice"],
  ["[command]", "command"],
  ["##[debug]", "plain"],
];

function toLine(text: string): LogLine {
  for (const [mark, kind] of MARKS) if (text.startsWith(mark)) return { text: text.slice(mark.length), kind };
  return { text, kind: "plain" };
}

/**
 * Splits GitHub's raw job log into its steps. A step starts at a "##[group]Run …" header; other
 * group headers are sections inside the current step, and a step's output (which follows its
 * folded header) stays with it. Lines before the first step are the job's set up, and everything
 * from "Post job cleanup." on is the clean up.
 */
export function parseLog(raw: string): LogStep[] {
  const steps: LogStep[] = [];
  let current: LogStep | null = null;
  const start = (title: string): LogStep => {
    const step: LogStep = { title, lines: [], errors: 0 };
    steps.push(step);
    return step;
  };
  for (const rawLine of raw.split(/\r?\n/)) {
    const text = rawLine.replace(STAMP, "").replace(ANSI, "");
    if (text.startsWith("##[endgroup]")) continue;
    if (!text.trim()) continue;
    if (text.startsWith("##[group]")) {
      const title = text.slice(9).trim();
      if (title.startsWith("Run ")) current = start(title);
      else (current ??= start("Set up job")).lines.push({ text: title, kind: "section" });
      continue;
    }
    if (text === "Post job cleanup." && current?.title !== "Post job cleanup") current = start("Post job cleanup");
    const step: LogStep = (current ??= start("Set up job"));
    const l = toLine(text);
    if (l.kind === "error") step.errors++;
    step.lines.push(l);
  }
  return steps;
}
