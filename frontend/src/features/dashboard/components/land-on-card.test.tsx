import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { LandOnCard } from "./land-on-card";

// The test setup's stand-in can be swapped but not redefined, so it is swapped and put back.
const original = globalThis.ResizeObserver;
afterEach(() => {
  globalThis.ResizeObserver = original;
  window.history.replaceState(null, "", "/");
  document.body.innerHTML = "";
});

it("keeps the card from the address in view as the page fills, and lets go once the person scrolls", () => {
  let grew = () => {};
  globalThis.ResizeObserver = class {
    constructor(cb: () => void) {
      grew = cb;
    }
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
  const card = document.createElement("section");
  card.id = "stock-and-batches";
  card.scrollIntoView = vi.fn();
  document.body.append(card);
  window.history.replaceState(null, "", "/#stock-and-batches");

  render(
    <QueryClientProvider client={new QueryClient()}>
      <LandOnCard />
    </QueryClientProvider>,
  );
  grew();
  expect(card.scrollIntoView).toHaveBeenCalledTimes(1);
  window.dispatchEvent(new Event("wheel"));
  grew();
  expect(card.scrollIntoView).toHaveBeenCalledTimes(1);
});
