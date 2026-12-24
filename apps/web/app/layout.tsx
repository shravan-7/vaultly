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
  title: {
    default: "Vaultly",
    template: "%s | Vaultly",
  },
  description: "Your team's secrets, on your own server.",
  // A private instance: nothing here belongs in a search index.
  robots: { index: false, follow: false },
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
          className="bg-sage-fill text-sage-ink skip-link rounded-lg px-4 py-2.5 text-[13px] font-medium"
        >
          Skip to content
        </a>
        <ClientRoot>{children}</ClientRoot>
      </body>
    </html>
  );
}
