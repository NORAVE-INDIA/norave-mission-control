import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { QrMaker } from "./qr-maker";

beforeEach(() => {
  vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: vi.fn(() => "blob:qr"), revokeObjectURL: vi.fn() }));
});
afterEach(() => vi.unstubAllGlobals());

describe("the QR code maker", () => {
  it("makes a code for a store address and shows it to save", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url) => (url.includes("/v1/tools/qr") ? [200, "<svg/>"] : undefined)]);
    render(<QrMaker />);
    await user.type(screen.getByLabelText("Store address"), "/collections/hats");
    await user.click(screen.getByRole("button", { name: "Make code" }));
    expect(await screen.findByRole("img", { name: /^QR code for .+\/collections\/hats$/ })).toHaveAttribute("src", "blob:qr");
    expect(calls[0].url).toContain("/v1/tools/qr?address=%2Fcollections%2Fhats&format=svg");
    expect(screen.getByRole("button", { name: "PNG" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "SVG" })).toBeEnabled();
  });

  it("shows the server's refusal on the address", async () => {
    const user = userEvent.setup();
    stubApi([() => error(400, "VALIDATION", "Please check the address.", { address: "Only addresses on the store make a code." })]);
    render(<QrMaker />);
    await user.type(screen.getByLabelText("Store address"), "https://elsewhere.example");
    await user.click(screen.getByRole("button", { name: "Make code" }));
    expect(await screen.findByText("Only addresses on the store make a code.")).toBeInTheDocument();
    expect(screen.getByLabelText("Store address")).toHaveAttribute("aria-invalid", "true");
    expect(screen.queryByRole("button", { name: "PNG" })).not.toBeInTheDocument();
  });
});
