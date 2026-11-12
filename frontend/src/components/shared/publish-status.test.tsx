import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { PublishStatus, publishState } from "./publish-status";

describe("publish state", () => {
  it("reads the status and the flags", () => {
    expect(publishState({ status: "draft" })).toBe("draft");
    expect(publishState({ status: "active" })).toBe("published");
    expect(publishState({ status: "active", hasChanges: true })).toBe("changes");
    expect(publishState({ status: "archived", hasChanges: true })).toBe("archived");
    expect(publishState({ status: "active", deleted: true })).toBe("trash");
    expect(publishState({ status: "mystery" })).toBe("draft");
  });
});

describe("PublishStatus", () => {
  it.each([
    [{ status: "draft" }, "Draft"],
    [{ status: "active" }, "Published"],
    [{ status: "active", hasChanges: true }, "Published with changes"],
    [{ status: "archived" }, "Archived"],
    [{ status: "draft", deleted: true }, "In trash"],
  ])("says %j in words", (input, label) => {
    render(<PublishStatus {...input} />);
    expect(screen.getByText(label)).toBeInTheDocument();
  });
});
