import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

/**
 * The steps an app gives for what it does not do (Phase 18, how_to_in_mission_control) live in one file the Go server
 * reads. They must stay true to the screens: every page exists, and every button name in quotes is on a screen, so a
 * renamed button fails here until its steps are updated.
 */
type Step = { id: string; page: string; steps: string[] };

const steps: Step[] = JSON.parse(readFileSync(join(process.cwd(), "../backend/internal/mcp/howto_steps.json"), "utf8"));

function screenText(dir: string): string {
  let out = "";
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) out += screenText(p);
    else if (name.endsWith(".tsx") && !name.endsWith(".test.tsx")) out += readFileSync(p, "utf8");
  }
  return out;
}

const screens = screenText(join(process.cwd(), "src"));

describe("how to steps", () => {
  it.each(steps.map((s) => [s.id, s] as const))("%s opens a real page", (_id, s) => {
    expect(existsSync(join(process.cwd(), "src/app/(dashboard)", s.page, "page.tsx")), s.page).toBe(true);
  });

  it.each(steps.map((s) => [s.id, s] as const))("%s names buttons that are on the screens", (_id, s) => {
    for (const line of s.steps) {
      for (const [, label] of line.matchAll(/"([^"]+)"/g)) {
        expect(screens.includes(label), `"${label}" in ${s.id}`).toBe(true);
      }
    }
  });
});
