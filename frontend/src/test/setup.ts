import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vitest";

afterEach(() => cleanup());

// jsdom has no matchMedia; tests set matches through this flag.
let deviceDark = false;
export function setDeviceDark(v: boolean) {
  deviceDark = v;
}
Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: vi.fn().mockImplementation((query: string) => ({
    matches: query.includes("dark") ? deviceDark : false,
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  })),
});

// jsdom has no ResizeObserver; the charts measure their box with one. A stub that never fires keeps them at rest.
if (!("ResizeObserver" in window)) {
  class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  Object.defineProperty(window, "ResizeObserver", { writable: true, value: ResizeObserverStub });
  Object.defineProperty(globalThis, "ResizeObserver", { writable: true, value: ResizeObserverStub });
}

// jsdom does not scroll; screens that bring a field into view call this. Tests that check the scroll put their own spy on it.
if (!Element.prototype.scrollIntoView) Element.prototype.scrollIntoView = () => {};

// jsdom cannot draw. Dropdown pixels and the theme rocker skip drawing when there is no context.
Object.defineProperty(HTMLCanvasElement.prototype, "getContext", { writable: true, value: () => null });

// next/font only runs inside a Next.js build. In tests every font loader hands back a plain family named after it
// (Playfair_Display gives 'Playfair Display'), so screens that draw font samples still render.
vi.mock("next/font/google", () => {
  const loader = (name: string) => () => ({ style: { fontFamily: `'${name.replace(/_/g, " ")}'` }, className: "", variable: "" });
  const names = ["Cormorant_Garamond", "DM_Sans", "EB_Garamond", "Gelasio", "Inter", "Manrope", "Playfair_Display", "Source_Sans_3"];
  return Object.fromEntries(names.map((n) => [n, loader(n)]));
});
