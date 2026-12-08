import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Signing in with Google",
  robots: { index: false },
};

export default function GoogleSignInLayout({ children }: { children: React.ReactNode }) {
  return children;
}
