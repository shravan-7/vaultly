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
  keywords: [
    "credentials",
    "secrets",
    "password manager",
    "team security",
    "AES-256",
  ],
  authors: [{ name: "Vaultly" }],
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#fafafa" },
    { media: "(prefers-color-scheme: dark)", color: "#262626" },
  ],
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`${geistSans.variable} ${geistMono.variable} dark h-full`}
      suppressHydrationWarning
    >
      <body className="flex min-h-full flex-col">
        <ClientRoot>{children}</ClientRoot>
      </body>
    </html>
  );
}
