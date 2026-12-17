import type { Metadata, Viewport } from "next";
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
    default: "Vaultly - Secure Credential Sharing",
    template: "%s | Vaultly",
  },
  description:
    "Secure, team-oriented credential and secret sharing platform. Encrypt, share, and monitor access to sensitive credentials with AES-256-GCM encryption and full audit logging.",
  keywords: ["credentials", "secrets", "password manager", "team security", "AES-256"],
  authors: [{ name: "Vaultly" }],
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: [
    { media: "(prefers-color-scheme: dark)", color: "#101318" },
    { media: "(prefers-color-scheme: light)", color: "#f3f4f6" },
  ],
};

/**
 * Runs before first paint: resolves the theme (saved choice, else the OS
 * preference) and sets the `dark` class on <html>. Inline and blocking so
 * neither theme ever flashes. The toggle (components/app/theme-toggle)
 * writes the same key.
 */
const themeInit = `(function(){try{var t=localStorage.getItem("vaultly.theme");var d=t?t==="dark":window.matchMedia("(prefers-color-scheme: dark)").matches;document.documentElement.classList.toggle("dark",d);}catch(e){}})();`;

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`${inter.variable} ${geistMono.variable} h-full`}
      suppressHydrationWarning
    >
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeInit }} />
      </head>
      <body className="flex min-h-full flex-col">
        <a
          href="#main"
          className="bg-sage-fill text-sage-ink sr-only rounded-lg px-4 py-2.5 text-[12px] font-medium focus:not-sr-only focus:absolute focus:top-3 focus:left-3 focus:z-100"
        >
          Skip to content
        </a>
        <ClientRoot>{children}</ClientRoot>
      </body>
    </html>
  );
}
