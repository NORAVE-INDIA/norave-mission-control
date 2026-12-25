import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { HeroValue } from "@/features/site/lib/home-form";

let pick: (h: HeroValue | null) => void;
vi.mock("@/features/site/components/hero-field", () => ({
  HeroField: ({ onChange }: { onChange: typeof pick }) => {
    pick = onChange;
    return null;
  },
  useHeroImage: (h: HeroValue | null) => ({ url: h?.url || null, alt: "" }),
}));

import type { SectionValue } from "../lib/pages-form";
import { InStory, SectionImageField } from "./section-image-field";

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

describe("how the store shows the photograph", () => {
  const show = (type: string, { story = false, cover = false, assetId = "a" } = {}) => {
    const { unmount } = render(
      <InStory value={story}>
        <SectionImageField cover={cover} section={{ id: "s", type, assetId, alt: "", x: 20, y: 80, image: assetId && "/a.webp" } as SectionValue} errors={{}} disabled={false} onChange={vi.fn()} />
      </InStory>,
    );
    const list = screen.queryByRole("list", { name: "How the store shows it" });
    const seen = list ? [...list.querySelectorAll("li")].map((l) => l.textContent) : [];
    const at = list?.querySelector("img")?.style.objectPosition;
    unmount();
    return { seen, at };
  };
  it("previews each cut, around the focus point", () => {
    expect(show("photo")).toEqual({ seen: ["On a phone", "On a computer"], at: "20% 80%" });
    expect(show("person").seen).toEqual(["On the store"]);
    expect(show("photo", { story: true, cover: true }).seen).toEqual(["On the Journal"]);
  });
  it("previews nothing without a photograph, or in a story, where it shows whole", () => {
    expect(show("photo", { assetId: "" }).seen).toEqual([]);
    expect(show("photo", { story: true }).seen).toEqual([]);
    expect(show("person", { story: true }).seen).toEqual(["On the store"]);
  });
});
