import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync, statSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { READER_WASM } from "@/lib/scan/reader";

import { BarcodeScanner } from "./barcode-scanner";

const detect = vi.fn();
vi.mock("@/lib/scan/reader", async (orig) => ({
  ...(await orig<typeof import("@/lib/scan/reader")>()),
  getDetector: () => Promise.resolve({ detect }),
}));

function fakeStream() {
  const track = { stop: vi.fn(), getSettings: () => ({ facingMode: "environment" }) };
  return { track, stream: { getTracks: () => [track], getVideoTracks: () => [track] } as unknown as MediaStream };
}

function camera(getUserMedia: () => Promise<MediaStream>) {
  Object.defineProperty(window, "isSecureContext", { value: true, configurable: true });
  Object.defineProperty(navigator, "mediaDevices", { value: { getUserMedia: vi.fn(getUserMedia), enumerateDevices: () => Promise.resolve([]) }, configurable: true });
}

beforeEach(() => {
  detect.mockReset();
  vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue();
  Object.defineProperty(HTMLMediaElement.prototype, "readyState", { value: 4, configurable: true });
});
afterEach(() => vi.restoreAllMocks());

describe("BarcodeScanner", () => {
  it("says plainly when the camera is not allowed, with Try again", async () => {
    camera(() => Promise.reject(new DOMException("no", "NotAllowedError")));
    render(<BarcodeScanner open onClose={() => {}} onRead={() => {}} />);
    expect(await screen.findByText(/The camera is not allowed for Mission Control/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("hands over a code after two matching frames, and turns the camera fully off on close", async () => {
    const { stream, track } = fakeStream();
    camera(() => Promise.resolve(stream));
    detect.mockResolvedValue([{ rawValue: "4006381333931" }]);
    const onRead = vi.fn();
    const { rerender } = render(<BarcodeScanner open onClose={() => {}} onRead={onRead} />);
    await waitFor(() => expect(onRead).toHaveBeenCalledWith("4006381333931"), { timeout: 2000 });
    expect(onRead).toHaveBeenCalledTimes(1);
    await act(async () => rerender(<BarcodeScanner open={false} onClose={() => {}} onRead={onRead} />));
    expect(track.stop).toHaveBeenCalled();
  });

  it("turns the camera off while there is nothing to read, keeps what is shown under it, and starts again", async () => {
    const { stream, track } = fakeStream();
    camera(() => Promise.resolve(stream));
    const { rerender } = render(<BarcodeScanner open onClose={() => {}} onRead={() => {}}>Every size is read</BarcodeScanner>);
    await waitFor(() => expect(screen.getByLabelText("Camera view")).toBeInTheDocument());
    await act(async () => rerender(<BarcodeScanner open reading={false} onClose={() => {}} onRead={() => {}}>Every size is read</BarcodeScanner>));
    expect(track.stop).toHaveBeenCalled();
    expect(screen.queryByLabelText("Camera view")).not.toBeInTheDocument();
    expect(screen.getByText("Every size is read")).toBeInTheDocument();
    await act(async () => rerender(<BarcodeScanner open onClose={() => {}} onRead={() => {}}>Every size is read</BarcodeScanner>));
    expect(await screen.findByLabelText("Camera view")).toBeInTheDocument();
  });

  it("a camera that answers after the scanner closed is stopped at once, so its light never stays on", async () => {
    const { stream, track } = fakeStream();
    let answer: (s: MediaStream) => void = () => {};
    camera(() => new Promise<MediaStream>((ok) => (answer = ok)));
    const { rerender } = render(<BarcodeScanner open onClose={() => {}} onRead={() => {}} />);
    await act(async () => rerender(<BarcodeScanner open={false} onClose={() => {}} onRead={() => {}} />));
    await act(async () => answer(stream));
    expect(track.stop).toHaveBeenCalled();
  });

  it("forgets a remembered camera that is gone and opens the usual one", async () => {
    localStorage.setItem("norave.scan.camera", "unplugged-webcam");
    const { stream } = fakeStream();
    const asks: unknown[] = [];
    camera(() => Promise.reject(new DOMException("gone", "OverconstrainedError")));
    (navigator.mediaDevices.getUserMedia as unknown as ReturnType<typeof vi.fn>).mockImplementation((c: MediaStreamConstraints) => {
      asks.push(c.video);
      return asks.length === 1 ? Promise.reject(new DOMException("gone", "OverconstrainedError")) : Promise.resolve(stream);
    });
    detect.mockResolvedValue([]);
    render(<BarcodeScanner open onClose={() => {}} onRead={() => {}} />);
    expect(await screen.findByRole("button", { name: "Flip view" })).toBeInTheDocument();
    expect(localStorage.getItem("norave.scan.camera")).toBeNull();
    expect(asks[1]).toMatchObject({ facingMode: { ideal: "environment" } });
  });

  it("a reader that fails frame after frame says so and lets the camera go", async () => {
    const { stream, track } = fakeStream();
    camera(() => Promise.resolve(stream));
    detect.mockRejectedValue(new Error("reader broke"));
    render(<BarcodeScanner open onClose={() => {}} onRead={() => {}} />);
    expect(await screen.findByText(/The scanner could not load just now/, undefined, { timeout: 4000 })).toBeInTheDocument();
    expect(track.stop).toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("a back camera is not flipped, and Flip view flips it", async () => {
    const user = userEvent.setup();
    camera(() => Promise.resolve(fakeStream().stream));
    detect.mockResolvedValue([]);
    render(<BarcodeScanner open onClose={() => {}} onRead={() => {}} />);
    const flip = await screen.findByRole("button", { name: "Flip view" });
    expect(flip).toHaveAttribute("aria-pressed", "false");
    await user.click(flip);
    expect(flip).toHaveAttribute("aria-pressed", "true");
  });
});

describe("the reader file", () => {
  it("is our own copy of the installed reader, so the two never drift apart", () => {
    const ours = resolve(process.cwd(), "public", READER_WASM.slice(1));
    const pkg = JSON.parse(readFileSync(resolve(process.cwd(), "node_modules/zxing-wasm/package.json"), "utf8")) as { version: string };
    expect(READER_WASM).toContain(pkg.version);
    expect(statSync(ours).size).toBe(statSync(resolve(process.cwd(), "node_modules/zxing-wasm/dist/reader/zxing_reader.wasm")).size);
  });
});
