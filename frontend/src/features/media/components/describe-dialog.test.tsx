import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render as rtlRender, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { summarise, uploadReducer, type UploadItem } from "../lib/upload-state";
import { DescribeDialog } from "./describe-dialog";
import { MediaTile } from "./media-grid";

// The AI menu on each row needs the app's data client.
const render = (ui: React.ReactElement) => rtlRender(<QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>{ui}</QueryClientProvider>);

const item = (key: string, over: Partial<UploadItem> = {}): UploadItem => ({
  key,
  name: `${key}.jpg`,
  size: 2048,
  previewUrl: "",
  status: "ready",
  progress: 1,
  alt: "",
  error: null,
  assetId: `id-${key}`,
  ...over,
});

function Harness({ initial, onSave = () => {} }: { initial: UploadItem[]; onSave?: () => void }) {
  const [items, setItems] = useState(initial);
  const dispatch = (a: Parameters<typeof uploadReducer>[1]) => setItems((s) => uploadReducer(s, a));
  return (
    <DescribeDialog
      items={items}
      summary={summarise(items)}
      onAlt={(key, alt) => dispatch({ type: "alt", key, alt })}
      onRemove={(key) => dispatch({ type: "remove", key })}
      onSave={onSave}
      onClose={() => dispatch({ type: "clear" })}
    />
  );
}

describe("DescribeDialog", () => {
  it("asks for a description and keeps the add button off until every image has one", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn();
    render(<Harness initial={[item("a"), item("b")]} onSave={onSave} />);
    expect(screen.getByText("Say what is in the photo, for someone who cannot see it.")).toBeInTheDocument();
    const add = screen.getByRole("button", { name: "Add 2 images" });
    expect(add).toBeDisabled();
    expect(screen.getByText("Describe 2 images to continue")).toBeInTheDocument();

    await user.type(screen.getByLabelText("Description of a.jpg"), "A brown felt hat");
    expect(add).toBeDisabled();
    await user.type(screen.getByLabelText("Description of b.jpg"), "A leather belt");
    expect(add).toBeEnabled();
    await user.click(add);
    expect(onSave).toHaveBeenCalledOnce();
  });

  it("writes a description from the uploaded photo with one tap, unsaved, with Undo", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url) => (url.endsWith("/v1/ai/alt") ? [200, { text: "A tan leather belt coiled on linen.", problems: [] }] : undefined)]);
    render(<Harness initial={[item("a"), item("b", { status: "uploading", progress: 0.5, assetId: null })]} />);
    expect(screen.queryByRole("button", { name: "Write the description of b.jpg for me with AI" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Write the description of a.jpg for me with AI" }));
    expect(await screen.findByDisplayValue("A tan leather belt coiled on linen.")).toBeInTheDocument();
    expect(screen.getByText("Written from the photo. Read it, then save.")).toBeInTheDocument();
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/ai/alt"))?.init.body))).toEqual({ media_id: "id-a" });
    await user.click(screen.getByRole("button", { name: /^Undo/ }));
    expect(screen.getByLabelText("Description of a.jpg")).toHaveValue("");
  });

  it("waits for uploads to finish and shows percent", () => {
    render(<Harness initial={[item("a", { status: "uploading", progress: 0.42, alt: "A hat" })]} />);
    expect(screen.getByRole("progressbar", { name: "Uploading a.jpg" })).toHaveAttribute("aria-valuenow", "42");
    expect(screen.getByText("42%")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add image" })).toBeDisabled();
  });

  it("shows the plain reason a file failed and lets it be removed", async () => {
    const user = userEvent.setup();
    render(<Harness initial={[item("bad", { status: "failed", error: "Images can be at most 15 MB." }), item("ok", { alt: "A wallet" })]} />);
    expect(screen.getByRole("alert")).toHaveTextContent("Images can be at most 15 MB.");
    await user.click(screen.getByRole("button", { name: "Remove bad.jpg" }));
    expect(screen.queryByText("bad.jpg")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add image" })).toBeEnabled();
  });

  it("cannot be changed while the server is processing", () => {
    render(<Harness initial={[item("a", { status: "processing", alt: "A hat" })]} />);
    expect(screen.getByRole("button", { name: "Adding" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Remove a.jpg" })).toBeDisabled();
    expect(screen.getByText(/Checking and preparing sizes/)).toBeInTheDocument();
  });
});

describe("MediaTile", () => {
  const summary = {
    id: "0197a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b",
    alt_text: "A brown felt cowboy hat",
    original_filename: "hat.jpg",
    width: 1200,
    height: 1500,
    created_at: "2026-11-12T10:15:00Z",
    thumb_url: "https://media.example/hat/320.webp",
    usage_count: 2,
  };

  it("names the button by the description, shows where it is used and opens on click", async () => {
    const onOpen = vi.fn();
    render(
      <ul>
        <MediaTile item={summary} trash={false} onOpen={onOpen} />
      </ul>,
    );
    const button = screen.getByRole("button", { name: /A brown felt cowboy hat/ });
    expect(screen.getByText("Used in 2")).toBeInTheDocument();
    const img = button.querySelector("img");
    expect(img).toHaveAttribute("loading", "lazy");
    expect(img).toHaveAttribute("width", "320");
    expect(img).toHaveAttribute("height", "400");
    await userEvent.setup().click(button);
    expect(onOpen).toHaveBeenCalledWith(summary.id);
  });

  it("says when an image was deleted in the trash", () => {
    render(
      <ul>
        <MediaTile item={{ ...summary, deleted_at: "2026-11-12T10:15:00Z" }} trash onOpen={() => {}} />
      </ul>,
    );
    expect(screen.getByText("Deleted 12 Nov 2026")).toBeInTheDocument();
    expect(screen.queryByText("Used in 2")).not.toBeInTheDocument();
  });
});
