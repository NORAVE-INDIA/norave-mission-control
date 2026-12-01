import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    include: ["src/**/*.test.{ts,tsx}"],
    css: false,
    // A whole screen walked by a user takes about 1.5 seconds here, but went past the 5 second default on the busy
    // build Mac (footer editor, 2 Dec 2026), so CI failed on time alone.
    testTimeout: 15_000,
  },
});
