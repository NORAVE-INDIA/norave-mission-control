import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { altFor, CampaignThumb } from "./campaign-thumb";

afterEach(() => vi.unstubAllGlobals());

function show(disabled: boolean) {
  const api = stubApi([]);
  const onChange = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <CampaignThumb assetId="" savedUrl={null} title="Winter Barn" disabled={disabled} onChange={onChange} />
    </QueryClientProvider>,
  );
  return { api, onChange };
}

const dropped = (file: File) => ({ dataTransfer: { types: ["Files"], files: [file], dropEffect: "none" } });

describe("the campaign picture", () => {
  it("offers a drop area with browse and the media library, and refuses a file that is not a photo in words", () => {
    const { api, onChange } = show(false);
    expect(screen.getByText("Drop the picture here")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Browse" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "choose from the media library" })).toBeInTheDocument();

    const frame = screen.getByText("Drop the picture here").closest("[class*='aspect-video']")!;
    const pdf = new File(["x"], "list.pdf", { type: "application/pdf" });
    fireEvent.dragEnter(frame, dropped(pdf));
    expect(screen.getByText("Let go to use this picture")).toBeInTheDocument();
    fireEvent.drop(frame, dropped(pdf));

    expect(screen.getByRole("alert")).toHaveTextContent("Only JPEG, PNG and WebP images can be uploaded.");
    expect(screen.queryByText("Let go to use this picture")).not.toBeInTheDocument();
    expect(api.calls).toHaveLength(0);
    expect(onChange).not.toHaveBeenCalled();
  });

  it("shows only the empty frame to someone who may not change it", () => {
    show(true);
    expect(screen.getByText("No picture yet")).toBeInTheDocument();
    expect(screen.queryByText("Drop the picture here")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Browse" })).not.toBeInTheDocument();
  });

  it("saves an upload with words made from the campaign title", () => {
    expect(altFor("  Winter Barn ")).toBe("Picture for the Winter Barn campaign");
    expect(altFor(" ")).toBe("Campaign picture");
  });
});
