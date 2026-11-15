import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api/client";

import { switchMessage } from "./login-code-switch";

describe("switchMessage", () => {
  it("says to confirm first when the confirm dialog was closed", () => {
    const e = new ApiError(403, "STEP_UP_REQUIRED", "Please enter a fresh code from your authenticator app.");
    expect(switchMessage(e)).toBe("Confirm it is you first to change your login code.");
  });

  it("keeps the usual words for a wrong password", () => {
    const e = new ApiError(401, "INVALID_CODE", "That password is not right.");
    expect(switchMessage(e)).toBe("That password is not right.");
  });
});
