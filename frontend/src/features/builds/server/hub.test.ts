import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { Hub } from "./hub";

const NO_DIR = "/nonexistent-runner-folder";

function setup(fetchMs = 0) {
  const fetchOverview = vi.fn(() => new Promise((r) => setTimeout(() => r({ runs: [] }), fetchMs)));
  const hub = new Hub({ fetchOverview, readMac: vi.fn(async () => ({ cpu: 1 })), dirs: [NO_DIR] });
  const got: string[] = [];
  const leave = hub.join((event) => got.push(event));
  return { hub, fetchOverview, got, leave };
}

describe("builds hub", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("asks GitHub at most once per four seconds while the runner never stops printing", async () => {
    const { hub, fetchOverview, leave } = setup();
    for (let t = 0; t < 20_000; t += 100) {
      hub.changed();
      await vi.advanceTimersByTimeAsync(100);
    }
    // 1.5s after the first change, then every 4s: 1.5, 5.5, 9.5, 13.5, 17.5.
    expect(fetchOverview).toHaveBeenCalledTimes(5);
    leave();
  });

  it("asks once more when news lands during a call, so no change is lost", async () => {
    const { hub, fetchOverview, leave } = setup(3_000);
    await vi.advanceTimersByTimeAsync(1_600); // first call starts and is still running
    hub.changed();
    await vi.advanceTimersByTimeAsync(5_000); // the waiting change fires while the call runs
    await vi.advanceTimersByTimeAsync(10_000);
    expect(fetchOverview).toHaveBeenCalledTimes(2);
    leave();
  });

  it("shares a fresh answer with the page instead of asking GitHub again", async () => {
    const { hub, fetchOverview, leave } = setup();
    await vi.advanceTimersByTimeAsync(1_600);
    await expect(hub.latest()).resolves.toEqual({ runs: [] });
    expect(fetchOverview).toHaveBeenCalledTimes(1);
    leave();
  });

  it("stops every timer when the last tab leaves", async () => {
    const { fetchOverview, got, leave } = setup();
    await vi.advanceTimersByTimeAsync(1_600);
    leave();
    const seen = got.length;
    await vi.advanceTimersByTimeAsync(10 * 60_000);
    expect(got.length).toBe(seen);
    expect(fetchOverview).toHaveBeenCalledTimes(1);
  });
});
