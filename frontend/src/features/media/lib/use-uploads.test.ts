import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api/client";

import { confirmUpload, discardUpload, requestUpload } from "../api/hooks";
import { putFile } from "./put-file";
import { useUploads } from "./use-uploads";

vi.mock("../api/hooks", () => ({
  requestUpload: vi.fn(),
  confirmUpload: vi.fn(),
  discardUpload: vi.fn(),
  useRefreshMedia: () => () => Promise.resolve(),
}));
vi.mock("./put-file", () => ({ putFile: vi.fn() }));

const file = () => new File(["x"], "hat.jpg", { type: "image/jpeg" });
const ticket = (id: string) => ({ id, upload_url: "https://r2.test/put", headers: {}, expires_at: "2026-11-12T10:05:00Z" });

beforeEach(() => {
  vi.resetAllMocks();
  let n = 0;
  vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: () => `blob:${n++}`, revokeObjectURL: () => {} }));
  vi.mocked(requestUpload).mockResolvedValue(ticket("asset-1") as never);
  vi.mocked(putFile).mockResolvedValue(undefined);
  vi.mocked(discardUpload).mockResolvedValue(null as never);
});

async function uploaded() {
  const hook = renderHook(() => useUploads(vi.fn(), vi.fn()));
  act(() => hook.result.current.add([file()]));
  await waitFor(() => expect(hook.result.current.items[0].status).toBe("ready"));
  return hook;
}

describe("discarding uploads", () => {
  it("tells the server when an uploaded file is removed", async () => {
    const { result } = await uploaded();
    act(() => result.current.remove(result.current.items[0].key));
    await waitFor(() => expect(result.current.items).toHaveLength(0));
    expect(discardUpload).toHaveBeenCalledWith("asset-1");
  });

  it("keeps the row, with a quiet error, when the discard fails, and lets it be removed again", async () => {
    vi.mocked(discardUpload).mockRejectedValueOnce(new ApiError(500, "INTERNAL", "boom"));
    const { result } = await uploaded();
    const key = result.current.items[0].key;
    act(() => result.current.remove(key));
    await waitFor(() => expect(result.current.items[0].status).toBe("failed"));
    expect(result.current.items[0].error).toBe("That upload could not be discarded. Try removing it again.");
    act(() => result.current.remove(key));
    await waitFor(() => expect(result.current.items).toHaveLength(0));
    expect(discardUpload).toHaveBeenCalledTimes(2);
  });

  it("stops an upload in flight and discards what the server already handed out", async () => {
    let signal: AbortSignal | undefined;
    vi.mocked(putFile).mockImplementation(
      (o) =>
        new Promise((_, reject) => {
          signal = o.signal;
          o.signal.addEventListener("abort", () => reject(new DOMException("Cancelled", "AbortError")));
        }),
    );
    const hook = renderHook(() => useUploads(vi.fn()));
    act(() => hook.result.current.add([file()]));
    await waitFor(() => expect(putFile).toHaveBeenCalled());
    act(() => hook.result.current.remove(hook.result.current.items[0].key));
    await waitFor(() => expect(hook.result.current.items).toHaveLength(0));
    expect(signal?.aborted).toBe(true);
    expect(discardUpload).toHaveBeenCalledWith("asset-1");
  });

  it("discards held uploads when the dialog is cancelled, and says so quietly if that fails", async () => {
    vi.mocked(discardUpload).mockRejectedValue(new ApiError(500, "INTERNAL", "boom"));
    const onProblem = vi.fn();
    const hook = renderHook(() => useUploads(vi.fn(), onProblem));
    act(() => hook.result.current.add([file()]));
    await waitFor(() => expect(hook.result.current.items[0].status).toBe("ready"));
    act(() => hook.result.current.clear());
    expect(hook.result.current.items).toHaveLength(0);
    await waitFor(() => expect(onProblem).toHaveBeenCalled());
    expect(discardUpload).toHaveBeenCalledWith("asset-1");
  });

  it("does not call the server for a file that never got an upload id, or one already added", async () => {
    const hook = renderHook(() => useUploads(vi.fn()));
    act(() => hook.result.current.add([new File(["x"], "doc.pdf", { type: "application/pdf" })]));
    expect(hook.result.current.items[0].status).toBe("failed");
    act(() => hook.result.current.remove(hook.result.current.items[0].key));
    expect(hook.result.current.items).toHaveLength(0);
    expect(discardUpload).not.toHaveBeenCalled();
  });

  it("keeps the too many pending message readable", async () => {
    const message = "You have too many uploads waiting. Add or remove some first.";
    vi.mocked(requestUpload).mockRejectedValue(new ApiError(429, "TOO_MANY_PENDING", message));
    const hook = renderHook(() => useUploads(vi.fn()));
    act(() => hook.result.current.add([file()]));
    await waitFor(() => expect(hook.result.current.items[0].status).toBe("failed"));
    expect(hook.result.current.items[0].error).toBe(message);
  });
});

describe("adding", () => {
  async function describedAndAdd(failWith: unknown) {
    vi.mocked(confirmUpload).mockRejectedValueOnce(failWith);
    const hook = await uploaded();
    act(() => hook.result.current.setAlt(hook.result.current.items[0].key, "A hat"));
    await act(() => hook.result.current.saveAll());
    return hook;
  }

  it.each([
    ["a dropped connection", new ApiError(0, "UNREACHABLE", "Mission Control's server could not be reached.")],
    ["a server problem", new ApiError(503, "BUSY", "Images are being processed right now. Please try again in a moment.")],
    ["a timeout", new ApiError(0, "UNREACHABLE", "Mission Control's server could not be reached.")],
  ])("returns the image to ready after %s, with the reason, so Add works again", async (_n, err) => {
    const { result } = await describedAndAdd(err);
    expect(result.current.items[0].status).toBe("ready");
    expect(result.current.items[0].error).toBe((err as ApiError).message);
    expect(result.current.summary.ready).toBe(1);
    vi.mocked(confirmUpload).mockResolvedValueOnce({} as never);
    await act(() => result.current.saveAll());
    expect(result.current.items[0].status).toBe("done");
    expect(confirmUpload).toHaveBeenCalledTimes(2);
  });

  it("keeps a refusal failed, and removing it does not call the server", async () => {
    const { result } = await describedAndAdd(new ApiError(422, "IMAGE_TOO_LARGE", "That image is too large."));
    expect(result.current.items[0].status).toBe("failed");
    expect(result.current.items[0].error).toBe("That image is too large.");
    act(() => result.current.remove(result.current.items[0].key));
    expect(result.current.items).toHaveLength(0);
    expect(discardUpload).not.toHaveBeenCalled();
  });

  it("can stop an add in flight", async () => {
    let signal: AbortSignal | undefined;
    vi.mocked(confirmUpload).mockReset();
    vi.mocked(confirmUpload).mockImplementation((_id, _alt, s) => {
      signal = s;
      return new Promise((_, reject) => s?.addEventListener("abort", () => reject(new DOMException("Cancelled", "AbortError"))));
    });
    const hook = await uploaded();
    act(() => hook.result.current.setAlt(hook.result.current.items[0].key, "A hat"));
    let done: Promise<void> = Promise.resolve();
    act(() => {
      done = hook.result.current.saveAll();
    });
    await waitFor(() => expect(signal).toBeDefined());
    expect(signal?.aborted).toBe(false);
    hook.unmount();
    expect(signal?.aborted).toBe(true);
    await done;
  });
});
