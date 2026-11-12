import { describe, expect, it } from "vitest";

import { addTags, splitTags, tagProblem } from "./tags";

const RULES = { max: 3, maxLength: 5 };

describe("tags", () => {
  it("splits a paste on commas and new lines", () => {
    expect(splitTags("S, M,L\nXL ,, ")).toEqual(["S", "M", "L", "XL"]);
  });
  it("adds new words in order", () => {
    expect(addTags(["S"], "M, L", RULES).values).toEqual(["S", "M", "L"]);
  });
  it("sets aside repeats ignoring case, and says so", () => {
    const r = addTags(["Tan"], "tan", RULES);
    expect(r.values).toEqual(["Tan"]);
    expect(tagProblem(r, RULES)).toBe("tan is already there.");
  });
  it("sets aside words that are too long and anything past the limit", () => {
    expect(tagProblem(addTags([], "abcdefg", RULES), RULES)).toBe("Keep each one to 5 characters.");
    const r = addTags(["a", "b", "c"], "d", RULES);
    expect(r.values).toHaveLength(3);
    expect(tagProblem(r, RULES)).toBe("You can add at most 3.");
  });
  it("has no problem when all went in", () => {
    expect(tagProblem(addTags([], "a, b", RULES), RULES)).toBeNull();
  });
});
