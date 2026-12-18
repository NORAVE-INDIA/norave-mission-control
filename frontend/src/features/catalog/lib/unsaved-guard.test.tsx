import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useUnsavedGuard } from "./unsaved-guard";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));

function Page({ dirty, samePage = false }: { dirty: boolean; samePage?: boolean }) {
  const { leaving, stay, leave } = useUnsavedGuard(dirty, samePage);
  return (
    <>
      <a href="/media">Media</a>
      <a href={`${window.location.pathname}?part=menu`}>Menu part</a>
      <a href={`${window.location.pathname}#section-seo`}>SEO</a>
      <p data-testid="leaving">{leaving ?? "no"}</p>
      <button onClick={stay}>Stay</button>
      <button onClick={leave}>Leave</button>
    </>
  );
}

describe("useUnsavedGuard", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    push.mockClear();
  });

  it("lets links through when nothing is unsaved", async () => {
    const user = userEvent.setup();
    render(<Page dirty={false} />);
    await user.click(screen.getByRole("link", { name: "Media" }));
    expect(screen.getByTestId("leaving")).toHaveTextContent("no");
  });

  it("catches a link to another page and goes on after Leave", async () => {
    const user = userEvent.setup();
    render(<Page dirty />);
    await user.click(screen.getByRole("link", { name: "Media" }));
    expect(screen.getByTestId("leaving")).toHaveTextContent("/media");
    await user.click(screen.getByRole("button", { name: "Stay" }));
    expect(screen.getByTestId("leaving")).toHaveTextContent("no");
    expect(push).not.toHaveBeenCalled();
    await user.click(screen.getByRole("link", { name: "Media" }));
    await user.click(screen.getByRole("button", { name: "Leave" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/media"));
  });

  it("does not stop a jump to a section of the same page", async () => {
    const user = userEvent.setup();
    render(<Page dirty />);
    await user.click(screen.getByRole("link", { name: "SEO" }));
    expect(screen.getByTestId("leaving")).toHaveTextContent("no");
  });

  it("lets a page move between its own views when it says so, and catches it otherwise", async () => {
    const user = userEvent.setup();
    const { unmount } = render(<Page dirty samePage />);
    await user.click(screen.getByRole("link", { name: "Menu part" }));
    expect(screen.getByTestId("leaving")).toHaveTextContent("no");
    unmount();
    render(<Page dirty />);
    await user.click(screen.getByRole("link", { name: "Menu part" }));
    expect(screen.getByTestId("leaving")).toHaveTextContent("?part=menu");
  });

  it("keeps the extra entry when the page moved inside itself meanwhile", () => {
    const back = vi.spyOn(window.history, "back").mockImplementation(() => {});
    const { rerender } = render(<Page dirty samePage />);
    window.history.replaceState(null, "", "?part=look");
    rerender(<Page dirty={false} samePage />);
    expect(back).not.toHaveBeenCalled();
    window.history.replaceState(null, "", window.location.pathname);
  });

  it("asks the browser before a reload or closing the tab", () => {
    render(<Page dirty />);
    const e = new Event("beforeunload", { cancelable: true });
    act(() => {
      window.dispatchEvent(e);
    });
    expect(e.defaultPrevented).toBe(true);
  });

  it("asks when Back is pressed", () => {
    render(<Page dirty />);
    act(() => {
      window.dispatchEvent(new PopStateEvent("popstate"));
    });
    expect(screen.getByTestId("leaving")).toHaveTextContent("back");
  });

  it("takes the extra history entry off when the form becomes clean", () => {
    const back = vi.spyOn(window.history, "back").mockImplementation(() => {});
    const { rerender } = render(<Page dirty />);
    expect(back).not.toHaveBeenCalled();
    rerender(<Page dirty={false} />);
    expect(back).toHaveBeenCalledTimes(1);
  });

  it("takes the extra entry off before following a link after Leave", async () => {
    const user = userEvent.setup();
    const back = vi.spyOn(window.history, "back").mockImplementation(() => {});
    render(<Page dirty />);
    await user.click(screen.getByRole("link", { name: "Media" }));
    await user.click(screen.getByRole("button", { name: "Leave" }));
    expect(back).toHaveBeenCalledTimes(1);
    expect(push).not.toHaveBeenCalled();
    act(() => {
      window.dispatchEvent(new PopStateEvent("popstate"));
    });
    expect(push).toHaveBeenCalledWith("/media");
  });

  it("keeps one guard entry however often Back is pressed", () => {
    const pushState = vi.spyOn(window.history, "pushState");
    render(<Page dirty />);
    for (let i = 0; i < 3; i++) {
      act(() => {
        window.dispatchEvent(new PopStateEvent("popstate"));
      });
    }
    // One at the start, then one put back after each Back that took it away.
    expect(pushState).toHaveBeenCalledTimes(4);
  });
});
