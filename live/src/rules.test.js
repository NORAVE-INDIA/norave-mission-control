import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { bearer, isRoom, readNote, sameSecret } from "./rules.js";

const ORDER = "order-01a1f0e2-4dfa-72ff-967a-4576ffea3f22";

describe("notes", () => {
  it("takes a known topic for a known room, with a short plain reference", () => {
    assert.deepEqual(readNote({ room: "mc", topic: "orders", ref: "NRV-1002" }), { room: "mc", note: { topic: "orders", ref: "NRV-1002" } });
    assert.deepEqual(readNote({ room: ORDER, topic: "orders" }), { room: ORDER, note: { topic: "orders", ref: "" } });
  });

  it("refuses anything else, so no personal data or unknown kind ever goes out", () => {
    for (const bad of [
      null,
      "orders",
      { room: "mc", topic: "secrets" },
      { room: "all", topic: "orders" },
      { room: "order-123", topic: "orders" },
      { room: "mc", topic: "orders", ref: "asha@example.com" },
      { room: "mc", topic: "orders", ref: "x".repeat(41) },
      { room: "mc", topic: "orders", ref: 7 },
    ]) {
      assert.equal(readNote(bad), null, JSON.stringify(bad));
    }
  });

  it("knows its rooms", () => {
    assert.ok(isRoom("mc") && isRoom("mcp") && isRoom(ORDER));
    assert.ok(!isRoom("mc2") && !isRoom("mcpx") && !isRoom("") && !isRoom(undefined));
  });
  it("tells app update streams that the tools changed", () => {
    assert.deepEqual(readNote({ room: "mcp", topic: "tools" }), { room: "mcp", note: { topic: "tools", ref: "" } });
  });
});

describe("secrets", () => {
  const s = "k".repeat(40);
  it("matches only the same long secret", () => {
    assert.ok(sameSecret(s, s));
    assert.ok(!sameSecret(s, `${"k".repeat(39)}x`));
    assert.ok(!sameSecret("short", "short"));
    assert.ok(!sameSecret(s, undefined));
  });

  it("reads a bearer secret", () => {
    assert.equal(bearer(`Bearer ${s}`), s);
    assert.equal(bearer(`Basic ${s}`), "");
    assert.equal(bearer(null), "");
  });
});
