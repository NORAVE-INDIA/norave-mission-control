import { render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { HeroValue } from "@/features/site/lib/home-form";

let pick: (h: HeroValue | null) => void;
vi.mock("@/features/site/components/hero-field", () => ({
  HeroField: ({ onChange }: { onChange: typeof pick }) => {
    pick = onChange;
    return null;
  },
}));

import type { SectionValue } from "../lib/pages-form";
import { SectionImageField } from "./section-image-field";

const photo = (assetId: string, alt: string): HeroValue => ({ assetId, x: 10, y: 20, url: "/a.webp", alt });

describe("the photograph's description", () => {
  it.each([
    ["comes from the library with a new photograph", "a", "Old words", photo("b", "New words"), "New words"],
    ["never stays from the last photograph", "a", "Old words", photo("b", ""), ""],
    ["keeps words typed before a photograph without any is chosen", "", "Typed", photo("b", ""), "Typed"],
    ["stays when only the focus moves", "a", "Typed", photo("a", "Library"), "Typed"],
    ["goes with a removed photograph", "a", "Old words", null, ""],
  ])("%s", (_, assetId, alt, next, want) => {
    const onChange = vi.fn();
    render(<SectionImageField section={{ id: "s", assetId, alt, x: 50, y: 50, image: "" } as SectionValue} errors={{}} disabled={false} onChange={onChange} />);
    pick(next);
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ alt: want }));
  });
});
