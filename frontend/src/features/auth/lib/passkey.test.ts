import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api/client";

import { signInMessage, stepUpMessage } from "./messages";
import { createPasskey, fromBase64url, getPasskey, passkeyProblem, passkeyWord, toBase64url } from "./passkey";

const buf = (...b: number[]) => new Uint8Array(b).buffer;
const text = (b: ArrayBuffer) => Array.from(new Uint8Array(b));

describe("base64url", () => {
  it("round trips every padding length and the url safe letters", () => {
    for (const bytes of [[], [251], [251, 255], [251, 255, 191], [0, 1, 2, 3, 254, 255]]) {
      const s = toBase64url(new Uint8Array(bytes));
      expect(s).not.toMatch(/[+/=]/);
      expect(text(fromBase64url(s))).toEqual(bytes);
    }
    expect(toBase64url(buf(251, 255))).toBe("-_8");
  });
});

describe("passkeyWord", () => {
  it.each([
    ["Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Safari/604.1", 5, "Face ID"],
    ["Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605.1.15", 5, "Face ID"],
    ["Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/131.0", 0, "Touch ID"],
    ["Mozilla/5.0 (Linux; Android 15) Chrome/131.0 Mobile", 5, "a passkey"],
    ["Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/131.0", 0, "a passkey"],
  ])("%s with %i touch points is %s", (ua, touch, word) => {
    expect(passkeyWord(ua, touch)).toBe(word);
  });
});

describe("device problems", () => {
  it("says cancelled, already added and wrong address in plain words", () => {
    expect(passkeyProblem(new DOMException("x", "NotAllowedError"))).toMatch(/cancelled/);
    expect(passkeyProblem(new DOMException("x", "InvalidStateError"))).toMatch(/already has a passkey/);
    expect(passkeyProblem(new DOMException("x", "SecurityError"))).toMatch(/usual address/);
    expect(passkeyProblem(new ApiError(401, "PASSKEY_FAILED", "That did not go through."))).toBeNull();
  });
  it("reaches the sign in and confirm messages, while server answers keep their own words", () => {
    const cancelled = new DOMException("x", "NotAllowedError");
    expect(signInMessage(cancelled)).toMatch(/cancelled/);
    expect(stepUpMessage(cancelled, false)).toMatch(/cancelled/);
    expect(stepUpMessage(new ApiError(401, "PASSKEY_FAILED", "That did not go through. Please try again."), false)).toBe("That did not go through. Please try again.");
  });
});

describe("talking to the device", () => {
  const credentials = { create: vi.fn(), get: vi.fn() };
  vi.stubGlobal("navigator", { ...navigator, credentials });
  afterEach(() => vi.clearAllMocks());

  const fake = (response: object) => ({
    id: "AQI",
    rawId: buf(1, 2),
    type: "public-key",
    response: { clientDataJSON: buf(123, 125), ...response },
    getClientExtensionResults: () => ({}),
    authenticatorAttachment: "platform",
  });

  it("turns the server's question into bytes and the new passkey into text", async () => {
    credentials.create.mockResolvedValue(fake({ attestationObject: buf(9), getTransports: () => ["internal", "hybrid"] }));
    const out = await createPasskey({
      publicKey: { challenge: "AAE", rp: { id: "localhost" }, user: { id: "Ag", name: "a" }, excludeCredentials: [{ id: "Aw", type: "public-key" }] },
    });
    const sent = credentials.create.mock.calls[0][0].publicKey;
    expect(text(sent.challenge)).toEqual([0, 1]);
    expect(text(sent.user.id)).toEqual([2]);
    expect(text(sent.excludeCredentials[0].id)).toEqual([3]);
    expect(sent.rp).toEqual({ id: "localhost" });
    expect(out).toEqual({
      id: "AQI",
      rawId: "AQI",
      type: "public-key",
      response: { clientDataJSON: "e30", attestationObject: "CQ", transports: ["internal", "hybrid"] },
      clientExtensionResults: {},
      authenticatorAttachment: "platform",
    });
  });

  it("answers a sign in question with the signature and whose passkey it is", async () => {
    credentials.get.mockResolvedValue(fake({ authenticatorData: buf(5), signature: buf(6), userHandle: buf(7) }));
    const out = await getPasskey({ publicKey: { challenge: "AAE", allowCredentials: [{ id: "Aw", type: "public-key" }] } });
    const sent = credentials.get.mock.calls[0][0].publicKey;
    expect(text(sent.allowCredentials[0].id)).toEqual([3]);
    expect(out.response).toEqual({ clientDataJSON: "e30", authenticatorData: "BQ", signature: "Bg", userHandle: "Bw" });
  });

  it("treats no answer from the device as cancelled", async () => {
    credentials.get.mockResolvedValue(null);
    const err = await getPasskey({ publicKey: { challenge: "AAE" } }).catch((e: unknown) => e);
    expect(passkeyProblem(err)).toMatch(/cancelled/);
  });
});
