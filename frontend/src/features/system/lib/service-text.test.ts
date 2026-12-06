import { describe, expect, it } from "vitest";

import type { ServiceRow } from "../api/services";
import { serviceText } from "./service-text";

const row = (over: Partial<ServiceRow>): ServiceRow => ({ key: "store", name: "The store", state: "ok", what: "sent", at: "2026-12-06T08:44:00Z", count: 0, ...over });

describe("service text", () => {
  it("says each fact in plain words, with the time in IST", () => {
    expect(serviceText(row({}))).toBe("The last change reached the store 6 Dec 2026, 2:14 PM.");
    expect(serviceText(row({ what: "retrying", count: 1 }))).toBe("The store did not answer, so 1 change is tried again every 30 minutes.");
    expect(serviceText(row({ what: "retrying", count: 3 }))).toContain("3 changes are");
    expect(serviceText(row({ what: "not_answering" }))).toBe("Razorpay did not answer when last tried, 6 Dec 2026, 2:14 PM.");
    expect(serviceText(row({ what: "tested_failed" }))).toBe("The last test failed, 6 Dec 2026, 2:14 PM.");
    expect(serviceText(row({ what: "tested_long_ago" }))).toContain("Test it again");
    expect(serviceText(row({ what: "job_failed" }))).toBe("Reading payouts did not finish, 6 Dec 2026, 2:14 PM. See Jobs below.");
  });

  it("never shows a code for a fact it does not know", () => {
    expect(serviceText(row({ what: "not_set_up", at: null }))).toBe("Its keys are not saved yet.");
    expect(serviceText(row({ what: "something_new", at: null }))).toBe("No details yet.");
  });
});
