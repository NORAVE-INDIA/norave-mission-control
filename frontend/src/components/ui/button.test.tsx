import { render, screen } from "@testing-library/react";
import { Plus } from "lucide-react";
import { describe, expect, it } from "vitest";

import { Button } from "./button";
import { iconFor, isWorking } from "./button-icon";

const icon = (name: string) => screen.getByRole("button", { name }).querySelector("svg")?.getAttribute("class") ?? "";

describe("button icons", () => {
  it("picks the longest phrase the words start with", () => {
    expect(iconFor("Cancel and refund ₹1,499")).toBe(iconFor("Send the refund again"));
    expect(iconFor("Cancel and refund")).not.toBe(iconFor("Cancel"));
    expect(iconFor("Save 3 leads")).toBe(iconFor("Save"));
    expect(iconFor("Something new")).toBeUndefined();
    // The confirm buttons of the recurring and input credit dialogs.
    for (const words of ["End it", "Mark seen", "Block it", "Yes, cancel it"]) expect(iconFor(words)).toBeDefined();
    expect(isWorking("Signing in")).toBe(true);
    expect(isWorking("Sign in")).toBe(false);
  });

  it("gives a text button its icon, and leaves buttons with their own icon alone", () => {
    render(
      <>
        <Button>Delete</Button>
        <Button>
          <Plus aria-hidden />
          Add
        </Button>
        <Button size="icon" aria-label="Close">
          x
        </Button>
      </>,
    );
    expect(icon("Delete")).toContain("lucide-trash");
    expect(screen.getByRole("button", { name: "Add" }).querySelectorAll("svg")).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Close" }).querySelector("svg")).toBeNull();
  });

  it("keeps the icon it had while it works", () => {
    const { rerender } = render(<Button>Make copy</Button>);
    expect(icon("Make copy")).toContain("lucide-copy");
    rerender(<Button>Making</Button>);
    expect(icon("Making")).toContain("lucide-copy");
  });
});
