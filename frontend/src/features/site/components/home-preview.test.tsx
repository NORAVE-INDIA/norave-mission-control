import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { EMPTY, type HomeValues } from "../lib/home-form";
import { HomePreview } from "./home-preview";

const values = (over: Partial<HomeValues> = {}): HomeValues => ({ ...EMPTY, eyebrow: "Autumn", headline: "Boots made to last", body: "Hand finished.", ctaLabel: "Shop boots", ctaHref: "/boots", hero: { assetId: "a1", x: 30, y: 70, url: "https://m.test/a.webp", alt: "A tan boot" }, ...over });

function show(v: HomeValues) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <HomePreview values={v} />
    </QueryClientProvider>,
  );
}

describe("HomePreview", () => {
  it("says it is not the live store and draws the words", () => {
    show(values());
    expect(screen.getByText("Preview, not the live store")).toBeInTheDocument();
    // The headline is drawn word by word, so it is found by the words of its line.
    expect(screen.getAllByText((_, el) => el?.tagName === "P" && el.textContent === "Boots made to last")).toHaveLength(2);
    expect(screen.getAllByText("Shop boots")).toHaveLength(2);
    expect(screen.getAllByText("Autumn")).toHaveLength(2);
  });
  it("shows bold, italic and lists as the store will", () => {
    show(values({ headline: "Boots *made* to last", body: "Hand **finished**.\n\n- Calf leather" }));
    expect(screen.getAllByText("made")[0].tagName).toBe("EM");
    expect(screen.getAllByText("finished")[0].tagName).toBe("STRONG");
    expect(screen.getAllByRole("listitem")[0]).toHaveTextContent("Calf leather");
  });
  it("crops both frames on the focus point", () => {
    show(values());
    expect(screen.getByTestId("preview-desktop")).toHaveStyle({ objectPosition: "30% 70%" });
    expect(screen.getByTestId("preview-phone")).toHaveStyle({ objectPosition: "30% 70%" });
    expect(screen.getByText("Desktop, 16 by 9")).toBeInTheDocument();
    expect(screen.getByText("Phone, 4 by 5")).toBeInTheDocument();
  });
  it("moves the crop when the focus point moves", () => {
    show(values({ hero: { assetId: "a1", x: 0, y: 100, url: "https://m.test/a.webp", alt: "A tan boot" } }));
    expect(screen.getByTestId("preview-desktop")).toHaveStyle({ objectPosition: "0% 100%" });
  });
  it("shows text only with no photograph, and a placeholder headline", () => {
    show(values({ hero: null, headline: "" }));
    expect(screen.queryByTestId("preview-desktop")).not.toBeInTheDocument();
    expect(screen.getAllByText("Your headline")).toHaveLength(2);
  });
});
