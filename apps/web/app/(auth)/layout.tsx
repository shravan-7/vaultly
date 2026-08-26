import "./../(marketing)/envelope.css";

/**
 * Auth Layout - Authentication pages (signin, signup, magic link)
 *
 * Full-page structure for authentication flows, rendered as a sealed
 * envelope: hatch over ink, with the form on a torn-open cream sheet.
 * Pages within this route group provide only the sheet content.
 *
 * @see apps/web/app/(auth)/signin/page.tsx - Login page
 * @see apps/web/app/(auth)/signup/page.tsx - Registration page
 */
export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="env-surface env-hatch flex min-h-screen flex-col bg-[var(--env-ink)] font-[family-name:var(--env-grotesk)] text-[var(--env-cream)] antialiased">
      <div className="relative flex flex-1 items-center justify-center px-4 py-12">
        <div className="w-full max-w-md">{children}</div>
      </div>
    </div>
  );
}
