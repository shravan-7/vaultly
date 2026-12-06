import type { Metadata } from "next";

/**
 * The reset link carries a single-use token in its fragment: never index the
 * page, and never send a referrer from it.
 */
export const metadata: Metadata = {
  title: "Choose a new password",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

export default function ResetPasswordLayout({ children }: { children: React.ReactNode }) {
  return children;
}
