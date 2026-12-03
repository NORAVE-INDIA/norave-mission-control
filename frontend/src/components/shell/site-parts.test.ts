import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { NAV } from "./nav";

// Every card on Site content can be found from the search bar: a card added there without a part in nav.ts fails here,
// so search never falls behind the page.
describe("Site content cards in search", () => {
  it("lists every card of the page", () => {
    const src = readFileSync(join(__dirname, "../../features/site/components/site-editor.tsx"), "utf8");
    const onPage = [...src.matchAll(/<section\s+id="([a-z-]+)"\s+aria-labelledby="\1-title"/g)].map((m) => m[1]);
    const site = NAV.flatMap((g) => g.items).find((i) => i.href === "/site");
    const listed = (site?.parts ?? []).map((p) => p.id);
    expect(onPage.length).toBeGreaterThan(10);
    expect(onPage.filter((id) => !listed.includes(id))).toEqual([]);
  });
});
