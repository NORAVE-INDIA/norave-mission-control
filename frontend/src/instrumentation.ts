/**
 * Runs once when the server starts. Locally only (`next dev` on the team Mac), it starts the builds
 * hub with the terminal logger, so every GitHub build and deploy is drawn in the `npm run norave`
 * terminal even when no Builds page is open, and resumes builds that failed when the internet dropped.
 * Staging and production skip it entirely.
 */
export async function register() {
  if (process.env.NEXT_RUNTIME !== "nodejs" || process.env.NODE_ENV !== "development") return;
  const [{ hub }, { terminalLogger, sayLine }, { autoResume }] = await Promise.all([
    import("@/features/builds/server/hub"),
    import("@/features/builds/server/terminal-log"),
    import("@/features/builds/server/resume"),
  ]);
  hub.join(terminalLogger(), { mac: false });
  // A build that failed because the internet dropped is resumed (failed jobs only) once it is back.
  hub.join(autoResume(sayLine), { mac: false });
}
