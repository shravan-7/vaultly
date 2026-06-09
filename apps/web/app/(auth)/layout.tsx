/**
 * Auth Layout - Authentication pages (signin, signup, magic link)
 *
 * This layout provides the full-page structure for authentication flows.
 * Pages within this route group provide only the card content.
 *
 * @see apps/web/app/(auth)/signin/page.tsx - Login page
 * @see apps/web/app/(auth)/signup/page.tsx - Registration page
 */
export default function AuthLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col antialiased">
      {/* Subtle background treatment - emerald accent */}
      <div className="pointer-events-none absolute inset-0 overflow-hidden">
        <div className="bg-accent/5 absolute top-0 -right-20 size-60 rounded-full blur-[80px]"></div>
        <div className="bg-accent/5 absolute -bottom-20 -left-20 size-60 rounded-full blur-[80px]"></div>
      </div>

      <div className="relative flex flex-1 items-center justify-center px-4 py-12">
        <div className="w-full max-w-md">{children}</div>
      </div>
    </div>
  );
}
