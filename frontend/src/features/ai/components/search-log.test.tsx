import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { groqLine, readerText, readText, rulesLine, storeSearchHref } from "../lib/search-log";
import { SearchLog } from "./search-log";

let search = new URLSearchParams();
vi.mock("next/navigation", () => ({ usePathname: () => "/ai-bots/shop_search", useSearchParams: () => search }));
afterEach(() => {
  vi.unstubAllGlobals();
  search = new URLSearchParams();
  window.history.replaceState(null, "", "/");
});

const totals = { searches: 10, by_ai: 7, groq_calls: 5, nothing_found: 2, let_go: 1, closed: 1, no_key: 0, resting: 0, minute_full: 1, failed: 2, empty: 0, avg_ms: 900 };
const reading = (over: Record<string, unknown> = {}) => ({
  id: 1, at: "2026-12-11T09:30:00Z", words: "black boots for a wedding", by: "ai", groq_called: true, fell_back: "", model: "m", ms: 1240, results: 3,
  understood: { by: "ai", words: [], collections: [{ slug: "boots", name: "Boots" }], colours: ["Black"], sizes: ["9"], min_price_paise: null, max_price_paise: 500000, offers: false, ready: false, occasion: "wedding", sort: "", dropped: null },
  closed: [], ...over,
});

function show(body: unknown) {
  const api = stubApi([(url) => (url.includes("/v1/analytics/searches") ? [200, body] : undefined)]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <SearchLog />
    </QueryClientProvider>,
  );
  return api;
}

describe("Shop search log", () => {
  it("says what was read and who read it in plain words", () => {
    const r = reading();
    expect(readText(r.understood)).toBe("Boots, Black, size 9, under ₹5,000, for wedding");
    expect(readerText(r)).toBe("AI in 1.2 seconds");
    expect(readerText(reading({ groq_called: false }))).toBe("AI, remembered from earlier");
    // 7 read by AI, 5 Groq calls of which 2 failed: 3 answered, so 4 were remembered.
    expect(groqLine(totals)).toBe("Groq answered in 0.9 seconds on average. 4 searches were read from memory, so Groq was not asked again.");
    expect(groqLine({ ...totals, by_ai: 0, groq_calls: 0, failed: 0 })).toBe("");
    expect(readerText(reading({ by: "words", fell_back: "minute_full", groq_called: false }))).toBe("Store's rules, the minute's share was used");
    expect(rulesLine(totals)).toBe("The store's own rules read 3 searches: 1 because the minute's share was used, 2 because Groq failed or was slow.");
    expect(rulesLine({ ...totals, by_ai: 10, minute_full: 0, failed: 0 })).toBe("");
    // A short search was never AI's to read (G1).
    expect(readerText(reading({ by: "words", fell_back: "", groq_called: false }))).toBe("Read by the store itself");
    expect(storeSearchHref("https://norave.test/", "kaala hat & belt")).toBe("https://norave.test/search?q=kaala+hat+%26+belt");
  });

  it("shows the counts, the searches that went wrong and each search, and a bar opens its own list", async () => {
    const api = show({
      totals,
      items: [reading(), reading({ id: 2, words: "", by: "words", fell_back: "failed", groq_called: true, results: 0, closed: ["price"], understood: { dropped: ["sizes"] } })],
    });
    expect(await screen.findByText("“black boots for a wedding”")).toHaveAttribute("href", expect.stringContaining("/search?q=black+boots+for+a+wedding"));
    expect(screen.getByText("Words not kept, they held a phone number or an email")).toBeInTheDocument();
    // A row whose words held a phone number says nothing of what was read either.
    expect(screen.getByText("Store's rules, Groq failed or was slow. Nothing found.")).toBeInTheDocument();
    expect(screen.getByText(/Read as Boots, Black, size 9, under ₹5,000, for wedding\. AI in 1\.2 seconds\. 3 pieces\./)).toBeInTheDocument();
    expect(screen.getByText("Let go of size to find pieces. The shopper closed price.")).toBeInTheDocument();
    expect(screen.getByText(/The store's own rules read 3 searches/)).toBeInTheDocument();
    expect(api.calls[0].url).toContain("show=all");

    await userEvent.click(screen.getByRole("button", { name: /Nothing found/ }));
    expect(window.location.search).toContain("show=nothing");
  });

  it("names the filter in use and offers every search back", async () => {
    search = new URLSearchParams({ show: "closed" });
    const api = show({ totals, items: [] });
    expect(await screen.findByText("None on these days.")).toBeInTheDocument();
    expect(screen.getByText("Searches after a chip was closed")).toBeInTheDocument();
    expect(api.calls[0].url).toContain("show=closed");
    window.history.replaceState(null, "", "/ai-bots/shop_search?show=closed");
    await userEvent.click(screen.getByRole("button", { name: "Show every search" }));
    expect(window.location.search).not.toContain("show=");
  });
});
