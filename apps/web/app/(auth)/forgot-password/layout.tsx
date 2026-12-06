import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Forgot password",
  description: "Get a link to choose a new Vaultly password.",
};

export default function ForgotPasswordLayout({ children }: { children: React.ReactNode }) {
  return children;
}
