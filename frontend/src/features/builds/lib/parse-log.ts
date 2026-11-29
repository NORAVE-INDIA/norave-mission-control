/** A coloured stretch of a line, from the terminal colour codes tools print (green ticks, red errors). */
export type Tone = "green" | "red" | "yellow" | "accent" | "dim" | "badge";
export type Part = { text: string; tone?: Tone; bold?: boolean };
/** One line of a job log, without GitHub's timestamp. A "section" is a small heading inside a step. */
export type LogLine = { text: string; kind: "plain" | "command" | "error" | "warning" | "notice" | "section"; parts?: Part[] };
/** One step of a job as it appears in the log. `title` matches the step name GitHub's API gives. */
export type LogStep = { title: string; lines: LogLine[]; errors: number };

const STAMP = /^﻿?\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z ?/;
// Terminal codes: colour ones (ending in m) become parts, cursor ones are dropped.
const ANSI = new RegExp(String.raw`\u001b\[([0-9;?]*)([A-Za-z])`, "g");

const FG: Record<string, Tone> = { "31": "red", "91": "red", "32": "green", "92": "green", "33": "yellow", "93": "yellow", "90": "dim", "2": "dim" };
for (const c of ["34", "35", "36", "94", "95", "96"]) FG[c] = "accent";

/** Splits a line at its colour codes. Returns the plain text and, when there was colour, its parts. */
export function colours(raw: string): { text: string; parts?: Part[] } {
  if (!raw.includes("\u001b")) return { text: raw };
  const parts: Part[] = [];
  let tone: Tone | undefined;
  let bold = false;
  let at = 0;
  const push = (text: string) => {
    if (text) parts.push({ text, ...(tone ? { tone } : {}), ...(bold ? { bold } : {}) });
  };
  for (const m of raw.matchAll(ANSI)) {
    push(raw.slice(at, m.index));
    at = m.index + m[0].length;
    if (m[2] !== "m") continue;
    for (const code of (m[1] || "0").split(";")) {
      if (code === "0" || code === "39" || code === "49") tone = undefined;
      if (code === "0" || code === "22") bold = false;
      if (code === "1") bold = true;
      else if (FG[code]) tone = FG[code];
      else if (/^(4[0-7]|10[0-7])$/.test(code)) tone = "badge";
    }
  }
  push(raw.slice(at));
  const text = parts.map((p) => p.text).join("");
  return parts.some((p) => p.tone || p.bold) ? { text, parts } : { text };
}
const MARKS: [string, LogLine["kind"]][] = [
  ["##[error]", "error"],
  ["##[warning]", "warning"],
  ["##[notice]", "notice"],
  ["[command]", "command"],
  ["##[debug]", "plain"],
];

function toLine(raw: string): LogLine {
  const { text, parts } = colours(raw);
  for (const [mark, kind] of MARKS) {
    if (!text.startsWith(mark)) continue;
    const rest = colours(raw.slice(raw.indexOf(mark) + mark.length));
    return rest.parts ? { text: rest.text, kind, parts: rest.parts } : { text: rest.text, kind };
  }
  return parts ? { text, kind: "plain", parts } : { text, kind: "plain" };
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
    const raw = rawLine.replace(STAMP, "");
    const text = colours(raw).text;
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
    const l = toLine(raw);
    if (l.kind === "error") step.errors++;
    step.lines.push(l);
  }
  return steps;
}
