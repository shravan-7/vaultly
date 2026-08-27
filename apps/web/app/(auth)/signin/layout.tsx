import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Sign in",
  description: "Open your Vaultly vault — every opening is logged, and access is revocable.",
};

export default function SignInLayout({ children }: { children: React.ReactNode }) {
  return children;
}
