import type { NextConfig } from "next";
import path from "path";

const nextConfig: NextConfig = {
  // Enable standalone output for Docker deployment
  output: "standalone",
  // The E2E suite builds into its own directory (NEXT_DIST_DIR=.next-e2e) so
  // it never clobbers a developer's running `next dev` output in `.next`.
  distDir: process.env.NEXT_DIST_DIR || ".next",
  turbopack: {
    root: path.join(__dirname, "."),
  },
};

export default nextConfig;
