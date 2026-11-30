/** The team Mac's runners: norave-mac, plus norave-mac-2 so two jobs run side by side (owner, 2026-11-30). */
export const RUNNER = "norave-mac";

/** True for any of the team Mac's runners, as GitHub names them on each job. */
export function isMac(name: string | null | undefined): boolean {
  return Boolean(name && (name === RUNNER || name.startsWith(`${RUNNER}-`)));
}

/** The runner folders on the Mac, one per runner, in the order they were set up. */
export const RUNNER_FOLDERS = ["actions-runner", "actions-runner-2"] as const;
