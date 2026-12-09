import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { VoiceButton } from "./voice-button";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

/** A stand in recorder: stop hands over one piece of sound, as a browser does. */
class FakeRecorder {
  static isTypeSupported = (k: string) => k === "audio/webm";
  state: "inactive" | "recording" = "inactive";
  mimeType = "audio/webm";
  ondataavailable: ((e: { data: Blob }) => void) | null = null;
  onstop: (() => void) | null = null;
  constructor(public stream: MediaStream) {}
  start() {
    this.state = "recording";
  }
  stop() {
    this.state = "inactive";
    this.ondataavailable?.({ data: new Blob([new Uint8Array(4096)], { type: "audio/webm" }) });
    this.onstop?.();
  }
}

function show(onText = vi.fn(), onProblem = vi.fn()) {
  const api = stubApi([(url) => (url.includes("/v1/ai/transcribe") ? [200, { text: "Riya's birthday" }] : undefined)]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <VoiceButton onText={onText} onProblem={onProblem} />
    </QueryClientProvider>,
  );
  return api;
}

describe("speaking instead of typing", () => {
  it("is not shown where the browser cannot record", () => {
    vi.stubGlobal("MediaRecorder", undefined);
    show();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("records, sends the recording and hands back the words", async () => {
    const stop = vi.fn();
    vi.stubGlobal("MediaRecorder", FakeRecorder);
    vi.stubGlobal("navigator", { ...navigator, mediaDevices: { getUserMedia: async () => ({ getTracks: () => [{ stop }] }) } });
    const now = vi.spyOn(Date, "now").mockReturnValue(1_000);
    const user = userEvent.setup();
    const onText = vi.fn();
    const { calls } = show(onText);
    await user.click(screen.getByRole("button", { name: "Speak instead of typing" }));
    expect(screen.getByRole("button", { name: "Stop and add the words" })).toHaveAttribute("aria-pressed", "true");
    now.mockReturnValue(3_000);
    await user.click(screen.getByRole("button", { name: "Stop and add the words" }));
    await waitFor(() => expect(onText).toHaveBeenCalledWith("Riya's birthday"));
    expect(stop).toHaveBeenCalled();
    const body = calls.find((c) => c.url.includes("/v1/ai/transcribe"))?.init.body;
    expect(body).toBeInstanceOf(FormData);
    expect((body as FormData).get("audio")).toBeInstanceOf(Blob);
  });

  it("says plainly when the microphone is refused", async () => {
    vi.stubGlobal("MediaRecorder", FakeRecorder);
    vi.stubGlobal("navigator", { ...navigator, mediaDevices: { getUserMedia: () => Promise.reject(new Error("denied")) } });
    const user = userEvent.setup();
    const onProblem = vi.fn();
    show(vi.fn(), onProblem);
    await user.click(screen.getByRole("button", { name: "Speak instead of typing" }));
    expect(onProblem).toHaveBeenLastCalledWith("The microphone is off for Mission Control. Allow it in the browser, then try again.");
  });
});
