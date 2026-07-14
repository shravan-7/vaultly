import path from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)));

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      // Mirror tsconfig `@/*` → project root. Safe with scoped packages:
      // the alias only matches `@/` (prefix) or exact `@`, never `@scope/...`.
      "@": root,
    },
  },
  test: {
    environment: "happy-dom",
    globals: true,
    setupFiles: ["./test-setup.ts"],
    include: ["**/*.test.{ts,tsx}"],
  },
});
