import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { MarkdownEditor } from "./markdown-editor";

function Harness({ kind, start = "" }: { kind: "line" | "text"; start?: string }) {
  const [value, setValue] = useState(start);
  return (
    <>
      <label htmlFor="f">Body</label>
      <MarkdownEditor kind={kind} name="body" field={{ id: "f" }} value={value} onChange={setValue} />
    </>
  );
}

function select(el: HTMLInputElement | HTMLTextAreaElement, a: number, b: number) {
  el.focus();
  el.setSelectionRange(a, b);
}

describe("MarkdownEditor", () => {
  it("makes the selected words bold and italic from the toolbar", async () => {
    const user = userEvent.setup();
    render(<Harness kind="text" start="Made with care" />);
    const box = screen.getByLabelText("Body") as HTMLTextAreaElement;
    select(box, 10, 14);
    await user.click(screen.getByRole("button", { name: "Bold" }));
    expect(box).toHaveValue("Made with **care**");
    select(box, 0, 4);
    await user.click(screen.getByRole("button", { name: "Italic" }));
    expect(box).toHaveValue("*Made* with **care**");
  });

  it("adds a link and a list, and shows them in the preview as shoppers will see them", async () => {
    const user = userEvent.setup();
    render(<Harness kind="text" start={"See the belt\nCowboy hats"} />);
    const box = screen.getByLabelText("Body") as HTMLTextAreaElement;
    select(box, 4, 12);
    await user.click(screen.getByRole("button", { name: "Link" }));
    expect(box).toHaveValue("See [the belt](https://)\nCowboy hats");
    fireEvent.change(box, { target: { value: "See [the belt](/products/belt)\n\nCowboy hats" } });
    select(box, box.value.length - 3, box.value.length - 3);
    await user.click(screen.getByRole("button", { name: "Bulleted list" }));
    expect(box).toHaveValue("See [the belt](/products/belt)\n\n- Cowboy hats");
    const preview = screen.getByRole("region", { name: "Preview of the body" });
    expect(preview).toHaveTextContent("See the belt");
    expect(screen.getByText("the belt")).toHaveAttribute("title", "/products/belt");
    expect(screen.getByRole("listitem")).toHaveTextContent("Cowboy hats");
  });

  it("takes keyboard shortcuts in the box", () => {
    render(<Harness kind="text" start="care" />);
    const box = screen.getByLabelText("Body") as HTMLTextAreaElement;
    select(box, 0, 4);
    fireEvent.keyDown(box, { key: "b", metaKey: true });
    expect(box).toHaveValue("**care**");
  });

  it("gives a line bold and italic only, with no preview", () => {
    render(<Harness kind="line" start="New season" />);
    expect(screen.getByRole("button", { name: "Bold" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Link" })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: /Preview/ })).not.toBeInTheDocument();
  });

  it("shows pasted HTML as plain words in the preview", () => {
    render(<Harness kind="text" start="Hi <script>alert(1)</script>" />);
    const preview = screen.getByRole("region", { name: "Preview of the body" });
    expect(preview.querySelector("script")).toBeNull();
    expect(preview).toHaveTextContent("Hi <script>alert(1)</script>");
  });

  it("switches between writing and the preview where there is no room for both", async () => {
    const user = userEvent.setup();
    render(<Harness kind="text" start="Words" />);
    await user.click(screen.getByRole("radio", { name: "Preview" }));
    expect(screen.getByRole("radio", { name: "Preview" })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByLabelText("Body").parentElement).toHaveClass("hidden");
  });
});

describe("MarkdownEditor details chips support", () => {
  it("types text at the cursor through insertRef, replacing a selection", () => {
    const insert: { current: ((t: string) => void) | null } = { current: null };
    function Box() {
      const [value, setValue] = useState("Hello Ravi");
      return (
        <>
          <label htmlFor="f">Body</label>
          <MarkdownEditor kind="text" name="body" field={{ id: "f" }} value={value} onChange={setValue} insertRef={insert} preview={false} />
        </>
      );
    }
    const { unmount } = render(<Box />);
    const box = screen.getByLabelText("Body") as HTMLTextAreaElement;
    select(box, 6, 10);
    act(() => insert.current?.("{name}"));
    expect(box).toHaveValue("Hello {name}");
    unmount();
    expect(insert.current).toBeNull();
  });

  it("can leave out its own preview and tells the screen when it gets focus", () => {
    let focused = 0;
    render(<MarkdownEditor kind="text" name="body" field={{ id: "f" }} value="x" onChange={() => {}} preview={false} onFocus={() => (focused += 1)} />);
    expect(screen.queryByText("As shoppers will see it")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Preview" })).not.toBeInTheDocument();
    fireEvent.focus(screen.getByRole("textbox"));
    expect(focused).toBe(1);
  });
});
