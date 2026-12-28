import { describe, expect, it } from "vitest";

import { seasonSchema, type Season } from "../api/schemas";
import { dateLook, seasonLine, trimSeason, usualDates, validateSeason } from "./season-form";

const season = (over: Partial<Season> = {}): Season => ({ ...seasonSchema.parse({}), ...over });
const DATES = usualDates(new Date("2026-12-26T10:00:00Z"));

describe("the season's form (W2)", () => {
  it("fills the usual dates of the coming season, in IST, with no gap between the looks", () => {
    expect(DATES).toEqual({
      christmas: { from: "2026-12-19T18:30:00Z", to: "2026-12-31T18:29:00Z" },
      new_year: { from: "2026-12-31T18:30:00Z", to: "2027-01-10T18:29:00Z" },
    });
    // Still this season in early January, and the next one once it is over.
    expect(usualDates(new Date("2027-01-05T00:00:00Z"))).toEqual(DATES);
    expect(usualDates(new Date("2027-01-10T18:30:00Z")).christmas.from).toBe("2027-12-19T18:30:00Z");
  });

  it("says the same dates are the same, however they were typed", () => {
    const typed = season({ christmas: { from: "2026-12-19T18:30:00.000Z", to: "2026-12-31T18:29:00.000Z" }, ledge: " a-hat ", words: { ...season().words, christmas: { headline: " Lit ", line: "", button: "", closing: "", ribbon: "" } } });
    const t = trimSeason(typed);
    expect(t.christmas).toEqual(DATES.christmas);
    expect(t.ledge).toBe("a-hat");
    expect(t.words.christmas.headline).toBe("Lit");
  });

  it("keeps the midnight piece only while midnight is on", () => {
    expect(trimSeason(season({ midnight: { on: true, product: "a-belt" } })).midnight.product).toBe("a-belt");
    expect(trimSeason(season({ midnight: { on: false, product: "a-belt" } })).midnight.product).toBe("");
  });

  it.each<[string, Partial<Season>, Record<string, string>]>([
    ["nothing set and off", {}, {}],
    ["by dates with the usual dates", { look: "dates", ...DATES }, {}],
    ["by dates with no dates", { look: "dates" }, { "season.look": "Set the dates of Christmas or New Year first, or pick a look by hand." }],
    ["a start with no end", { christmas: { from: DATES.christmas.from, to: "" } }, { "season.christmas.to": "Set the end too, or clear the start." }],
    ["an end with no start", { new_year: { from: "", to: DATES.new_year.to } }, { "season.new_year.from": "Set the start too, or clear the end." }],
    ["an end before the start", { christmas: { from: DATES.christmas.to, to: DATES.christmas.from } }, { "season.christmas.to": "The end must be after the start." }],
    ["both looks at once", { christmas: DATES.christmas, new_year: { from: DATES.christmas.to, to: DATES.new_year.to } }, { "season.new_year.from": "Christmas and New Year run at the same time. Start one after the other ends." }],
  ])("checks %s as the server does", (_, over, want) => {
    expect(validateSeason(season(over))).toEqual(want);
  });

  it("checks the words of both looks by the letters a shopper reads", () => {
    const words = season().words;
    expect(validateSeason(season({ words: { ...words, christmas: { headline: `*${"a".repeat(60)}*`, line: "", button: "", closing: "", ribbon: "" } } }))).toEqual({});
    const e = validateSeason(season({ words: { christmas: { headline: "a".repeat(61), line: "a".repeat(161), button: "", closing: "a".repeat(81), ribbon: "a".repeat(61) }, new_year: { headline: "", line: "", button: "a".repeat(31), closing: "", ribbon: "" } } }));
    expect(Object.keys(e).sort()).toEqual(["season.words.christmas.closing", "season.words.christmas.headline", "season.words.christmas.line", "season.words.christmas.ribbon", "season.words.new_year.button"]);
    expect(e["season.words.new_year.button"]).toBe("Keep the button text to 30 characters or fewer.");
    expect(validateSeason(season({ words_women: { ...words, new_year: { ...words.new_year, ribbon: "a".repeat(61) } } }))).toEqual({ "season.words_women.new_year.ribbon": "Keep the ribbon words to 60 characters or fewer." });
  });

  it("knows which look the dates show at a moment, the last minute included", () => {
    const s = season({ look: "dates", ...DATES });
    const at = (iso: string) => dateLook(s, new Date(iso));
    expect(at("2026-12-19T18:29:59Z")).toBe("off");
    expect(at("2026-12-19T18:30:00Z")).toBe("christmas");
    expect(at("2026-12-31T18:29:59Z")).toBe("christmas");
    expect(at("2026-12-31T18:30:00Z")).toBe("new_year");
    expect(at("2027-01-10T18:30:00Z")).toBe("off");
  });

  it("says in one line what shoppers see", () => {
    const line = (s: Season, iso: string) => seasonLine(s, new Date(iso));
    const by = season({ look: "dates", ...DATES });
    expect(line(season(), "2026-12-26T00:00:00Z")).toBe("Off, the everyday store");
    expect(line(season({ look: "christmas" }), "2026-12-26T00:00:00Z")).toBe("Christmas, until someone turns it off");
    expect(line(by, "2026-12-01T00:00:00Z")).toBe("By dates, Christmas starts 20 Dec 2026, 12:00 AM");
    expect(line(by, "2026-12-26T00:00:00Z")).toBe("By dates, Christmas until 31 Dec 2026, 11:59 PM");
    expect(line(by, "2027-01-02T00:00:00Z")).toBe("By dates, New Year until 10 Jan 2027, 11:59 PM");
    expect(line(by, "2027-02-01T00:00:00Z")).toBe("By dates, but every date has passed");
    expect(line(season({ look: "dates" }), "2027-02-01T00:00:00Z")).toBe("By dates, with no dates yet");
  });
});
