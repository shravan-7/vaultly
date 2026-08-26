import type { Metadata, Viewport } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import { ClientRoot } from "@/components/providers/client-root";
import "./globals.css";

const geistSans = Geist({
  variable: "--font-geist-sans",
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
  themeColor: "#16181d",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`${geistSans.variable} ${geistMono.variable} h-full`}
      suppressHydrationWarning
    >
      <body className="flex min-h-full flex-col">
        <a
          href="#main"
          className="env-num bg-env-indigo text-env-cream sr-only rounded-sm px-4 py-2.5 text-[12px] tracking-[0.14em] uppercase focus:not-sr-only focus:absolute focus:top-3 focus:left-3 focus:z-100"
        >
          Skip to content
        </a>
        <ClientRoot>{children}</ClientRoot>
      </body>
    </html>
  );
}
