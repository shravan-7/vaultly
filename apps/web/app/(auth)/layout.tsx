import type { Metadata } from "next";

/**
 * Auth Layout - Authentication pages (signin, signup, magic link)
 *
 * Full-page structure for authentication flows, rendered as a sealed
 * envelope: hatch over ink, with the form on an opened cream sheet.
 * Pages within this route group provide only the sheet content.
 *
 * @see apps/web/app/(auth)/signin/page.tsx - Login page
 * @see apps/web/app/(auth)/signup/page.tsx - Registration page
 */
export const metadata: Metadata = {
  title: "Sign in",
};

export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <main
      id="main"
      className="env-surface env-hatch bg-env-ink font-grotesk text-env-cream flex min-h-screen flex-col antialiased"
    >
      <div className="relative flex flex-1 items-center justify-center px-4 py-12">
        <div className="w-full max-w-md">{children}</div>
      </div>
    </main>
  );
}
