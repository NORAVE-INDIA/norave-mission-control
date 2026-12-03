import { fireEvent, render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { DotTrail, trailPath } from "./dot-trail";

/** A dot at a place on screen (jsdom lays nothing out, so each dot says where it is). */
function dot(at: "tab" | "row" | "part", x: number, y: number, host: HTMLElement) {
  const el = document.createElement("span");
  el.dataset.dot = at;
  el.getBoundingClientRect = () => ({ left: x, top: y, width: 6, height: 6, right: x + 6, bottom: y + 6, x, y, toJSON: () => ({}) });
  host.appendChild(el);
  return el;
}

function tab() {
  const a = document.createElement("a");
  a.href = "#orders";
  a.addEventListener("click", (e) => e.preventDefault());
  document.body.appendChild(a);
  dot("tab", 40, 100, a);
  return a;
}

afterEach(() => {
  document.body.innerHTML = "";
});

describe("DotTrail", () => {
  it("bends along the longer direction", () => {
    expect(trailPath({ x: 0, y: 0 }, { x: 100, y: 20 })).toBe("M 0 0 C 50 0, 50 20, 100 20");
    expect(trailPath({ x: 0, y: 0 }, { x: 20, y: 100 })).toBe("M 0 0 C 0 50, 20 50, 20 100");
  });

  it("draws from a tapped tab to the next page's row, not to a row already on screen", async () => {
    const { container } = render(<DotTrail />);
    dot("row", 900, 300, document.body); // the page being left
    fireEvent.click(tab(), { detail: 1 });
    expect(container.querySelector("svg")).toBeNull();
    dot("row", 400, 300, document.body); // the new page's first row
    await waitFor(() => expect(container.querySelector("svg path")).toHaveAttribute("d", "M 43 103 C 223 103, 223 303, 403 303"));
  });

  it("stays still for a keyboard tap", async () => {
    const { container } = render(<DotTrail />);
    fireEvent.click(tab(), { detail: 0 });
    dot("row", 400, 300, document.body);
    await new Promise((r) => setTimeout(r, 200));
    expect(container.querySelector("svg")).toBeNull();
  });

  it("leads from a row's dot only when the row or its own link is tapped, never another button in it", async () => {
    const { container } = render(<DotTrail />);
    const table = document.createElement("table");
    const tr = document.createElement("tr");
    const td = document.createElement("td");
    const link = document.createElement("a");
    link.href = "#o1";
    link.addEventListener("click", (e) => e.preventDefault());
    const button = document.createElement("button");
    td.append(link, button);
    tr.appendChild(td);
    table.appendChild(tr);
    document.body.appendChild(table);
    dot("row", 100, 100, td);
    fireEvent.click(button, { detail: 1 });
    dot("part", 600, 200, document.body);
    await new Promise((r) => setTimeout(r, 200));
    expect(container.querySelector("svg")).toBeNull();
    fireEvent.click(link, { detail: 1 });
    dot("part", 700, 300, document.body);
    await waitFor(() => expect(container.querySelector("svg path")).toHaveAttribute("d", "M 103 103 C 403 103, 403 303, 703 303"));
  });
});
