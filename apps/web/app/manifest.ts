import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "Vaultly - Secure Credential Sharing",
    short_name: "Vaultly",
    description:
      "Secure, team-oriented credential and secret sharing platform with AES-256-GCM encryption and full audit logging.",
    start_url: "/",
    display: "standalone",
    background_color: "#101318",
    theme_color: "#a8c5ab",
    icons: [
      {
        src: "/icon-192.png",
        sizes: "192x192",
        type: "image/png",
        purpose: "any",
      },
      {
        src: "/icon-512.png",
        sizes: "512x512",
        type: "image/png",
        purpose: "any",
      },
    ],
  };
}
