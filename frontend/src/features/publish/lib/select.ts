/** Adds or removes a version from the picked ones. At most two stay picked, the oldest pick drops first. */
export function toggleVersion(picked: readonly number[], n: number): number[] {
  if (picked.includes(n)) return picked.filter((p) => p !== n);
  return [...picked, n].slice(-2);
}
