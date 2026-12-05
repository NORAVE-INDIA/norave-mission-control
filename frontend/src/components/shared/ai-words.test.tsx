import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { LabelRow } from "./restore-default";

afterEach(() => vi.unstubAllGlobals());

function Box({ start }: { start: string }) {
  const [v, setV] = useState(start);
  return (
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <LabelRow htmlFor="f" label="Footer note" ai={{ field: "site.footer.note", value: v, onChange: setV }} />
      <textarea id="f" value={v} onChange={(e) => setV(e.target.value)} />
    </QueryClientProvider>
  );
}

describe("AI help on a field", () => {
  it("waits for words, then reworks them unsaved, with Undo", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/ai/text") && init.method === "POST" ? [200, { text: "Made by hand." }] : undefined)]);
    render(<Box start="" />);
    expect(screen.getByRole("button", { name: "AI help with Footer note" })).toBeDisabled();
    await user.type(screen.getByLabelText("Footer note"), "Every piece is made by hand in our workshop.");
    await user.click(screen.getByRole("button", { name: "AI help with Footer note" }));
    await user.click(await screen.findByRole("menuitem", { name: "Brief, one line" }));
    await waitFor(() => expect(screen.getByLabelText("Footer note")).toHaveValue("Made by hand."));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "POST")?.init.body))).toEqual({ field: "site.footer.note", action: "brief", text: "Every piece is made by hand in our workshop." });
    expect(screen.getByText("A suggestion. Save keeps it.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Undo the AI words in Footer note" }));
    expect(screen.getByLabelText("Footer note")).toHaveValue("Every piece is made by hand in our workshop.");
  });

  it("names a rule the answer still breaks, and says when the key is missing", async () => {
    const user = userEvent.setup();
    let ready = true;
    stubApi([
      (url, init) =>
        url.endsWith("/v1/ai/text") && init.method === "POST"
          ? ready
            ? [200, { text: "Made in Punjab.", problems: ["It names a place."] }]
            : error(409, "AI_NOT_READY", "The AI button needs the Groq key in Integrations.")
          : undefined,
    ]);
    render(<Box start="Made by hand." />);
    await user.click(screen.getByRole("button", { name: "AI help with Footer note" }));
    await user.click(await screen.findByRole("menuitem", { name: "Rephrase" }));
    expect(await screen.findByText("Check before saving: It names a place.")).toBeInTheDocument();
    ready = false;
    await user.click(screen.getByRole("button", { name: "AI help with Footer note" }));
    await user.click(await screen.findByRole("menuitem", { name: "Shorter" }));
    expect(await screen.findByText("The AI button needs the Groq key in Integrations.")).toBeInTheDocument();
  });
  it("sets the answer aside when the words changed while AI was writing", async () => {
    const user = userEvent.setup();
    let answer: (r: [number, unknown]) => void = () => {};
    stubApi([(url, init) => (url.endsWith("/v1/ai/text") && init.method === "POST" ? new Promise((done) => (answer = done)) : undefined)]);
    render(<Box start="Made by hand." />);
    await user.click(screen.getByRole("button", { name: "AI help with Footer note" }));
    await user.click(await screen.findByRole("menuitem", { name: "Shorter" }));
    await user.type(screen.getByLabelText("Footer note"), " In small batches.");
    answer([200, { text: "Handmade." }]);
    expect(await screen.findByText("The words changed while AI was writing, so its answer was set aside.")).toBeInTheDocument();
    expect(screen.getByLabelText("Footer note")).toHaveValue("Made by hand. In small batches.");
  });
});
