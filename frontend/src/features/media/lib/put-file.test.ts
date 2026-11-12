import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { putFile, UPLOAD_STALL_MS, UPLOAD_TIMEOUT_MS } from "./put-file";

class FakeXhr {
  static last: FakeXhr;
  timeout = 0;
  status = 0;
  upload: { onprogress: ((e: { lengthComputable: boolean; loaded: number; total: number }) => void) | null } = { onprogress: null };
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  ontimeout: (() => void) | null = null;
  onabort: (() => void) | null = null;
  onloadend: (() => void) | null = null;
  aborted = false;
  constructor() {
    FakeXhr.last = this;
  }
  open() {}
  setRequestHeader() {}
  send() {}
  abort() {
    this.aborted = true;
    this.onabort?.();
    this.onloadend?.();
  }
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("XMLHttpRequest", FakeXhr);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const run = (signal = new AbortController().signal, onProgress = vi.fn()) => putFile({ url: "https://x", headers: {}, file: new Blob(["a"]), onProgress, signal });

describe("putFile", () => {
  it("sets a 120 second timeout on the request", () => {
    void run().catch(() => {});
    expect(FakeXhr.last.timeout).toBe(UPLOAD_TIMEOUT_MS);
    expect(UPLOAD_TIMEOUT_MS).toBe(120_000);
  });

  it("aborts with a plain message after 60 seconds without progress", async () => {
    const p = run();
    const caught = p.catch((e: Error) => e);
    vi.advanceTimersByTime(UPLOAD_STALL_MS - 1);
    expect(FakeXhr.last.aborted).toBe(false);
    vi.advanceTimersByTime(1);
    const e = await caught;
    expect(FakeXhr.last.aborted).toBe(true);
    expect(e).toBeInstanceOf(Error);
    expect((e as Error).name).not.toBe("AbortError");
    expect((e as Error).message).toBe("The upload stopped moving. Check the connection and try again.");
  });

  it("keeps going while progress arrives", () => {
    const p = run().catch(() => {});
    for (let i = 0; i < 5; i++) {
      vi.advanceTimersByTime(UPLOAD_STALL_MS - 1000);
      FakeXhr.last.upload.onprogress?.({ lengthComputable: true, loaded: i, total: 10 });
    }
    expect(FakeXhr.last.aborted).toBe(false);
    FakeXhr.last.abort();
    return p;
  });

  it("treats a cancel by the person as an abort, not a stall", async () => {
    const ctl = new AbortController();
    const caught = run(ctl.signal).catch((e: Error) => e);
    ctl.abort();
    const e = await caught;
    expect((e as Error).name).toBe("AbortError");
  });

  it("explains a timeout", async () => {
    const caught = run().catch((e: Error) => e);
    FakeXhr.last.ontimeout?.();
    expect(((await caught) as Error).message).toMatch(/took too long/);
  });
});
