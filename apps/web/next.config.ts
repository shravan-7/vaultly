import type { NextConfig } from "next";
import path from "path";

const nextConfig: NextConfig = {
  // Enable standalone output for Docker deployment
  output: "standalone",
  turbopack: {
    root: path.join(__dirname, "."),
  },
};

export default nextConfig;
