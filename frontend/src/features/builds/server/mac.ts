import { execFile } from "node:child_process";
import { statfs } from "node:fs/promises";
import { cpus, totalmem } from "node:os";
import { promisify } from "node:util";

const run = promisify(execFile);

/** Busy share of all cores over a short window, 0 to 100. */
async function cpuPercent(windowMs = 300): Promise<number> {
  const sum = () => cpus().reduce((a, c) => ({ idle: a.idle + c.times.idle, all: a.all + Object.values(c.times).reduce((x, y) => x + y, 0) }), { idle: 0, all: 0 });
  const a = sum();
  await new Promise((r) => setTimeout(r, windowMs));
  const b = sum();
  const all = b.all - a.all;
  return all > 0 ? Math.round(100 * (1 - (b.idle - a.idle) / all)) : 0;
}

/** Memory in use the way Activity Monitor counts it: app memory (anonymous less purgeable), wired and compressed. */
export function usedMemory(vmStat: string): number {
  const size = Number(/page size of (\d+) bytes/.exec(vmStat)?.[1] ?? 16384);
  const pages = (label: string) => Number(new RegExp(`${label}:\\s+(\\d+)`).exec(vmStat)?.[1] ?? 0);
  const app = Math.max(0, pages("Anonymous pages") - pages("Pages purgeable"));
  return (app + pages("Pages wired down") + pages("Pages occupied by compressor")) * size;
}

/** The Mac this page runs on: CPU, memory and free disk. Read live, never stored. */
export async function macStats() {
  const [cpu, vm, disk] = await Promise.all([
    cpuPercent(),
    run("vm_stat", [], { timeout: 3000 }).then((r) => r.stdout).catch(() => ""),
    // macOS keeps everything a person stores on the Data volume.
    statfs("/System/Volumes/Data").catch(() => statfs("/")),
  ]);
  const total = totalmem();
  return {
    cpu,
    cores: cpus().length,
    memoryUsed: vm ? usedMemory(vm) : null,
    memoryTotal: total,
    diskFree: disk.bavail * disk.bsize,
    diskTotal: disk.blocks * disk.bsize,
  };
}
