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
  // Headers that are the same on every response (Slice 7.1). The CSP is
  // per request, so proxy.ts sets it. Caddy sets some of these too; the app
  // sets them itself so they hold behind any proxy, or none.
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          // For browsers without CSP frame-ancestors.
          { key: "X-Frame-Options", value: "DENY" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          {
            key: "Permissions-Policy",
            value: [
              "accelerometer=()",
              "autoplay=()",
              "bluetooth=()",
              "browsing-topics=()",
              "camera=()",
              "display-capture=()",
              "geolocation=()",
              "gyroscope=()",
              "hid=()",
              "magnetometer=()",
              "microphone=()",
              "midi=()",
              "payment=()",
              "serial=()",
              "usb=()",
            ].join(", "),
          },
        ],
      },
    ];
  },
  // Route aliases that resolve before any component renders. /settings is
  // a directory of sections with no index of its own; a redirect here (not
  // a redirect() page component) keeps the alias without rendering — and
  // measuring — a page whose only act is to throw.
  async redirects() {
    return [{ source: "/settings", destination: "/settings/profile", permanent: false }];
  },
};

export default nextConfig;
