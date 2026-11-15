import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api/client";

import { mapSiteError } from "./errors";

describe("mapSiteError", () => {
  it("keeps an email refusal for the emails card and never puts it on the home body", () => {
    const e = new ApiError(400, "VALIDATION", "Please check the highlighted fields.", undefined, { "emails.invoice.body": "Write the email.", "emails.invoice.subject": "Write a subject." });
    const { errors, rest } = mapSiteError(e);
    expect(errors).toEqual({});
    expect(rest).toBe("Please check the highlighted fields.");
  });

  it("still puts a home refusal on its field", () => {
    const e = new ApiError(400, "VALIDATION", "Please check the highlighted fields.", undefined, { "home.body": "Too long." });
    expect(mapSiteError(e).errors).toEqual({ body: "Too long." });
  });
});
