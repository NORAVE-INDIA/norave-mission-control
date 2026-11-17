import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api/client";

import { mapApiError } from "./form-errors";

const KNOWN = ["name", "slug", "gst_band_limit"];
const rename = (n: string) => (n === "gst_band_limit_paise" ? "gst_band_limit" : n);

describe("mapApiError", () => {
  it("puts field errors on their fields, renaming API names", () => {
    const e = new ApiError(400, "VALIDATION", "Check the form.", undefined, { name: "Too long.", gst_band_limit_paise: "Too small." });
    expect(mapApiError(e, KNOWN, rename)).toEqual({
      fields: [
        { field: "name", message: "Too long." },
        { field: "gst_band_limit", message: "Too small." },
      ],
      rest: null,
    });
  });
  it("puts a slug clash on the web address field", () => {
    const e = new ApiError(409, "SLUG_TAKEN", "That web address is already used.");
    expect(mapApiError(e, KNOWN)).toEqual({ fields: [{ field: "slug", message: "That web address is already used." }], rest: null });
  });
  it("keeps an error for an unknown field as a general message", () => {
    const e = new ApiError(400, "VALIDATION", "Check the form.", undefined, { mystery: "Bad." });
    expect(mapApiError(e, KNOWN)).toEqual({ fields: [], rest: "Check the form." });
  });
  it("gives a friendly message for something that is not an API error", () => {
    expect(mapApiError(new Error("boom"), KNOWN).rest).toBe("Something went wrong. Please try again.");
  });
});
