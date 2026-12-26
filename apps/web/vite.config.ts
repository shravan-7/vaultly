import { readdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { brotliCompress, gzip } from "node:zlib";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vite";

/** The packages every page needs. */
const VENDOR =
  /node_modules.(react|react-dom|scheduler|@tanstack|axios|zustand|clsx|tailwind-merge)./;

const root = path.dirname(fileURLToPath(import.meta.url));

/**
 * Compresses the scripts and styles once, as small as they get, instead of
 * every time one is asked for. The web server sends these (Caddyfile).
 */
function precompress(): Plugin {
  return {
    name: "precompress",
    apply: "build",
    async writeBundle({ dir }) {
      const assets = path.join(dir ?? "dist", "assets");
      const files = (await readdir(assets)).filter((name) => /\.(js|css)$/.test(name));
      await Promise.all(
        files.map(async (name) => {
          const file = path.join(assets, name);
          const content = await readFile(file);
          await Promise.all([
            writeFile(`${file}.br`, await promisify(brotliCompress)(content)),
            writeFile(`${file}.gz`, await promisify(gzip)(content, { level: 9 })),
          ]);
        }),
      );
    },
  };
}

/** /config.json in development, as the web server answers it (Caddyfile). */
function config(): Plugin {
  return {
    name: "config",
    configureServer({ middlewares }) {
      middlewares.use("/config.json", (_, res) => {
        res.setHeader("Content-Type", "application/json");
        res.end(JSON.stringify({ sourceUrl: process.env.SOURCE_URL ?? "" }));
      });
    },
  };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), config(), precompress()],
  resolve: { alias: { "@": root } },
  server: { port: 3000, strictPort: true },
  // Nothing inlined: the Content-Security-Policy allows no data: fonts.
  build: {
    assetsInlineLimit: 0,
    rolldownOptions: {
      output: {
        // What many pages share comes in three files, not a hundred small
        // ones: each is a round trip, and a slow connection feels them.
        codeSplitting: {
          minSize: 20_000,
          groups: [
            { name: "vendor", test: VENDOR, priority: 2 },
            { name: "app", minShareCount: 15, priority: 1 },
            { name: "shared", minShareCount: 3 },
          ],
        },
      },
    },
  },
});
