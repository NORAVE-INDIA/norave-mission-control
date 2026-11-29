import { describe, expect, it } from "vitest";

import { colours, parseLog } from "./parse-log";

const T = "2026-11-29T20:34:40.9680550Z ";
const sample = [
  `﻿${T}Current runner version: '2.338.2'`,
  `${T}##[group]GITHUB_TOKEN Permissions`,
  `${T}Contents: read`,
  `${T}##[endgroup]`,
  `${T}##[group]Run actions/checkout@v7`,
  `${T}with:`,
  `${T}##[endgroup]`,
  `${T}##[group]Fetching the repository`,
  `${T}[command]/usr/bin/git fetch`,
  `${T}##[endgroup]`,
  `${T}##[group]Run npm test`,
  `${T}npm test`,
  `${T}##[endgroup]`,
  `${T}\u001b[32m✓\u001b[39m 12 passed`,
  `${T}##[error]Process completed with exit code 1.`,
  `${T}##[warning]Slow test`,
  `${T}Post job cleanup.`,
  `${T}Post job cleanup.`,
  `${T}Cleaning up orphan processes`,
].join("\n");

describe("parseLog", () => {
  const steps = parseLog(sample);

  it("splits the log at each Run step, with set up first and clean up last", () => {
    expect(steps.map((s) => s.title)).toEqual(["Set up job", "Run actions/checkout@v7", "Run npm test", "Post job cleanup"]);
  });

  it("keeps a step's output after its folded header, without timestamps or colour codes", () => {
    const test = steps[2]!;
    expect(test.lines.map((l) => l.text)).toEqual(["npm test", "✓ 12 passed", "Process completed with exit code 1.", "Slow test"]);
    expect(test.lines.map((l) => l.kind)).toEqual(["plain", "plain", "error", "warning"]);
    expect(test.errors).toBe(1);
  });

  it("turns smaller headers into sections of the current step and marks commands", () => {
    expect(steps[0]!.lines).toContainEqual({ text: "GITHUB_TOKEN Permissions", kind: "section" });
    expect(steps[1]!.lines).toContainEqual({ text: "Fetching the repository", kind: "section" });
    expect(steps[1]!.lines).toContainEqual({ text: "/usr/bin/git fetch", kind: "command" });
  });

  it("starts the clean up once, however many times GitHub repeats its first line", () => {
    expect(steps[3]!.lines.map((l) => l.text)).toEqual(["Post job cleanup.", "Post job cleanup.", "Cleaning up orphan processes"]);
  });

  it("keeps the colours tools print, as parts of the line", () => {
    const test = steps[2]!;
    expect(test.lines[1]!.parts).toEqual([{ text: "✓", tone: "green" }, { text: " 12 passed" }]);
    expect(colours("\u001b[46m\u001b[30m RUN \u001b[49m\u001b[39m v5").parts).toEqual([{ text: " RUN ", tone: "badge" }, { text: " v5" }]);
    expect(colours("\u001b[1m\u001b[31mFAIL\u001b[39m\u001b[22m done").parts).toEqual([{ text: "FAIL", tone: "red", bold: true }, { text: " done" }]);
    expect(colours("plain")).toEqual({ text: "plain" });
    expect(colours("\u001b[2K\u001b[1Gcursor only")).toEqual({ text: "cursor only" });
  });

  it("returns nothing for an empty log", () => {
    expect(parseLog("")).toEqual([]);
  });
});
