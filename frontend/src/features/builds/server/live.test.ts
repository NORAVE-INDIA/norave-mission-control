import { describe, expect, it } from "vitest";

import { belongsTo, joinJobPages } from "./live";

const T = "2026-11-29T21:49:25.0567760Z ";
const job1 = `﻿${T}Current runner version: '2.338.2'\n${T}Complete job name: backend\n${T}##[group]Run actions/checkout@v7\n${T}  repository: NORAVE-INDIA/norave-mission-control\n`;
const job2 = `${T}##[group]Run go test ./...\n${T}ok\n`;
const stepPage = `${T}##[group]Run go test ./...\n${T}ok\n`;

describe("live log pages", () => {
  it("joins the job record's pages in order and ignores the per step copies", () => {
    const log = joinJobPages([
      { record: "step", page: 1, text: stepPage },
      { record: "job", page: 2, text: job2 },
      { record: "job", page: 1, text: job1 },
    ]);
    expect(log).toBe(job1 + job2);
  });

  it("finds nothing when the job's own page is not there", () => {
    expect(joinJobPages([{ record: "step", page: 1, text: stepPage }])).toBeNull();
    expect(joinJobPages([])).toBeNull();
  });

  it("shows a log only for the job and app it belongs to", () => {
    expect(belongsTo(job1, "norave-mission-control", "backend")).toBe(true);
    expect(belongsTo(job1, "norave-mission-control", "frontend")).toBe(false);
    expect(belongsTo(job1, "norave-store", "backend")).toBe(false);
  });
});
