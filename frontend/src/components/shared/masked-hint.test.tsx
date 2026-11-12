import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { MaskedHint, hintTail } from "./masked-hint";

describe("hintTail", () => {
  it("takes the last characters from either shape the server may send", () => {
    expect(hintTail("abcd")).toBe("abcd");
    expect(hintTail("•••• abcd")).toBe("abcd");
    expect(hintTail("**** abcd")).toBe("abcd");
  });
  it("has nothing for an empty hint", () => {
    expect(hintTail(null)).toBeNull();
    expect(hintTail("")).toBeNull();
    expect(hintTail("••••")).toBeNull();
  });
});

describe("MaskedHint", () => {
  it("shows four dots and the last characters, and tells screen readers in words", () => {
    render(<MaskedHint hint="abcd" />);
    expect(screen.getByText("•••• abcd")).toBeInTheDocument();
    expect(screen.getByText("Hidden, ends in abcd")).toBeInTheDocument();
  });
  it("says Hidden when there is no hint, as for notes and logins", () => {
    render(<MaskedHint hint={null} />);
    expect(screen.getByText("Hidden")).toBeInTheDocument();
    expect(screen.queryByText(/•/)).not.toBeInTheDocument();
  });
});
