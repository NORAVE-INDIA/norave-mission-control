import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { BotDetail } from "./bot-detail";
import { BotsView } from "./bots-view";

afterEach(() => vi.unstubAllGlobals());

const bot = (over: Record<string, unknown> = {}) => ({
  key: "words_brief", name: "Brief", description: "Cuts the words of any field to one short line.", prompt: "Cut these words to {max} letters.",
  builtin: "Cut these words to one short line. At most {max} letters.", vars: [{ name: "max", meaning: "The most letters the field may have", usual: "300" }],
  enabled: true, edited: true, updated_at: "2026-12-04T00:00:00Z", updated_by: "Simran Dhindsa", can_edit: true, ...over,
});
const fields = [{ key: "site.footer.note", what: "the note in the store's footer", max: 300 }];

function show(ui: React.ReactElement, items: unknown[], extra: Parameters<typeof stubApi>[0] = []) {
  const api = stubApi([
    (url) => (url.endsWith("/v1/ai/models") ? [200, { items: [], choices: [], problem: "", problem_code: "", can_edit: false }] : undefined),
    (url, init) => (url.endsWith("/v1/ai/bots") && (!init.method || init.method === "GET") ? [200, { items, fields }] : undefined),
    ...extra,
  ]);
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
  return api;
}

describe("AI bots", () => {
  it("offers Try again when the bots did not load", async () => {
    stubApi([
      (url) => (url.endsWith("/v1/ai/models") ? [200, { items: [], choices: [], problem: "", problem_code: "", can_edit: false }] : undefined),
      (url) => (url.endsWith("/v1/ai/bots") ? [503, { error: { code: "DOWN", message: "Mission Control could not be reached." } }] : undefined),
    ]);
    render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><BotsView /></QueryClientProvider>);
    expect(await screen.findByText("The bots did not load")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("lists every bot with its state, each opening its own page", async () => {
    show(<BotsView />, [bot(), bot({ key: "shorter", name: "Shorter", enabled: false, edited: false, updated_by: "" })]);
    const brief = await screen.findByRole("link", { name: /Brief/ });
    expect(brief).toHaveAttribute("href", "/ai-bots/words_brief");
    // One mark for phones, one beside the arrow on wider screens.
    expect(within(brief).getAllByText("Own words")).toHaveLength(2);
    expect(within(screen.getByRole("link", { name: /Shorter/ })).getAllByText("Off")).toHaveLength(2);
  });

  it("colours the bot's variables, warns about one it does not know, and saves the words", async () => {
    const user = userEvent.setup();
    const { calls } = show(<BotDetail botKey="words_brief" />, [bot()], [
      (url, init) => (url.includes("/v1/ai/bots/words_brief") && init.method === "PATCH" ? [200, bot({ prompt: JSON.parse(String(init.body)).prompt })] : undefined),
    ]);
    const box = await screen.findByLabelText("Words the bot follows");
    expect(document.querySelector("pre")?.textContent).toContain("{max}");
    await user.click(box);
    await user.type(box, " {{shout}");
    expect(await screen.findByText(/\{shout\} is not a variable of this bot/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    await user.clear(box);
    await user.type(box, "Cut to {{max} letters.");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PATCH")).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PATCH")?.init.body))).toEqual({ prompt: "Cut to {max} letters." });
  });

  it("previews the words as Markdown with the usual values", async () => {
    const user = userEvent.setup();
    show(<BotDetail botKey="words_brief" />, [bot()]);
    await user.click(await screen.findByRole("radio", { name: "Preview" }));
    expect(screen.getByText("300")).toBeInTheDocument();
    expect(screen.getByText(/variables are shown with their usual values, in bold/)).toBeInTheDocument();
  });

  it("tests the unsaved words on a field's words and shows the answer with the rules check", async () => {
    const user = userEvent.setup();
    const { calls } = show(<BotDetail botKey="words_brief" />, [bot()], [
      (url, init) => (url.endsWith("/v1/ai/bots/words_brief/test") && init.method === "POST" ? [200, { text: "Made by hand.", problems: [] }] : undefined),
    ]);
    await user.type(await screen.findByLabelText("Words to try it on"), "Every piece is made by hand.");
    await user.click(screen.getByRole("button", { name: "Run test" }));
    expect(await screen.findByText("Made by hand.")).toBeInTheDocument();
    expect(screen.getByText("Keeps every house rule.")).toBeInTheDocument();
    expect(JSON.parse(String(calls.find((c) => c.init.method === "POST")?.init.body))).toEqual({
      prompt: "Cut these words to {max} letters.", vars: {}, field: "site.footer.note", text: "Every piece is made by hand.",
    });
  });

  it("shows a viewer the words and the preview, without editing or Test", async () => {
    show(<BotDetail botKey="words_brief" />, [bot({ can_edit: false })]);
    expect(await screen.findByText("Owners and admins change and test the AI bots.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Run test" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Variables" })).toBeNull();
  });
});
