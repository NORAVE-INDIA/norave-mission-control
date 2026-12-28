import { describe, expect, it } from "vitest";

import { womenSchema } from "../api/schemas";
import { menuWords, sameWomen, toWomenBody, toWomenForm, validateWomen, womenLine, womenMenuErrors } from "./women-form";

const women = womenSchema.parse({ state: "team", nav: [{ label: "Shop", href: "/women/shop", on: true }], title: "For women", description: "Boots and hats." });

describe("the women's side form", () => {
  it("reads a state or colours it does not know as off and moving, as the store does", () => {
    expect(womenSchema.parse({ state: "open", wall: "fast" })).toEqual({ state: "off", wall: "moving", nav: [], title: "", description: "" });
  });
  it("round trips, and spaces or row keys are no change", () => {
    const v = toWomenForm(women);
    expect(toWomenBody(v)).toEqual(women);
    expect(sameWomen(v, { ...toWomenForm(women), title: " For women " })).toBe(true);
    expect(sameWomen(v, { ...v, wall: "still" })).toBe(false);
    expect(sameWomen(v, { ...v, nav: [{ ...v.nav[0], on: false }] })).toBe(false);
  });
  it("names each problem by the server's field, and gives the menu its own names back", () => {
    const e = validateWomen({ ...toWomenForm(women), title: "t".repeat(61), description: "d".repeat(161), nav: [{ key: "a", label: "", href: "women", on: true }] });
    expect(Object.keys(e).sort()).toEqual(["women.description", "women.nav.0.href", "women.nav.0.label", "women.title"]);
    expect(Object.keys(womenMenuErrors(e)).sort()).toEqual(["nav.0.href", "nav.0.label"]);
    expect(validateWomen(toWomenForm(women))).toEqual({});
  });
  it("says who sees it, and a hidden link is not the default menu", () => {
    expect(womenLine(toWomenForm(women))).toBe("On team devices only");
    expect(menuWords([{ label: "Shop", href: "/women/shop", on: false }])).not.toBe(menuWords(women.nav));
  });
});
