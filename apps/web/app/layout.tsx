import type { Metadata, Viewport } from "next";
import { headers } from "next/headers";
import { Geist_Mono, Inter } from "next/font/google";
import { ClientRoot } from "@/components/providers/client-root";
import "./globals.css";

const inter = Inter({
  variable: "--font-inter",
  subsets: ["latin"],
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  metadataBase: new URL(process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000"),
  title: {
    default: "Vaultly - Secure Credential Sharing",
    template: "%s | Vaultly",
  },
  description:
    "Self-hosted credential sharing for engineering teams. Store secrets with AES-256-GCM encryption, share them with expiring links, and record every open in the audit log.",
  keywords: ["credentials", "secrets", "password manager", "team security", "AES-256"],
  authors: [{ name: "Vaultly" }],
  openGraph: {
    type: "website",
    siteName: "Vaultly",
    title: "Vaultly — Sealed credential sharing for engineering teams",
    description:
      "Self-hosted, open source, and honest about what it records: every open lands in the audit log.",
  },
  twitter: {
    card: "summary_large_image",
    title: "Vaultly — Sealed credential sharing for engineering teams",
    description:
      "Self-hosted, open source, and honest about what it records: every open lands in the audit log.",
  },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: [
    { media: "(prefers-color-scheme: dark)", color: "#101318" },
    { media: "(prefers-color-scheme: light)", color: "#f6f6f2" },
  ],
};

/**
 * Runs before first paint: resolves the theme (saved choice, else the OS
 * preference) and sets the `dark` class on <html>. Inline and blocking so
 * neither theme ever flashes. The toggle (components/app/theme-toggle)
 * writes the same key. It carries the request's CSP nonce (Slice 7.1), or
 * the policy would refuse it.
 */
const themeInit = `(function(){try{var t=localStorage.getItem("vaultly.theme");var d=t?t==="dark":window.matchMedia("(prefers-color-scheme: dark)").matches;document.documentElement.classList.toggle("dark",d);}catch(e){}})();`;

export default async function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  // Set by proxy.ts. Reading it renders every page per request, which a
  // per-request nonce needs anyway.
  const nonce = (await headers()).get("x-nonce") ?? undefined;
  return (
    <html
      lang="en"
      className={`${inter.variable} ${geistMono.variable} h-full`}
      suppressHydrationWarning
    >
      <head>
        <script nonce={nonce} dangerouslySetInnerHTML={{ __html: themeInit }} />
      </head>
      <body className="flex min-h-full flex-col">
        <a
          href="#main"
          className="bg-sage-fill text-sage-ink skip-link rounded-lg px-4 py-2.5 text-[12px] font-medium"
        >
          Skip to content
        </a>
        <ClientRoot>{children}</ClientRoot>
      </body>
    </html>
  );
}
