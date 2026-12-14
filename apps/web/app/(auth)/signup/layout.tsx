import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Sign up",
  description: "Create a Vaultly account on this instance — two minutes to your first secret.",
};

export default function SignUpLayout({ children }: { children: React.ReactNode }) {
  return children;
}
