import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { FieldGroup } from "./field-group";

describe("FieldGroup", () => {
  it("has one shrinkable column so a long line cannot push a phone page sideways", () => {
    const { container } = render(<FieldGroup disabled={false}>x</FieldGroup>);
    const fieldset = container.querySelector("fieldset");
    expect(fieldset?.className).toContain("grid-cols-1");
    expect(fieldset?.className).toContain("min-w-0");
  });
});
